// Command watch-fills follows the fills on every paper trading account of
// the key owner, made in the Tesseract Pro app or through the API, and the
// positions they close, until interrupted.
//
// The trading channels keep no history: on OnResync (once subscribed, and
// after every reconnect) the program reads the latest fills of each account
// over REST instead. The key needs trading:read.
//
//	TESSERACTPRO_API_KEY=tpro_… go run ./examples/watch-fills
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"time"

	tesseractpro "github.com/tesseractpro-io/tesseractpro-go"
)

func main() {
	client, err := tesseractpro.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err = run(ctx, client, os.Stdout)
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, client *tesseractpro.Client, out io.Writer) error {
	rt, err := client.Realtime.Connect(ctx, &tesseractpro.RealtimeOptions{
		OnError: func(err error) { fmt.Fprintln(out, "realtime:", err) },
	})
	if err != nil {
		return err
	}
	defer rt.Close()

	// Handlers run on the connection's goroutine; the REST read runs on its
	// own so that it does not hold up events.
	resync := func() {
		go func() {
			if err := latestFills(ctx, client, out); err != nil {
				fmt.Fprintln(out, "reading the fills over REST:", err)
			}
		}()
	}
	onError := func(err error) { fmt.Fprintln(out, "subscription:", err) }

	if _, err := rt.Fills(ctx, tesseractpro.Handlers[tesseractpro.FillEvent]{
		OnEvent:  func(e tesseractpro.FillEvent) { printFill(out, e.Fill) },
		OnResync: resync,
		OnError:  onError,
	}); err != nil {
		return err
	}
	if _, err := rt.Positions(ctx, tesseractpro.Handlers[tesseractpro.PositionEvent]{
		OnEvent: func(ev tesseractpro.PositionEvent) {
			if e, ok := ev.(*tesseractpro.PositionClosed); ok {
				fmt.Fprintf(out, "position %s %s closed (%s) at %g, realized %+.2f\n", e.Side, e.Market, e.Reason, e.ExitPrice, e.RealizedPnL)
			}
		},
		OnError: onError,
	}); err != nil {
		return err
	}
	fmt.Fprintln(out, "watching fills")

	select {
	case <-ctx.Done():
		return nil
	case <-rt.Done():
		return rt.Err()
	}
}

func printFill(out io.Writer, f tesseractpro.Fill) {
	fmt.Fprintf(out, "%s %s %s %g at %g, realized %+.2f\n", f.CreatedAt.Format(time.RFC3339), f.Market, f.Side, f.Quantity, f.Price, f.RealizedPnL)
}

// latestFills prints the latest fills of each account, read over REST.
func latestFills(ctx context.Context, client *tesseractpro.Client, out io.Writer) error {
	accounts, err := client.Trading.Accounts.List(ctx)
	if err != nil {
		return err
	}
	for _, a := range accounts {
		page, err := client.Trading.Fills.List(ctx, a.ID, &tesseractpro.ListFillsParams{Limit: 5})
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "latest fills of %q:\n", a.Name)
		for i := len(page.Data) - 1; i >= 0; i-- {
			printFill(out, page.Data[i])
		}
	}
	return nil
}
