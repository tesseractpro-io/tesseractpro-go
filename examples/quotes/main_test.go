package main

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	tesseractpro "github.com/tesseractpro-io/tesseractpro-go"
	"github.com/tesseractpro-io/tesseractpro-go/internal/mockapi"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRun(t *testing.T) {
	srv := mockapi.New(t)
	rs := mockapi.NewRealtime(t)
	srv.AttachRealtime(rs)
	client, err := tesseractpro.NewClient(tesseractpro.WithAPIKey(mockapi.APIKey), tesseractpro.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var out syncBuffer
	done := make(chan error, 1)
	go func() { done <- run(ctx, client, []string{"btcusdt", "ethusdt", "eurusd"}, &out) }()

	channel := "api_quotes:btcusdt"
	for _, m := range []string{"btcusdt", "ethusdt", "eurusd"} {
		if !rs.WaitSubscribes("api_quotes:"+m, 1, 5*time.Second) {
			t.Fatalf("%s not subscribed", m)
		}
	}
	raw, err := mockapi.Fixture("QuoteEnvelope")
	if err != nil {
		t.Fatal(err)
	}
	rs.Publish(channel, raw)
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "btcusdt    12:00:00  101873.5  +1.92%") {
		if time.Now().After(deadline) {
			t.Fatalf("output:\n%s", out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
