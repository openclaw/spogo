package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/steipete/spogo/internal/app"
	"github.com/steipete/spogo/internal/output"
	"github.com/steipete/spogo/internal/playbacklog"
	"github.com/steipete/spogo/internal/spotify"
)

type WatchCmd struct {
	Interval time.Duration `default:"5s" help:"Polling interval (minimum 2s)."`
	Duration time.Duration `help:"Stop after this duration (default: until interrupted)."`
	Log      string        `env:"SPOGO_PLAYBACK_LOG" help:"Append NDJSON to this local, owner-only file."`
}

type playbackReader func(context.Context) (spotify.PlaybackSample, error)

func (cmd *WatchCmd) Run(ctx *app.Context) error {
	if cmd.Interval < 2*time.Second {
		return app.WrapExit(2, errors.New("watch interval must be at least 2s"))
	}
	if cmd.Duration < 0 {
		return app.WrapExit(2, errors.New("watch duration cannot be negative"))
	}
	client, err := ctx.PlaybackObserver()
	if err != nil {
		return err
	}
	runCtx, cancel := signal.NotifyContext(ctx.CommandContext(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if cmd.Duration > 0 {
		var end context.CancelFunc
		runCtx, end = context.WithTimeout(runCtx, cmd.Duration)
		defer end()
	}

	var log *playbacklog.Journal
	if cmd.Log != "" {
		log, err = playbacklog.Open(cmd.Log)
		if err != nil {
			return err
		}
		defer func() { _ = log.Close() }()
	}
	err = watchPlayback(runCtx, cmd.Interval, client.PlaybackSample, func(e playbacklog.Event) error {
		if log != nil {
			if err := playbacklog.Write(log, e); err != nil {
				return fmt.Errorf("append playback log: %w", err)
			}
		}
		if ctx.Output.Format == output.FormatJSON {
			return playbacklog.Write(ctx.Output.Out, e)
		}
		name := e.Track.Name
		if name == "" {
			name = e.Track.URI
		}
		name = strings.NewReplacer("\\", "\\\\", "\t", "\\t", "\r", "\\r", "\n", "\\n").Replace(name)
		device := strings.NewReplacer("\\", "\\\\", "\t", "\\t", "\r", "\\r", "\n", "\\n").Replace(e.Device)
		at := e.At.Format(time.RFC3339Nano)
		plain := strings.Join([]string{at, e.Kind, e.Track.URI, name, device}, "\t")
		return ctx.Output.Emit(nil, []string{plain}, []string{fmt.Sprintf("%s  %-13s  %s [%s]", at, e.Kind, name, device)})
	}, func(wait time.Duration) {
		ctx.Output.Errorf("playback watch: sample unavailable; retrying in %s", wait)
	})
	if runCtx.Err() != nil && errors.Is(err, runCtx.Err()) {
		return nil
	}
	return err
}

func watchPlayback(ctx context.Context, interval time.Duration, read playbackReader, emit func(playbacklog.Event) error, warn func(time.Duration)) error {
	var tracker playbacklog.Tracker
	var failures int
	for ctx.Err() == nil {
		sample, err := read(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}

		delay := interval
		if err != nil {
			var apiErr spotify.APIError
			if app.ExitCode(err) == 3 ||
				(errors.As(err, &apiErr) && apiErr.Status >= 400 && apiErr.Status < 500 && apiErr.Status != http.StatusTooManyRequests) {
				return err
			}
			tracker.Reset()
			failures = min(failures+1, 5)
			delay = retryPlaybackDelay(interval, failures, apiErr.RetryAfter)
			warn(delay)
		} else {
			failures = 0
			for _, event := range tracker.Observe(sample, time.Now()) {
				if err := emit(event); err != nil {
					return err
				}
			}
		}

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return ctx.Err()
}

func retryPlaybackDelay(interval time.Duration, failures int, hint time.Duration) time.Duration {
	// Don't retry faster than the user's configured polling interval, and
	// never cut short a Spotify Retry-After hint.
	return max(interval, 5*time.Second<<min(failures, 5), hint)
}
