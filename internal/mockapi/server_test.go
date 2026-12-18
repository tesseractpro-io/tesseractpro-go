package mockapi

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// recorder captures contract violations instead of failing the test.
type recorder struct {
	testing.TB
	mu   sync.Mutex
	errs []string
}

func (r *recorder) Errorf(format string, args ...any) {
	r.mu.Lock()
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
	r.mu.Unlock()
}

func (r *recorder) violations() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.errs, "\n")
}

func do(t *testing.T, s *Server, method, path, body string, header ...string) int {
	t.Helper()
	req, err := http.NewRequest(method, s.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+APIKey)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// TestServerFlagsContractViolations makes sure the mock catches a client
// that drifts from the spec, which is what the client tests rely on.
func TestServerFlagsContractViolations(t *testing.T) {
	cases := []struct {
		name, method, path, body string
		header                   []string
		want                     string
	}{
		{"unknown query parameter", "GET", "/markets?page=2", "", nil, `unknown query parameter "page"`},
		{"missing required parameter", "GET", "/markets/btcusdt/candles", "", nil, `missing required query parameter "timeframe"`},
		{"invalid parameter", "GET", "/markets/btcusdt/candles?timeframe=1H", "", nil, `query parameter "timeframe"`},
		{"limit out of range", "GET", "/markets?limit=201", "", nil, `query parameter "limit"`},
		{"invalid path parameter", "GET", "/markets/BTC USDT", "", nil, `path parameter "market"`},
		{"body not in schema", "PATCH", "/drawings/0c4d2a1b-6e8f-4a0b-9c1d-2e3f4a5b6c7d", `{"color":"red"}`, nil, "body"},
		{"body where none is taken", "GET", "/me", `{}`, nil, "unexpected request body"},
		{"invalid Idempotency-Key", "POST", "/layouts/5a7b9c1d-2e3f-4a5b-8c6d-7e8f9a0b1c2d/drawings", `{"market":"btcusdt","timeframe":"1h","tool_id":"t","points":[{"time":1,"price":2}]}`, []string{"Idempotency-Key", "with space"}, `header parameter "Idempotency-Key"`},
		{"unknown route", "GET", "/accounts", "", nil, "no operation"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recorder{TB: t}
			s := New(rec)
			do(t, s, tc.method, tc.path, tc.body, tc.header...)
			if got := rec.violations(); !strings.Contains(got, tc.want) {
				t.Fatalf("violations %q, want %q", got, tc.want)
			}
		})
	}
}

func TestServerFlagsUndeclaredResponses(t *testing.T) {
	rec := &recorder{TB: t}
	s := New(rec)
	s.Handle("getMe", func(*Request) Response { return JSON(200, map[string]any{"user_id": "x"}) })
	do(t, s, "GET", "/me", "")
	s.Handle("getMarket", func(*Request) Response { return Problem(409, "idempotency-in-progress") })
	do(t, s, "GET", "/markets/btcusdt", "")
	got := rec.violations()
	if !strings.Contains(got, "getMe: 200 response does not match") || !strings.Contains(got, "getMarket: status 409 is not declared") {
		t.Fatalf("violations:\n%s", got)
	}
}

func TestServerAcceptsValidRequests(t *testing.T) {
	rec := &recorder{TB: t}
	s := New(rec)
	do(t, s, "GET", "/quotes?markets=btcusdt,eurusd", "")
	do(t, s, "GET", "/markets/btcusdt/candles?timeframe=1h&start=0&limit=5000", "")
	do(t, s, "POST", "/layouts/5a7b9c1d-2e3f-4a5b-8c6d-7e8f9a0b1c2d/drawings",
		`{"market":"btcusdt","timeframe":"1h","tool_id":"t","points":[{"time":1,"price":2}]}`, "Idempotency-Key", "k-1")
	if got := rec.violations(); got != "" {
		t.Fatalf("violations:\n%s", got)
	}
	if status := do(t, s, "GET", "/me", "", "Authorization", "Bearer tpro_wrong"); status != http.StatusUnauthorized {
		t.Fatalf("wrong key: status %d", status)
	}
}
