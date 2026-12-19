package tesseractpro

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/centrifugal/centrifuge-go"
)

// Realtime error codes the API uses on subscriptions.
const (
	// CodePermissionDenied refuses a channel the key may not read.
	CodePermissionDenied uint32 = 103
	// CodeSubscriptionLimit refuses a market subscription beyond the
	// account's or the connection's limit (Me.RateLimits).
	CodeSubscriptionLimit uint32 = 1429
)

// RealtimeError is an error the realtime server sent: a refused
// subscription or a closed connection. Compare with errors.Is against
// ErrPermissionDenied and ErrSubscriptionLimit.
type RealtimeError struct {
	Code    uint32
	Message string
	// Temporary errors are retried by the client.
	Temporary bool
}

var (
	// ErrPermissionDenied matches a *RealtimeError with code 103: the key
	// may not read the channel.
	ErrPermissionDenied = &RealtimeError{Code: CodePermissionDenied, Message: "permission denied"}
	// ErrSubscriptionLimit matches a *RealtimeError with code 1429: too
	// many market subscriptions.
	ErrSubscriptionLimit = &RealtimeError{Code: CodeSubscriptionLimit, Message: "subscription limit reached"}
)

func (e *RealtimeError) Error() string {
	return fmt.Sprintf("tesseractpro: realtime error %d: %s", e.Code, e.Message)
}

// Is reports whether target is a *RealtimeError with the same code.
func (e *RealtimeError) Is(target error) bool {
	t, ok := target.(*RealtimeError)
	return ok && t.Code == e.Code
}

// realtimeError converts centrifuge errors to *RealtimeError where they
// carry a server code.
func realtimeError(err error) error {
	var ce *centrifuge.Error
	if errors.As(err, &ce) {
		return &RealtimeError{Code: ce.Code, Message: ce.Message, Temporary: ce.Temporary}
	}
	return err
}

// RealtimeService exchanges the API key for connection tokens and opens
// realtime connections.
type RealtimeService struct{ client *Client }

// CreateToken exchanges the API key for a realtime connection token
// (createRealtimeToken). Connect calls it for you, also to refresh the
// token before it expires.
func (s *RealtimeService) CreateToken(ctx context.Context, opts ...RequestOption) (*RealtimeToken, error) {
	var out RealtimeToken
	if _, err := s.client.do(ctx, http.MethodPost, "/realtime/token", nil, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// RealtimeOptions configures a realtime connection.
type RealtimeOptions struct {
	// OnConnected is called on every (re)connection.
	OnConnected func()
	// OnDisconnected is called once when the connection ends for good:
	// after Close (err is nil), or when the server refuses it, for example
	// because the key was revoked (err says why).
	OnDisconnected func(err error)
	// OnError receives errors the connection recovers from, such as a
	// failed token refresh that will be retried or a dropped transport.
	OnError func(err error)
	// TokenTimeout bounds each token request made to refresh the
	// connection (default 30 seconds).
	TokenTimeout time.Duration
}

// Realtime is a connection to the realtime WebSocket. The client
// reconnects on its own, refreshes its token before it expires and
// resubscribes; account channels recover missed events. Event handlers run
// one at a time on the connection's goroutine and must not block for long.
type Realtime struct {
	client *Client
	cf     *centrifuge.Client
	opts   RealtimeOptions

	done     chan struct{}
	doneOnce sync.Once
	mu       sync.Mutex
	err      error // why the connection ended

	ownerMu sync.Mutex
	userID  string // the key owner's id, for account channels
}

// Connect opens a realtime connection and returns once it is connected.
// opts may be nil.
func (s *RealtimeService) Connect(ctx context.Context, opts *RealtimeOptions) (*Realtime, error) {
	tok, err := s.CreateToken(ctx)
	if err != nil {
		return nil, err
	}
	r := &Realtime{client: s.client, done: make(chan struct{})}
	if opts != nil {
		r.opts = *opts
	}
	if r.opts.TokenTimeout <= 0 {
		r.opts.TokenTimeout = 30 * time.Second
	}
	r.cf = centrifuge.NewJsonClient(tok.WebsocketURL, centrifuge.Config{
		Token:    tok.Token,
		GetToken: r.refreshToken,
		Name:     "tesseractpro-go",
		Version:  Version,
	})

	connected := make(chan struct{}, 1)
	r.cf.OnConnected(func(centrifuge.ConnectedEvent) {
		select {
		case connected <- struct{}{}:
		default:
		}
		if r.opts.OnConnected != nil {
			r.opts.OnConnected()
		}
	})
	r.cf.OnDisconnected(func(e centrifuge.DisconnectedEvent) {
		r.finish(e)
	})
	r.cf.OnError(func(e centrifuge.ErrorEvent) {
		if r.opts.OnError != nil {
			r.opts.OnError(realtimeError(e.Error))
		}
	})

	if err := r.cf.Connect(); err != nil {
		r.cf.Close()
		return nil, fmt.Errorf("tesseractpro: realtime connect: %w", err)
	}
	select {
	case <-connected:
		return r, nil
	case <-r.done:
		r.cf.Close()
		if err := r.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("tesseractpro: realtime connection closed while connecting")
	case <-ctx.Done():
		r.cf.Close()
		return nil, ctx.Err()
	}
}

// refreshToken is centrifuge's token getter. A refusal of the key itself
// (authentication, plan, permission) ends the connection; anything else is
// retried by centrifuge.
func (r *Realtime) refreshToken(centrifuge.ConnectionTokenEvent) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.opts.TokenTimeout)
	defer cancel()
	tok, err := r.client.Realtime.CreateToken(ctx)
	if err == nil {
		return tok.Token, nil
	}
	var authErr *AuthenticationError
	var planErr *PlanRequiredError
	var permErr *PermissionError
	if errors.As(err, &authErr) || errors.As(err, &planErr) || errors.As(err, &permErr) {
		r.setErr(err)
		return "", centrifuge.ErrUnauthorized
	}
	return "", err
}

func (r *Realtime) setErr(err error) {
	r.mu.Lock()
	if r.err == nil {
		r.err = err
	}
	r.mu.Unlock()
}

func (r *Realtime) finish(e centrifuge.DisconnectedEvent) {
	// Code 0 is a disconnect the caller asked for.
	if e.Code != 0 {
		r.setErr(&RealtimeError{Code: e.Code, Message: e.Reason})
	}
	r.doneOnce.Do(func() {
		close(r.done)
		if r.opts.OnDisconnected != nil {
			r.opts.OnDisconnected(r.Err())
		}
	})
}

// Done is closed when the connection has ended for good.
func (r *Realtime) Done() <-chan struct{} { return r.done }

// Err returns why the connection ended: nil after Close, the API error of
// a refused token refresh (such as *AuthenticationError for a revoked
// key), or a *RealtimeError from the server.
func (r *Realtime) Err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}

// Close closes the connection and all its subscriptions.
func (r *Realtime) Close() {
	r.cf.Close()
	r.doneOnce.Do(func() {
		close(r.done)
		if r.opts.OnDisconnected != nil {
			r.opts.OnDisconnected(r.Err())
		}
	})
}

// Handlers receive the events of one subscription. Only OnEvent is
// required.
type Handlers[E any] struct {
	// OnEvent receives each event. Event types this version of the
	// library does not know are skipped.
	OnEvent func(event E)
	// OnResync is called when the subscription resumed without the events
	// it missed: after every reconnect on a market or trading channel (they
	// keep no history), or when a layout or drawing channel could not
	// recover. Re-read the state you track over REST. Trading channels also
	// call it once first subscribed: read the initial state there, so that
	// the events from then on apply to it.
	OnResync func()
	// OnError receives errors after the subscription was established: a
	// refused resubscription (*RealtimeError) or an event that failed to
	// decode.
	OnError func(err error)
}

// Subscription is a subscription to one channel.
type Subscription struct {
	r   *Realtime
	sub *centrifuge.Subscription
}

// Channel returns the subscribed channel.
func (s *Subscription) Channel() string { return s.sub.Channel }

// Unsubscribe ends the subscription.
func (s *Subscription) Unsubscribe() error {
	if err := s.sub.Unsubscribe(); err != nil {
		return err
	}
	return s.r.cf.RemoveSubscription(s.sub)
}

// Quotes subscribes to a market's quotes (channel api_quotes:<market>,
// scope market:read). The first event is the latest quote.
func (r *Realtime) Quotes(ctx context.Context, market string, h Handlers[Quote]) (*Subscription, error) {
	return subscribe(ctx, r, "api_quotes:"+market, false, false, decodeQuote, h)
}

// Candles subscribes to a market's candles on one timeframe (channel
// api_candles:<market>:<timeframe>, scope market:read). The first event is
// the forming candle; a closing bar arrives with Closed set before the
// next one starts.
func (r *Realtime) Candles(ctx context.Context, market string, timeframe Timeframe, h Handlers[CandleEvent]) (*Subscription, error) {
	if err := timeframe.Validate(); err != nil {
		return nil, err
	}
	return subscribe(ctx, r, "api_candles:"+market+":"+string(timeframe), false, false, decodeCandle, h)
}

// Trades subscribes to a market's trades (channel api_trades:<market>,
// scope market:read). Markets that do not record trades refuse the
// subscription with ErrPermissionDenied.
func (r *Realtime) Trades(ctx context.Context, market string, h Handlers[TradesEvent]) (*Subscription, error) {
	return subscribe(ctx, r, "api_trades:"+market, false, false, decodeTrades, h)
}

// Layouts subscribes to the layout events of the key's owner (channel
// api_layouts:<user_id>, scope layouts:read).
func (r *Realtime) Layouts(ctx context.Context, h Handlers[LayoutEvent]) (*Subscription, error) {
	uid, err := r.owner(ctx)
	if err != nil {
		return nil, err
	}
	return subscribe(ctx, r, "api_layouts:"+uid, true, false, decodeLayoutEvent, h)
}

// Drawings subscribes to the drawing events of the key's owner (channel
// api_drawings:<user_id>, scope drawings:read), for changes made in the
// app and through the API alike.
func (r *Realtime) Drawings(ctx context.Context, h Handlers[DrawingEvent]) (*Subscription, error) {
	uid, err := r.owner(ctx)
	if err != nil {
		return nil, err
	}
	return subscribe(ctx, r, "api_drawings:"+uid, true, false, decodeDrawingEvent, h)
}

// Orders subscribes to the order changes of the key owner's paper trading
// accounts (channel api_orders:<user_id>, scope trading:read): placed,
// moved, filled, cancelled, rejected and expired orders, made in the app,
// through the API or by Tesseract Pro. Each event carries the whole order.
// OnResync is called once subscribed and after every reconnect: re-read
// the open orders over REST then.
func (r *Realtime) Orders(ctx context.Context, h Handlers[OrderEvent]) (*Subscription, error) {
	return subscribeOwner(ctx, r, "api_orders:", decodeOrderEvent, h)
}

// Fills subscribes to the fills on the key owner's paper trading accounts
// (channel api_fills:<user_id>, scope trading:read).
// OnResync is called once subscribed and after every reconnect: re-read
// the fills over REST then.
func (r *Realtime) Fills(ctx context.Context, h Handlers[FillEvent]) (*Subscription, error) {
	return subscribeOwner(ctx, r, "api_fills:", decodeFillEvent, h)
}

// Positions subscribes to the position events of the key owner's paper
// trading accounts (channel api_positions:<user_id>, scope trading:read):
// all open positions of an account after every change (at most 4 times a
// second while only mark prices move), closed positions with their reason,
// and margin warnings.
// OnResync is called once subscribed and after every reconnect: re-read
// the positions over REST then.
func (r *Realtime) Positions(ctx context.Context, h Handlers[PositionEvent]) (*Subscription, error) {
	return subscribeOwner(ctx, r, "api_positions:", decodePositionEvent, h)
}

// TradingAccounts subscribes to balances and account changes of the key
// owner's paper trading accounts (channel api_trading_accounts:<user_id>,
// scope trading:read). Balances arrive after every change, at most 4 times
// a second while only open profit or loss moves.
// OnResync is called once subscribed and after every reconnect: re-read
// the accounts and balances over REST then.
func (r *Realtime) TradingAccounts(ctx context.Context, h Handlers[TradingAccountEvent]) (*Subscription, error) {
	return subscribeOwner(ctx, r, "api_trading_accounts:", decodeTradingAccountEvent, h)
}

// subscribeOwner subscribes to a trading channel of the key's owner.
func subscribeOwner[E any](ctx context.Context, r *Realtime, prefix string, decode eventDecoder[E], h Handlers[E]) (*Subscription, error) {
	uid, err := r.owner(ctx)
	if err != nil {
		return nil, err
	}
	return subscribe(ctx, r, prefix+uid, false, true, decode, h)
}

// owner returns the key owner's user id, read once with GET /me.
func (r *Realtime) owner(ctx context.Context) (string, error) {
	r.ownerMu.Lock()
	defer r.ownerMu.Unlock()
	if r.userID == "" {
		me, err := r.client.Me.Get(ctx)
		if err != nil {
			return "", err
		}
		r.userID = me.UserID
	}
	return r.userID, nil
}

// subscribe subscribes to channel and returns once the subscription is
// established, or with the error that refused it.
// With resyncOnFirst, OnResync is also called once the subscription is
// first established, for channels whose state is read over REST then.
func subscribe[E any](ctx context.Context, r *Realtime, channel string, recoverable, resyncOnFirst bool, decode eventDecoder[E], h Handlers[E]) (*Subscription, error) {
	if h.OnEvent == nil {
		return nil, errors.New("tesseractpro: Handlers.OnEvent is required")
	}
	sub, err := r.cf.NewSubscription(channel, centrifuge.SubscriptionConfig{Recoverable: recoverable, Positioned: recoverable})
	if err != nil {
		return nil, fmt.Errorf("tesseractpro: subscribing to %s: %w", channel, err)
	}

	var established atomic.Bool
	first := make(chan error, 1)
	report := func(err error) {
		if h.OnError != nil {
			h.OnError(err)
		}
	}

	sub.OnSubscribed(func(e centrifuge.SubscribedEvent) {
		if established.Swap(true) {
			if (!e.WasRecovering || !e.Recovered) && h.OnResync != nil {
				h.OnResync()
			}
			return
		}
		first <- nil
		if resyncOnFirst && h.OnResync != nil {
			h.OnResync()
		}
	})
	sub.OnError(func(e centrifuge.SubscriptionErrorEvent) {
		err := realtimeError(e.Error)
		if !established.Load() {
			select {
			case first <- err:
			default:
			}
			return
		}
		report(err)
	})
	sub.OnPublication(func(e centrifuge.PublicationEvent) {
		ev, ok, err := decodeEnvelope(e.Data, decode)
		switch {
		case err != nil:
			report(err)
		case ok:
			h.OnEvent(ev)
		}
	})

	if err := sub.Subscribe(); err != nil {
		_ = r.cf.RemoveSubscription(sub)
		return nil, fmt.Errorf("tesseractpro: subscribing to %s: %w", channel, err)
	}
	s := &Subscription{r: r, sub: sub}
	select {
	case err := <-first:
		if err == nil {
			return s, nil
		}
		_ = s.Unsubscribe()
		return nil, err
	case <-r.done:
		_ = s.Unsubscribe()
		if err := r.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("tesseractpro: realtime connection closed")
	case <-ctx.Done():
		_ = s.Unsubscribe()
		return nil, ctx.Err()
	}
}
