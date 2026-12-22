package cli

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/steipete/spogo/internal/output"
	"github.com/steipete/spogo/internal/playbacklog"
	"github.com/steipete/spogo/internal/spotify"
	"github.com/steipete/spogo/internal/testutil"
)

func TestWatchPlaybackCancellationAndNoDuplicates(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	calls := 0
	visible := false
	var events []string
	err := watchPlayback(ctx, time.Millisecond, func(context.Context) (spotify.PlaybackSample, error) {
		calls++
		return spotify.PlaybackSample{
			Item: spotify.Item{URI: "spotify:track:abc"}, Device: spotify.Device{ID: "d"},
			PrivateSession: &visible, IsPlaying: calls < 3,
		}, nil
	}, func(e playbacklog.Event) error {
		events = append(events, e.Kind)
		if e.Kind == "pause" {
			cancel()
		}
		return nil
	}, func(time.Duration) { t.Fatal("unexpected retry") })
	if !errors.Is(err, context.Canceled) || calls != 3 || !reflect.DeepEqual(events, []string{"snapshot", "pause"}) {
		t.Fatalf("calls=%d events=%v error=%v", calls, events, err)
	}
}

func TestWatchStopsOnAuthAndSinkErrors(t *testing.T) {
	auth := spotify.APIError{Status: http.StatusUnauthorized}
	if err := watchPlayback(context.Background(), time.Second, func(context.Context) (spotify.PlaybackSample, error) {
		return spotify.PlaybackSample{}, auth
	}, func(playbacklog.Event) error { t.Fatal("unexpected event"); return nil }, func(time.Duration) { t.Fatal("unexpected retry") }); !errors.Is(err, auth) {
		t.Fatalf("want auth error, got %v", err)
	}
	failed := errors.New("write failed")
	visible := false
	if err := watchPlayback(context.Background(), time.Second, func(context.Context) (spotify.PlaybackSample, error) {
		return spotify.PlaybackSample{Item: spotify.Item{URI: "spotify:track:abc"}, PrivateSession: &visible}, nil
	}, func(playbacklog.Event) error { return failed }, func(time.Duration) { t.Fatal("unexpected retry") }); !errors.Is(err, failed) {
		t.Fatalf("want sink error, got %v", err)
	}
}

func TestWatchRespectsLongerRetryHintAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := watchPlayback(ctx, 5*time.Second, func(context.Context) (spotify.PlaybackSample, error) {
		return spotify.PlaybackSample{}, spotify.APIError{Status: http.StatusTooManyRequests, RetryAfter: time.Minute}
	}, func(playbacklog.Event) error { t.Fatal("unexpected event"); return nil }, func(delay time.Duration) {
		if delay != time.Minute {
			t.Errorf("expected retry-after, got %v", delay)
		}
		cancel()
	}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

type journalTestClient struct {
	*testutil.SpotifyMock
	read playbackReader
}

func (c journalTestClient) PlaybackSample(ctx context.Context) (spotify.PlaybackSample, error) {
	return c.read(ctx)
}

func TestWatchCommandOutputAndLocalFile(t *testing.T) {
	for _, format := range []output.Format{output.FormatJSON, output.FormatPlain, output.FormatHuman} {
		t.Run(string(format), func(t *testing.T) {
			ctx, out, _ := testutil.NewTestContext(t, format)
			visible := false
			ctx.SetSpotify(journalTestClient{read: func(context.Context) (spotify.PlaybackSample, error) {
				return spotify.PlaybackSample{
					Item: spotify.Item{URI: "spotify:track:abc", Name: "Song"}, Device: spotify.Device{Name: "iPhone"},
					PrivateSession: &visible, IsPlaying: true,
				}, nil
			}})
			path := filepath.Join(t.TempDir(), "events.ndjson")
			cmd := WatchCmd{Interval: 2 * time.Second, Duration: 100 * time.Millisecond, Log: path}
			if err := cmd.Run(ctx); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "iPhone") || !strings.Contains(out.String(), "snapshot") {
				t.Fatalf("missing output: %s", out.String())
			}
			file, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(file), `"schema_version":1,`) || !strings.Contains(string(file), `"event":"snapshot"`) || strings.Count(string(file), "\n") != 1 {
				t.Fatalf("wrong journal data: %s, %v", file, err)
			}
			if format == output.FormatJSON && string(file) != out.String() {
				t.Fatal("stdout and the NDJSON file differ")
			}
		})
	}
}

func TestWatchCommandValidation(t *testing.T) {
	ctx, _, _ := testutil.NewTestContext(t, output.FormatJSON)
	for _, cmd := range []WatchCmd{{Interval: time.Second}, {Interval: 2 * time.Second, Duration: -time.Second}} {
		if err := cmd.Run(ctx); err == nil {
			t.Fatal("invalid watch options were accepted")
		}
	}
	ctx.Profile.Engine = "applescript"
	if err := (&WatchCmd{Interval: 2 * time.Second}).Run(ctx); err == nil {
		t.Fatal("unsupported local engine was accepted")
	}
}

func TestPlaybackCommandsAppendOnlyOnSuccess(t *testing.T) {
	ctx, _, errOut := testutil.NewTestContext(t, output.FormatJSON)
	visible := false
	failed := errors.New("next failed")
	mock := &testutil.SpotifyMock{NextFn: func(context.Context) error { return failed }, PauseFn: func(context.Context) error { return nil }}
	ctx.SetSpotify(journalTestClient{SpotifyMock: mock, read: func(context.Context) (spotify.PlaybackSample, error) {
		return spotify.PlaybackSample{Item: spotify.Item{URI: "spotify:track:abc"}, PrivateSession: &visible}, nil
	}})
	path := filepath.Join(t.TempDir(), "events.ndjson")
	t.Setenv(playbacklog.PathEnv, path)
	if err := (&NextCmd{}).Run(ctx); !errors.Is(err, failed) {
		t.Fatalf("unexpected command result %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed command created log")
	}
	if err := (&PauseCmd{}).Run(ctx); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(content), `"schema_version":1,`) || !strings.Contains(string(content), `"source":"command","event":"pause"`) {
		t.Fatalf("missing command event: %s %v", content, err)
	}
	t.Setenv(playbacklog.PathEnv, filepath.Dir(path))
	if err := (&PauseCmd{}).Run(ctx); err != nil {
		t.Fatal("journal failure changed playback result", err)
	}
	if !strings.Contains(errOut.String(), "playback log:") {
		t.Fatal("missing journal failure warning")
	}
}
