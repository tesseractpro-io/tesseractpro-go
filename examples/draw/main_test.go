package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	tesseractpro "github.com/tesseractpro-io/tesseractpro-go"
	"github.com/tesseractpro-io/tesseractpro-go/internal/mockapi"
)

func TestRun(t *testing.T) {
	srv := mockapi.New(t)
	client, err := tesseractpro.NewClient(tesseractpro.WithAPIKey(mockapi.APIKey), tesseractpro.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(context.Background(), client, "", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "drew ") {
		t.Fatalf("output: %s", out.String())
	}
	var body tesseractpro.DrawingCreate
	if err := json.Unmarshal(srv.Requests("createDrawing")[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Market != "btcusdt" || body.Timeframe != "1h" || len(body.Points) != 2 || body.Points[0].Price != 101100 {
		t.Fatalf("created %+v", body)
	}
}
