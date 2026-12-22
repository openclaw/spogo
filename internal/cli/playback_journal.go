package cli

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/steipete/spogo/internal/app"
	"github.com/steipete/spogo/internal/playbacklog"
	"github.com/steipete/spogo/internal/spotify"
)

// Only read player state for the opt-in journal. A journal failure must not
// change the outcome of the playback command (especially a successful skip).
func capturePlaybackCommand(ctx *app.Context, cmdCtx context.Context, kind, requestedURI string) func() {
	path := os.Getenv(playbacklog.PathEnv)
	noop := func() {}
	if path == "" {
		return noop
	}
	client, err := ctx.PlaybackObserver()
	if err != nil {
		ctx.Output.Errorf("playback log: couldn't initialize playback observer")
		return noop
	}
	return preparePlaybackCommand(cmdCtx, kind, requestedURI, ctx.Profile.Device, client.PlaybackSample,
		func(e playbacklog.Event) { appendPlaybackCommand(ctx, path, e) }, func() {
			ctx.Output.Errorf("playback log: couldn't read current playback state")
		})
}

func preparePlaybackCommand(ctx context.Context, kind, requestedURI, device string, read playbackReader, appendEvent func(playbacklog.Event), warn func()) func() {
	readState := func() (spotify.PlaybackSample, bool) {
		// Keep the optional read from delaying a normal playback command
		// for its full network timeout.
		readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		s, err := read(readCtx)
		if err != nil {
			warn()
			return s, false
		}
		return s, playbacklog.Loggable(s) && matchesJournalDevice(device, s.Device.ID, s.Device.Name)
	}
	emit := func(s spotify.PlaybackSample) {
		e := playbacklog.NewEvent(time.Now(), "command", kind, s)
		e.RequestedURI = requestedURI
		appendEvent(e)
	}
	if kind == "play" {
		// Observe the requested result rather than naming the outgoing song.
		return func() {
			s, ok := readState()
			if !ok || !s.MatchesPlay(requestedURI) {
				return
			}
			emit(s)
		}
	}
	// For pause/skip the relevant song is the one before the command.
	if s, ok := readState(); ok {
		return func() { emit(s) }
	}
	return func() {}
}

func matchesJournalDevice(requested, id, name string) bool {
	return requested == "" || requested == id || strings.EqualFold(requested, name)
}

func appendPlaybackCommand(ctx *app.Context, path string, e playbacklog.Event) {
	f, err := playbacklog.Open(path)
	if err == nil {
		err = playbacklog.Write(f, e)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		ctx.Output.Errorf("playback log: %v", err)
	}
}
