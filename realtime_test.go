package tesseractpro

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/tesseractpro-io/tesseractpro-go/internal/mockapi"
)

const (
	testUserID = "3f6c1d2e-8a4b-4c3d-9e1f-2a3b4c5d6e7f"
	waitFor    = 5 * time.Second
)

// realtimeSetup starts a REST and a realtime mock and connects.
func realtimeSetup(t *testing.T, opts *RealtimeOptions) (*mockapi.Server, *mockapi.RealtimeServer, *Realtime) {
	t.Helper()
	srv := mockapi.New(t)
	rs := mockapi.NewRealtime(t)
	srv.AttachRealtime(rs)
	c := newTestClient(t, srv)
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	rt, err := c.Realtime.Connect(ctx, opts)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(rt.Close)
	return srv, rs, rt
}

// collector gathers events and signals delivered from handler goroutines.
type collector[E any] struct {
	mu      sync.Mutex
	events  []E
	resyncs int
	errs    []error
	notify  chan struct{}
}

func newCollector[E any]() *collector[E] { return &collector[E]{notify: make(chan struct{}, 100)} }

func (c *collector[E]) handlers() Handlers[E] {
	return Handlers[E]{
		OnEvent:  func(e E) { c.mu.Lock(); c.events = append(c.events, e); c.mu.Unlock(); c.notify <- struct{}{} },
		OnResync: func() { c.mu.Lock(); c.resyncs++; c.mu.Unlock(); c.notify <- struct{}{} },
		OnError:  func(err error) { c.mu.Lock(); c.errs = append(c.errs, err); c.mu.Unlock(); c.notify <- struct{}{} },
	}
}

// wait blocks until cond holds.
func (c *collector[E]) wait(t *testing.T, what string, cond func(c *collector[E]) bool) {
	t.Helper()
	deadline := time.After(waitFor)
	for {
		c.mu.Lock()
		ok := cond(c)
		c.mu.Unlock()
		if ok {
			return
		}
		select {
		case <-c.notify:
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := mockapi.Fixture(name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestRealtimeTypedMarketEvents(t *testing.T) {
	_, rs, rt := realtimeSetup(t, nil)
	ctx := context.Background()

	quotes := newCollector[Quote]()
	if _, err := rt.Quotes(ctx, "btcusdt", quotes.handlers()); err != nil {
		t.Fatal(err)
	}
	candles := newCollector[CandleEvent]()
	if _, err := rt.Candles(ctx, "btcusdt", "1h", candles.handlers()); err != nil {
		t.Fatal(err)
	}
	trades := newCollector[TradesEvent]()
	if _, err := rt.Trades(ctx, "btcusdt", trades.handlers()); err != nil {
		t.Fatal(err)
	}

	rs.Publish("api_quotes:btcusdt", []byte(`{"type":"quote.v2-preview","v":1,"data":{}}`)) // unknown: skipped
	rs.Publish("api_quotes:btcusdt", fixture(t, "QuoteEnvelope"))
	rs.Publish("api_candles:btcusdt:1h", fixture(t, "CandleEnvelope"))
	rs.Publish("api_trades:btcusdt", fixture(t, "TradesEnvelope"))

	quotes.wait(t, "quote", func(c *collector[Quote]) bool { return len(c.events) == 1 })
	if q := quotes.events[0]; q.Market != "btcusdt" || *q.Price != 101873.5 {
		t.Errorf("quote %+v", q)
	}
	candles.wait(t, "candle", func(c *collector[CandleEvent]) bool { return len(c.events) == 1 })
	if e := candles.events[0]; e.Timeframe != "1h" || e.Candle.Closed || e.Candle.High != 101950 {
		t.Errorf("candle %+v", e)
	}
	trades.wait(t, "trades", func(c *collector[TradesEvent]) bool { return len(c.events) == 1 })
	if e := trades.events[0]; len(e.Trades) != 1 || e.Trades[0].ID != "5214900311" || e.Trades[0].Side != "buy" {
		t.Errorf("trades %+v", e)
	}
	if len(quotes.errs) != 0 {
		t.Errorf("errors: %v", quotes.errs)
	}

	if _, err := rt.Candles(ctx, "btcusdt", "1H", candles.handlers()); err == nil {
		t.Error("invalid timeframe subscribed")
	}
}

func TestRealtimeDrawingEventsAreAUnion(t *testing.T) {
	srv, rs, rt := realtimeSetup(t, nil)
	drawings := newCollector[DrawingEvent]()
	sub, err := rt.Drawings(context.Background(), drawings.handlers())
	if err != nil {
		t.Fatal(err)
	}
	if sub.Channel() != "api_drawings:"+testUserID {
		t.Fatalf("channel %s", sub.Channel())
	}
	for _, name := range []string{"DrawingEnvelope.created", "DrawingEnvelope", "DrawingDeletedEnvelope", "DrawingsClearedEnvelope"} {
		rs.Publish(sub.Channel(), fixture(t, name))
	}
	drawings.wait(t, "4 drawing events", func(c *collector[DrawingEvent]) bool { return len(c.events) == 4 })
	created, ok1 := drawings.events[0].(*DrawingCreated)
	updated, ok2 := drawings.events[1].(*DrawingUpdated)
	deleted, ok3 := drawings.events[2].(*DrawingDeleted)
	cleared, ok4 := drawings.events[3].(*DrawingsCleared)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("events %T %T %T %T", drawings.events[0], drawings.events[1], drawings.events[2], drawings.events[3])
	}
	if created.Origin.Source != OriginApp || created.Origin.KeyID != nil {
		t.Errorf("created origin %+v", created.Origin)
	}
	if updated.Origin.Source != OriginAPI || *updated.Origin.KeyID == "" || updated.Drawing.Points[1].Price != 103900 {
		t.Errorf("updated %+v", updated)
	}
	if deleted.DrawingID != testDrawingID || cleared.DeletedCount != 4 || cleared.Timeframe != nil {
		t.Errorf("deleted %+v cleared %+v", deleted, cleared)
	}

	layouts := newCollector[LayoutEvent]()
	if _, err := rt.Layouts(context.Background(), layouts.handlers()); err != nil {
		t.Fatal(err)
	}
	rs.Publish("api_layouts:"+testUserID, fixture(t, "LayoutEnvelope"))
	layouts.wait(t, "layout event", func(c *collector[LayoutEvent]) bool { return len(c.events) == 1 })
	if lu, ok := layouts.events[0].(*LayoutUpdated); !ok || len(lu.Layout.Charts) != 2 {
		t.Errorf("layout event %#v", layouts.events[0])
	}
	if n := len(srv.Requests("getMe")); n != 1 {
		t.Errorf("GET /me called %d times, want once", n)
	}
}

func TestRealtimeRefusals(t *testing.T) {
	_, rs, rt := realtimeSetup(t, nil)
	rs.Refuse("api_trades:eurusd", 103, "permission denied")
	rs.Refuse("api_quotes:", 1429, "too many market subscriptions")
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()

	_, err := rt.Trades(ctx, "eurusd", newCollector[TradesEvent]().handlers())
	var re *RealtimeError
	if !errors.Is(err, ErrPermissionDenied) || !errors.As(err, &re) || re.Code != CodePermissionDenied {
		t.Errorf("trades: %T %v", err, err)
	}
	_, err = rt.Quotes(ctx, "btcusdt", newCollector[Quote]().handlers())
	if !errors.Is(err, ErrSubscriptionLimit) || errors.Is(err, ErrPermissionDenied) {
		t.Errorf("quotes: %T %v", err, err)
	}
}

func TestRealtimeTokenRefresh(t *testing.T) {
	srv := mockapi.New(t)
	rs := mockapi.NewRealtime(t)
	rs.TokenTTL = 2 * time.Second
	srv.AttachRealtime(rs)
	c := newTestClient(t, srv)
	rt, err := c.Realtime.Connect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	quotes := newCollector[Quote]()
	if _, err := rt.Quotes(context.Background(), "btcusdt", quotes.handlers()); err != nil {
		t.Fatal(err)
	}

	time.Sleep(3500 * time.Millisecond) // past the first token's expiry
	if n := rs.TokensIssued(); n < 2 {
		t.Fatalf("%d tokens issued, want a refresh", n)
	}
	rs.Publish("api_quotes:btcusdt", fixture(t, "QuoteEnvelope"))
	quotes.wait(t, "quote after refresh", func(c *collector[Quote]) bool { return len(c.events) == 1 })
	if rs.Subscribes("api_quotes:btcusdt") != 1 {
		t.Errorf("the connection was re-established instead of refreshed")
	}
}

func TestRealtimeRefusedRefreshEndsConnection(t *testing.T) {
	srv := mockapi.New(t)
	rs := mockapi.NewRealtime(t)
	rs.TokenTTL = time.Second
	srv.AttachRealtime(rs)
	c := newTestClient(t, srv)
	var disconnected = make(chan error, 1)
	rt, err := c.Realtime.Connect(context.Background(), &RealtimeOptions{
		OnDisconnected: func(err error) { disconnected <- err },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	srv.Handle("createRealtimeToken", func(*mockapi.Request) mockapi.Response {
		return mockapi.Problem(401, "invalid-api-key")
	})
	select {
	case err := <-disconnected:
		var ae *AuthenticationError
		if !errors.As(err, &ae) || ae.Code != CodeInvalidAPIKey {
			t.Fatalf("disconnect cause %T %v", err, err)
		}
	case <-time.After(waitFor):
		t.Fatal("connection survived a revoked key")
	}
	<-rt.Done()
	if !errors.As(rt.Err(), new(*AuthenticationError)) {
		t.Errorf("Err() = %v", rt.Err())
	}
}

func TestRealtimeRevocationEndsConnection(t *testing.T) {
	_, rs, rt := realtimeSetup(t, nil)
	rs.Revoke()
	select {
	case <-rt.Done():
	case <-time.After(waitFor):
		t.Fatal("connection survived revocation")
	}
	var re *RealtimeError
	if !errors.As(rt.Err(), &re) || re.Code != 3503 {
		t.Errorf("Err() = %v", rt.Err())
	}
}

func TestRealtimeRecovery(t *testing.T) {
	_, rs, rt := realtimeSetup(t, nil)
	rs.HistorySize = 2
	drawings := newCollector[DrawingEvent]()
	sub, err := rt.Drawings(context.Background(), drawings.handlers())
	if err != nil {
		t.Fatal(err)
	}
	ch := sub.Channel()
	rs.Publish(ch, fixture(t, "DrawingEnvelope"))
	drawings.wait(t, "first event", func(c *collector[DrawingEvent]) bool { return len(c.events) == 1 })

	// Missed one publication, within history: recovered, no resync.
	rs.Pause()
	rs.DropConnections()
	rs.Publish(ch, fixture(t, "DrawingDeletedEnvelope"))
	rs.Resume()
	drawings.wait(t, "recovered event", func(c *collector[DrawingEvent]) bool { return len(c.events) == 2 })
	if _, ok := drawings.events[1].(*DrawingDeleted); !ok {
		t.Fatalf("recovered %T", drawings.events[1])
	}
	if drawings.resyncs != 0 {
		t.Fatalf("resync after a recovered reconnect")
	}

	// Missed more than the history keeps: not recovered, resync.
	rs.Pause()
	rs.DropConnections()
	for range 3 {
		rs.Publish(ch, fixture(t, "DrawingEnvelope"))
	}
	rs.Resume()
	drawings.wait(t, "resync", func(c *collector[DrawingEvent]) bool { return c.resyncs == 1 })
}

func TestRealtimeMarketChannelResyncsAfterReconnect(t *testing.T) {
	_, rs, rt := realtimeSetup(t, nil)
	quotes := newCollector[Quote]()
	if _, err := rt.Quotes(context.Background(), "btcusdt", quotes.handlers()); err != nil {
		t.Fatal(err)
	}
	rs.DropConnections()
	quotes.wait(t, "resync", func(c *collector[Quote]) bool { return c.resyncs == 1 })
	if !rs.WaitSubscribes("api_quotes:btcusdt", 2, waitFor) {
		t.Fatal("not resubscribed")
	}
}

func TestRealtimeUnsubscribe(t *testing.T) {
	_, rs, rt := realtimeSetup(t, nil)
	quotes := newCollector[Quote]()
	sub, err := rt.Quotes(context.Background(), "btcusdt", quotes.handlers())
	if err != nil {
		t.Fatal(err)
	}
	if err := sub.Unsubscribe(); err != nil {
		t.Fatal(err)
	}
	rs.Publish("api_quotes:btcusdt", fixture(t, "QuoteEnvelope"))
	// Subscribe again to the same channel: allowed after Unsubscribe.
	again := newCollector[Quote]()
	if _, err := rt.Quotes(context.Background(), "btcusdt", again.handlers()); err != nil {
		t.Fatal(err)
	}
	rs.Publish("api_quotes:btcusdt", fixture(t, "QuoteEnvelope"))
	again.wait(t, "quote", func(c *collector[Quote]) bool { return len(c.events) == 1 })
	quotes.mu.Lock()
	defer quotes.mu.Unlock()
	if len(quotes.events) != 0 {
		t.Errorf("unsubscribed handler got %d events", len(quotes.events))
	}
}

func TestRealtimeTradingChannels(t *testing.T) {
	srv, rs, rt := realtimeSetup(t, nil)
	ctx := context.Background()

	orders := newCollector[OrderEvent]()
	ordersSub, err := rt.Orders(ctx, orders.handlers())
	if err != nil {
		t.Fatal(err)
	}
	fills := newCollector[FillEvent]()
	fillsSub, err := rt.Fills(ctx, fills.handlers())
	if err != nil {
		t.Fatal(err)
	}
	positions := newCollector[PositionEvent]()
	positionsSub, err := rt.Positions(ctx, positions.handlers())
	if err != nil {
		t.Fatal(err)
	}
	accounts := newCollector[TradingAccountEvent]()
	accountsSub, err := rt.TradingAccounts(ctx, accounts.handlers())
	if err != nil {
		t.Fatal(err)
	}
	for sub, want := range map[*Subscription]string{
		ordersSub: "api_orders:", fillsSub: "api_fills:", positionsSub: "api_positions:", accountsSub: "api_trading_accounts:",
	} {
		if sub.Channel() != want+testUserID {
			t.Errorf("channel %s, want %s%s", sub.Channel(), want, testUserID)
		}
	}
	if n := len(srv.Requests("getMe")); n != 1 {
		t.Errorf("GET /me called %d times, want once", n)
	}

	rs.Publish(ordersSub.Channel(), fixture(t, "OrderEnvelope"))
	rs.Publish(fillsSub.Channel(), fixture(t, "FillEnvelope"))
	for _, name := range []string{"PositionsEnvelope", "PositionClosedEnvelope", "MarginWarningEnvelope"} {
		rs.Publish(positionsSub.Channel(), fixture(t, name))
	}
	for _, name := range []string{"BalanceEnvelope", "TradingAccountEnvelope.created", "TradingAccountEnvelope", "TradingAccountDeletedEnvelope"} {
		rs.Publish(accountsSub.Channel(), fixture(t, name))
	}

	orders.wait(t, "order event", func(c *collector[OrderEvent]) bool { return len(c.events) == 1 })
	if o := orders.events[0].Order; o.ID != testOrderID || o.Status != OrderOpen || orders.events[0].OccurredAt.IsZero() {
		t.Errorf("order event %+v", orders.events[0])
	}
	fills.wait(t, "fill", func(c *collector[FillEvent]) bool { return len(c.events) == 1 })
	if f := fills.events[0].Fill; f.Side != Sell || f.RealizedPnL != 86.85 {
		t.Errorf("fill %+v", f)
	}
	positions.wait(t, "3 position events", func(c *collector[PositionEvent]) bool { return len(c.events) == 3 })
	pu, ok1 := positions.events[0].(*PositionsUpdated)
	pc, ok2 := positions.events[1].(*PositionClosed)
	mw, ok3 := positions.events[2].(*MarginWarning)
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("events %T %T %T", positions.events[0], positions.events[1], positions.events[2])
	}
	if len(pu.Positions) != 1 || pu.Positions[0].TakeProfit != nil || pc.Reason != CloseTakeProfit || mw.MarginRatio != 0.61 {
		t.Errorf("positions %+v closed %+v warning %+v", pu, pc, mw)
	}
	accounts.wait(t, "4 account events", func(c *collector[TradingAccountEvent]) bool { return len(c.events) == 4 })
	bal, ok1 := accounts.events[0].(*BalanceUpdated)
	created, ok2 := accounts.events[1].(*TradingAccountCreated)
	updated, ok3 := accounts.events[2].(*TradingAccountUpdated)
	deleted, ok4 := accounts.events[3].(*TradingAccountDeleted)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("events %T %T %T %T", accounts.events[0], accounts.events[1], accounts.events[2], accounts.events[3])
	}
	if bal.Balance.Available != 98478.55 || created.Origin.Source != OriginAPI || updated.Account.Status != TradingAccountActive || deleted.AccountID == "" {
		t.Errorf("balance %+v created %+v updated %+v deleted %+v", bal, created, updated, deleted)
	}
	if len(orders.errs)+len(fills.errs)+len(positions.errs)+len(accounts.errs) != 0 {
		t.Errorf("errors: %v %v %v %v", orders.errs, fills.errs, positions.errs, accounts.errs)
	}
}

func TestRealtimeTradingChannelsResyncOnSubscribeAndReconnect(t *testing.T) {
	_, rs, rt := realtimeSetup(t, nil)
	fills := newCollector[FillEvent]()
	sub, err := rt.Fills(context.Background(), fills.handlers())
	if err != nil {
		t.Fatal(err)
	}
	fills.wait(t, "resync once subscribed", func(c *collector[FillEvent]) bool { return c.resyncs == 1 })
	rs.DropConnections()
	fills.wait(t, "resync after the reconnect", func(c *collector[FillEvent]) bool { return c.resyncs == 2 })
	if !rs.WaitSubscribes(sub.Channel(), 2, waitFor) {
		t.Fatal("not resubscribed")
	}
	rs.Publish(sub.Channel(), fixture(t, "FillEnvelope"))
	fills.wait(t, "fill after resubscribe", func(c *collector[FillEvent]) bool { return len(c.events) == 1 })
}

func TestRealtimeTradingChannelRefused(t *testing.T) {
	_, rs, rt := realtimeSetup(t, nil)
	rs.Refuse("api_orders:", CodePermissionDenied, "permission denied")
	_, err := rt.Orders(context.Background(), newCollector[OrderEvent]().handlers())
	if !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("%T %v", err, err)
	}
}
