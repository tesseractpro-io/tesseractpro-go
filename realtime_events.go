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
)

// Origin tells where an account change was made.
type Origin struct {
	// Source is OriginApp or OriginAPI; new values may appear within v1.
	Source string `json:"source"`
	// KeyID is the API key that made the change; nil for the app.
	KeyID *string `json:"key_id"`
}

// AccountEvent is the part every layout and drawing event shares.
type AccountEvent struct {
	Origin     Origin    `json:"origin"`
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
	Market string  `json:"market"`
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
	DrawingID string     `json:"drawing_id"`
	LayoutID  string     `json:"layout_id"`
	Market    string     `json:"market"`
	Timeframe *Timeframe `json:"timeframe"`
}

// DrawingsCleared reports that all drawings of a chart were deleted.
type DrawingsCleared struct {
	AccountEvent
	LayoutID     string     `json:"layout_id"`
	Market       string     `json:"market"`
	Timeframe    *Timeframe `json:"timeframe"`
	DeletedCount int        `json:"deleted_count"`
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
