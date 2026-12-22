package app

import (
	"path/filepath"
	"testing"

	"github.com/steipete/spogo/internal/config"
	"github.com/steipete/spogo/internal/spotify"
)

func TestPlaybackObserverUsesOnlyRemoteState(t *testing.T) {
	for _, tc := range []struct {
		engine, auth string
		web          bool
		wantErr      bool
	}{
		{engine: "connect"},
		{engine: "auto"},
		{engine: "web", web: true},
		{engine: "auto", auth: "oauth", web: true},
		{engine: "applescript", wantErr: true},
		{engine: "broken", wantErr: true},
		{engine: "connect", auth: "broken", wantErr: true},
	} {
		t.Run(tc.engine+"/"+tc.auth, func(t *testing.T) {
			ctx := &Context{ConfigPath: filepath.Join(t.TempDir(), "config.toml"), Profile: config.Profile{
				Engine: tc.engine, Auth: tc.auth, SpotifyClientID: "example",
				SpotifyRedirectURI: "http://127.0.0.1:8888/callback",
			}}
			client, err := ctx.PlaybackObserver()
			if (err != nil) != tc.wantErr {
				t.Fatalf("client %T error %v; expected error %v", client, err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if tc.web {
				if _, ok := client.(*spotify.Client); !ok {
					t.Fatalf("expected documented Web engine, got %T", client)
				}
			} else if _, ok := client.(*spotify.ConnectClient); !ok {
				t.Fatalf("expected Connect, got %T", client)
			}
		})
	}
}
