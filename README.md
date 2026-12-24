# Tesseract Pro Go client

The official Go client for the [Tesseract Pro](https://tesseractpro.io) public API: market data,
layouts, charts, drawings and paper trading over REST, and realtime quotes, candles, trades,
account and trading events over WebSocket.

- Every call takes a `context.Context`.
- Lists come as pages and as `iter.Seq2` iterators that follow the cursors for you.
- Typed errors for every problem code, retries with backoff for `429` and `503` that honour
  `Retry-After`, and an automatic `Idempotency-Key` on every `POST`.
- A typed realtime client that refreshes its token, reconnects, and recovers missed account
  events.

> [!IMPORTANT]
> API keys are secrets. This library is for servers: never put a key in a web page, a mobile
> app or a repository. Keys are created in Tesseract Pro under **Settings → API keys** and work
> while the account is on the Pro plan.

**Status**: 0.x, built against version `1.0.0-draft.18` of the API contract (`spec/VERSION`).
Requires Go 1.23 or later.

## Install

```sh
go get github.com/tesseractpro-io/tesseractpro-go@latest
```

```go
import tesseractpro "github.com/tesseractpro-io/tesseractpro-go"
```

## Quick start

### First request

```go
package main

import (
	"context"
	"fmt"
	"log"

	tesseractpro "github.com/tesseractpro-io/tesseractpro-go"
)

func main() {
	client, err := tesseractpro.NewClient() // reads TESSERACTPRO_API_KEY
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	page, err := client.Markets.Candles(ctx, "btcusdt", &tesseractpro.ListCandlesParams{
		Timeframe: "1h",
		Limit:     100,
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, c := range page.Data {
		fmt.Println(c.OpenTime(), c.Open, c.High, c.Low, c.Close, c.Closed)
	}
}
```

### First subscription

```go
rt, err := client.Realtime.Connect(ctx, nil)
if err != nil {
	log.Fatal(err)
}
defer rt.Close()

_, err = rt.Quotes(ctx, "btcusdt", tesseractpro.Handlers[tesseractpro.Quote]{
	OnEvent: func(q tesseractpro.Quote) {
		if q.Price != nil {
			fmt.Println(q.Market, *q.Price)
		}
	},
})
if err != nil {
	log.Fatal(err)
}
<-rt.Done()
```

## Configuration

```go
client, err := tesseractpro.NewClient(
	tesseractpro.WithAPIKey(key),                 // default: $TESSERACTPRO_API_KEY
	tesseractpro.WithBaseURL(url),                // default: $TESSERACTPRO_BASE_URL, then https://api.tesseractpro.io/v1
	tesseractpro.WithMaxRetries(2),               // retries after the first attempt; 0 disables
	tesseractpro.WithTimeout(30*time.Second),     // per attempt; default 60s
	tesseractpro.WithHTTPClient(&http.Client{}),  // your own client and transport
	tesseractpro.WithUserAgent("my-app/1.2"),     // prepended to the User-Agent
)
```

`NewClient` fails when no key is configured. A `*Client` is safe for concurrent use.

## Resources

Method names follow the `operationId`s of the API.

| Service | Methods | Scope |
|---|---|---|
| `client.Me` | `Get` | any |
| `client.Markets` | `List`, `ListAll`, `Get`, `Quotes`, `Candles`, `CandlesAll`, `Trades`, `TradesAll` | `market:read` |
| `client.Layouts` | `List`, `ListAll`, `Get` | `layouts:read` |
| `client.Layouts.Charts` | `Get`, `Update` | `layouts:read`, `layouts:write` |
| `client.Views` | `List`, `Get`, `SetRange`, `AddIndicator` | `layouts:read`, `layouts:write` |
| `client.Indicators` | `List`, `ListAll` | `layouts:read` |
| `client.DrawingTools` | `List` | `drawings:read` |
| `client.Drawings` | `List`, `ListAll`, `Create`, `Get`, `Update`, `Delete` | `drawings:read`, `drawings:write` |
| `client.Trading.Accounts` | `List`, `Create`, `Get`, `Delete`, `Reset`, `Balance` | `trading:read`, `trading:write` |
| `client.Trading.Positions` | `List`, `Get`, `Update`, `Close` | `trading:read`, `trading:write` |
| `client.Trading.Orders` | `List`, `ListAll`, `Place`, `Get`, `Modify`, `Cancel` | `trading:read`, `trading:write` |
| `client.Trading.Fills` | `List`, `ListAll` | `trading:read` |
| `client.Realtime` | `CreateToken`, `Connect` | any |
| `client.Docs` | `Search`, `Get` | any |
| `client.Scripts` | `List`, `ListAll`, `Get`, `Create`, `Update`, `Check` | `scripts:read`, `scripts:write` |
| `client.Layouts.Charts.Indicators` | `List`, `Add`, `Remove`, `Output` | `layouts:read`, `layouts:write` |

Market-data times (`Candle.Time`, `Trade.Time`, `Point.Time`) are Unix epoch milliseconds, as in
the API; `Candle.OpenTime`, `Trade.ExecutedAt` and `tesseractpro.PointAt` convert. Optional
fields of update requests are pointers; `tesseractpro.Ptr` makes one:

```go
chart, err := client.Layouts.Charts.Update(ctx, layoutID, chartID, tesseractpro.ChartUpdate{
	Market:    tesseractpro.Ptr("ethusdt"),
	Timeframe: tesseractpro.Ptr(tesseractpro.Timeframe("4h")),
})
```

## Paper trading

Paper trading uses play money at live prices; nothing reaches a real broker. Reading needs the
`trading:read` scope; placing, moving and cancelling orders, setting stop losses and take
profits, closing positions and creating, resetting and deleting accounts need `trading:write`,
which a key only has when its owner chose it explicitly.

```go
market, err := client.Markets.Get(ctx, "btcusdt")
// …
// Quantities must be on the market's lot size and prices on its tick; the API
// refuses anything else and never rounds. Size the order at 1,000 USDT:
price, err := tesseractpro.RoundToTick(95000, market)
quantity, err := tesseractpro.QuantityFromAmount(1000, price, *market.LotSize)
orders, err := client.Trading.Orders.Place(ctx, accountID, tesseractpro.OrderCreate{
	Market:   "btcusdt",
	Side:     tesseractpro.Buy,
	Type:     tesseractpro.OrderTypeLimit,
	Quantity: quantity,
	Price:    &price,
	Leverage: 10,
})
var rejected *tesseractpro.OrderRejectedError
if errors.As(err, &rejected) {
	fmt.Println("refused:", rejected.Reason) // such as tesseractpro.ReasonInsufficientMargin
}
order := orders[0]

// Move it, then cancel it.
_, err = client.Trading.Orders.Modify(ctx, accountID, order.ID, tesseractpro.OrderUpdate{Price: tesseractpro.Ptr(94500.0)})
cancelled, err := client.Trading.Orders.Cancel(ctx, accountID, order.ID)

// Protect a position, move only its stop loss, remove its take profit, close it.
_, err = client.Trading.Positions.Update(ctx, accountID, "btcusdt", tesseractpro.PositionUpdate{
	StopLossPrice:   tesseractpro.Ptr(99500.0),
	TakeProfitPrice: tesseractpro.Ptr(106000.0),
})
_, err = client.Trading.Positions.Update(ctx, accountID, "btcusdt", tesseractpro.PositionUpdate{StopLossPrice: tesseractpro.Ptr(100200.0)})
_, err = client.Trading.Positions.Update(ctx, accountID, "btcusdt", tesseractpro.PositionUpdate{RemoveTakeProfit: true})
closing, err := client.Trading.Positions.Close(ctx, accountID, "btcusdt")
```

- Every trading `POST` (`Orders.Place`, `Positions.Close`, `Accounts.Create`, `Accounts.Reset`)
  carries an `Idempotency-Key`, a random UUIDv4 unless `WithIdempotencyKey` sets one, reused when
  the request is retried, so a retried order is placed once.
- An `oco` order places a limit and a stop order with the same `GroupID`; `Place` returns both,
  the limit order first. Cancelling one order of a group cancels the group, and `Cancel` returns
  every order it cancelled, the requested one first.
- `Positions.Close` answers with the closing market order, which fills at the next live price;
  a position that is already gone is a `*NotFoundError`. To close part of a position, place an
  order on the other side with `ReduceOnly`.
- Sizing as the Trading panel does it, each returning an error for a value that is not
  positive:

  | Helper | Result |
  |---|---|
  | `QuantityFromAmount(amount, price, lotSize)` | `floor(amount / price / lotSize) × lotSize`; 0 below one lot, so compare with `MinQuantity` |
  | `RoundToTick(price, market)` | the nearest tick, halfway rounding up: the market's `TickSize` (0.25 for `es`), or `10^-Precision` when that is nil |
  | `RequiredMargin(quantity, price, leverage)` | `quantity × price / leverage`, the margin an order reserves |
  | `EstimatedLiquidationPrice(side, entry, leverage)` | long `entry × (1 − 0.5 / leverage)`, short `entry × (1 + 0.5 / leverage)` |

- Trading writes spend their own budget, `Me.RateLimits.OrdersPerMinute`, on top of the write
  budget.

## Pagination

Every list call has a page method and an iterator that fetches the next pages as you range:

```go
for m, err := range client.Markets.ListAll(ctx, &tesseractpro.ListMarketsParams{AssetType: "crypto"}) {
	if err != nil {
		return err
	}
	fmt.Println(m.ID)
}
```

Breaking out of the loop stops fetching. Candle pages walk back in time (newest page first) and
are oldest first within a page.

## Errors

Every non-2xx response becomes a typed error that wraps `*tesseractpro.APIError` with `Status`,
`Code`, `RequestID`, the decoded `Problem` and the response headers:

| Error | Codes |
|---|---|
| `*BadRequestError` | `invalid-request`, `idempotency-key-required` |
| `*AuthenticationError` | `unauthenticated`, `invalid-api-key`, `api-key-expired` |
| `*PlanRequiredError` | `plan-required` |
| `*PermissionError` (with `Scope`) | `insufficient-scope`, `api-key-blocked`, `api-access-suspended`, `account-blocked` |
| `*NotFoundError` | `not-found`, `trades-not-recorded` |
| `*ConflictError` | `idempotency-in-progress` |
| `*PreconditionFailedError` (with `CurrentETag`) | `precondition-failed` |
| `*ValidationError` (with `Errors`) | `validation-failed`, `unsupported-timeframe`, `idempotency-key-reused` |
| `*RateLimitError` (with `RetryAfter`) | `rate-limited` |
| `*ServerError` (with `RetryAfter`) | `internal`, `unavailable`, other 5xx |

Paper trading adds errors for its own codes; each also matches the family it belongs to:

| Error | Also | Codes |
|---|---|---|
| `*OrderRejectedError` (with `Reason`) | `*ValidationError` | `order-rejected` |
| `*TradingSuspendedError` | `*PermissionError` | `trading-suspended`: no trading writes with this key; reads keep working |
| `*TradingAccountDisabledError` | `*PermissionError` | `trading-account-disabled`: orders on this account cannot be placed, moved or closed; they can be cancelled |
| `*TradingDisabledError` | `*ServerError` | `trading-disabled`: trading is switched off for maintenance, returned once the retries are used up |

```go
_, err := client.Drawings.Create(ctx, layoutID, drawing)
var ve *tesseractpro.ValidationError
if errors.As(err, &ve) {
	for _, fe := range ve.Errors {
		fmt.Println(fe.Field, fe.Message)
	}
}
```

Quote `RequestID` when you contact support.

## Retries and idempotency

`GET` and `DELETE` requests, and `POST` requests (which always carry an `Idempotency-Key`), are
retried on `429`, `503` and network errors: up to two retries by default, with exponential
backoff and jitter, or after the `Retry-After` the response asks for (up to 60 seconds; a longer
wait is returned as the error). `PATCH` requests are not retried.

Every `POST` gets a random UUIDv4 `Idempotency-Key`, reused on its retries, so a retried
`Drawings.Create` never creates a second drawing. Pass your own with
`tesseractpro.WithIdempotencyKey(key)`.

## Concurrent changes

Layouts, charts and drawings carry the `ETag` they were read with. Make a change conditional with
`WithIfMatch(etag)`, or `WithIfMatchResource(resource)` to use the resource's tag; a stale tag
fails with `*PreconditionFailedError`:

```go
d, err := client.Drawings.Get(ctx, drawingID)
// …
_, err = client.Drawings.Update(ctx, d.ID, tesseractpro.DrawingUpdate{Points: points},
	tesseractpro.WithIfMatchResource(d))
```

## Rate limits

`client.RateLimit()` returns the `RateLimit-Limit`, `RateLimit-Remaining` and `RateLimit-Reset`
of the last response. `client.Me.Get` reports the budgets of the key.

## Realtime

`client.Realtime.Connect` exchanges the key for a connection token, connects, and refreshes the
token before it expires. Subscriptions are typed:

| Method | Channel | Events |
|---|---|---|
| `rt.Quotes(ctx, market, h)` | `api_quotes:<market>` | `Quote` |
| `rt.Candles(ctx, market, timeframe, h)` | `api_candles:<market>:<timeframe>` | `CandleEvent` |
| `rt.Trades(ctx, market, h)` | `api_trades:<market>` | `TradesEvent` |
| `rt.Layouts(ctx, h)` | `api_layouts:<user_id>` | `LayoutEvent`: `*LayoutCreated`, `*LayoutUpdated`, `*LayoutDeleted` |
| `rt.Drawings(ctx, h)` | `api_drawings:<user_id>` | `DrawingEvent`: `*DrawingCreated`, `*DrawingUpdated`, `*DrawingDeleted`, `*DrawingsCleared` |
| `rt.Orders(ctx, h)` | `api_orders:<user_id>` | `OrderEvent` |
| `rt.Fills(ctx, h)` | `api_fills:<user_id>` | `FillEvent` |
| `rt.Positions(ctx, h)` | `api_positions:<user_id>` | `PositionEvent`: `*PositionsUpdated`, `*PositionClosed`, `*MarginWarning` |
| `rt.TradingAccounts(ctx, h)` | `api_trading_accounts:<user_id>` | `TradingAccountEvent`: `*BalanceUpdated`, `*TradingAccountCreated`, `*TradingAccountUpdated`, `*TradingAccountDeleted` |

```go
_, err = rt.Drawings(ctx, tesseractpro.Handlers[tesseractpro.DrawingEvent]{
	OnEvent: func(ev tesseractpro.DrawingEvent) {
		switch e := ev.(type) {
		case *tesseractpro.DrawingUpdated:
			fmt.Println(e.Origin.Source, "moved", e.Drawing.ID)
		case *tesseractpro.DrawingDeleted:
			fmt.Println(e.Origin.Source, "deleted", e.DrawingID)
		}
	},
	OnResync: func() {
		// Events were missed while disconnected: re-read over REST.
	},
	OnError: func(err error) { log.Println(err) },
})
```

- Subscribing returns once the subscription is established, or with the error that refused
  it: `errors.Is(err, tesseractpro.ErrPermissionDenied)` (code 103, the key may not read the
  channel) or `errors.Is(err, tesseractpro.ErrSubscriptionLimit)` (code 1429, too many market
  subscriptions).
- After a reconnect, layout and drawing channels recover the events they missed. When they
  cannot, and after every reconnect of a market or trading channel (they keep no history),
  `OnResync` is called. Trading channels also call `OnResync` once first subscribed: read the
  accounts, balances, positions, open orders or fills you track over REST there, so the events
  from then on apply to them.
- Event types this version does not know are skipped.
- Handlers run one at a time on the connection's goroutine; keep them short.
- `rt.Done()` is closed when the connection ends for good; `rt.Err()` says why, for example an
  `*AuthenticationError` when the key was revoked.

## Timeframes

Timeframes are a count and a case-sensitive unit: `s`, `m`, `h`, `D` (days), `W` (weeks), `M`
(months), up to `60s`, `1440m`, `24h`, `365D`, `52W`, `12M`.

```go
tf, err := tesseractpro.NewTimeframe(4, tesseractpro.Hours) // "4h"
tf, err = tesseractpro.ParseTimeframe("1D")
```

## Examples

| Example | What it does |
|---|---|
| [`examples/candles`](examples/candles) | Print the last 100 one-hour candles of a market. |
| [`examples/draw`](examples/draw) | Draw a trend line on a layout's chart. |
| [`examples/watch-drawings`](examples/watch-drawings) | Print drawing changes made in the app or through the API. |
| [`examples/quotes`](examples/quotes) | Stream the quotes of three markets. |
| [`examples/orders`](examples/orders) | Place a paper limit order, move it, cancel it, and show a refused order with its reason. |
| [`examples/position`](examples/position) | Open a paper position, set its stop loss and take profit, move the stop loss, close it. |
| [`examples/watch-fills`](examples/watch-fills) | Print fills and closed positions live, reading the latest fills over REST once subscribed and after a gap. |

```sh
export TESSERACTPRO_API_KEY=tpro_…
go run ./examples/candles btcusdt
```

## The API contract

`spec/` holds pinned copies of the OpenAPI and AsyncAPI documents this version is built from,
with one or more valid payloads per schema in `spec/fixtures/`. The tests check every Go type
against its schema, check that every operation and every schema has a Go counterpart, and run
the client against a mock server that validates each request and response against the spec.
See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE)
