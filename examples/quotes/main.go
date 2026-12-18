// Command quotes streams the quotes of three markets until interrupted.
//
//	TESSERACTPRO_API_KEY=tpro_… go run ./examples/quotes btcusdt ethusdt eurusd
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strconv"
	"time"

	tesseractpro "github.com/tesseractpro-io/tesseractpro-go"
)

func main() {
	markets := []string{"btcusdt", "ethusdt", "eurusd"}
	if len(os.Args) > 1 {
		markets = os.Args[1:]
	}
	client, err := tesseractpro.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err = run(ctx, client, markets, os.Stdout)
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, client *tesseractpro.Client, markets []string, out io.Writer) error {
	rt, err := client.Realtime.Connect(ctx, nil)
	if err != nil {
		return err
	}
	defer rt.Close()

	for _, m := range markets {
		_, err := rt.Quotes(ctx, m, tesseractpro.Handlers[tesseractpro.Quote]{
			OnEvent: func(q tesseractpro.Quote) {
				if q.Price == nil {
					fmt.Fprintf(out, "%-10s no price yet\n", q.Market)
					return
				}
				change := ""
				if q.Change24hPercent != nil {
					change = fmt.Sprintf("  %+.2f%%", *q.Change24hPercent)
				}
				at := ""
				if q.Time != nil {
					at = time.UnixMilli(*q.Time).UTC().Format(time.TimeOnly)
				}
				fmt.Fprintf(out, "%-10s %s  %s%s\n", q.Market, at, strconv.FormatFloat(*q.Price, 'f', -1, 64), change)
			},
		})
		if err != nil {
			return fmt.Errorf("subscribing to %s: %w", m, err)
		}
	}

	select {
	case <-ctx.Done():
		return nil
	case <-rt.Done():
		return rt.Err()
	}
}
