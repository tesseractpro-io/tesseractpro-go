package tesseractpro

import "time"

// The types in this file mirror the component schemas of spec/openapi.yaml.
// They are written by hand and checked against the schemas by
// contract_test.go. Unknown fields in responses are ignored, and enum-like
// string types accept values this version does not list, so the client
// keeps working when the API adds to version 1.

// ProblemCode is the stable code of an API error. New codes may be added
// within v1.
type ProblemCode string

// Problem codes of API version 1.
const (
	CodeInvalidRequest        ProblemCode = "invalid-request"
	CodeUnauthenticated       ProblemCode = "unauthenticated"
	CodeInvalidAPIKey         ProblemCode = "invalid-api-key"
	CodeAPIKeyExpired         ProblemCode = "api-key-expired"
	CodePlanRequired          ProblemCode = "plan-required"
	CodeInsufficientScope     ProblemCode = "insufficient-scope"
	CodeAPIKeyBlocked         ProblemCode = "api-key-blocked"
	CodeAPIAccessSuspended    ProblemCode = "api-access-suspended"
	CodeAccountBlocked        ProblemCode = "account-blocked"
	CodeNotFound              ProblemCode = "not-found"
	CodeTradesNotRecorded     ProblemCode = "trades-not-recorded"
	CodeIdempotencyInProgress ProblemCode = "idempotency-in-progress"
	CodePreconditionFailed    ProblemCode = "precondition-failed"
	CodeValidationFailed      ProblemCode = "validation-failed"
	CodeUnsupportedTimeframe  ProblemCode = "unsupported-timeframe"
	CodeIdempotencyKeyReused  ProblemCode = "idempotency-key-reused"
	CodeRateLimited           ProblemCode = "rate-limited"
	CodeInternal              ProblemCode = "internal"
	CodeUnavailable           ProblemCode = "unavailable"

	// CodeOrderRejected refuses an order or a change to it; the problem's
	// Reason says why.
	CodeOrderRejected ProblemCode = "order-rejected"
	// CodeIdempotencyKeyRequired refuses a trading write sent without an
	// Idempotency-Key.
	CodeIdempotencyKeyRequired ProblemCode = "idempotency-key-required"
	// CodeTradingSuspended: Tesseract Pro suspended trading for this key.
	CodeTradingSuspended ProblemCode = "trading-suspended"
	// CodeTradingAccountDisabled: Tesseract Pro disabled trading on this
	// paper account; its orders can still be cancelled.
	CodeTradingAccountDisabled ProblemCode = "trading-account-disabled"
	// CodeTradingDisabled: trading is switched off for maintenance.
	CodeTradingDisabled ProblemCode = "trading-disabled"
)

// Problem is an RFC 9457 problem document with Tesseract Pro extensions.
type Problem struct {
	Type      string      `json:"type"`
	Title     string      `json:"title"`
	Status    int         `json:"status"`
	Detail    string      `json:"detail,omitempty"`
	Instance  string      `json:"instance,omitempty"`
	Code      ProblemCode `json:"code"`
	RequestID string      `json:"request_id"`
	// Scope is the scope the operation needs, with insufficient-scope.
	Scope *Scope `json:"scope,omitempty"`
	// Errors lists each invalid field, with validation-failed.
	Errors []FieldError `json:"errors,omitempty"`
	// Reason says why an order was refused, with order-rejected.
	Reason *OrderRejectReason `json:"reason,omitempty"`
}

// FieldError is one invalid field of a request.
type FieldError struct {
	// Field is the JSON path of the field (points, points[1].price,
	// constants.width).
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Scope is a permission an API key is created with.
type Scope string

// Scopes of API version 1. A write scope implies its read scope.
const (
	ScopeMarketRead    Scope = "market:read"
	ScopeLayoutsRead   Scope = "layouts:read"
	ScopeLayoutsWrite  Scope = "layouts:write"
	ScopeDrawingsRead  Scope = "drawings:read"
	ScopeDrawingsWrite Scope = "drawings:write"
	// ScopeTradingRead reads paper trading accounts, balances, positions,
	// orders and fills, and subscribes to the trading channels.
	ScopeTradingRead Scope = "trading:read"
	// ScopeTradingWrite creates, resets and deletes paper trading accounts,
	// places, moves and cancels orders, and sets stop losses and take
	// profits and closes positions. A key gets it only when its owner
	// chooses it explicitly.
	ScopeTradingWrite Scope = "trading:write"
)

// AssetType is a market's asset class (crypto, forex, index, future,
// metal, …). An open set: new values may appear within v1.
type AssetType string

// Me describes the key in use, its owner and its limits.
type Me struct {
	UserID     string     `json:"user_id"`
	Plan       string     `json:"plan"`
	Key        APIKeyInfo `json:"key"`
	RateLimits RateLimits `json:"rate_limits"`
}

// APIKeyInfo describes an API key.
type APIKeyInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Prefix is the first 12 characters of the key, as shown in Settings.
	Prefix    string     `json:"prefix"`
	Scopes    []Scope    `json:"scopes"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// RateLimits are the budgets that apply to a key.
type RateLimits struct {
	// ReadsPerMinute is GET requests per minute per key; all of the
	// account's keys together get twice this.
	ReadsPerMinute int `json:"reads_per_minute"`
	// WritesPerMinute is POST, PATCH and DELETE requests per minute per
	// key; all of the account's keys together get twice this.
	WritesPerMinute int `json:"writes_per_minute"`
	// RealtimeTokensPerMinute is realtime token exchanges per minute per key.
	RealtimeTokensPerMinute int `json:"realtime_tokens_per_minute"`
	// MarketSubscriptions is concurrent market channel subscriptions of
	// the account, all keys and connections together.
	MarketSubscriptions int `json:"market_subscriptions"`
	// MarketSubscriptionsPerConnection is concurrent market channel
	// subscriptions of one connection.
	MarketSubscriptionsPerConnection int `json:"market_subscriptions_per_connection"`
	// OrdersPerMinute is trading writes per minute per key, on top of
	// WritesPerMinute; all of the account's keys together get twice this.
	// 0 for keys without trading:write.
	OrdersPerMinute int `json:"orders_per_minute,omitempty"`
}

// Market is an active market.
type Market struct {
	ID        string    `json:"id"`
	Name      *string   `json:"name"`
	Symbol    *string   `json:"symbol"`
	Currency  *string   `json:"currency"` // quote currency
	AssetType AssetType `json:"asset_type"`
	// Precision is the number of price decimals.
	Precision int `json:"precision"`
	// Continuous markets trade around the clock (no session calendar).
	Continuous bool `json:"continuous"`
	// MarketOpen reports whether the market is in a trading session now.
	MarketOpen   bool               `json:"market_open"`
	IconURL      *string            `json:"icon_url,omitempty"`
	LotSize      *float64           `json:"lot_size,omitempty"`
	MinQuantity  *float64           `json:"min_quantity,omitempty"`
	Capabilities MarketCapabilities `json:"capabilities"`
}

// MarketCapabilities says what a market records.
type MarketCapabilities struct {
	// Trades reports whether the market records individual trades.
	Trades bool `json:"trades"`
}

// MarketPage is a page of markets.
type MarketPage struct {
	Data []Market `json:"data"`
	// NextCursor continues the listing; nil on the last page.
	NextCursor *string `json:"next_cursor"`
}

// Quote is a market's latest price and 24-hour change.
type Quote struct {
	Market string `json:"market"`
	// Price is the last price; nil before the first price.
	Price *float64 `json:"price"`
	// Change24hPercent is the change against 24 hours ago (continuous
	// markets) or the previous trading day's close (session markets).
	Change24hPercent *float64 `json:"change_24h_percent"`
	// Time is the time of the last price in epoch milliseconds.
	Time *int64 `json:"time"`
}

// QuoteList holds one quote per requested market, in request order.
type QuoteList struct {
	Data []Quote `json:"data"`
}

// Candle is one bar.
type Candle struct {
	// Time is the bar's open time in epoch milliseconds.
	Time  int64   `json:"time"`
	Open  float64 `json:"open"`
	High  float64 `json:"high"`
	Low   float64 `json:"low"`
	Close float64 `json:"close"`
	// Volume is the traded volume; 0 for markets that report none.
	Volume float64 `json:"volume"`
	// Closed is false for the bar still forming.
	Closed bool `json:"closed"`
}

// OpenTime returns the bar's open time.
func (c Candle) OpenTime() time.Time { return time.UnixMilli(c.Time) }

// CandlePage is a page of candles, oldest first.
type CandlePage struct {
	Market    string    `json:"market"`
	Timeframe Timeframe `json:"timeframe"`
	Data      []Candle  `json:"data"`
	// NextCursor continues with older bars; nil when none remain.
	NextCursor *string `json:"next_cursor"`
}

// Trade is one executed trade.
type Trade struct {
	// ID is the trade key, unique and increasing per market. It is a
	// string because it exceeds 2^53.
	ID string `json:"id"`
	// Time is the execution time in epoch milliseconds.
	Time  int64   `json:"time"`
	Price float64 `json:"price"`
	Size  float64 `json:"size"`
	// Side is the aggressor's side: "buy" or "sell".
	Side string `json:"side"`
}

// ExecutedAt returns the trade's execution time.
func (t Trade) ExecutedAt() time.Time { return time.UnixMilli(t.Time) }

// TradePage is a page of trades, oldest first.
type TradePage struct {
	Market string  `json:"market"`
	Data   []Trade `json:"data"`
	// NextCursor continues after the last trade; nil on the last page.
	NextCursor *string `json:"next_cursor"`
}

// LayoutSummary describes a layout without its charts.
type LayoutSummary struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	SpaceID string `json:"space_id"`
	// IsSpaceDefault marks the default layout of its space, which space
	// owners and admins edit.
	IsSpaceDefault bool      `json:"is_space_default"`
	ChartCount     int       `json:"chart_count"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// LayoutPage is a page of layouts, newest first.
type LayoutPage struct {
	Data       []LayoutSummary `json:"data"`
	NextCursor *string         `json:"next_cursor"`
}

// Layout is a layout with its charts.
type Layout struct {
	LayoutSummary
	// Charts are the layout's charts, tiled ones in reading order, then
	// floating ones.
	Charts []Chart `json:"charts"`
	// ETag is the version the layout was read at, for WithIfMatch.
	ETag string `json:"-"`
}

// GetETag returns the version the layout was read at.
func (l *Layout) GetETag() string { return l.ETag }

// Chart placements.
const (
	PlacementTiled    = "tiled"
	PlacementFloating = "floating"
)

// Chart is one chart of a layout.
type Chart struct {
	ID       string `json:"id"`
	LayoutID string `json:"layout_id"`
	// Market is the chart's own market; nil when the chart follows the
	// market selected in the app.
	Market *string `json:"market"`
	// Timeframe is nil when the chart's timeframe is below one second.
	Timeframe *Timeframe `json:"timeframe"`
	// Placement is PlacementTiled or PlacementFloating.
	Placement string `json:"placement"`
	// ETag is the layout's version the chart was read at.
	ETag string `json:"-"`
}

// GetETag returns the layout version the chart was read at.
func (c *Chart) GetETag() string { return c.ETag }

// ChartUpdate sets a chart's market, timeframe or both.
type ChartUpdate struct {
	Market    *string    `json:"market,omitempty"`
	Timeframe *Timeframe `json:"timeframe,omitempty"`
}

// DrawingTool is a tool drawings can be made with.
type DrawingTool struct {
	// ID is the tool id drawings name in ToolID.
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	// PointCount is the number of points every drawing of this tool has.
	PointCount int      `json:"point_count"`
	PointNames []string `json:"point_names,omitempty"`
	// BuiltIn tools ship with Tesseract Pro; the others are tscript drawing
	// tools of the caller's.
	BuiltIn bool `json:"built_in"`
	// Constants are the settings a drawing of this tool takes.
	Constants []DrawingToolConstant `json:"constants"`
}

// DrawingToolConstant is one setting of a drawing tool.
type DrawingToolConstant struct {
	Name string `json:"name"`
	// Type is int, float, bool, color, string or select; new types may be
	// added within v1.
	Type  string `json:"type"`
	Label string `json:"label"`
	// Default is the value a drawing gets when it leaves the constant out:
	// a float64, bool or string.
	Default any      `json:"default"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	// Options are the allowed values of a select.
	Options []string `json:"options,omitempty"`
}

// DrawingToolList holds the tools the caller can place.
type DrawingToolList struct {
	Data []DrawingTool `json:"data"`
}

// Point is a point of a drawing in time and price.
type Point struct {
	// Time is in epoch milliseconds; fractions place a point between bars.
	Time  float64 `json:"time"`
	Price float64 `json:"price"`
}

// PointAt returns the point at time t and price p.
func PointAt(t time.Time, price float64) Point {
	return Point{Time: float64(t.UnixMilli()), Price: price}
}

// Drawing is a drawing on a chart.
type Drawing struct {
	ID       string `json:"id"`
	LayoutID string `json:"layout_id"`
	Market   string `json:"market"`
	// Timeframe is nil when the drawing was made on a timeframe below one
	// second.
	Timeframe *Timeframe `json:"timeframe"`
	ToolID    string     `json:"tool_id"`
	Points    []Point    `json:"points"`
	// Constants holds every constant of the tool, set or default.
	Constants map[string]any `json:"constants"`
	Hidden    bool           `json:"hidden"`
	// Global drawings show on every timeframe of their market.
	Global    bool      `json:"global"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// ETag is the version the drawing was read at, for WithIfMatch.
	ETag string `json:"-"`
}

// GetETag returns the version the drawing was read at.
func (d *Drawing) GetETag() string { return d.ETag }

// DrawingCreate is a new drawing.
type DrawingCreate struct {
	Market    string    `json:"market"`
	Timeframe Timeframe `json:"timeframe"`
	ToolID    string    `json:"tool_id"`
	// Points must number the tool's PointCount.
	Points []Point `json:"points"`
	// Constants left out take the tool's defaults.
	Constants map[string]any `json:"constants,omitempty"`
	Hidden    bool           `json:"hidden,omitempty"`
	Global    bool           `json:"global,omitempty"`
}

// DrawingUpdate changes the fields that are set. Points replaces all
// points; Constants sets the constants given and keeps the others.
type DrawingUpdate struct {
	Points    []Point        `json:"points,omitempty"`
	Constants map[string]any `json:"constants,omitempty"`
	Hidden    *bool          `json:"hidden,omitempty"`
	Global    *bool          `json:"global,omitempty"`
}

// DrawingPage is a page of drawings, oldest first.
type DrawingPage struct {
	Data       []Drawing `json:"data"`
	NextCursor *string   `json:"next_cursor"`
}

// RealtimeToken is a connection token for the realtime WebSocket.
type RealtimeToken struct {
	Token string `json:"token"`
	// ExpiresAt is when the token expires; refresh before (15 minutes
	// after issue).
	ExpiresAt    time.Time `json:"expires_at"`
	WebsocketURL string    `json:"websocket_url"`
	// Channels are the channel patterns the connection may subscribe to.
	Channels []string `json:"channels"`
}

// Ptr returns a pointer to v, for optional fields such as
// ChartUpdate.Market or DrawingUpdate.Hidden.
func Ptr[T any](v T) *T { return &v }
