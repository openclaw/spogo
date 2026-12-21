package spotify

import (
	"net/http"
	"sync"
	"testing"
	"time"
)

func newConnectClientForTests(transport http.RoundTripper) *ConnectClient {
	client := &http.Client{Transport: transport}
	web, err := NewClient(Options{TokenProvider: staticTokenProvider{}, HTTPClient: client})
	if err != nil {
		panic(err)
	}
	session := &connectSession{
		client:       client,
		token:        Token{AccessToken: "access", ExpiresAt: time.Now().Add(time.Hour), ClientID: "client"},
		clientToken:  "client-token",
		clientTokenT: time.Now().Add(time.Hour),
		clientVer:    "1.0.0",
		deviceID:     "device",
	}
	hashes := &hashResolver{client: client, session: session, hashes: map[string]string{}}
	return &ConnectClient{client: client, session: session, hashes: hashes, web: web}
}

func newRegisteredConnectClientForTests(transport http.RoundTripper) *ConnectClient {
	client := newConnectClientForTests(transport)
	client.session.connectDeviceID = "device"
	client.session.connectionID = "conn"
	client.session.registeredAt = time.Now()
	return client
}

func attachConnectCacheForTests(client *ConnectClient, path string) {
	cache := newConnectCacheStore(path)
	client.cache = cache
	client.session.cache = cache
}

// Hold the first request until another worker arrives. A sleep can elapse
// before a second worker is scheduled on a busy runner.
func requestOverlap(t *testing.T, limit int) func() func() {
	t.Helper()
	var mu sync.Mutex
	active := 0
	overlap := make(chan struct{})
	var release sync.Once
	return func() func() {
		mu.Lock()
		active++
		if active > limit {
			t.Errorf("got %d concurrent requests, limit %d", active, limit)
		}
		if active >= 2 {
			release.Do(func() { close(overlap) })
		}
		mu.Unlock()
		select {
		case <-overlap:
		case <-time.After(5 * time.Second):
			t.Error("requests did not overlap")
			release.Do(func() { close(overlap) })
		}
		return func() {
			mu.Lock()
			active--
			mu.Unlock()
		}
	}
}
