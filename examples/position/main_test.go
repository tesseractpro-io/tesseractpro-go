package main

import (
	"bytes"
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tesseractpro "github.com/tesseractpro-io/tesseractpro-go"
	"github.com/tesseractpro-io/tesseractpro-go/internal/mockapi"
)

func TestRun(t *testing.T) {
	srv := mockapi.New(t)
	client, err := tesseractpro.NewClient(tesseractpro.WithAPIKey(mockapi.APIKey), tesseractpro.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	// The position shows once the market order filled, and is gone once
	// the close filled.
	var closed atomic.Bool
	var gets atomic.Int32
	srv.Handle("getPosition", func(*mockapi.Request) mockapi.Response {
		if gets.Add(1) == 1 || closed.Load() {
			return mockapi.Problem(404, "not-found")
		}
		return mockapi.JSON(200, mockapi.FixtureBody(t, "Position"))
	})
	srv.Handle("closePosition", func(*mockapi.Request) mockapi.Response {
		closed.Store(true)
		return mockapi.JSON(200, mockapi.FixtureBody(t, "Order"))
	})
	var out bytes.Buffer
	if err := run(context.Background(), client, "", "btcusdt", time.Millisecond, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, want := range []string{"bought 0.009 btcusdt", "position: long 0.1 at 101250", "stop loss 99500, take profit 106000", "closing with order", "realized +86.85 USDT"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}

	if body := string(srv.Requests("placeOrder")[0].Body); body != `{"market":"btcusdt","side":"buy","type":"market","quantity":0.009}` {
		t.Errorf("placed %s", body)
	}
	updates := srv.Requests("updatePosition")
	if len(updates) != 2 {
		t.Fatalf("%d updates", len(updates))
	}
	if got := string(updates[0].Body); got != `{"stop_loss_price":99225,"take_profit_price":104287.5}` {
		t.Errorf("protect %s", got)
	}
	if got := string(updates[1].Body); got != `{"stop_loss_price":100237.5}` {
		t.Errorf("move %s", got)
	}
	if q := srv.Requests("listFills")[0].HTTP.URL.Query(); q.Get("realized") != "true" || q.Get("market") != "btcusdt" {
		t.Errorf("fills query %v", q)
	}
}
