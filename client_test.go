package tesseractpro

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tesseractpro-io/tesseractpro-go/internal/mockapi"
)

const (
	testLayoutID    = "5a7b9c1d-2e3f-4a5b-8c6d-7e8f9a0b1c2d"
	testScriptID    = "2b7d4c1e-9f3a-4e6b-8c2d-1a5f7e9b3c4d"
	testIndicatorID = "6f1e2d3c-4b5a-4968-8778-695a4b3c2d1e"
	testDrawingID   = "0c4d2a1b-6e8f-4a0b-9c1d-2e3f4a5b6c7d"
	testToolID      = "7f0c6a52-2b8e-4c41-9a51-0d2f3c8e9b10"
	testAccountID   = "8a3e5c1f-2b4d-4e6f-9a1b-3c5d7e9f0a2b"
	testOrderID     = "4f2a9c7e-1b3d-4e5f-8a6b-7c9d0e1f2a3b"
)

func testDrawingCreate() DrawingCreate {
	return DrawingCreate{
		Market:    "btcusdt",
		Timeframe: "1h",
		ToolID:    testToolID,
		Points:    []Point{{Time: 1765958400000, Price: 101250.5}, {Time: 1766044800000, Price: 103900}},
		Constants: map[string]any{"color": "#2962ff", "width": 2},
	}
}

// newTestClient returns a client for srv with instant retries.
func newTestClient(t *testing.T, srv *mockapi.Server, opts ...Option) *Client {
	t.Helper()
	c, err := NewClient(append([]Option{WithAPIKey(mockapi.APIKey), WithBaseURL(srv.URL)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	c.backoff = backoff{base: time.Millisecond, max: 2 * time.Millisecond, maxRetryAfter: time.Second}
	return c
}

func TestNewClientNeedsAKey(t *testing.T) {
	t.Setenv("TESSERACTPRO_API_KEY", "")
	if _, err := NewClient(); err == nil {
		t.Fatal("NewClient without a key succeeded")
	}
	t.Setenv("TESSERACTPRO_API_KEY", mockapi.APIKey)
	t.Setenv("TESSERACTPRO_BASE_URL", "")
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	if c.apiKey != mockapi.APIKey || c.baseURL != DefaultBaseURL {
		t.Fatalf("key %q base %q", c.apiKey, c.baseURL)
	}
}

func TestRequestEncoding(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	ctx := context.Background()

	start := time.UnixMilli(1765958400000)
	end := time.UnixMilli(1766044800000)
	if _, err := c.Markets.Candles(ctx, "btcusdt", &ListCandlesParams{Timeframe: "4h", Start: start, End: end, Limit: 5000, Cursor: "abc"}); err != nil {
		t.Fatal(err)
	}
	q := srv.Requests("listCandles")[0].HTTP.URL.Query()
	want := map[string]string{"timeframe": "4h", "start": "1765958400000", "end": "1766044800000", "limit": "5000", "cursor": "abc"}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("candles %s = %q, want %q", k, q.Get(k), v)
		}
	}

	if _, err := c.Markets.Quotes(ctx, []string{"btcusdt", "ethusdt", "eurusd"}); err != nil {
		t.Fatal(err)
	}
	if got := srv.Requests("listQuotes")[0].HTTP.URL.Query().Get("markets"); got != "btcusdt,ethusdt,eurusd" {
		t.Errorf("markets = %q", got)
	}

	r := srv.Requests("listCandles")[0].HTTP
	if r.Header.Get("Authorization") != "Bearer "+mockapi.APIKey {
		t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
	}
	if ua := r.Header.Get("User-Agent"); ua != "tesseractpro-go/"+Version {
		t.Errorf("User-Agent = %q", ua)
	}
}

func TestDecodedResponses(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	ctx := context.Background()

	layout, err := c.Layouts.Get(ctx, testLayoutID)
	if err != nil {
		t.Fatal(err)
	}
	if len(layout.Charts) != 2 || layout.Name != "Crypto desk" || layout.ChartCount != 2 {
		t.Fatalf("layout = %+v", layout)
	}
	if layout.ETag == "" || layout.Charts[0].ETag != layout.ETag {
		t.Errorf("ETags: layout %q chart %q", layout.ETag, layout.Charts[0].ETag)
	}
	if follow := layout.Charts[1]; follow.Market != nil || follow.Timeframe != nil || follow.Placement != PlacementFloating {
		t.Errorf("follow-app chart = %+v", follow)
	}

	quotes, err := c.Markets.Quotes(ctx, []string{"btcusdt", "eurusd"})
	if err != nil {
		t.Fatal(err)
	}
	if quotes.Data[0].Price == nil || *quotes.Data[0].Price != 101873.5 || quotes.Data[1].Price != nil {
		t.Errorf("quotes = %+v", quotes.Data)
	}

	d, err := c.Drawings.Get(ctx, testDrawingID)
	if err != nil {
		t.Fatal(err)
	}
	if d.ETag != `"d1766052902418000"` || len(d.Points) != 2 || d.Constants["color"] != "#2962ff" || *d.Timeframe != "1h" {
		t.Errorf("drawing = %+v", d)
	}
	if c.RateLimit().Limit != 600 || c.RateLimit().Remaining != 599 || c.RateLimit().Reset != time.Second {
		t.Errorf("rate limit = %+v", c.RateLimit())
	}
}

func TestTypedErrors(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv, WithMaxRetries(0))
	ctx := context.Background()

	cases := []struct {
		resp  mockapi.Response
		check func(t *testing.T, err error)
	}{
		{mockapi.Problem(401, "api-key-expired"), func(t *testing.T, err error) {
			var e *AuthenticationError
			if !errors.As(err, &e) || e.Code != CodeAPIKeyExpired || e.Status != 401 {
				t.Errorf("%T %v", err, err)
			}
		}},
		{mockapi.Problem(402, "plan-required"), func(t *testing.T, err error) {
			var e *PlanRequiredError
			if !errors.As(err, &e) {
				t.Errorf("%T %v", err, err)
			}
		}},
		{mockapi.Problem(403, "insufficient-scope", "scope", "market:read"), func(t *testing.T, err error) {
			var e *PermissionError
			if !errors.As(err, &e) || e.Scope != ScopeMarketRead || e.RequestID != "req_mock" {
				t.Errorf("%T %+v", err, err)
			}
		}},
		{mockapi.Problem(404, "trades-not-recorded"), func(t *testing.T, err error) {
			var e *NotFoundError
			if !errors.As(err, &e) || e.Code != CodeTradesNotRecorded {
				t.Errorf("%T %v", err, err)
			}
		}},
		{mockapi.Problem(422, "unsupported-timeframe"), func(t *testing.T, err error) {
			var e *ValidationError
			if !errors.As(err, &e) || e.Code != CodeUnsupportedTimeframe {
				t.Errorf("%T %v", err, err)
			}
		}},
		{mockapi.Problem(429, "rate-limited", http.Header{"Retry-After": {"7"}}), func(t *testing.T, err error) {
			var e *RateLimitError
			if !errors.As(err, &e) || e.RetryAfter != 7*time.Second {
				t.Errorf("%T %+v", err, err)
			}
		}},
		{mockapi.Problem(500, "internal"), func(t *testing.T, err error) {
			var e *ServerError
			var base *APIError
			if !errors.As(err, &e) || !errors.As(err, &base) || base.Status != 500 {
				t.Errorf("%T %v", err, err)
			}
		}},
		{mockapi.Problem(400, "invalid-request"), func(t *testing.T, err error) {
			var e *BadRequestError
			if !errors.As(err, &e) {
				t.Errorf("%T %v", err, err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.resp.Body.(map[string]any)["code"].(string), func(t *testing.T) {
			srv.Handle("listCandles", func(*mockapi.Request) mockapi.Response { return tc.resp })
			_, err := c.Markets.Candles(ctx, "btcusdt", &ListCandlesParams{Timeframe: "1h"})
			if err == nil {
				t.Fatal("no error")
			}
			tc.check(t, err)
		})
	}
}

func TestValidationErrorFields(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	srv.Handle("createDrawing", func(*mockapi.Request) mockapi.Response {
		return mockapi.Problem(422, "validation-failed", "errors", []map[string]string{
			{"field": "points", "message": "the tool takes 2 points, got 3"},
			{"field": "constants.width", "message": "must be at most 10"},
		})
	})
	_, err := c.Drawings.Create(context.Background(), testLayoutID, testDrawingCreate())
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Errors) != 2 || ve.Errors[1].Field != "constants.width" {
		t.Fatalf("%T %+v", err, err)
	}
	if n := len(srv.Requests("createDrawing")); n != 1 {
		t.Fatalf("422 was retried: %d requests", n)
	}
}

func TestNonProblemErrorBody(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv, WithMaxRetries(0))
	srv.Handle("getMe", func(*mockapi.Request) mockapi.Response {
		return mockapi.Response{Status: 502, Header: http.Header{"Request-Id": {"req_x"}}, Raw: []byte("<html>bad gateway</html>"), ContentType: "text/html"}
	})
	_, err := c.Me.Get(context.Background())
	var se *ServerError
	if !errors.As(err, &se) || se.Code != "" || se.RequestID != "req_x" || se.Problem != nil {
		t.Fatalf("%T %+v", err, err)
	}
}

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestRetriesHonourRetryAfterAndReuseIdempotencyKey(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	var calls atomic.Int32
	srv.Handle("createDrawing", func(*mockapi.Request) mockapi.Response {
		switch calls.Add(1) {
		case 1:
			return mockapi.Problem(429, "rate-limited", http.Header{"Retry-After": {"0"}})
		case 2:
			return mockapi.Problem(503, "unavailable")
		}
		return mockapi.JSON(201, mockapi.FixtureBody(t, "Drawing"), "ETag", `"d2"`)
	})
	d, err := c.Drawings.Create(context.Background(), testLayoutID, testDrawingCreate())
	if err != nil {
		t.Fatal(err)
	}
	if d.ETag != `"d2"` {
		t.Errorf("ETag %q", d.ETag)
	}
	reqs := srv.Requests("createDrawing")
	if len(reqs) != 3 {
		t.Fatalf("%d attempts, want 3", len(reqs))
	}
	key := reqs[0].HTTP.Header.Get("Idempotency-Key")
	if !uuidV4.MatchString(key) {
		t.Fatalf("Idempotency-Key %q is not a UUIDv4", key)
	}
	for i, r := range reqs {
		if got := r.HTTP.Header.Get("Idempotency-Key"); got != key {
			t.Errorf("attempt %d key %q, want %q", i, got, key)
		}
		if string(r.Body) != string(reqs[0].Body) {
			t.Errorf("attempt %d body differs", i)
		}
	}

	// A second create gets a new key; a caller's key is used as is.
	if _, err := c.Drawings.Create(context.Background(), testLayoutID, testDrawingCreate(), WithIdempotencyKey("order-42")); err != nil {
		t.Fatal(err)
	}
	if got := srv.Requests("createDrawing")[3].HTTP.Header.Get("Idempotency-Key"); got != "order-42" {
		t.Errorf("caller key %q", got)
	}
}

func TestRetryGivesUpAfterMaxRetries(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	srv.Handle("getMe", func(*mockapi.Request) mockapi.Response { return mockapi.Problem(503, "unavailable") })
	_, err := c.Me.Get(context.Background())
	var se *ServerError
	if !errors.As(err, &se) || se.Code != CodeUnavailable {
		t.Fatalf("%T %v", err, err)
	}
	if n := len(srv.Requests("getMe")); n != DefaultMaxRetries+1 {
		t.Fatalf("%d attempts, want %d", n, DefaultMaxRetries+1)
	}
}

func TestNoRetry(t *testing.T) {
	cases := []struct {
		name string
		op   string
		resp mockapi.Response
		call func(c *Client) error
	}{
		{"PATCH is not idempotent", "updateDrawing", mockapi.Problem(503, "unavailable"), func(c *Client) error {
			_, err := c.Drawings.Update(context.Background(), testDrawingID, DrawingUpdate{Hidden: Ptr(true)})
			return err
		}},
		{"500 is not retried", "getMe", mockapi.Problem(500, "internal"), func(c *Client) error {
			_, err := c.Me.Get(context.Background())
			return err
		}},
		{"Retry-After beyond the cap", "getMe", mockapi.Problem(429, "rate-limited", http.Header{"Retry-After": {"3600"}}), func(c *Client) error {
			_, err := c.Me.Get(context.Background())
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := mockapi.New(t)
			c := newTestClient(t, srv)
			srv.Handle(tc.op, func(*mockapi.Request) mockapi.Response { return tc.resp })
			if err := tc.call(c); err == nil {
				t.Fatal("no error")
			}
			if n := len(srv.Requests(tc.op)); n != 1 {
				t.Fatalf("%d attempts, want 1", n)
			}
		})
	}
}

// failingTransport fails the first n round trips with a network error.
type failingTransport struct {
	n    atomic.Int32
	base http.RoundTripper
}

func (f *failingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if f.n.Add(-1) >= 0 {
		return nil, errors.New("connection reset by peer")
	}
	return f.base.RoundTrip(r)
}

func TestNetworkErrorsAreRetried(t *testing.T) {
	srv := mockapi.New(t)
	ft := &failingTransport{base: http.DefaultTransport}
	ft.n.Store(2)
	c := newTestClient(t, srv, WithHTTPClient(&http.Client{Transport: ft}))
	if _, err := c.Me.Get(context.Background()); err != nil {
		t.Fatal(err)
	}
	ft.n.Store(3)
	if _, err := c.Me.Get(context.Background()); err == nil {
		t.Fatal("three network errors with two retries succeeded")
	}
}

func TestRetryWaitStopsOnContextCancel(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	c.backoff = defaultBackoff
	srv.Handle("getMe", func(*mockapi.Request) mockapi.Response {
		return mockapi.Problem(429, "rate-limited", http.Header{"Retry-After": {"30"}})
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.Me.Get(ctx)
	if time.Since(start) > 5*time.Second {
		t.Fatal("waited for Retry-After despite the cancelled context")
	}
	var rl *RateLimitError
	if !errors.As(err, &rl) || rl.RetryAfter != 30*time.Second {
		t.Fatalf("%T %v", err, err)
	}
}

func TestBackoffDelay(t *testing.T) {
	b := defaultBackoff
	for attempt := range 8 {
		d := b.delay(attempt)
		full := min(b.base<<attempt, b.max)
		if d < full/2 || d > full {
			t.Errorf("attempt %d: %v outside [%v, %v]", attempt, d, full/2, full)
		}
	}
	now := time.Now()
	h := http.Header{"Retry-After": {now.Add(10 * time.Second).UTC().Format(http.TimeFormat)}}
	if d, ok := parseRetryAfter(h, now); !ok || d < 9*time.Second || d > 10*time.Second {
		t.Errorf("HTTP-date Retry-After: %v %v", d, ok)
	}
}

func TestIfMatch(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	ctx := context.Background()
	d, err := c.Drawings.Get(ctx, testDrawingID)
	if err != nil {
		t.Fatal(err)
	}
	srv.Handle("deleteDrawing", func(r *mockapi.Request) mockapi.Response {
		if r.HTTP.Header.Get("If-Match") != d.ETag {
			return mockapi.Problem(412, "precondition-failed", http.Header{"ETag": {`"d9"`}})
		}
		return mockapi.Response{Status: 204}
	})
	if err := c.Drawings.Delete(ctx, testDrawingID, WithIfMatchResource(d)); err != nil {
		t.Fatal(err)
	}
	err = c.Drawings.Delete(ctx, testDrawingID, WithIfMatch(`"d0"`))
	var pf *PreconditionFailedError
	if !errors.As(err, &pf) || pf.CurrentETag != `"d9"` {
		t.Fatalf("%T %v", err, err)
	}
}

// pagedMarkets serves n pages of one market each.
func pagedMarkets(t *testing.T, srv *mockapi.Server, pages int) {
	srv.Handle("listMarkets", func(r *mockapi.Request) mockapi.Response {
		page := 0
		if cur := r.HTTP.URL.Query().Get("cursor"); cur != "" {
			page, _ = strconv.Atoi(cur)
		}
		m := mockapi.FixtureBody(t, "Market")
		m["id"] = "m" + strconv.Itoa(page)
		var next any
		if page+1 < pages {
			next = strconv.Itoa(page + 1)
		}
		return mockapi.JSON(200, map[string]any{"data": []any{m}, "next_cursor": next})
	})
}

func TestAutoPaging(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	pagedMarkets(t, srv, 3)
	var ids []string
	for m, err := range c.Markets.ListAll(context.Background(), &ListMarketsParams{AssetType: "crypto"}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	if len(ids) != 3 || ids[0] != "m0" || ids[2] != "m2" {
		t.Fatalf("ids = %v", ids)
	}
	for _, r := range srv.Requests("listMarkets") {
		if r.HTTP.URL.Query().Get("asset_type") != "crypto" {
			t.Errorf("filter dropped on a later page: %s", r.HTTP.URL.RawQuery)
		}
	}
}

func TestAutoPagingStopsWhenCallerStops(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	pagedMarkets(t, srv, 5)
	for _, err := range c.Markets.ListAll(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if n := len(srv.Requests("listMarkets")); n != 1 {
		t.Fatalf("%d pages fetched after break, want 1", n)
	}
}

func TestAutoPagingYieldsErrors(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	srv.Handle("listDrawings", func(r *mockapi.Request) mockapi.Response {
		if r.HTTP.URL.Query().Get("cursor") == "" {
			return mockapi.JSON(200, map[string]any{"data": []any{mockapi.FixtureBody(t, "Drawing")}, "next_cursor": "c2"})
		}
		return mockapi.Problem(400, "invalid-request")
	})
	var got int
	var lastErr error
	for _, err := range c.Drawings.ListAll(context.Background(), testLayoutID, &ListDrawingsParams{Market: "btcusdt"}) {
		if err != nil {
			lastErr = err
			continue
		}
		got++
	}
	var br *BadRequestError
	if got != 1 || !errors.As(lastErr, &br) {
		t.Fatalf("got %d drawings, err %v", got, lastErr)
	}
}
