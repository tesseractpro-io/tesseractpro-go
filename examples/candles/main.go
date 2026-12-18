// Command candles prints the last 100 one-hour candles of a market.
//
//	TESSERACTPRO_API_KEY=tpro_… go run ./examples/candles btcusdt
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	tesseractpro "github.com/tesseractpro-io/tesseractpro-go"
)

func main() {
	market := "btcusdt"
	if len(os.Args) > 1 {
		market = os.Args[1]
	}
	client, err := tesseractpro.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	if err := run(context.Background(), client, market, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, client *tesseractpro.Client, market string, out io.Writer) error {
	page, err := client.Markets.Candles(ctx, market, &tesseractpro.ListCandlesParams{
		Timeframe: "1h",
		Limit:     100,
	})
	if err != nil {
		return err
	}
	for _, c := range page.Data {
		state := ""
		if !c.Closed {
			state = " (forming)"
		}
		fmt.Fprintf(out, "%s  O %.2f  H %.2f  L %.2f  C %.2f  V %.2f%s\n",
			c.OpenTime().UTC().Format(time.DateTime), c.Open, c.High, c.Low, c.Close, c.Volume, state)
	}
	return nil
}
