package tesseractpro

import (
	"encoding/json"
	"fmt"
	"time"
)

// The types in this file mirror the event payloads of spec/asyncapi.yaml.
// Every publication is an envelope {"type", "v", "data"}; the client
// decodes data by type and skips types it does not know.

// Event types of API version 1.
const (
	EventQuote           = "quote"
	EventCandle          = "candle"
	EventTrades          = "trades"
	EventLayoutCreated   = "layout.created"
	EventLayoutUpdated   = "layout.updated"
	EventLayoutDeleted   = "layout.deleted"
	EventDrawingCreated  = "drawing.created"
	EventDrawingUpdated  = "drawing.updated"
	EventDrawingDeleted  = "drawing.deleted"
	EventDrawingsCleared = "drawings.cleared"
)

// Origin sources.
const (
	OriginApp = "app"
	OriginAPI = "api"
	// OriginConsole is the live console of the API documentation.
	OriginConsole = "console"
	// OriginSystem is a change Tesseract Pro made itself, such as a paper
	// trading account liquidated, disabled or enabled.
	OriginSystem = "system"
)

// Origin tells where an account change was made.
type Origin struct {
	// Source is OriginApp, OriginAPI, OriginConsole or OriginSystem; new
	// values may appear within v1.
	Source string `json:"source"`
	// KeyID is the API key that made the change, with a request of its own
	// or in the live console of the API documentation, which always acts as
	// one of the user's keys; nil for changes made in the app or by
	// Tesseract Pro.
	KeyID *string `json:"key_id"`
}

// AccountEvent is the part every layout, drawing and paper trading account
// event shares.
type AccountEvent struct {
	// Origin tells where the change was made.
	Origin Origin `json:"origin"`
	// OccurredAt is when the change was made.
	OccurredAt time.Time `json:"occurred_at"`
}

// CandleEvent is an update of a market's forming candle, or its final
// values with Candle.Closed set.
type CandleEvent struct {
	Market    string    `json:"market"`
	Timeframe Timeframe `json:"timeframe"`
	Candle    Candle    `json:"candle"`
}

// TradesEvent is a batch of executed trades in key order.
type TradesEvent struct {
	Market string `json:"market"`
	// Trades are the trades, in trade key order.
	Trades []Trade `json:"trades"`
}

// LayoutEvent is an event of the api_layouts channel: *LayoutCreated,
// *LayoutUpdated or *LayoutDeleted.
type LayoutEvent interface {
	// EventType returns the event's type, such as EventLayoutUpdated.
	EventType() string
	layoutEvent()
}

// LayoutCreated reports a new layout.
type LayoutCreated struct {
	AccountEvent
	Layout Layout `json:"layout"`
}

// LayoutUpdated reports a change of something the API shows: the name,
// the set of charts, or a chart's market, timeframe or placement.
type LayoutUpdated struct {
	AccountEvent
	Layout Layout `json:"layout"`
}

// LayoutDeleted reports a deleted layout.
type LayoutDeleted struct {
	AccountEvent
	// LayoutID is the id of the deleted layout.
	LayoutID string `json:"layout_id"`
}

// EventType returns EventLayoutCreated.
func (*LayoutCreated) EventType() string { return EventLayoutCreated }

// EventType returns EventLayoutUpdated.
func (*LayoutUpdated) EventType() string { return EventLayoutUpdated }

// EventType returns EventLayoutDeleted.
func (*LayoutDeleted) EventType() string { return EventLayoutDeleted }
func (*LayoutCreated) layoutEvent()      {}
func (*LayoutUpdated) layoutEvent()      {}
func (*LayoutDeleted) layoutEvent()      {}

// DrawingEvent is an event of the api_drawings channel: *DrawingCreated,
// *DrawingUpdated, *DrawingDeleted or *DrawingsCleared.
type DrawingEvent interface {
	// EventType returns the event's type, such as EventDrawingUpdated.
	EventType() string
	drawingEvent()
}

// DrawingCreated reports a new drawing.
type DrawingCreated struct {
	AccountEvent
	Drawing Drawing `json:"drawing"`
}

// DrawingUpdated reports a changed drawing. A drag in the app sends one
// when it ends.
type DrawingUpdated struct {
	AccountEvent
	Drawing Drawing `json:"drawing"`
}

// DrawingDeleted reports a deleted drawing.
type DrawingDeleted struct {
	AccountEvent
	// DrawingID is the id of the deleted drawing.
	DrawingID string `json:"drawing_id"`
	// LayoutID is the layout it was on.
	LayoutID string `json:"layout_id"`
	// Market is the market it was on.
	Market string `json:"market"`
	// Timeframe is the timeframe it was on; nil below one second.
	Timeframe *Timeframe `json:"timeframe"`
}

// DrawingsCleared reports that all drawings of a chart were deleted.
type DrawingsCleared struct {
	AccountEvent
	// LayoutID is the layout of the chart.
	LayoutID string `json:"layout_id"`
	// Market is the chart's market.
	Market string `json:"market"`
	// Timeframe is the chart's timeframe; nil below one second.
	Timeframe *Timeframe `json:"timeframe"`
	// DeletedCount is how many drawings were deleted.
	DeletedCount int `json:"deleted_count"`
}

// EventType returns EventDrawingCreated.
func (*DrawingCreated) EventType() string { return EventDrawingCreated }

// EventType returns EventDrawingUpdated.
func (*DrawingUpdated) EventType() string { return EventDrawingUpdated }

// EventType returns EventDrawingDeleted.
func (*DrawingDeleted) EventType() string { return EventDrawingDeleted }

// EventType returns EventDrawingsCleared.
func (*DrawingsCleared) EventType() string { return EventDrawingsCleared }
func (*DrawingCreated) drawingEvent()      {}
func (*DrawingUpdated) drawingEvent()      {}
func (*DrawingDeleted) drawingEvent()      {}
func (*DrawingsCleared) drawingEvent()     {}

// envelope is the wire form of every publication.
type envelope struct {
	Type string          `json:"type"`
	V    int             `json:"v"`
	Data json.RawMessage `json:"data"`
}

// eventDecoder turns an envelope's data into an event. ok is false for
// event types the channel does not know, which are skipped.
type eventDecoder[E any] func(typ string, data json.RawMessage) (event E, ok bool, err error)

func decodeEnvelope[E any](raw []byte, decode eventDecoder[E]) (E, bool, error) {
	var zero E
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return zero, false, fmt.Errorf("tesseractpro: decoding realtime envelope: %w", err)
	}
	ev, ok, err := decode(env.Type, env.Data)
	if err != nil {
		return zero, false, fmt.Errorf("tesseractpro: decoding %s event: %w", env.Type, err)
	}
	return ev, ok, nil
}

// decodeAs decodes data into a new T when typ is want.
func decodeAs[T any](typ, want string, data json.RawMessage) (T, bool, error) {
	var v T
	if typ != want {
		return v, false, nil
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return v, false, err
	}
	return v, true, nil
}

func decodeQuote(typ string, data json.RawMessage) (Quote, bool, error) {
	return decodeAs[Quote](typ, EventQuote, data)
}

func decodeCandle(typ string, data json.RawMessage) (CandleEvent, bool, error) {
	return decodeAs[CandleEvent](typ, EventCandle, data)
}

func decodeTrades(typ string, data json.RawMessage) (TradesEvent, bool, error) {
	return decodeAs[TradesEvent](typ, EventTrades, data)
}

func decodeLayoutEvent(typ string, data json.RawMessage) (LayoutEvent, bool, error) {
	var ev LayoutEvent
	switch typ {
	case EventLayoutCreated:
		ev = &LayoutCreated{}
	case EventLayoutUpdated:
		ev = &LayoutUpdated{}
	case EventLayoutDeleted:
		ev = &LayoutDeleted{}
	default:
		return nil, false, nil
	}
	if err := json.Unmarshal(data, ev); err != nil {
		return nil, false, err
	}
	return ev, true, nil
}

func decodeDrawingEvent(typ string, data json.RawMessage) (DrawingEvent, bool, error) {
	var ev DrawingEvent
	switch typ {
	case EventDrawingCreated:
		ev = &DrawingCreated{}
	case EventDrawingUpdated:
		ev = &DrawingUpdated{}
	case EventDrawingDeleted:
		ev = &DrawingDeleted{}
	case EventDrawingsCleared:
		ev = &DrawingsCleared{}
	default:
		return nil, false, nil
	}
	if err := json.Unmarshal(data, ev); err != nil {
		return nil, false, err
	}
	return ev, true, nil
}

// Trading event types of API version 1.
const (
	EventOrderUpdated          = "order.updated"
	EventFill                  = "fill"
	EventPositions             = "positions"
	EventPositionClosed        = "position.closed"
	EventMarginWarning         = "margin.warning"
	EventBalance               = "balance"
	EventTradingAccountCreated = "trading_account.created"
	EventTradingAccountUpdated = "trading_account.updated"
	EventTradingAccountDeleted = "trading_account.deleted"
)

// TradingEvent is the part every order, fill, position and balance event
// shares.
type TradingEvent struct {
	// OccurredAt is when the change happened.
	OccurredAt time.Time `json:"occurred_at"`
}

// OrderEvent is an event of the api_orders channel: an order of one of the
// owner's paper trading accounts was placed, moved, filled, cancelled,
// rejected or expired, in the app, through the API or by Tesseract Pro.
type OrderEvent struct {
	TradingEvent
	// Order is the whole order after the change.
	Order Order `json:"order"`
}

// FillEvent is an event of the api_fills channel: a fill on one of the
// owner's paper trading accounts.
type FillEvent struct {
	TradingEvent
	Fill Fill `json:"fill"`
}

// PositionEvent is an event of the api_positions channel:
// *PositionsUpdated, *PositionClosed or *MarginWarning.
type PositionEvent interface {
	// EventType returns the event's type, such as EventPositionClosed.
	EventType() string
	positionEvent()
}

// PositionsUpdated holds all open positions of one account, after every
// change and at most 4 times a second while only their mark prices move.
type PositionsUpdated struct {
	TradingEvent
	// AccountID is the paper trading account.
	AccountID string `json:"account_id"`
	// Positions are every open position of the account; empty when none is
	// left.
	Positions []Position `json:"positions"`
}

// Reasons a position closed.
const (
	// CloseManual: closed by an order of the owner (the app, the API, a
	// close).
	CloseManual = "manual"
	// CloseStopLoss and CloseTakeProfit: closed by the position's own stop
	// loss or take profit.
	CloseStopLoss   = "stop_loss"
	CloseTakeProfit = "take_profit"
	// CloseLiquidation: liquidated by Tesseract Pro.
	CloseLiquidation = "liquidation"
)

// PositionClosed reports a closed position.
type PositionClosed struct {
	TradingEvent
	// AccountID is the paper trading account.
	AccountID string `json:"account_id"`
	// Market is the market the position was in.
	Market string `json:"market"`
	// Side is the position's side.
	Side PositionSide `json:"side"`
	// Quantity is the closed quantity, in the market's base asset.
	Quantity float64 `json:"quantity"`
	// EntryPrice is the average entry price, in the market's quote currency.
	EntryPrice float64 `json:"entry_price"`
	// ExitPrice is the price of the closing fill.
	ExitPrice float64 `json:"exit_price"`
	// RealizedPnL is the profit or loss the close realized.
	RealizedPnL float64 `json:"realized_pnl"`
	// Leverage is the position's leverage.
	Leverage float64 `json:"leverage"`
	// Reason is CloseManual, CloseStopLoss, CloseTakeProfit or
	// CloseLiquidation.
	Reason string `json:"reason"`
	// FillID is the closing fill.
	FillID string `json:"fill_id"`
}

// MarginWarning reports a position close to liquidation.
type MarginWarning struct {
	TradingEvent
	// AccountID is the paper trading account.
	AccountID string `json:"account_id"`
	// Market is the market the position is in.
	Market string `json:"market"`
	// Side is the position's side.
	Side PositionSide `json:"side"`
	// MarginRatio is the effective margin over the initial margin. The
	// warning comes at 0.625 and repeats while the position stays close;
	// the position is liquidated at 0.5.
	MarginRatio float64 `json:"margin_ratio"`
	// LiquidationPrice is the price at which the position is liquidated.
	LiquidationPrice float64 `json:"liquidation_price"`
}

// EventType returns EventPositions.
func (*PositionsUpdated) EventType() string { return EventPositions }

// EventType returns EventPositionClosed.
func (*PositionClosed) EventType() string { return EventPositionClosed }

// EventType returns EventMarginWarning.
func (*MarginWarning) EventType() string { return EventMarginWarning }
func (*PositionsUpdated) positionEvent() {}
func (*PositionClosed) positionEvent()   {}
func (*MarginWarning) positionEvent()    {}

// TradingAccountEvent is an event of the api_trading_accounts channel:
// *BalanceUpdated, *TradingAccountCreated, *TradingAccountUpdated or
// *TradingAccountDeleted.
type TradingAccountEvent interface {
	// EventType returns the event's type, such as EventBalance.
	EventType() string
	tradingAccountEvent()
}

// BalanceUpdated holds an account's balance, after every change and at
// most 4 times a second while only open profit or loss moves.
type BalanceUpdated struct {
	TradingEvent
	Balance TradingBalance `json:"balance"`
}

// TradingAccountCreated reports a new paper trading account.
type TradingAccountCreated struct {
	AccountEvent
	Account TradingAccount `json:"account"`
}

// TradingAccountUpdated reports a paper trading account that was reset,
// liquidated, disabled or enabled. Tesseract Pro's own changes carry
// OriginSystem.
type TradingAccountUpdated struct {
	AccountEvent
	Account TradingAccount `json:"account"`
}

// TradingAccountDeleted reports a deleted paper trading account.
type TradingAccountDeleted struct {
	AccountEvent
	// AccountID is the deleted paper trading account.
	AccountID string `json:"account_id"`
}

// EventType returns EventBalance.
func (*BalanceUpdated) EventType() string { return EventBalance }

// EventType returns EventTradingAccountCreated.
func (*TradingAccountCreated) EventType() string { return EventTradingAccountCreated }

// EventType returns EventTradingAccountUpdated.
func (*TradingAccountUpdated) EventType() string { return EventTradingAccountUpdated }

// EventType returns EventTradingAccountDeleted.
func (*TradingAccountDeleted) EventType() string    { return EventTradingAccountDeleted }
func (*BalanceUpdated) tradingAccountEvent()        {}
func (*TradingAccountCreated) tradingAccountEvent() {}
func (*TradingAccountUpdated) tradingAccountEvent() {}
func (*TradingAccountDeleted) tradingAccountEvent() {}

func decodeOrderEvent(typ string, data json.RawMessage) (OrderEvent, bool, error) {
	return decodeAs[OrderEvent](typ, EventOrderUpdated, data)
}

func decodeFillEvent(typ string, data json.RawMessage) (FillEvent, bool, error) {
	return decodeAs[FillEvent](typ, EventFill, data)
}

func decodePositionEvent(typ string, data json.RawMessage) (PositionEvent, bool, error) {
	var ev PositionEvent
	switch typ {
	case EventPositions:
		ev = &PositionsUpdated{}
	case EventPositionClosed:
		ev = &PositionClosed{}
	case EventMarginWarning:
		ev = &MarginWarning{}
	default:
		return nil, false, nil
	}
	if err := json.Unmarshal(data, ev); err != nil {
		return nil, false, err
	}
	return ev, true, nil
}

func decodeTradingAccountEvent(typ string, data json.RawMessage) (TradingAccountEvent, bool, error) {
	var ev TradingAccountEvent
	switch typ {
	case EventBalance:
		ev = &BalanceUpdated{}
	case EventTradingAccountCreated:
		ev = &TradingAccountCreated{}
	case EventTradingAccountUpdated:
		ev = &TradingAccountUpdated{}
	case EventTradingAccountDeleted:
		ev = &TradingAccountDeleted{}
	default:
		return nil, false, nil
	}
	if err := json.Unmarshal(data, ev); err != nil {
		return nil, false, err
	}
	return ev, true, nil
}
