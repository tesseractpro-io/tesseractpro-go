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

func waitOutput(t *testing.T, out *syncBuffer, want string, count int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for strings.Count(out.String(), want) < count {
		if time.Now().After(deadline) {
			t.Fatalf("%d× %q not in output:\n%s", count, want, out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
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
	go func() { done <- run(ctx, client, &out) }()

	const user = "3f6c1d2e-8a4b-4c3d-9e1f-2a3b4c5d6e7f"
	const fill = "2026-12-19T10:05:51Z btcusdt sell 0.1 at 102118.5, realized +86.85"
	// Once subscribed: the latest fills of each account over REST.
	waitOutput(t, &out, `latest fills of "Breakout plan":`+"\n"+fill, 1)

	for channel, fixture := range map[string]string{
		"api_fills:" + user:     "FillEnvelope",
		"api_positions:" + user: "PositionClosedEnvelope",
	} {
		raw, err := mockapi.Fixture(fixture)
		if err != nil {
			t.Fatal(err)
		}
		rs.Publish(channel, raw)
	}
	waitOutput(t, &out, "position long btcusdt closed (take_profit) at 102118.5, realized +86.85", 1)
	// Two accounts read over REST, one live event.
	waitOutput(t, &out, fill, 3)

	// A reconnect loses the events in between: the fills are read again.
	rs.DropConnections()
	waitOutput(t, &out, `latest fills of "Breakout plan"`, 2)

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
