package tesseractpro

import (
	"encoding/json"
	"errors"
	"time"
)

// The types in this file mirror the paper trading schemas of
// spec/openapi.yaml. Paper trading uses play money at live prices; nothing
// reaches a real broker.

// MarketType is the kind of a paper trading account.
type MarketType string

// Market types.
const (
	// MarketTypeSpot accounts trade at 1x.
	MarketTypeSpot MarketType = "spot"
	// MarketTypeFutures accounts trade with leverage up to MaxLeverage,
	// long or short, with margin and liquidation.
	MarketTypeFutures MarketType = "futures"
)

// TradingAccountStatus is the state of a paper trading account.
type TradingAccountStatus string

// Account states.
const (
	TradingAccountActive TradingAccountStatus = "active"
	// TradingAccountLiquidated accounts have no money and no positions
	// left; orders are refused (ReasonAccountLiquidated) until a reset.
	TradingAccountLiquidated TradingAccountStatus = "liquidated"
)

// BrokerPaper is the only broker: play money at live prices.
const BrokerPaper = "paper"

// TradingAccount is a paper trading account.
type TradingAccount struct {
	// ID is the account's id.
	ID string `json:"id"`
	// Name is the account's name as the app shows it.
	Name string `json:"name"`
	// Broker is BrokerPaper; an open set.
	Broker string `json:"broker"`
	// MarketType is MarketTypeSpot, trading at 1x, or MarketTypeFutures,
	// with leverage up to MaxLeverage, long or short, with margin and
	// liquidation.
	MarketType MarketType `json:"market_type"`
	// Currency is the currency of the balance and of profit and loss.
	Currency string `json:"currency"`
	// InitialBalance is the balance the account started with, and returns
	// to on a reset.
	InitialBalance float64 `json:"initial_balance"`
	// MaxLeverage is the highest leverage an order may use; 1 on spot
	// accounts.
	MaxLeverage int `json:"max_leverage"`
	// Status is liquidated when the account has no money and no positions
	// left; orders are refused (ReasonAccountLiquidated) until it is reset.
	Status TradingAccountStatus `json:"status"`
	// Disabled accounts refuse new, moved and closing orders
	// (CodeTradingAccountDisabled); their orders can still be cancelled.
	Disabled bool `json:"disabled"`
	// CreatedAt is when the account was created.
	CreatedAt time.Time `json:"created_at"`
}

// TradingAccountCreate is a new paper trading account.
type TradingAccountCreate struct {
	// Name is the account's name.
	Name string `json:"name"`
	// MarketType is MarketTypeSpot, trading at 1x, or MarketTypeFutures,
	// with leverage, long or short.
	MarketType MarketType `json:"market_type"`
	// InitialBalance is the starting balance in USDT; 0 for the default
	// of 100000.
	InitialBalance float64 `json:"initial_balance,omitempty"`
}

// TradingAccountList holds the caller's paper trading accounts, newest
// first.
type TradingAccountList struct {
	// Data holds the accounts.
	Data []TradingAccount `json:"data"`
}

// TradingBalance is the balance of a paper trading account at the latest
// price.
type TradingBalance struct {
	// AccountID is the account the balance belongs to.
	AccountID string `json:"account_id"`
	// Currency is the currency of the balance.
	Currency string `json:"currency"`
	// Available is the money free for new orders; below zero when open
	// losses exceed it.
	Available float64 `json:"available"`
	// Locked is the margin held by open positions and reserved by resting
	// orders.
	Locked float64 `json:"locked"`
	// Total is the equity: Available + Locked plus the open profit or loss
	// of the positions.
	Total float64 `json:"total"`
}

// PositionSide is the direction of a position.
type PositionSide string

// Position sides.
const (
	Long  PositionSide = "long"
	Short PositionSide = "short"
)

// PositionExit is a position's stop loss or take profit.
type PositionExit struct {
	// Price is the price the position closes at.
	Price float64 `json:"price"`
	// OrderID is the order that closes the position at Price; it is listed
	// with the open orders.
	OrderID string `json:"order_id"`
}

// Position is an open position. An account has at most one per market.
type Position struct {
	// AccountID is the account that holds the position.
	AccountID string `json:"account_id"`
	// Market is the market the position is in.
	Market string `json:"market"`
	// Side is Long, gaining when the price rises, or Short, gaining when it
	// falls.
	Side PositionSide `json:"side"`
	// Quantity is the size in the market's base currency.
	Quantity float64 `json:"quantity"`
	// EntryPrice is the average price of the fills that opened and grew
	// the position.
	EntryPrice float64 `json:"entry_price"`
	// MarkPrice is the live price profit and loss are calculated with.
	MarkPrice float64 `json:"mark_price"`
	// Leverage is the leverage of the position.
	Leverage float64 `json:"leverage"`
	// MarginUsed is the position's own (isolated) initial margin. Its
	// effective margin is MarginUsed + UnrealizedPnL; a margin warning comes
	// when that falls to 62.5% of MarginUsed, and the position is
	// liquidated at 50%.
	MarginUsed float64 `json:"margin_used"`
	// LiquidationPrice is the mark price at which the position is
	// liquidated.
	LiquidationPrice float64 `json:"liquidation_price"`
	// UnrealizedPnL is the open profit or loss at MarkPrice.
	UnrealizedPnL float64 `json:"unrealized_pnl"`
	// RealizedPnL is the profit or loss already realized by reducing the
	// position.
	RealizedPnL float64 `json:"realized_pnl"`
	// StopLoss is nil without a stop loss.
	StopLoss *PositionExit `json:"stop_loss"`
	// TakeProfit is nil without a take profit.
	TakeProfit *PositionExit `json:"take_profit"`
	// OpenedAt is when the position was opened.
	OpenedAt time.Time `json:"opened_at"`
	// UpdatedAt is when the position last changed.
	UpdatedAt time.Time `json:"updated_at"`
}

// PositionList holds the open positions of an account, ordered by market.
type PositionList struct {
	// Data holds the positions.
	Data []Position `json:"data"`
}

// PositionUpdate sets, moves or removes a position's stop loss and take
// profit. A price left nil keeps that order as it is; the Remove fields
// remove it. Setting a price and removing it at once is an error.
type PositionUpdate struct {
	StopLossPrice    *float64
	TakeProfitPrice  *float64
	RemoveStopLoss   bool
	RemoveTakeProfit bool
}

type positionUpdateWire struct {
	StopLossPrice   json.RawMessage `json:"stop_loss_price,omitempty"`
	TakeProfitPrice json.RawMessage `json:"take_profit_price,omitempty"`
}

var jsonNull = json.RawMessage("null")

func exitField(price *float64, remove bool, name string) (json.RawMessage, error) {
	switch {
	case price != nil && remove:
		return nil, errors.New("tesseractpro: PositionUpdate sets and removes the " + name)
	case remove:
		return jsonNull, nil
	case price != nil:
		return json.Marshal(*price)
	}
	return nil, nil
}

// MarshalJSON encodes a removed exit as null and leaves out the exits that
// stay as they are.
func (u PositionUpdate) MarshalJSON() ([]byte, error) {
	var w positionUpdateWire
	var err error
	if w.StopLossPrice, err = exitField(u.StopLossPrice, u.RemoveStopLoss, "stop loss"); err != nil {
		return nil, err
	}
	if w.TakeProfitPrice, err = exitField(u.TakeProfitPrice, u.RemoveTakeProfit, "take profit"); err != nil {
		return nil, err
	}
	return json.Marshal(w)
}

// UnmarshalJSON decodes null as a removal.
func (u *PositionUpdate) UnmarshalJSON(data []byte) error {
	var w positionUpdateWire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	*u = PositionUpdate{}
	decode := func(raw json.RawMessage, price **float64, remove *bool) error {
		switch {
		case raw == nil:
		case string(raw) == "null":
			*remove = true
		default:
			var p float64
			if err := json.Unmarshal(raw, &p); err != nil {
				return err
			}
			*price = &p
		}
		return nil
	}
	if err := decode(w.StopLossPrice, &u.StopLossPrice, &u.RemoveStopLoss); err != nil {
		return err
	}
	return decode(w.TakeProfitPrice, &u.TakeProfitPrice, &u.RemoveTakeProfit)
}

// OrderSide is buy or sell.
type OrderSide string

// Order sides.
const (
	Buy  OrderSide = "buy"
	Sell OrderSide = "sell"
)

// OrderType is the type of an order.
type OrderType string

// Order types. See OrderCreate for the fields each needs.
const (
	// OrderTypeMarket fills at once, at the live price.
	OrderTypeMarket OrderType = "market"
	// OrderTypeLimit fills at Price or better.
	OrderTypeLimit OrderType = "limit"
	// OrderTypeStop fills at the market once the price reaches StopPrice.
	OrderTypeStop OrderType = "stop"
	// OrderTypeStopLimit places a limit order at Price once the price
	// reaches StopPrice.
	OrderTypeStopLimit OrderType = "stop_limit"
	// OrderTypeOCO places a limit order at Price and a stop order at
	// StopPrice; when one fills or is cancelled, the other is cancelled.
	// It is only placed: the two orders it becomes are a limit and a stop
	// order sharing a GroupID.
	OrderTypeOCO OrderType = "oco"
	// OrderTypeTrailingStop follows the best price at TrailAmount and fills
	// at the market when the price turns by it; it starts trailing once the
	// market reaches ActivationPrice, or at once without one.
	OrderTypeTrailingStop OrderType = "trailing_stop"
)

// OrderStatus is the state of an order.
type OrderStatus string

// Order states. Pending and open orders are working (open orders); the
// others are final (order history).
const (
	OrderPending   OrderStatus = "pending"
	OrderOpen      OrderStatus = "open"
	OrderFilled    OrderStatus = "filled"
	OrderCancelled OrderStatus = "cancelled"
	OrderRejected  OrderStatus = "rejected"
	OrderExpired   OrderStatus = "expired"
)

// Final reports whether the order is filled, cancelled, rejected or
// expired.
func (s OrderStatus) Final() bool { return s != OrderPending && s != OrderOpen }

// OrderRole says who placed an order and why.
type OrderRole string

// Order roles.
const (
	// RoleOrder orders are placed by their owner.
	RoleOrder OrderRole = "order"
	// RoleStopLoss and RoleTakeProfit orders are a position's stop loss and
	// take profit (Positions.Update).
	RoleStopLoss   OrderRole = "stop_loss"
	RoleTakeProfit OrderRole = "take_profit"
	// RoleLiquidation orders are placed by Tesseract Pro to liquidate a
	// position.
	RoleLiquidation OrderRole = "liquidation"
)

// TimeInForce says how long an order works.
type TimeInForce string

// Times in force. As every order fills completely in one fill, IOC and FOK
// behave the same.
const (
	// GTC (good till cancelled) rests until it fills or is cancelled.
	GTC TimeInForce = "gtc"
	// IOC (immediate or cancel) fills at once or is cancelled.
	IOC TimeInForce = "ioc"
	// FOK (fill or kill) fills at once or is cancelled.
	FOK TimeInForce = "fok"
)

// Leverages lists the leverage an order may use, up to the account's
// MaxLeverage.
var Leverages = []int{1, 2, 3, 5, 10, 20, 50, 75, 100}

// Order is a paper order.
type Order struct {
	// ID is the order's id.
	ID string `json:"id"`
	// AccountID is the account the order belongs to.
	AccountID string `json:"account_id"`
	// Market is the market the order trades.
	Market string `json:"market"`
	// Side is Buy or Sell.
	Side OrderSide `json:"side"`
	// Type is never OrderTypeOCO: an OCO placement becomes a limit and a
	// stop order with the same GroupID.
	Type OrderType `json:"type"`
	// Status is pending or open for working orders (open orders); filled,
	// cancelled, rejected and expired are final (order history). An IOC or
	// FOK order that cannot fill at once ends cancelled.
	Status OrderStatus `json:"status"`
	// Role says who placed the order and why: its owner, a position's stop
	// loss or take profit (Positions.Update), or Tesseract Pro to liquidate
	// a position.
	Role OrderRole `json:"role"`
	// Quantity is the size in the market's base currency.
	Quantity float64 `json:"quantity"`
	// Price is the limit price.
	Price *float64 `json:"price"`
	// StopPrice is the trigger price of a stop or stop limit order.
	StopPrice *float64 `json:"stop_price"`
	// TrailAmount is the trailing distance of a trailing stop, in price.
	TrailAmount *float64 `json:"trail_amount"`
	// ActivationPrice is where a trailing stop starts trailing.
	ActivationPrice *float64 `json:"activation_price"`
	// TimeInForce says how long the order works.
	TimeInForce TimeInForce `json:"time_in_force"`
	// PostOnly orders only rest on the book; one that would fill at once is
	// refused.
	PostOnly bool `json:"post_only"`
	// ReduceOnly orders may only reduce or close a position, never open or
	// grow one.
	ReduceOnly bool `json:"reduce_only"`
	// Leverage is the leverage the order uses.
	Leverage float64 `json:"leverage"`
	// GroupID joins orders that are cancelled together: the two orders of
	// an OCO, or a position's stop loss and take profit.
	GroupID *string `json:"group_id"`
	// CreatedAt is when the order was placed.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is when the order last changed.
	UpdatedAt time.Time `json:"updated_at"`
}

// OrderCreate is a new order. The fields each type needs:
//
//	market         —
//	limit          Price
//	stop           StopPrice
//	stop_limit     Price, StopPrice
//	oco            Price, StopPrice
//	trailing_stop  TrailAmount (ActivationPrice optional)
//
// Quantity is in the market's base currency, a whole multiple of the
// market's LotSize and at least its MinQuantity; prices and TrailAmount are
// whole multiples of the market's tick: its TickSize, or 10^-Precision when
// that is nil. Off-grid values are refused, never rounded:
// QuantityFromAmount and RoundToTick put them on the grid.
type OrderCreate struct {
	// Market is the market to trade.
	Market string `json:"market"`
	// Side is Buy or Sell.
	Side OrderSide `json:"side"`
	// Type is the order type; an OCO places a limit and a stop order that
	// cancel each other.
	Type OrderType `json:"type"`
	// Quantity is in the market's base currency; a whole multiple of the
	// market's LotSize, at least its MinQuantity.
	Quantity float64 `json:"quantity"`
	// Price is the limit price (limit, stop_limit, oco).
	Price *float64 `json:"price,omitempty"`
	// StopPrice is the trigger price (stop, stop_limit, oco).
	StopPrice *float64 `json:"stop_price,omitempty"`
	// TrailAmount is the trailing distance in price (trailing_stop).
	TrailAmount *float64 `json:"trail_amount,omitempty"`
	// ActivationPrice is where a trailing_stop starts trailing; without
	// it, at once.
	ActivationPrice *float64 `json:"activation_price,omitempty"`
	// TimeInForce IOC and FOK apply to limit orders only; empty for GTC.
	TimeInForce TimeInForce `json:"time_in_force,omitempty"`
	// PostOnly limit orders only rest: one that would fill at once is
	// refused. Not with IOC or FOK.
	PostOnly bool `json:"post_only,omitempty"`
	// ReduceOnly refuses an order that would open or grow a position.
	ReduceOnly bool `json:"reduce_only,omitempty"`
	// Leverage is one of Leverages, up to the account's MaxLeverage; 0 for
	// 1x. The order reserves Quantity × price / Leverage of margin.
	Leverage int `json:"leverage,omitempty"`
}

// OrderUpdate moves an open order. Quantity, side and type cannot change.
type OrderUpdate struct {
	// Price moves limit and stop limit orders and the limit order of an
	// OCO.
	Price *float64 `json:"price,omitempty"`
	// StopPrice moves stop and stop limit orders and the stop order of an
	// OCO.
	StopPrice *float64 `json:"stop_price,omitempty"`
	// ActivationPrice moves a trailing stop that has not started trailing.
	ActivationPrice *float64 `json:"activation_price,omitempty"`
}

// OrderPlacement holds the placed order; for an OCO its limit order, then
// its stop order.
type OrderPlacement struct {
	// Orders holds the new order; for an OCO its limit order, then its
	// stop order.
	Orders []Order `json:"orders"`
}

// OrderPage is a page of orders: open orders oldest first, the history
// most recently changed first.
type OrderPage struct {
	// Data is the orders of this page.
	Data []Order `json:"data"`
	// NextCursor continues the listing; nil on the last page.
	NextCursor *string `json:"next_cursor"`
}

// CancelledOrders holds the cancelled order first, then the other orders
// of its group that were cancelled with it.
type CancelledOrders struct {
	// Orders holds the cancelled order first, then the other orders of its
	// group that were cancelled with it.
	Orders []Order `json:"orders"`
}

// Fill is an execution of an order. Orders fill completely, in one fill.
type Fill struct {
	// ID is the fill's id.
	ID string `json:"id"`
	// OrderID is the order that filled.
	OrderID string `json:"order_id"`
	// AccountID is the account of the order.
	AccountID string `json:"account_id"`
	// Market is the market the order traded.
	Market string `json:"market"`
	// Side is Buy or Sell.
	Side OrderSide `json:"side"`
	// Price is the price the order filled at, in the account's currency.
	Price float64 `json:"price"`
	// Quantity is the order's whole quantity; orders fill in one fill.
	Quantity float64 `json:"quantity"`
	// Commission is the fee charged; paper accounts charge none.
	Commission float64 `json:"commission"`
	// RealizedPnL is the profit or loss this fill realized by reducing or
	// closing a position; 0 for a fill that only opened or grew one, and
	// for a close at the entry price.
	RealizedPnL float64 `json:"realized_pnl"`
	// Leverage is the leverage of the order.
	Leverage float64 `json:"leverage"`
	// CreatedAt is when the order filled.
	CreatedAt time.Time `json:"created_at"`
}

// FillPage is a page of fills, newest first.
type FillPage struct {
	// Data is the fills of this page.
	Data []Fill `json:"data"`
	// NextCursor continues the listing; nil on the last page.
	NextCursor *string `json:"next_cursor"`
}

// OrderRejectReason says why an order or a change to it was refused. New
// reasons may be added within v1.
type OrderRejectReason string

// Reasons of an order rejection.
const (
	// ReasonMarketClosed: a market, IOC or FOK order, or a close, while the
	// market is closed.
	ReasonMarketClosed OrderRejectReason = "market-closed"
	// ReasonInsufficientMargin: Available does not cover the margin the
	// order needs.
	ReasonInsufficientMargin OrderRejectReason = "insufficient-margin"
	// ReasonLimitWouldFill: a buy limit at or above the market, or a sell
	// limit at or below it.
	ReasonLimitWouldFill OrderRejectReason = "limit-would-fill"
	// ReasonStopWouldTrigger: a stop the market has already passed.
	ReasonStopWouldTrigger OrderRejectReason = "stop-would-trigger"
	// ReasonPostOnlyWouldFill: a post-only order that would fill at once.
	ReasonPostOnlyWouldFill OrderRejectReason = "post-only-would-fill"
	// ReasonPriceNotOnTick: a price or trail amount off the market's tick.
	ReasonPriceNotOnTick OrderRejectReason = "price-not-on-tick"
	// ReasonQuantityNotOnLot: a quantity off the market's lot size.
	ReasonQuantityNotOnLot OrderRejectReason = "quantity-not-on-lot"
	// ReasonQuantityBelowMin: a quantity below the market's minimum.
	ReasonQuantityBelowMin OrderRejectReason = "quantity-below-min"
	// ReasonReduceOnlyWouldIncrease: a reduce-only order that would open or
	// grow a position.
	ReasonReduceOnlyWouldIncrease OrderRejectReason = "reduce-only-would-increase"
	// ReasonOCOInvalidPrices: an OCO whose limit and stop are not on either
	// side of the market.
	ReasonOCOInvalidPrices OrderRejectReason = "oco-invalid-prices"
	// ReasonInvalidLeverage: leverage above the account's MaxLeverage.
	ReasonInvalidLeverage OrderRejectReason = "invalid-leverage"
	// ReasonAccountLiquidated: the account is liquidated; reset it to trade
	// again.
	ReasonAccountLiquidated OrderRejectReason = "account-liquidated"
	// ReasonOrderNotLive: the order already filled, was rejected or
	// expired.
	ReasonOrderNotLive OrderRejectReason = "order-not-live"
)
