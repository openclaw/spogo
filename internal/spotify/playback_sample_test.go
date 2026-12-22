package spotify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPlaybackSampleReadsPrivacyWithoutHydrating(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/me/player" {
			t.Errorf("unexpected metadata request: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = w.Write([]byte(`{"context":{"uri":"spotify:playlist:example"},"is_playing":true,"timestamp":123,"progress_ms":null,"item":{"id":"abc","uri":"spotify:track:abc"},"device":{"id":"abc-device","name":"Phone","is_private_session":false}}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	c, err := NewClient(Options{TokenProvider: staticTokenProvider{}, BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.PlaybackSample(context.Background())
	if err != nil || !s.MatchesPlay("spotify:playlist:example") || s.TimestampMS != 123 || s.ProgressMS != -1 || s.Item.URI != "spotify:track:abc" || s.Device.Name != "Phone" || s.PrivateSession == nil || *s.PrivateSession || !s.IsPlaying {
		t.Fatalf("unexpected playback sample: %+v (%v)", s, err)
	}
	s, err = c.PlaybackSample(context.Background())
	if err != nil || s.Item.URI != "" || s.PrivateSession != nil || calls != 2 {
		t.Fatalf("unexpected idle sample: %+v, calls=%d (%v)", s, calls, err)
	}
}
