// Command orders places a paper buy limit order 5% below the market, sized
// at 1,000 in the quote currency, moves it down another 1%, and cancels it.
// It also shows a refused order: a buy limit above the market would fill at
// once and is rejected with a reason. Paper trading uses play money; nothing
// reaches a real broker.
//
// The key needs the trading:write scope. Without an account id the first
// active paper trading account is used.
//
//	TESSERACTPRO_API_KEY=tpro_… go run ./examples/orders [account id] [market]
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"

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
	if err := run(context.Background(), client, accountID, market, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, client *tesseractpro.Client, accountID, marketID string, out io.Writer) error {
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
	last := quotes.Data[0].Price
	if last == nil {
		return fmt.Errorf("%s has no price yet", market.ID)
	}

	if market.LotSize == nil || market.MinQuantity == nil {
		return fmt.Errorf("%s cannot be traded", market.ID)
	}

	// Size the order at 1,000 in the quote currency, on the market's grid:
	// the API refuses quantities off the lot size and prices off the tick.
	price, err := tesseractpro.RoundToTick(*last*0.95, market.Precision)
	if err != nil {
		return err
	}
	quantity, err := tesseractpro.QuantityFromAmount(1000, price, *market.LotSize)
	if err != nil {
		return err
	}
	if quantity < *market.MinQuantity {
		return fmt.Errorf("1000 buys %g, less than the minimum of %g", quantity, *market.MinQuantity)
	}

	placed, err := client.Trading.Orders.Place(ctx, account.ID, tesseractpro.OrderCreate{
		Market:   market.ID,
		Side:     tesseractpro.Buy,
		Type:     tesseractpro.OrderTypeLimit,
		Quantity: quantity,
		Price:    &price,
	})
	if err != nil {
		return err
	}
	order := placed[0]
	fmt.Fprintf(out, "placed %s: buy %g %s at %g in %q (%s)\n", order.ID, order.Quantity, order.Market, *order.Price, account.Name, order.Status)

	lower, err := tesseractpro.RoundToTick(price*0.99, market.Precision)
	if err != nil {
		return err
	}
	moved, err := client.Trading.Orders.Modify(ctx, account.ID, order.ID, tesseractpro.OrderUpdate{Price: &lower})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "moved %s to %g\n", moved.ID, *moved.Price)

	cancelled, err := client.Trading.Orders.Cancel(ctx, account.ID, order.ID)
	if err != nil {
		return err
	}
	for _, o := range cancelled {
		fmt.Fprintf(out, "cancelled %s (%s)\n", o.ID, o.Status)
	}

	// A buy limit above the market would fill at once: the API refuses it
	// and says why.
	above, err := tesseractpro.RoundToTick(*last*1.05, market.Precision)
	if err != nil {
		return err
	}
	_, err = client.Trading.Orders.Place(ctx, account.ID, tesseractpro.OrderCreate{
		Market:   market.ID,
		Side:     tesseractpro.Buy,
		Type:     tesseractpro.OrderTypeLimit,
		Quantity: quantity,
		Price:    &above,
	})
	var rejected *tesseractpro.OrderRejectedError
	switch {
	case errors.As(err, &rejected):
		fmt.Fprintf(out, "rejected: %s\n", rejected.Reason)
	case err != nil:
		return err
	default:
		return errors.New("a buy limit above the market was accepted")
	}
	return nil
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
