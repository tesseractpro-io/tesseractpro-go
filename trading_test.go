package tesseractpro

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/tesseractpro-io/tesseractpro-go/internal/mockapi"
)

func TestTradingWritesCarryAnIdempotencyKeyReusedOnRetry(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	ctx := context.Background()
	var calls atomic.Int32
	srv.Handle("placeOrder", func(*mockapi.Request) mockapi.Response {
		if calls.Add(1) == 1 {
			return mockapi.Problem(503, "unavailable")
		}
		return mockapi.JSON(201, mockapi.FixtureBody(t, "OrderPlacement"))
	})
	order := OrderCreate{Market: "btcusdt", Side: Buy, Type: OrderTypeLimit, Quantity: 0.05, Price: Ptr(101000.0), Leverage: 10}
	placed, err := c.Trading.Orders.Place(ctx, testAccountID, order)
	if err != nil {
		t.Fatal(err)
	}
	if len(placed) != 1 || placed[0].Status != OrderOpen || *placed[0].Price != 101000 {
		t.Fatalf("placed %+v", placed)
	}
	reqs := srv.Requests("placeOrder")
	if len(reqs) != 2 {
		t.Fatalf("%d attempts, want 2", len(reqs))
	}
	key := reqs[0].HTTP.Header.Get("Idempotency-Key")
	if !uuidV4.MatchString(key) || reqs[1].HTTP.Header.Get("Idempotency-Key") != key {
		t.Fatalf("keys %q, %q", key, reqs[1].HTTP.Header.Get("Idempotency-Key"))
	}
	var body map[string]any
	if err := json.Unmarshal(reqs[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 6 || body["type"] != "limit" || body["leverage"] != 10.0 {
		t.Errorf("body %s", reqs[0].Body)
	}

	// Every trading POST gets a key; a caller's key is used as is.
	if _, err := c.Trading.Accounts.Create(ctx, TradingAccountCreate{Name: "Breakout plan", MarketType: MarketTypeFutures}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Trading.Accounts.Reset(ctx, testAccountID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Trading.Positions.Close(ctx, testAccountID, "btcusdt", WithIdempotencyKey("close-btc-1")); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"createTradingAccount", "resetTradingAccount"} {
		if k := srv.Requests(op)[0].HTTP.Header.Get("Idempotency-Key"); !uuidV4.MatchString(k) {
			t.Errorf("%s key %q", op, k)
		}
	}
	if k := srv.Requests("closePosition")[0].HTTP.Header.Get("Idempotency-Key"); k != "close-btc-1" {
		t.Errorf("caller key %q", k)
	}
}

func TestOrderRejectedError(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	srv.Handle("placeOrder", func(*mockapi.Request) mockapi.Response {
		return mockapi.Problem(422, "order-rejected", "reason", "limit-would-fill", "detail", "A buy limit at or above the market would fill at once.")
	})
	_, err := c.Trading.Orders.Place(context.Background(), testAccountID, OrderCreate{Market: "btcusdt", Side: Buy, Type: OrderTypeLimit, Quantity: 0.05, Price: Ptr(200000.0)})
	var oe *OrderRejectedError
	if !errors.As(err, &oe) || oe.Reason != ReasonLimitWouldFill || oe.Code != CodeOrderRejected || oe.Status != 422 {
		t.Fatalf("%T %v", err, err)
	}
	if !errors.As(err, new(*ValidationError)) {
		t.Error("an order rejection is not a *ValidationError")
	}
	if n := len(srv.Requests("placeOrder")); n != 1 {
		t.Errorf("a rejection was retried: %d attempts", n)
	}
}

func TestTradingProblemCodes(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv, WithMaxRetries(0))
	cases := []struct {
		resp  mockapi.Response
		check func(err error) bool
	}{
		{mockapi.Problem(400, "idempotency-key-required"), func(err error) bool { return errors.As(err, new(*BadRequestError)) }},
		{mockapi.Problem(403, "trading-suspended"), func(err error) bool {
			return errors.As(err, new(*TradingSuspendedError)) && errors.As(err, new(*PermissionError))
		}},
		{mockapi.Problem(403, "trading-account-disabled"), func(err error) bool {
			return errors.As(err, new(*TradingAccountDisabledError)) && errors.As(err, new(*PermissionError)) &&
				!errors.As(err, new(*TradingSuspendedError))
		}},
		{mockapi.Problem(503, "trading-disabled", http.Header{"Retry-After": {"30"}}), func(err error) bool {
			var se *ServerError
			return errors.As(err, new(*TradingDisabledError)) && errors.As(err, &se) && se.RetryAfter.Seconds() == 30
		}},
		{mockapi.Problem(503, "unavailable"), func(err error) bool {
			return errors.As(err, new(*ServerError)) && !errors.As(err, new(*TradingDisabledError))
		}},
	}
	for _, tc := range cases {
		code := tc.resp.Body.(map[string]any)["code"].(string)
		t.Run(code, func(t *testing.T) {
			srv.Handle("closePosition", func(*mockapi.Request) mockapi.Response { return tc.resp })
			_, err := c.Trading.Positions.Close(context.Background(), testAccountID, "btcusdt")
			var apiErr *APIError
			if !tc.check(err) || !errors.As(err, &apiErr) || string(apiErr.Code) != code {
				t.Fatalf("%T %v", err, err)
			}
		})
	}
}

func TestPositionUpdateEncoding(t *testing.T) {
	cases := []struct {
		update PositionUpdate
		want   string
	}{
		{PositionUpdate{StopLossPrice: Ptr(99500.0), TakeProfitPrice: Ptr(106000.0)}, `{"stop_loss_price":99500,"take_profit_price":106000}`},
		{PositionUpdate{StopLossPrice: Ptr(100200.0)}, `{"stop_loss_price":100200}`},
		{PositionUpdate{RemoveTakeProfit: true}, `{"take_profit_price":null}`},
		{PositionUpdate{RemoveStopLoss: true, RemoveTakeProfit: true}, `{"stop_loss_price":null,"take_profit_price":null}`},
	}
	for _, tc := range cases {
		got, err := json.Marshal(tc.update)
		if err != nil || string(got) != tc.want {
			t.Errorf("%+v: %s %v, want %s", tc.update, got, err, tc.want)
		}
		var back PositionUpdate
		if err := json.Unmarshal(got, &back); err != nil {
			t.Fatal(err)
		}
		again, _ := json.Marshal(back)
		if string(again) != tc.want {
			t.Errorf("round trip %s, want %s", again, tc.want)
		}
	}
	if _, err := json.Marshal(PositionUpdate{StopLossPrice: Ptr(1.0), RemoveStopLoss: true}); err == nil {
		t.Error("setting and removing the stop loss encoded")
	}

	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	if _, err := c.Trading.Positions.Update(context.Background(), testAccountID, "btcusdt", PositionUpdate{RemoveStopLoss: true}); err != nil {
		t.Fatal(err)
	}
	if body := string(srv.Requests("updatePosition")[0].Body); body != `{"stop_loss_price":null}` {
		t.Errorf("sent %s", body)
	}
}

func TestTradingListParamsAndPaging(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	ctx := context.Background()
	order := mockapi.FixtureBody(t, "Order")
	srv.Handle("listOrders", func(r *mockapi.Request) mockapi.Response {
		if r.HTTP.URL.Query().Get("cursor") == "" {
			return mockapi.JSON(200, map[string]any{"data": []any{order, order}, "next_cursor": "c2"})
		}
		return mockapi.JSON(200, map[string]any{"data": []any{order}, "next_cursor": nil})
	})
	n := 0
	for o, err := range c.Trading.Orders.ListAll(ctx, testAccountID, &ListOrdersParams{State: OrdersClosed, Market: "btcusdt", Limit: 2}) {
		if err != nil {
			t.Fatal(err)
		}
		if o.ID != testOrderID {
			t.Fatalf("order %+v", o)
		}
		n++
	}
	reqs := srv.Requests("listOrders")
	if n != 3 || len(reqs) != 2 {
		t.Fatalf("%d orders in %d requests", n, len(reqs))
	}
	q := reqs[1].HTTP.URL.Query()
	if q.Get("state") != "closed" || q.Get("market") != "btcusdt" || q.Get("limit") != "2" || q.Get("cursor") != "c2" {
		t.Errorf("query %v", q)
	}

	if _, err := c.Trading.Orders.List(ctx, testAccountID, nil); err != nil {
		t.Fatal(err)
	}
	if q := srv.Requests("listOrders")[2].HTTP.URL.RawQuery; q != "" {
		t.Errorf("default query %q", q)
	}

	fills := 0
	for f, err := range c.Trading.Fills.ListAll(ctx, testAccountID, &ListFillsParams{Realized: true}) {
		if err != nil {
			t.Fatal(err)
		}
		if f.RealizedPnL != 86.85 {
			t.Errorf("fill %+v", f)
		}
		fills++
	}
	if q := srv.Requests("listFills")[0].HTTP.URL.Query(); fills != 1 || q.Get("realized") != "true" || q.Has("market") {
		t.Errorf("%d fills, query %v", fills, q)
	}
}

func TestDecodedTradingResponses(t *testing.T) {
	srv := mockapi.New(t)
	c := newTestClient(t, srv)
	ctx := context.Background()

	srv.Handle("placeOrder", func(*mockapi.Request) mockapi.Response {
		return mockapi.JSON(201, mockapi.FixtureBody(t, "OrderPlacement.oco"))
	})
	oco, err := c.Trading.Orders.Place(ctx, testAccountID, OrderCreate{
		Market: "btcusdt", Side: Sell, Type: OrderTypeOCO, Quantity: 0.1, Price: Ptr(106000.0), StopPrice: Ptr(99500.0), ReduceOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(oco) != 2 || oco[0].Type != OrderTypeLimit || oco[1].Type != OrderTypeStop ||
		*oco[0].GroupID != *oco[1].GroupID || oco[1].Price != nil {
		t.Fatalf("oco %+v", oco)
	}

	p, err := c.Trading.Positions.Get(ctx, testAccountID, "btcusdt")
	if err != nil {
		t.Fatal(err)
	}
	if p.Side != Long || p.StopLoss.Price != 99500 || p.TakeProfit.OrderID == "" {
		t.Errorf("position %+v", p)
	}
	srv.Handle("getPosition", func(*mockapi.Request) mockapi.Response {
		return mockapi.JSON(200, mockapi.FixtureBody(t, "Position.unprotected"))
	})
	p, err = c.Trading.Positions.Get(ctx, testAccountID, "btcusdt")
	if err != nil || p.StopLoss != nil || p.TakeProfit != nil || p.Side != Short {
		t.Errorf("unprotected position %+v %v", p, err)
	}

	cancelled, err := c.Trading.Orders.Cancel(ctx, testAccountID, testOrderID)
	if err != nil || cancelled[0].Status != OrderCancelled || !cancelled[0].Status.Final() {
		t.Errorf("cancelled %+v %v", cancelled, err)
	}
	b, err := c.Trading.Accounts.Balance(ctx, testAccountID)
	if err != nil || b.Total != 100097.3 {
		t.Errorf("balance %+v %v", b, err)
	}
}

func TestSizing(t *testing.T) {
	quantities := []struct {
		amount, price, lot, want float64
	}{
		{1000, 101873.5, 0.00001, 0.00981}, // the example of the documentation
		{10000, 101873.5, 0.001, 0.098},    // 0.09816… rounded down onto the lot
		{30000, 100000, 0.1, 0.3},          // no float residue such as 0.30000000000000004
		{0.3, 1, 0.1, 0.3},                 // 0.3 / 0.1 = 2.9999… still counts as 3 lots
		{50, 100000, 0.001, 0},             // less than one lot
		{5000.123456, 1, 0.001, 5000.123},  // rounded down, not to the nearest lot
		{23, 1, 5, 20},                     // whole lots
		{0.123456789, 1, 1e-8, 0.12345678}, // a lot written with an exponent
	}
	for _, tc := range quantities {
		if got, err := QuantityFromAmount(tc.amount, tc.price, tc.lot); err != nil || got != tc.want {
			t.Errorf("QuantityFromAmount(%v, %v, %v) = %v, %v; want %v", tc.amount, tc.price, tc.lot, got, err, tc.want)
		}
	}
	for _, bad := range [][3]float64{{0, 1, 1}, {1, -1, 1}, {1, 1, 0}, {math.NaN(), 1, 1}, {1, math.Inf(1), 1}} {
		if _, err := QuantityFromAmount(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("QuantityFromAmount%v accepted", bad)
		}
	}

	ticks := []struct {
		price     float64
		precision int
		want      float64
	}{
		{98817.295, 2, 98817.3}, // halfway as written rounds up, despite its binary value
		{96779.825, 2, 96779.83},
		{101873.46, 1, 101873.5},
		{101873.44, 1, 101873.4},
		{1.23456, 0, 1},
		{1.5, 0, 2},
		{0.000123456, 5, 0.00012},
		{1e-7, 8, 1e-7},
	}
	for _, tc := range ticks {
		if got, err := RoundToTick(tc.price, &Market{Precision: tc.precision}); err != nil || got != tc.want {
			t.Errorf("RoundToTick(%v, %d) = %v, %v; want %v", tc.price, tc.precision, got, err, tc.want)
		}
	}
	steps := []struct {
		price     float64
		precision int
		step      float64
		want      float64
	}{
		{6843.37, 2, 0.25, 6843.25},
		{6843.38, 2, 0.25, 6843.5},
		{6843.375, 2, 0.25, 6843.5}, // halfway rounds up
		{6843.5, 2, 0.25, 6843.5},
		{4512.34, 2, 0.1, 4512.3},
		{4512.35, 2, 0.1, 4512.4}, // no float residue: 45124 * 0.1 = 4512.400000000001
		{0.30000004, 8, 1e-7, 0.3},
		{1234, 0, 5, 1235},
	}
	for _, tc := range steps {
		if got, err := RoundToTick(tc.price, &Market{Precision: tc.precision, TickSize: &tc.step}); err != nil || got != tc.want {
			t.Errorf("RoundToTick(%v, step %v) = %v, %v; want %v", tc.price, tc.step, got, err, tc.want)
		}
	}
	if _, err := RoundToTick(1, &Market{Precision: 2, TickSize: Ptr(0.0)}); err == nil {
		t.Error("price step 0 accepted")
	}
	if _, err := RoundToTick(1, &Market{Precision: -1}); err == nil {
		t.Error("negative precision accepted")
	}
	if _, err := RoundToTick(0, &Market{Precision: 2}); err == nil {
		t.Error("price 0 accepted")
	}

	if got, err := RequiredMargin(0.1, 101250, 10); err != nil || got != 1012.5 {
		t.Errorf("RequiredMargin = %v, %v", got, err)
	}
	if _, err := RequiredMargin(0.1, 101250, 0); err == nil {
		t.Error("leverage 0 accepted")
	}
	if got, err := EstimatedLiquidationPrice(Long, 101250, 10); err != nil || got != 96187.5 {
		t.Errorf("long liquidation = %v, %v", got, err)
	}
	if got, err := EstimatedLiquidationPrice(Short, 100000, 20); err != nil || math.Abs(got-102500) > 1e-6 {
		t.Errorf("short liquidation = %v, %v", got, err)
	}
	if _, err := EstimatedLiquidationPrice(Long, 0, 10); err == nil {
		t.Error("entry 0 accepted")
	}
}
