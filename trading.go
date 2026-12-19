package tesseractpro

import (
	"context"
	"iter"
	"net/http"
	"net/url"
	"strconv"
)

// TradingService is paper trading: accounts with play money, their
// balances, positions, orders and fills. Orders fill at live prices and
// nothing reaches a real broker. Reads need the trading:read scope, writes
// trading:write.
//
// Every trading POST carries an Idempotency-Key, generated unless
// WithIdempotencyKey sets one, and reused when the request is retried, so a
// retried order is placed once. Trading writes spend their own budget
// (Me.RateLimits.OrdersPerMinute) on top of the write budget.
type TradingService struct {
	// Accounts creates, reads, resets and deletes paper trading accounts.
	Accounts *TradingAccountsService
	// Positions reads positions, sets their stop loss and take profit and
	// closes them.
	Positions *PositionsService
	// Orders places, reads, moves and cancels orders.
	Orders *OrdersService
	// Fills reads the fills of an account.
	Fills *FillsService
}

func newTradingService(c *Client) *TradingService {
	return &TradingService{
		Accounts:  &TradingAccountsService{c},
		Positions: &PositionsService{c},
		Orders:    &OrdersService{c},
		Fills:     &FillsService{c},
	}
}

func accountPath(accountID string) string { return "/trading/accounts/" + pathEscape(accountID) }

// call sends a request answered with a JSON body of type T.
func call[T any](ctx context.Context, c *Client, method, path string, query url.Values, body any, opts []RequestOption) (*T, error) {
	var out T
	if _, err := c.do(ctx, method, path, query, body, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// TradingAccountsService creates, reads, resets and deletes paper trading
// accounts.
type TradingAccountsService struct{ client *Client }

// List returns the caller's paper trading accounts, newest first
// (listTradingAccounts).
func (s *TradingAccountsService) List(ctx context.Context, opts ...RequestOption) ([]TradingAccount, error) {
	out, err := call[TradingAccountList](ctx, s.client, http.MethodGet, "/trading/accounts", nil, nil, opts)
	if err != nil {
		return nil, err
	}
	return out.Data, nil
}

// Create creates a paper trading account (createTradingAccount).
func (s *TradingAccountsService) Create(ctx context.Context, account TradingAccountCreate, opts ...RequestOption) (*TradingAccount, error) {
	return call[TradingAccount](ctx, s.client, http.MethodPost, "/trading/accounts", nil, account, opts)
}

// Get returns one paper trading account (getTradingAccount).
func (s *TradingAccountsService) Get(ctx context.Context, accountID string, opts ...RequestOption) (*TradingAccount, error) {
	return call[TradingAccount](ctx, s.client, http.MethodGet, accountPath(accountID), nil, nil, opts)
}

// Delete deletes an account with all its orders, positions and history
// (deleteTradingAccount). It cannot be undone.
func (s *TradingAccountsService) Delete(ctx context.Context, accountID string, opts ...RequestOption) error {
	_, err := s.client.do(ctx, http.MethodDelete, accountPath(accountID), nil, nil, nil, opts)
	return err
}

// Reset starts an account over (resetTradingAccount): it closes the open
// positions, cancels the orders, clears the history and restores the
// initial balance; a liquidated account becomes active again. It cannot be
// undone.
func (s *TradingAccountsService) Reset(ctx context.Context, accountID string, opts ...RequestOption) (*TradingAccount, error) {
	return call[TradingAccount](ctx, s.client, http.MethodPost, accountPath(accountID)+"/reset", nil, nil, opts)
}

// Balance returns an account's balance at the latest price
// (getTradingBalance).
func (s *TradingAccountsService) Balance(ctx context.Context, accountID string, opts ...RequestOption) (*TradingBalance, error) {
	return call[TradingBalance](ctx, s.client, http.MethodGet, accountPath(accountID)+"/balance", nil, nil, opts)
}

// PositionsService reads positions, sets their stop loss and take profit
// and closes them. An account has at most one position per market, so a
// position is addressed by its market.
type PositionsService struct{ client *Client }

func positionPath(accountID, market string) string {
	return accountPath(accountID) + "/positions/" + pathEscape(market)
}

// List returns an account's open positions at the latest price, ordered by
// market (listPositions).
func (s *PositionsService) List(ctx context.Context, accountID string, opts ...RequestOption) ([]Position, error) {
	out, err := call[PositionList](ctx, s.client, http.MethodGet, accountPath(accountID)+"/positions", nil, nil, opts)
	if err != nil {
		return nil, err
	}
	return out.Data, nil
}

// Get returns the open position in one market (getPosition); a
// *NotFoundError when there is none.
func (s *PositionsService) Get(ctx context.Context, accountID, market string, opts ...RequestOption) (*Position, error) {
	return call[Position](ctx, s.client, http.MethodGet, positionPath(accountID, market), nil, nil, opts)
}

// Update sets, moves or removes a position's stop loss and take profit
// (updatePosition). Each is an order for the whole position (a stop order
// with RoleStopLoss, a limit order with RoleTakeProfit); with both set,
// when one fills or is cancelled the other is cancelled too. A stop loss
// the market has already passed is refused (ReasonStopWouldTrigger).
func (s *PositionsService) Update(ctx context.Context, accountID, market string, update PositionUpdate, opts ...RequestOption) (*Position, error) {
	return call[Position](ctx, s.client, http.MethodPatch, positionPath(accountID, market), nil, update, opts)
}

// Close closes a position at the market price (closePosition) and returns
// the closing market order, which fills at the next live price, usually
// within a second. It only closes: a position that is already gone answers
// with a *NotFoundError and nothing opens on the other side. To close part
// of a position, place an order on the other side with ReduceOnly.
func (s *PositionsService) Close(ctx context.Context, accountID, market string, opts ...RequestOption) (*Order, error) {
	return call[Order](ctx, s.client, http.MethodPost, positionPath(accountID, market)+"/close", nil, nil, opts)
}

// OrderState selects open orders or the order history.
type OrderState string

// Order states to list.
const (
	// OrdersOpen are the working orders, oldest first, including the
	// orders of positions' stop losses and take profits.
	OrdersOpen OrderState = "open"
	// OrdersClosed is the history: filled, cancelled, rejected and expired
	// orders, most recently changed first.
	OrdersClosed OrderState = "closed"
)

// ListOrdersParams selects orders.
type ListOrdersParams struct {
	// State is OrdersOpen (the default) or OrdersClosed.
	State OrderState
	// Market keeps only the orders in this market.
	Market string
	// Limit is the page size (1-200, server default 50).
	Limit  int
	Cursor string
}

func (p *ListOrdersParams) cursor() string {
	if p == nil {
		return ""
	}
	return p.Cursor
}

func (p *ListOrdersParams) query(cursor string) url.Values {
	q := url.Values{}
	if p == nil {
		return pageQuery(q, 0, cursor)
	}
	if p.State != "" {
		q.Set("state", string(p.State))
	}
	if p.Market != "" {
		q.Set("market", p.Market)
	}
	return pageQuery(q, p.Limit, cursor)
}

// OrdersService places, reads, moves and cancels orders.
type OrdersService struct{ client *Client }

func orderPath(accountID, orderID string) string {
	return accountPath(accountID) + "/orders/" + pathEscape(orderID)
}

// List returns one page of an account's open orders or order history
// (listOrders).
func (s *OrdersService) List(ctx context.Context, accountID string, params *ListOrdersParams, opts ...RequestOption) (*OrderPage, error) {
	return s.list(ctx, accountID, params, cursorOf(params), opts)
}

// ListAll iterates over an account's open orders or order history.
func (s *OrdersService) ListAll(ctx context.Context, accountID string, params *ListOrdersParams, opts ...RequestOption) iter.Seq2[Order, error] {
	return paginate(ctx, cursorOf(params), func(ctx context.Context, cursor string) ([]Order, *string, error) {
		page, err := s.list(ctx, accountID, params, cursor, opts)
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func (s *OrdersService) list(ctx context.Context, accountID string, params *ListOrdersParams, cursor string, opts []RequestOption) (*OrderPage, error) {
	return call[OrderPage](ctx, s.client, http.MethodGet, accountPath(accountID)+"/orders", params.query(cursor), nil, opts)
}

// Place places a paper order (placeOrder) and returns the new order, or
// for an OCO both orders, the limit order first. A refused order is an
// *OrderRejectedError with its Reason. The request carries an
// Idempotency-Key, generated unless WithIdempotencyKey sets one and reused
// on retries, so a retried order is placed once.
func (s *OrdersService) Place(ctx context.Context, accountID string, order OrderCreate, opts ...RequestOption) ([]Order, error) {
	out, err := call[OrderPlacement](ctx, s.client, http.MethodPost, accountPath(accountID)+"/orders", nil, order, opts)
	if err != nil {
		return nil, err
	}
	return out.Orders, nil
}

// Get returns one order (getOrder).
func (s *OrdersService) Get(ctx context.Context, accountID, orderID string, opts ...RequestOption) (*Order, error) {
	return call[Order](ctx, s.client, http.MethodGet, orderPath(accountID, orderID), nil, nil, opts)
}

// Modify moves an open order to new prices, as dragging its line on the
// chart does (modifyOrder). A new Price re-reserves the order's margin at
// that price; a move that would make the order fill or trigger at once is
// refused.
func (s *OrdersService) Modify(ctx context.Context, accountID, orderID string, update OrderUpdate, opts ...RequestOption) (*Order, error) {
	return call[Order](ctx, s.client, http.MethodPatch, orderPath(accountID, orderID), nil, update, opts)
}

// Cancel cancels an open order and releases its reserved margin
// (cancelOrder). The other orders of its group go with it: the other order
// of an OCO, or a position's take profit when its stop loss is cancelled
// and the other way round. It returns the cancelled order first, then the
// others it cancelled. Cancelling an order that is already cancelled
// answers with it again, so a retry is safe; an order that filled, was
// rejected or expired is refused (ReasonOrderNotLive).
func (s *OrdersService) Cancel(ctx context.Context, accountID, orderID string, opts ...RequestOption) ([]Order, error) {
	out, err := call[CancelledOrders](ctx, s.client, http.MethodDelete, orderPath(accountID, orderID), nil, nil, opts)
	if err != nil {
		return nil, err
	}
	return out.Orders, nil
}

// ListFillsParams selects fills.
type ListFillsParams struct {
	// Market keeps only the fills in this market.
	Market string
	// Realized keeps only the fills that reduced or closed a position,
	// whatever they realized: the closing trades of a trade journal, one per
	// close, a close at the entry price included.
	Realized bool
	// Limit is the page size (1-200, server default 50).
	Limit  int
	Cursor string
}

func (p *ListFillsParams) cursor() string {
	if p == nil {
		return ""
	}
	return p.Cursor
}

func (p *ListFillsParams) query(cursor string) url.Values {
	q := url.Values{}
	if p == nil {
		return pageQuery(q, 0, cursor)
	}
	if p.Market != "" {
		q.Set("market", p.Market)
	}
	if p.Realized {
		q.Set("realized", strconv.FormatBool(true))
	}
	return pageQuery(q, p.Limit, cursor)
}

// FillsService reads the fills of an account.
type FillsService struct{ client *Client }

// List returns one page of an account's fills, newest first (listFills).
func (s *FillsService) List(ctx context.Context, accountID string, params *ListFillsParams, opts ...RequestOption) (*FillPage, error) {
	return s.list(ctx, accountID, params, cursorOf(params), opts)
}

// ListAll iterates over an account's fills, newest first.
func (s *FillsService) ListAll(ctx context.Context, accountID string, params *ListFillsParams, opts ...RequestOption) iter.Seq2[Fill, error] {
	return paginate(ctx, cursorOf(params), func(ctx context.Context, cursor string) ([]Fill, *string, error) {
		page, err := s.list(ctx, accountID, params, cursor, opts)
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func (s *FillsService) list(ctx context.Context, accountID string, params *ListFillsParams, cursor string, opts []RequestOption) (*FillPage, error) {
	return call[FillPage](ctx, s.client, http.MethodGet, accountPath(accountID)+"/fills", params.query(cursor), nil, opts)
}
