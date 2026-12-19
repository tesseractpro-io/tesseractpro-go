// Command position opens a paper position with a market buy sized at 1,000
// in the quote currency, protects it with a stop loss 2% below the entry
// and a take profit 3% above it, moves the stop loss up to 1% below the
// entry, and closes the position at the market. Paper trading uses play
// money; nothing reaches a real broker.
//
// The key needs the trading:write scope, and the market must be open. Use
// an account without a position in the market: the buy adds to an open
// one, and the close closes all of it. Without an account id the first
// active paper trading account is used.
//
//	TESSERACTPRO_API_KEY=tpro_… go run ./examples/position [account id] [market]
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	tesseractpro "github.com/tesseractpro-io/tesseractpro-go"
)

func main() {
	accountID, market := "", "btcusdt"
	if len(os.Args) > 1 {
		accountID = os.Args[1]
	}
	if len(os.Args) > 2 {
		market = os.Args[2]
	}
	client, err := tesseractpro.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	if err := run(context.Background(), client, accountID, market, time.Second, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, client *tesseractpro.Client, accountID, marketID string, poll time.Duration, out io.Writer) error {
	account, err := tradingAccount(ctx, client, accountID)
	if err != nil {
		return err
	}
	market, err := client.Markets.Get(ctx, marketID)
	if err != nil {
		return err
	}
	quotes, err := client.Markets.Quotes(ctx, []string{market.ID})
	if err != nil {
		return err
	}
	if quotes.Data[0].Price == nil {
		return fmt.Errorf("%s has no price yet", market.ID)
	}
	if market.LotSize == nil || market.MinQuantity == nil {
		return fmt.Errorf("%s cannot be traded", market.ID)
	}
	quantity, err := tesseractpro.QuantityFromAmount(1000, *quotes.Data[0].Price, *market.LotSize)
	if err != nil {
		return err
	}
	if quantity < *market.MinQuantity {
		return fmt.Errorf("1000 buys %g, less than the minimum of %g", quantity, *market.MinQuantity)
	}

	placed, err := client.Trading.Orders.Place(ctx, account.ID, tesseractpro.OrderCreate{
		Market:   market.ID,
		Side:     tesseractpro.Buy,
		Type:     tesseractpro.OrderTypeMarket,
		Quantity: quantity,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "bought %g %s at the market in %q (order %s)\n", quantity, market.ID, account.Name, placed[0].ID)

	// A market order fills at the next live price, usually within a second.
	position, err := waitForPosition(ctx, client, account.ID, market.ID, poll, true)
	if err != nil {
		return err
	}
	entry := position.EntryPrice
	fmt.Fprintf(out, "position: %s %g at %g, liquidation at %g\n", position.Side, position.Quantity, entry, position.LiquidationPrice)

	stopLoss, err := tesseractpro.RoundToTick(entry*0.98, market.Precision)
	if err != nil {
		return err
	}
	takeProfit, err := tesseractpro.RoundToTick(entry*1.03, market.Precision)
	if err != nil {
		return err
	}
	position, err = client.Trading.Positions.Update(ctx, account.ID, market.ID, tesseractpro.PositionUpdate{
		StopLossPrice:   &stopLoss,
		TakeProfitPrice: &takeProfit,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "stop loss %g, take profit %g\n", position.StopLoss.Price, position.TakeProfit.Price)

	// Move the stop loss only; the take profit stays.
	if stopLoss, err = tesseractpro.RoundToTick(entry*0.99, market.Precision); err != nil {
		return err
	}
	position, err = client.Trading.Positions.Update(ctx, account.ID, market.ID, tesseractpro.PositionUpdate{
		StopLossPrice: &stopLoss,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "moved the stop loss to %g\n", position.StopLoss.Price)

	closing, err := client.Trading.Positions.Close(ctx, account.ID, market.ID)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "closing with order %s\n", closing.ID)
	if _, err := waitForPosition(ctx, client, account.ID, market.ID, poll, false); err != nil {
		return err
	}

	fills, err := client.Trading.Fills.List(ctx, account.ID, &tesseractpro.ListFillsParams{Market: market.ID, Realized: true, Limit: 1})
	if err != nil {
		return err
	}
	if len(fills.Data) == 0 {
		return errors.New("the closing fill is missing")
	}
	f := fills.Data[0]
	fmt.Fprintf(out, "closed: sold %g at %g, realized %+.2f %s\n", f.Quantity, f.Price, f.RealizedPnL, account.Currency)
	return nil
}

// waitForPosition polls until the position in market is open (open true)
// or gone (open false), for up to 30 seconds.
func waitForPosition(ctx context.Context, client *tesseractpro.Client, accountID, market string, poll time.Duration, open bool) (*tesseractpro.Position, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		p, err := client.Trading.Positions.Get(ctx, accountID, market)
		var notFound *tesseractpro.NotFoundError
		switch {
		case err == nil && open:
			return p, nil
		case errors.As(err, &notFound) && !open:
			return nil, nil
		case err != nil && !errors.As(err, &notFound):
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("waiting for the position in %s: %w", market, ctx.Err())
		case <-time.After(poll):
		}
	}
}

// tradingAccount returns the account with this id, or the first active one.
func tradingAccount(ctx context.Context, client *tesseractpro.Client, accountID string) (*tesseractpro.TradingAccount, error) {
	if accountID != "" {
		return client.Trading.Accounts.Get(ctx, accountID)
	}
	accounts, err := client.Trading.Accounts.List(ctx)
	if err != nil {
		return nil, err
	}
	for i, a := range accounts {
		if a.Status == tesseractpro.TradingAccountActive && !a.Disabled {
			return &accounts[i], nil
		}
	}
	return nil, errors.New("no active paper trading account: create one in Tesseract Pro or with client.Trading.Accounts.Create")
}
