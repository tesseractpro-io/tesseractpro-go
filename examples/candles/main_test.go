package main

import (
	"bytes"
	"context"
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
	if err := run(context.Background(), client, "btcusdt", &out); err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(out.String()), "\n"); len(lines) != 2 || !strings.HasSuffix(lines[1], "(forming)") {
		t.Fatalf("output:\n%s", out.String())
	}
	if q := srv.Requests("listCandles")[0].HTTP.URL.Query(); q.Get("timeframe") != "1h" || q.Get("limit") != "100" {
		t.Fatalf("query %v", q)
	}
}
