// Package tesseractpro is the official Go client for the Tesseract Pro public
// API: market data, layouts, charts, drawings and paper trading over REST,
// and realtime quotes, candles, trades, account and trading events over
// WebSocket.
//
// API keys are secrets. Use this package from servers, never ship a key to a
// browser or a mobile app.
//
//	client, err := tesseractpro.NewClient() // reads TESSERACTPRO_API_KEY
//	if err != nil {
//		log.Fatal(err)
//	}
//	page, err := client.Markets.Candles(ctx, "btcusdt", &tesseractpro.ListCandlesParams{Timeframe: "1h", Limit: 100})
package tesseractpro

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	// Version is the version of this library.
	Version = "0.1.0" // x-release-please-version
	// SpecVersion is the version of the API contract (spec/VERSION) this
	// library is built from.
	SpecVersion = "1.0.0-draft.18"

	// DefaultBaseURL is the production endpoint of API version 1.
	DefaultBaseURL = "https://api.tesseractpro.io/v1"
	// DefaultMaxRetries is the number of retries after the first attempt.
	DefaultMaxRetries = 2
	// DefaultTimeout bounds one HTTP attempt when no HTTP client is given.
	DefaultTimeout = 60 * time.Second

	envAPIKey  = "TESSERACTPRO_API_KEY" //nolint:gosec // the name of an environment variable, not a credential
	envBaseURL = "TESSERACTPRO_BASE_URL"
)

// Client is a Tesseract Pro API client. It is safe for concurrent use.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	maxRetries int
	userAgent  string
	backoff    backoff

	rateMu    sync.Mutex
	rateLimit RateLimit

	// Me reads the key in use and its limits.
	Me *MeService
	// Markets reads markets, quotes, candles and trades.
	Markets *MarketsService
	// Layouts reads layouts and reads and changes their charts.
	Layouts *LayoutsService
	// Views reads the charts open in the app and zooms and scrolls them.
	Views *ViewsService
	// Indicators lists the indicators you can put on a chart.
	Indicators *IndicatorCatalogService
	// DrawingTools lists the tools drawings are made with.
	DrawingTools *DrawingToolsService
	// Drawings reads, creates, changes and deletes drawings.
	Drawings *DrawingsService
	// Trading is paper trading: accounts, balances, positions, orders and
	// fills.
	Trading *TradingService
	// Realtime exchanges the key for connection tokens and opens realtime
	// connections.
	Realtime *RealtimeService
	// Docs searches and reads the documentation.
	Docs *DocsService
	// Scripts checks TScript scripts.
	Scripts *ScriptsService
}

// Option configures a Client.
type Option func(*Client)

// WithAPIKey sets the API key. Without it, NewClient reads
// TESSERACTPRO_API_KEY.
func WithAPIKey(key string) Option { return func(c *Client) { c.apiKey = key } }

// WithBaseURL sets the API base URL, including the version path. Without it,
// NewClient reads TESSERACTPRO_BASE_URL and falls back to DefaultBaseURL.
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = u } }

// WithHTTPClient sets the HTTP client. Its Timeout applies to each attempt.
func WithHTTPClient(hc *http.Client) Option { return func(c *Client) { c.httpClient = hc } }

// WithTimeout sets the timeout of one HTTP attempt on the default HTTP
// client. It has no effect together with WithHTTPClient.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if c.httpClient == nil {
			c.httpClient = &http.Client{}
		}
		c.httpClient.Timeout = d
	}
}

// WithMaxRetries sets how often a retryable request is retried (default 2,
// 0 disables retries).
func WithMaxRetries(n int) Option { return func(c *Client) { c.maxRetries = max(n, 0) } }

// WithUserAgent prepends an application identifier to the User-Agent header.
func WithUserAgent(ua string) Option {
	return func(c *Client) { c.userAgent = ua + " " + c.userAgent }
}

// NewClient returns a client. It fails when no API key is configured.
func NewClient(opts ...Option) (*Client, error) {
	c := &Client{
		apiKey:     os.Getenv(envAPIKey),
		baseURL:    os.Getenv(envBaseURL),
		maxRetries: DefaultMaxRetries,
		userAgent:  "tesseractpro-go/" + Version,
		backoff:    defaultBackoff,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.apiKey == "" {
		return nil, errors.New("tesseractpro: no API key: pass WithAPIKey or set " + envAPIKey)
	}
	if c.baseURL == "" {
		c.baseURL = DefaultBaseURL
	}
	c.baseURL = strings.TrimRight(c.baseURL, "/")
	if _, err := url.Parse(c.baseURL); err != nil {
		return nil, fmt.Errorf("tesseractpro: invalid base URL: %w", err)
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{Timeout: DefaultTimeout}
	}
	c.Me = &MeService{c}
	c.Markets = &MarketsService{c}
	c.Layouts = &LayoutsService{client: c, Charts: &ChartsService{client: c, Indicators: &IndicatorsService{c}}}
	c.Views = &ViewsService{c}
	c.Indicators = &IndicatorCatalogService{c}
	c.DrawingTools = &DrawingToolsService{c}
	c.Drawings = &DrawingsService{c}
	c.Trading = newTradingService(c)
	c.Docs = &DocsService{c}
	c.Scripts = &ScriptsService{c}
	c.Realtime = &RealtimeService{c}
	return c, nil
}

// RateLimit is the rate-limit state reported by the last response.
type RateLimit struct {
	// Limit is the number of requests the bucket allows per window.
	Limit int
	// Remaining is the number of requests left in the current window.
	Remaining int
	// Reset is the time until the bucket is full again.
	Reset time.Duration
	// Observed is when the response carrying these values arrived; zero
	// before the first response with rate-limit headers.
	Observed time.Time
}

// RateLimit returns the RateLimit-* values of the most recent response that
// carried them.
func (c *Client) RateLimit() RateLimit {
	c.rateMu.Lock()
	defer c.rateMu.Unlock()
	return c.rateLimit
}

func (c *Client) recordRateLimit(h http.Header) {
	limit, ok1 := headerInt(h, "RateLimit-Limit")
	remaining, ok2 := headerInt(h, "RateLimit-Remaining")
	reset, ok3 := headerInt(h, "RateLimit-Reset")
	if !ok1 && !ok2 && !ok3 {
		return
	}
	c.rateMu.Lock()
	c.rateLimit = RateLimit{Limit: limit, Remaining: remaining, Reset: time.Duration(reset) * time.Second, Observed: time.Now()}
	c.rateMu.Unlock()
}

// RequestOption changes one request.
type RequestOption func(*requestConfig)

type requestConfig struct {
	header http.Header
}

// WithIdempotencyKey sets the Idempotency-Key of a POST. Without it the
// client sends a random UUIDv4; either way the key is reused on retries.
func WithIdempotencyKey(key string) RequestOption {
	return func(r *requestConfig) { r.header.Set("Idempotency-Key", key) }
}

// WithIfMatch makes a PATCH or DELETE conditional on the resource still
// having this ETag; a stale tag fails with *PreconditionFailedError.
func WithIfMatch(etag string) RequestOption {
	return func(r *requestConfig) { r.header.Set("If-Match", etag) }
}

// Versioned is a resource that carries the ETag it was read with.
type Versioned interface {
	GetETag() string
}

// WithIfMatchResource is WithIfMatch with the ETag of a resource read
// earlier, such as a *Drawing or a *Chart.
func WithIfMatchResource(v Versioned) RequestOption {
	return WithIfMatch(v.GetETag())
}

// WithHeader sets an extra request header.
func WithHeader(key, value string) RequestOption {
	return func(r *requestConfig) { r.header.Set(key, value) }
}

// response is what do hands back to the typed methods.
type response struct {
	header http.Header
}

// do sends one API call with retries and decodes a JSON body into out.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any, opts []RequestOption) (*response, error) {
	cfg := requestConfig{header: http.Header{}}
	for _, opt := range opts {
		opt(&cfg)
	}
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, fmt.Errorf("tesseractpro: encoding request: %w", err)
		}
	}
	if method == http.MethodPost && cfg.header.Get("Idempotency-Key") == "" {
		cfg.header.Set("Idempotency-Key", newIdempotencyKey())
	}
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	retryable := isRetryableMethod(method, cfg.header)

	for attempt := 0; ; attempt++ {
		resp, err := c.send(ctx, method, u, payload, cfg.header)
		if err != nil {
			if ctx.Err() != nil || !retryable || attempt >= c.maxRetries {
				return nil, fmt.Errorf("tesseractpro: %s %s: %w", method, path, err)
			}
			if werr := sleep(ctx, c.backoff.delay(attempt)); werr != nil {
				return nil, fmt.Errorf("tesseractpro: %s %s: %w", method, path, err)
			}
			continue
		}
		c.recordRateLimit(resp.Header)
		if resp.StatusCode < 300 {
			err := decodeBody(resp, out)
			if err != nil {
				return nil, fmt.Errorf("tesseractpro: %s %s: decoding response: %w", method, path, err)
			}
			return &response{header: resp.Header}, nil
		}
		apiErr := errorFromResponse(resp)
		if retryable && attempt < c.maxRetries && isRetryableStatus(resp.StatusCode) {
			if wait, ok := c.backoff.retryDelay(attempt, resp.Header); ok {
				if werr := sleep(ctx, wait); werr != nil {
					return nil, apiErr
				}
				continue
			}
		}
		return nil, apiErr
	}
}

func (c *Client) send(ctx context.Context, method, u string, payload []byte, header http.Header) (*http.Response, error) {
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.httpClient.Do(req)
}

func decodeBody(resp *http.Response, out any) error {
	defer resp.Body.Close()
	if out == nil || resp.StatusCode == http.StatusNoContent {
		_, err := io.Copy(io.Discard, resp.Body)
		return err
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func pathEscape(s string) string { return url.PathEscape(s) }
