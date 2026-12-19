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
	// The quote is 101873.5: a buy limit above it is refused, as the API does.
	srv.Handle("placeOrder", func(r *mockapi.Request) mockapi.Response {
		var o tesseractpro.OrderCreate
		if err := json.Unmarshal(r.Body, &o); err != nil {
			t.Fatal(err)
		}
		if *o.Price > 101873.5 {
			return mockapi.Problem(422, "order-rejected", "reason", "limit-would-fill")
		}
		return mockapi.JSON(201, mockapi.FixtureBody(t, "OrderPlacement"))
	})
	var out bytes.Buffer
	if err := run(context.Background(), client, "", "btcusdt", &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, want := range []string{"placed 4f2a9c7e-", "moved 4f2a9c7e-", "cancelled 4f2a9c7e-", "rejected: limit-would-fill"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}

	var first tesseractpro.OrderCreate
	if err := json.Unmarshal(srv.Requests("placeOrder")[0].Body, &first); err != nil {
		t.Fatal(err)
	}
	// 5% below 101873.5 on the 0.01 tick; 1,000 of it on the 0.001 lot.
	if *first.Price != 96779.83 || first.Quantity != 0.01 || first.Side != tesseractpro.Buy || first.Type != tesseractpro.OrderTypeLimit {
		t.Errorf("placed %+v (price %v)", first, *first.Price)
	}
	var moved tesseractpro.OrderUpdate
	if err := json.Unmarshal(srv.Requests("modifyOrder")[0].Body, &moved); err != nil {
		t.Fatal(err)
	}
	if *moved.Price != 95812.03 {
		t.Errorf("moved to %v", *moved.Price)
	}
	if n := len(srv.Requests("cancelOrder")); n != 1 {
		t.Errorf("%d cancels", n)
	}
}
