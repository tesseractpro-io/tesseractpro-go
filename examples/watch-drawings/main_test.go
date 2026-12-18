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
	go func() { done <- run(ctx, client, &out) }()

	channel := "api_drawings:3f6c1d2e-8a4b-4c3d-9e1f-2a3b4c5d6e7f"
	if !rs.WaitSubscribes(channel, 1, 5*time.Second) {
		t.Fatal("not subscribed")
	}
	raw, err := mockapi.Fixture("DrawingEnvelope")
	if err != nil {
		t.Fatal(err)
	}
	rs.Publish(channel, raw)
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "api updated 0c4d2a1b-6e8f-4a0b-9c1d-2e3f4a5b6c7d: 2 points") {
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
