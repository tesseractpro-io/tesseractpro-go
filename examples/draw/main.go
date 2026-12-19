// Command draw draws a trend line (the built-in Ray tool) on the first chart
// of a layout, from the low of the bar 50 hours ago to the high of the latest
// bar. Open the layout in Tesseract Pro to see it appear.
//
//	TESSERACTPRO_API_KEY=tpro_… go run ./examples/draw [layout id]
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
	layoutID := ""
	if len(os.Args) > 1 {
		layoutID = os.Args[1]
	}
	client, err := tesseractpro.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	if err := run(context.Background(), client, layoutID, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, client *tesseractpro.Client, layoutID string, out io.Writer) error {
	if layoutID == "" {
		page, err := client.Layouts.List(ctx, &tesseractpro.ListParams{Limit: 1})
		if err != nil {
			return err
		}
		if len(page.Data) == 0 {
			return errors.New("no layouts")
		}
		layoutID = page.Data[0].ID
	}
	layout, err := client.Layouts.Get(ctx, layoutID)
	if err != nil {
		return err
	}
	var chart *tesseractpro.Chart
	for i := range layout.Charts {
		if c := &layout.Charts[i]; c.Market != nil && c.Timeframe != nil {
			chart = c
			break
		}
	}
	if chart == nil {
		return errors.New("the layout has no chart with its own market and timeframe")
	}

	tool, err := trendLineTool(ctx, client)
	if err != nil {
		return err
	}
	candles, err := client.Markets.Candles(ctx, *chart.Market, &tesseractpro.ListCandlesParams{Timeframe: "1h", Limit: 50})
	if err != nil {
		return err
	}
	if len(candles.Data) < 2 {
		return errors.New("not enough candles")
	}
	first, last := candles.Data[0], candles.Data[len(candles.Data)-1]

	drawing, err := client.Drawings.Create(ctx, layout.ID, tesseractpro.DrawingCreate{
		Market:    *chart.Market,
		Timeframe: *chart.Timeframe,
		ToolID:    tool.ID,
		Points: []tesseractpro.Point{
			{Time: float64(first.Time), Price: first.Low},
			{Time: float64(last.Time), Price: last.High},
		},
		Constants: map[string]any{"lineColor": "#2962ff"},
	})
	if err != nil {
		var ve *tesseractpro.ValidationError
		if errors.As(err, &ve) {
			for _, fe := range ve.Errors {
				fmt.Fprintf(out, "  %s: %s\n", fe.Field, fe.Message)
			}
		}
		return err
	}
	fmt.Fprintf(out, "drew %s on %s %s in layout %q (%s)\n", drawing.ID, drawing.Market, *chart.Timeframe, layout.Name, tool.Name)
	return nil
}

// trendLineTool finds the built-in two-point line tool, Ray.
func trendLineTool(ctx context.Context, client *tesseractpro.Client) (*tesseractpro.DrawingTool, error) {
	tools, err := client.DrawingTools.List(ctx)
	if err != nil {
		return nil, err
	}
	for i, t := range tools.Data {
		if t.BuiltIn && t.PointCount == 2 && t.Name == "Ray" {
			return &tools.Data[i], nil
		}
	}
	return nil, errors.New("no built-in Ray tool")
}
