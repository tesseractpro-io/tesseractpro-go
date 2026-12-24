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
	// Type is https://api.tesseractpro.io/problems/<code>.
	Type string `json:"type"`
	// Title is a short summary, the same for every occurrence of the code.
	Title string `json:"title"`
	// Status is the HTTP status of the response.
	Status int `json:"status"`
	// Detail explains this occurrence.
	Detail string `json:"detail,omitempty"`
	// Instance is the request path.
	Instance string `json:"instance,omitempty"`
	// Code is the stable code of the error.
	Code ProblemCode `json:"code"`
	// RequestID is the request's id, also sent as the Request-Id header.
	// Quote it to support.
	RequestID string `json:"request_id"`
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
	Field string `json:"field"`
	// Message says what is wrong with the field, in words for people.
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
	// UserID is the id of the user who created the key; the key acts as this
	// user. Account channels carry it.
	UserID string `json:"user_id"`
	// Plan is the owner's plan. Only the paid Pro plan has API access.
	Plan string `json:"plan"`
	// Key is the key that sent the request.
	Key APIKeyInfo `json:"key"`
	// RateLimits are the budgets in force for the key.
	RateLimits RateLimits `json:"rate_limits"`
}

// APIKeyInfo describes an API key.
type APIKeyInfo struct {
	// ID is the key's id. Realtime events of changes made with this key
	// carry it as Origin.KeyID.
	ID string `json:"id"`
	// Name is the name the key was given when it was created.
	Name string `json:"name"`
	// Prefix is the first 12 characters of the key, as shown in Settings.
	Prefix string `json:"prefix"`
	// Scopes are what the key may do.
	Scopes []Scope `json:"scopes"`
	// CreatedAt is when the key was created.
	CreatedAt time.Time `json:"created_at"`
	// ExpiresAt is when the key stops working; nil for a key that does not
	// expire.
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
	// OrdersPerMinute is trading writes per minute per key; they also count
	// as writes (WritesPerMinute). All of the account's keys together get
	// twice this. 0 for keys without trading:write.
	OrdersPerMinute int `json:"orders_per_minute,omitempty"`
	// ScriptChecksPerMinute is script checks (Scripts.Check) per minute per
	// key; they do not count as writes. All of the account's keys together
	// get twice this. 0 for keys without scripts:read.
	ScriptChecksPerMinute int `json:"script_checks_per_minute,omitempty"`
}

// Market is an active market.
type Market struct {
	// ID is the market's identifier (btcusdt).
	ID string `json:"id"`
	// Name is the market's name as the app shows it.
	Name *string `json:"name"`
	// Symbol is the symbol the market trades under at its source.
	Symbol *string `json:"symbol"`
	// Currency is the quote currency, the currency prices are in (usdt for
	// btcusdt).
	Currency *string `json:"currency"`
	// AssetType is the market's asset class.
	AssetType AssetType `json:"asset_type"`
	// Precision is the number of decimals the app shows the market's prices
	// with.
	Precision int `json:"precision"`
	// TickSize is the step the market's prices move in (0.25 for es, an
	// index future); the prices of an order are whole multiples of it. It is
	// nil when the step is one unit of the last decimal, 10^-Precision.
	TickSize *float64 `json:"tick_size,omitempty"`
	// Continuous markets trade around the clock (no session calendar).
	Continuous bool `json:"continuous"`
	// MarketOpen reports whether the market is in a trading session now.
	MarketOpen bool `json:"market_open"`
	// IconURL is the market's icon; nil when it has none.
	IconURL *string `json:"icon_url,omitempty"`
	// LotSize is the step a traded quantity moves in, in units of the base
	// asset (bitcoin for btcusdt); nil when unknown.
	LotSize *float64 `json:"lot_size,omitempty"`
	// MinQuantity is the smallest tradable quantity, in units of the base
	// asset; nil when unknown.
	MinQuantity *float64 `json:"min_quantity,omitempty"`
	// Capabilities say what the API offers for this market.
	Capabilities MarketCapabilities `json:"capabilities"`
}

// MarketCapabilities says what a market records.
type MarketCapabilities struct {
	// Trades reports whether the market records individual trades
	// (Markets.Trades, the api_trades channel).
	Trades bool `json:"trades"`
}

// MarketPage is a page of markets.
type MarketPage struct {
	// Data is the markets of this page.
	Data []Market `json:"data"`
	// NextCursor continues the listing; nil on the last page.
	NextCursor *string `json:"next_cursor"`
}

// Quote is a market's latest price and 24-hour change.
type Quote struct {
	// Market is the market's identifier.
	Market string `json:"market"`
	// Price is the last price, in the market's quote currency
	// (Market.Currency); nil before the first price.
	Price *float64 `json:"price"`
	// Change24hPercent is the change against 24 hours ago (continuous
	// markets) or the previous trading day's close (session markets), in
	// percent.
	Change24hPercent *float64 `json:"change_24h_percent"`
	// Time is the time of the last price in epoch milliseconds.
	Time *int64 `json:"time"`
}

// QuoteList holds one quote per requested market, in request order.
type QuoteList struct {
	// Data holds one quote per market asked for.
	Data []Quote `json:"data"`
}

// Candle is one bar.
type Candle struct {
	// Time is the bar's open time in epoch milliseconds.
	Time int64 `json:"time"`
	// Open is the first price of the bar.
	Open float64 `json:"open"`
	// High is the highest price of the bar.
	High float64 `json:"high"`
	// Low is the lowest price of the bar.
	Low float64 `json:"low"`
	// Close is the last price of the bar; the latest price while the bar is
	// forming.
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
	// Market is the market's identifier.
	Market string `json:"market"`
	// Timeframe is the timeframe of the bars.
	Timeframe Timeframe `json:"timeframe"`
	// Data is the bars, oldest first.
	Data []Candle `json:"data"`
	// NextCursor continues with older bars; nil when none remain.
	NextCursor *string `json:"next_cursor"`
}

// Trade is one executed trade.
type Trade struct {
	// ID is the trade key, unique and increasing per market. It is a
	// string because it exceeds 2^53.
	ID string `json:"id"`
	// Time is the execution time in epoch milliseconds.
	Time int64 `json:"time"`
	// Price is the price the trade executed at, in the market's quote
	// currency (Market.Currency; USDT for btcusdt).
	Price float64 `json:"price"`
	// Size is the quantity traded, in units of the base asset (bitcoin for
	// btcusdt).
	Size float64 `json:"size"`
	// Side is the aggressor's side: "buy" or "sell".
	Side string `json:"side"`
}

// ExecutedAt returns the trade's execution time.
func (t Trade) ExecutedAt() time.Time { return time.UnixMilli(t.Time) }

// TradePage is a page of trades, oldest first.
type TradePage struct {
	// Market is the market's identifier.
	Market string `json:"market"`
	// Data is the trades, oldest first.
	Data []Trade `json:"data"`
	// NextCursor continues after the last trade; nil on the last page.
	NextCursor *string `json:"next_cursor"`
}

// LayoutSummary describes a layout without its charts.
type LayoutSummary struct {
	// ID is the layout's id.
	ID string `json:"id"`
	// Name is the layout's name as the app shows it.
	Name string `json:"name"`
	// SpaceID is the space the layout belongs to.
	SpaceID string `json:"space_id"`
	// IsSpaceDefault marks the default layout of its space, which space
	// owners and admins edit.
	IsSpaceDefault bool `json:"is_space_default"`
	// ChartCount is how many charts the layout has.
	ChartCount int `json:"chart_count"`
	// CreatedAt is when the layout was created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is when the layout last changed.
	UpdatedAt time.Time `json:"updated_at"`
}

// LayoutPage is a page of layouts, newest first.
type LayoutPage struct {
	// Data is the layouts of this page.
	Data []LayoutSummary `json:"data"`
	// NextCursor continues the listing; nil on the last page.
	NextCursor *string `json:"next_cursor"`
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
	// ID is the chart's id.
	ID string `json:"id"`
	// LayoutID is the layout the chart belongs to.
	LayoutID string `json:"layout_id"`
	// Market is the market the chart shows: its own, else the layout's market
	// (the one last selected in the app on this layout); nil when the layout
	// has no market saved yet.
	Market *string `json:"market"`
	// Timeframe is the chart's timeframe; nil when it cannot be written in
	// the public form (below one second).
	Timeframe *Timeframe `json:"timeframe"`
	// Placement says whether the chart sits in the layout's grid
	// (PlacementTiled) or floats over it (PlacementFloating).
	Placement string `json:"placement"`
	// Scaling is how the price scale is controlled, by timeframe, for the
	// market the chart shows: the timeframe it shows and every other one with
	// a saved scaling. A timeframe that is not listed is on ScalingAuto.
	Scaling map[Timeframe]ChartScaling `json:"scaling"`
	// ETag is the layout's version the chart was read at.
	ETag string `json:"-"`
}

// GetETag returns the layout version the chart was read at.
func (c *Chart) GetETag() string { return c.ETag }

// ScalingMode is how a price scale is controlled.
type ScalingMode string

// Scaling modes.
const (
	// ScalingAuto fits the prices on screen.
	ScalingAuto ScalingMode = "auto"
	// ScalingLocked fixes the ratio between price and time.
	ScalingLocked ScalingMode = "locked"
	// ScalingFree leaves the scale where the user put it.
	ScalingFree ScalingMode = "free"
)

// ChartScaling is how the price scale of a chart is controlled on one
// timeframe.
type ChartScaling struct {
	// Mode is ScalingAuto, ScalingLocked or ScalingFree.
	Mode ScalingMode `json:"mode"`
	// Ratio is the locked ratio, in price units per bar: this price distance
	// is as high on screen as one bar is wide. It is nil unless Mode is
	// ScalingLocked.
	Ratio *float64 `json:"ratio"`
}

// ChartScalingUpdate is the scaling to set on one timeframe.
type ChartScalingUpdate struct {
	// Mode is ScalingAuto, ScalingLocked or ScalingFree.
	Mode ScalingMode `json:"mode"`
	// Ratio is the ratio to lock, in price units per bar; required with
	// ScalingLocked, nil with the other modes.
	Ratio *float64 `json:"ratio,omitempty"`
}

// ChartUpdate sets a chart's market, timeframe or scaling.
type ChartUpdate struct {
	// Market is the market the chart shows from now on.
	Market *string `json:"market,omitempty"`
	// Timeframe is the timeframe the chart shows from now on.
	Timeframe *Timeframe `json:"timeframe,omitempty"`
	// Scaling is the price scale of each timeframe to change, for the market
	// the chart shows, or Market when it is set too; timeframes left out stay
	// as they are.
	Scaling map[Timeframe]ChartScalingUpdate `json:"scaling,omitempty"`
}

// DrawingTool is a tool drawings can be made with.
type DrawingTool struct {
	// ID is the tool id drawings name in ToolID.
	ID string `json:"id"`
	// Name is the tool's name as the app's tool menu shows it.
	Name string `json:"name"`
	// Category is the group of the tool menu the tool is in.
	Category string `json:"category"`
	// PointCount is the number of points every drawing of this tool has.
	PointCount int `json:"point_count"`
	// PointNames are the names of the points, in order; empty when the tool
	// does not name them.
	PointNames []string `json:"point_names,omitempty"`
	// BuiltIn tools ship with Tesseract Pro; the others are TScript drawing
	// tools of the caller's.
	BuiltIn bool `json:"built_in"`
	// Constants are the settings a drawing of this tool takes.
	Constants []DrawingToolConstant `json:"constants"`
}

// DrawingToolConstant is one setting of a drawing tool.
type DrawingToolConstant struct {
	// Name is the key of the setting in a drawing's Constants.
	Name string `json:"name"`
	// Type is int, float, bool, color, string or select; new types may be
	// added within v1.
	Type string `json:"type"`
	// Label is the setting's name as the app shows it.
	Label string `json:"label"`
	// Default is the value a drawing gets when it leaves the constant out:
	// a float64, bool or string.
	Default any `json:"default"`
	// Min is the lowest value of an int or float; nil for no bound.
	Min *float64 `json:"min,omitempty"`
	// Max is the highest value of an int or float; nil for no bound.
	Max *float64 `json:"max,omitempty"`
	// Options are the allowed values of a select.
	Options []string `json:"options,omitempty"`
}

// DrawingToolList holds the tools the caller can place.
type DrawingToolList struct {
	// Data is the built-in tools, then the owner's TScript drawing tools.
	Data []DrawingTool `json:"data"`
}

// Point is a point of a drawing in time and price.
type Point struct {
	// Time is in epoch milliseconds; fractions place a point between bars.
	Time float64 `json:"time"`
	// Price is the price the point sits at, in the market's quote currency.
	Price float64 `json:"price"`
}

// PointAt returns the point at time t and price p.
func PointAt(t time.Time, price float64) Point {
	return Point{Time: float64(t.UnixMilli()), Price: price}
}

// Drawing is a drawing on a chart.
type Drawing struct {
	// ID is the drawing's id.
	ID string `json:"id"`
	// LayoutID is the layout the drawing is on.
	LayoutID string `json:"layout_id"`
	// Market is the market the drawing is on.
	Market string `json:"market"`
	// Timeframe is the timeframe the drawing was made on; nil when the
	// public form cannot write it (below one second).
	Timeframe *Timeframe `json:"timeframe"`
	// ToolID is the tool the drawing was made with (DrawingTool.ID).
	ToolID string `json:"tool_id"`
	// Points are the drawing's points, as many as its tool's PointCount.
	Points []Point `json:"points"`
	// Constants holds every constant of the tool, set or default.
	Constants map[string]any `json:"constants"`
	// Hidden drawings do not show in the app; they keep their place and can
	// be shown again.
	Hidden bool `json:"hidden"`
	// Global drawings show on every timeframe of their market.
	Global bool `json:"global"`
	// CreatedAt is when the drawing was made.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is when the drawing last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// AlertsWaitForChart is only set in the answer of DrawingsService.Update:
	// alerts on this drawing are paused until a chart in the app has
	// calculated the area they watch.
	AlertsWaitForChart bool `json:"alerts_wait_for_chart,omitempty"`
	// ETag is the version the drawing was read at, for WithIfMatch.
	ETag string `json:"-"`
}

// GetETag returns the version the drawing was read at.
func (d *Drawing) GetETag() string { return d.ETag }

// DrawingCreate is a new drawing.
type DrawingCreate struct {
	// Market is the market to draw on.
	Market string `json:"market"`
	// Timeframe is the timeframe to draw on.
	Timeframe Timeframe `json:"timeframe"`
	// ToolID is the tool to draw with (DrawingTool.ID).
	ToolID string `json:"tool_id"`
	// Points must number the tool's PointCount.
	Points []Point `json:"points"`
	// Constants are the settings of the tool, by name; the ones left out
	// take the tool's defaults.
	Constants map[string]any `json:"constants,omitempty"`
	// Hidden hides the drawing in the app.
	Hidden bool `json:"hidden,omitempty"`
	// Global shows the drawing on every timeframe of the market.
	Global bool `json:"global,omitempty"`
}

// DrawingUpdate changes the fields that are set. Points replaces all
// points; Constants sets the constants given and keeps the others.
type DrawingUpdate struct {
	// Points replaces all points; exactly the tool's PointCount.
	Points []Point `json:"points,omitempty"`
	// Constants sets the settings given and keeps the others.
	Constants map[string]any `json:"constants,omitempty"`
	// Hidden hides or shows the drawing in the app.
	Hidden *bool `json:"hidden,omitempty"`
	// Global shows the drawing on every timeframe of the market, or only on
	// its own.
	Global *bool `json:"global,omitempty"`
}

// DrawingPage is a page of drawings, oldest first.
type DrawingPage struct {
	// Data is the drawings of this page.
	Data []Drawing `json:"data"`
	// NextCursor continues the listing; nil on the last page.
	NextCursor *string `json:"next_cursor"`
}

// RealtimeToken is a connection token for the realtime WebSocket.
type RealtimeToken struct {
	// Token is the connection token for the WebSocket.
	Token string `json:"token"`
	// ExpiresAt is when the token expires; refresh before (15 minutes
	// after issue).
	ExpiresAt time.Time `json:"expires_at"`
	// WebsocketURL is where to connect with the token.
	WebsocketURL string `json:"websocket_url"`
	// Channels are the channel patterns the connection may subscribe to,
	// from the key's scopes.
	Channels []string `json:"channels"`
}

// Ptr returns a pointer to v, for optional fields such as
// ChartUpdate.Market or DrawingUpdate.Hidden.
func Ptr[T any](v T) *T { return &v }
