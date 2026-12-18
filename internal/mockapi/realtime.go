package mockapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/centrifugal/centrifuge"
)

// RealtimeServer is an in-process Centrifugo-compatible server that
// behaves like the API's realtime endpoint: token authentication with
// client-side refresh, recoverable account channels and refusals by code.
type RealtimeServer struct {
	// URL is the WebSocket URL to connect to.
	URL  string
	Node *centrifuge.Node
	// TokenTTL is the lifetime of issued tokens (default 15 minutes).
	TokenTTL time.Duration
	// HistorySize is how many publications account channels keep
	// (default 100, as in the API).
	HistorySize int

	t   testing.TB
	srv *httptest.Server

	mu       sync.Mutex
	tokens   map[string]time.Time // token → expiry
	issued   int
	refusals map[string]*centrifuge.Error // channel prefix → error
	subs     map[string]int               // channel → successful subscribes
	paused   bool
	subWait  chan struct{}
}

// NewRealtime starts a realtime server that is stopped when the test ends.
func NewRealtime(t testing.TB) *RealtimeServer {
	t.Helper()
	node, err := centrifuge.New(centrifuge.Config{LogLevel: centrifuge.LogLevelNone})
	if err != nil {
		t.Fatalf("mockapi: realtime node: %v", err)
	}
	rs := &RealtimeServer{
		Node:        node,
		TokenTTL:    15 * time.Minute,
		HistorySize: 100,
		t:           t,
		tokens:      map[string]time.Time{},
		refusals:    map[string]*centrifuge.Error{},
		subs:        map[string]int{},
		subWait:     make(chan struct{}),
	}
	node.OnConnecting(func(_ context.Context, e centrifuge.ConnectEvent) (centrifuge.ConnectReply, error) {
		if rs.isPaused() {
			return centrifuge.ConnectReply{}, centrifuge.ErrorInternal
		}
		exp, ok := rs.valid(e.Token)
		if !ok {
			return centrifuge.ConnectReply{}, centrifuge.DisconnectInvalidToken
		}
		return centrifuge.ConnectReply{
			Credentials:       &centrifuge.Credentials{UserID: "apikey:mock", ExpireAt: exp.Unix()},
			ClientSideRefresh: true,
		}, nil
	})
	node.OnConnect(func(client *centrifuge.Client) {
		client.OnRefresh(func(e centrifuge.RefreshEvent, cb centrifuge.RefreshCallback) {
			exp, ok := rs.valid(e.Token)
			if !ok {
				cb(centrifuge.RefreshReply{}, centrifuge.DisconnectInvalidToken)
				return
			}
			cb(centrifuge.RefreshReply{ExpireAt: exp.Unix()}, nil)
		})
		client.OnSubscribe(func(e centrifuge.SubscribeEvent, cb centrifuge.SubscribeCallback) {
			if err := rs.refusal(e.Channel); err != nil {
				cb(centrifuge.SubscribeReply{}, err)
				return
			}
			account := isAccountChannel(e.Channel)
			cb(centrifuge.SubscribeReply{Options: centrifuge.SubscribeOptions{
				EnableRecovery:    account,
				EnablePositioning: account,
			}}, nil)
			rs.mu.Lock()
			rs.subs[e.Channel]++
			close(rs.subWait)
			rs.subWait = make(chan struct{})
			rs.mu.Unlock()
		})
	})
	if err := node.Run(); err != nil {
		t.Fatalf("mockapi: realtime node: %v", err)
	}
	rs.srv = httptest.NewServer(centrifuge.NewWebsocketHandler(node, centrifuge.WebsocketConfig{}))
	rs.URL = "ws" + strings.TrimPrefix(rs.srv.URL, "http") + "/v1/realtime/websocket"
	t.Cleanup(func() {
		rs.srv.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = node.Shutdown(ctx)
	})
	return rs
}

func isAccountChannel(ch string) bool {
	return strings.HasPrefix(ch, "api_layouts:") || strings.HasPrefix(ch, "api_drawings:")
}

func (rs *RealtimeServer) valid(token string) (time.Time, bool) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	exp, ok := rs.tokens[token]
	return exp, ok && time.Now().Before(exp)
}

func (rs *RealtimeServer) refusal(channel string) *centrifuge.Error {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	for prefix, err := range rs.refusals {
		if strings.HasPrefix(channel, prefix) {
			return err
		}
	}
	return nil
}

// Refuse makes subscriptions to channels starting with prefix fail with
// code and message.
func (rs *RealtimeServer) Refuse(prefix string, code uint32, message string) {
	rs.mu.Lock()
	rs.refusals[prefix] = &centrifuge.Error{Code: code, Message: message}
	rs.mu.Unlock()
}

// TokenResponse issues a token and returns a RealtimeToken body for it.
func (rs *RealtimeServer) TokenResponse() map[string]any {
	var b [16]byte
	_, _ = rand.Read(b[:])
	tok := hex.EncodeToString(b[:])
	exp := time.Now().Add(rs.TokenTTL)
	rs.mu.Lock()
	rs.tokens[tok] = exp
	rs.issued++
	rs.mu.Unlock()
	return map[string]any{
		"token":         tok,
		"expires_at":    exp.UTC().Format(time.RFC3339Nano),
		"websocket_url": rs.URL,
		"channels":      []string{"api_quotes:{market}", "api_candles:{market}:{timeframe}", "api_trades:{market}"},
	}
}

// TokensIssued returns how many tokens were issued.
func (rs *RealtimeServer) TokensIssued() int {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.issued
}

// Subscribes returns how often channel was subscribed successfully.
func (rs *RealtimeServer) Subscribes(channel string) int {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.subs[channel]
}

// WaitSubscribes waits until channel was subscribed n times.
func (rs *RealtimeServer) WaitSubscribes(channel string, n int, timeout time.Duration) bool {
	deadline := time.After(timeout)
	for {
		rs.mu.Lock()
		got, wait := rs.subs[channel], rs.subWait
		rs.mu.Unlock()
		if got >= n {
			return true
		}
		select {
		case <-wait:
		case <-deadline:
			return false
		}
	}
}

// Publish sends payload to channel. Account channels keep history for
// recovery, as in the API.
func (rs *RealtimeServer) Publish(channel string, payload []byte) {
	var opts []centrifuge.PublishOption
	if isAccountChannel(channel) {
		opts = append(opts, centrifuge.WithHistory(rs.HistorySize, 10*time.Minute))
	}
	if _, err := rs.Node.Publish(channel, payload, opts...); err != nil {
		rs.t.Errorf("mockapi: publish to %s: %v", channel, err)
	}
}

// DropConnections closes every connection with a reconnect advice, as a
// network failure or a server restart would.
func (rs *RealtimeServer) DropConnections() {
	if err := rs.Node.Disconnect("apikey:mock", centrifuge.WithCustomDisconnect(centrifuge.DisconnectForceReconnect)); err != nil {
		rs.t.Errorf("mockapi: disconnect: %v", err)
	}
}

// Revoke closes every connection without a reconnect advice and forgets
// the issued tokens, as revoking the key does.
func (rs *RealtimeServer) Revoke() {
	rs.mu.Lock()
	rs.tokens = map[string]time.Time{}
	rs.mu.Unlock()
	if err := rs.Node.Disconnect("apikey:mock", centrifuge.WithCustomDisconnect(centrifuge.DisconnectForceNoReconnect)); err != nil {
		rs.t.Errorf("mockapi: disconnect: %v", err)
	}
}

// Pause refuses connections with a temporary error until Resume, so that
// publications made meanwhile are missed by clients that were dropped.
func (rs *RealtimeServer) Pause() {
	rs.mu.Lock()
	rs.paused = true
	rs.mu.Unlock()
}

// Resume accepts connections again.
func (rs *RealtimeServer) Resume() {
	rs.mu.Lock()
	rs.paused = false
	rs.mu.Unlock()
}

func (rs *RealtimeServer) isPaused() bool {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.paused
}
