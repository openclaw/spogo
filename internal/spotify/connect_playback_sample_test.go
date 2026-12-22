package spotify

import "testing"

func TestConnectPlaybackSamplePrivacyAndTiming(t *testing.T) {
	device := map[string]any{"name": "Phone", "device_type": "SMARTPHONE"}
	state := connectState{
		raw:            map[string]any{"server_timestamp_ms": float64(1_735_000_000_500)},
		activeDeviceID: "phone", devices: map[string]any{"phone": device},
		playerState: map[string]any{
			"context_uri": "spotify:album:example", "is_paused": false, "position_as_of_timestamp": float64(10_000), "timestamp": float64(1_735_000_000_000),
			"track": map[string]any{"uri": "spotify:track:one", "metadata": map[string]any{"title": "One", "duration": "90000"}},
		},
	}
	s := connectPlaybackSample(state)
	if !s.MatchesPlay("spotify:album:example") || s.Item.URI != "spotify:track:one" || s.Device.Name != "Phone" || s.ProgressMS != 10_500 || s.PrivateSession == nil || *s.PrivateSession {
		t.Fatalf("unexpected public sample: %+v", s)
	}
	device["is_private_session"] = true
	if got := connectPlaybackSample(state); got.PrivateSession == nil || !*got.PrivateSession {
		t.Fatalf("private session not marked: %+v", got)
	}
	device["is_private_session"] = "unexpected"
	if got := connectPlaybackSample(state); got.PrivateSession != nil || got.Item.URI != "" {
		t.Fatalf("unknown device privacy accepted: %+v", got)
	}
	state.activeDeviceID = "missing"
	if got := connectPlaybackSample(state); got.PrivateSession != nil || got.Item.URI != "" {
		t.Fatalf("missing device accepted: %+v", got)
	}
}
