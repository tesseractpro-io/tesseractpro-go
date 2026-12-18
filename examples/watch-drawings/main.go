// Command watch-drawings prints drawing changes as they happen, whether
// made in the Tesseract Pro app or through the API, until interrupted.
//
//	TESSERACTPRO_API_KEY=tpro_… go run ./examples/watch-drawings
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"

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

	_, err = rt.Drawings(ctx, tesseractpro.Handlers[tesseractpro.DrawingEvent]{
		OnEvent: func(ev tesseractpro.DrawingEvent) {
			switch e := ev.(type) {
			case *tesseractpro.DrawingCreated:
				fmt.Fprintf(out, "%s created %s on %s (%s)\n", e.Origin.Source, e.Drawing.ID, e.Drawing.Market, e.Drawing.ToolID)
			case *tesseractpro.DrawingUpdated:
				fmt.Fprintf(out, "%s updated %s: %d points\n", e.Origin.Source, e.Drawing.ID, len(e.Drawing.Points))
			case *tesseractpro.DrawingDeleted:
				fmt.Fprintf(out, "%s deleted %s\n", e.Origin.Source, e.DrawingID)
			case *tesseractpro.DrawingsCleared:
				fmt.Fprintf(out, "%s cleared %d drawings on %s\n", e.Origin.Source, e.DeletedCount, e.Market)
			}
		},
		OnResync: func() {
			fmt.Fprintln(out, "missed events while disconnected; re-read drawings over REST")
		},
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "watching drawings")

	select {
	case <-ctx.Done():
		return nil
	case <-rt.Done():
		return rt.Err()
	}
}
