package cli

import (
	"context"
	"reflect"
	"testing"

	"github.com/steipete/spogo/internal/playbacklog"
	"github.com/steipete/spogo/internal/spotify"
)

func TestCommandJournalCapturesCorrectSideAndSuppressesPrivateEvents(t *testing.T) {
	public, private := false, true
	s := spotify.PlaybackSample{
		Item: spotify.Item{URI: "spotify:track:outgoing"}, Device: spotify.Device{ID: "device", Name: "Phone"},
		PrivateSession: &public, IsPlaying: true,
	}
	read := func(context.Context) (spotify.PlaybackSample, error) { return s, nil }
	var logged []playbacklog.Event
	appendEvent := func(e playbacklog.Event) { logged = append(logged, e) }
	warn := func() { t.Fatal("unexpected warning") }
	preparePlaybackCommand(context.Background(), "pause", "", "Phone", read, appendEvent, warn)()
	next := preparePlaybackCommand(context.Background(), "skip_next", "", "device", read, appendEvent, warn)
	play := preparePlaybackCommand(context.Background(), "play", "spotify:track:incoming", "PHONE", read, appendEvent, warn)
	if len(logged) != 1 {
		t.Fatal("logged a play or skip before it succeeded")
	}
	s.Item.URI = "spotify:track:incoming"
	next()
	play()
	s.PrivateSession = &private
	preparePlaybackCommand(context.Background(), "pause", "", "Phone", read, appendEvent, warn)()
	s.PrivateSession = &public
	preparePlaybackCommand(context.Background(), "pause", "", "speaker", read, appendEvent, warn)()
	if len(logged) != 3 {
		t.Fatalf("log contains unexpected events: %+v", logged)
	}
	if got := []string{logged[0].Kind, logged[1].Kind, logged[2].Kind}; !reflect.DeepEqual(got, []string{"pause", "skip_next", "play"}) {
		t.Fatalf("wrong event kinds: %v", got)
	}
	if logged[1].Track.URI != "spotify:track:outgoing" || logged[2].Track.URI != "spotify:track:incoming" ||
		logged[2].RequestedURI != "spotify:track:incoming" || logged[2].Source != "command" {
		t.Fatalf("wrong track attribution: %+v", logged)
	}
}

func TestPlayJournalSkipsStaleSamples(t *testing.T) {
	private := false
	s := spotify.PlaybackSample{
		Item:           spotify.Item{URI: "spotify:track:outgoing"},
		PrivateSession: &private, IsPlaying: true,
	}
	read := func(context.Context) (spotify.PlaybackSample, error) { return s, nil }
	emit := func(e playbacklog.Event) { t.Errorf("recorded stale playback: %+v", e) }
	warn := func() { t.Fatal("unexpected warning") }
	preparePlaybackCommand(context.Background(), "play", "spotify:track:incoming", "", read, emit, warn)()
	s.ContextURI = "spotify:playlist:previous"
	preparePlaybackCommand(context.Background(), "play", "spotify:playlist:requested", "", read, emit, warn)()
	s.IsPlaying = false
	preparePlaybackCommand(context.Background(), "play", "", "", read, emit, warn)()
}
