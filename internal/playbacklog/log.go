// Package playbacklog records opt-in, local Spotify playback observations.
package playbacklog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/steipete/spogo/internal/spotify"
)

const PathEnv = "SPOGO_PLAYBACK_LOG"

// Event is one NDJSON record. Observations and successful CLI requests are
// deliberately separate: an accepted request is not proof of a state change.
type Event struct {
	SchemaVersion    int       `json:"schema_version"`
	At               time.Time `json:"at"`
	Source           string    `json:"source"`
	Kind             string    `json:"event"`
	Track            *Track    `json:"track,omitempty"`
	PreviousTrack    *Track    `json:"previous_track,omitempty"`
	Device           string    `json:"device,omitempty"`
	Playing          *bool     `json:"is_playing,omitempty"`
	ProgressMS       *int      `json:"progress_ms,omitempty"`
	StateTimestampMS int64     `json:"state_timestamp_ms,omitempty"`
	RequestedURI     string    `json:"requested_uri,omitempty"`
}

type Track struct {
	URI     string   `json:"uri"`
	Name    string   `json:"name,omitempty"`
	Artists []string `json:"artists,omitempty"`
}

func Loggable(s spotify.PlaybackSample) bool {
	// Report neither identities nor playback changes when Spotify doesn't
	// explicitly report whether the active account playback is private.
	return s.PrivateSession != nil && !*s.PrivateSession &&
		(strings.HasPrefix(s.Item.URI, "spotify:track:") || strings.HasPrefix(s.Item.URI, "spotify:local:"))
}

func NewEvent(at time.Time, source, kind string, s spotify.PlaybackSample) Event {
	e := Event{SchemaVersion: 1, At: at.UTC(), Source: source, Kind: kind}
	if Loggable(s) {
		e.Track = track(s.Item)
		e.Device = s.Device.Name
		e.Playing = &s.IsPlaying
		e.StateTimestampMS = s.TimestampMS
		if s.ProgressMS >= 0 {
			e.ProgressMS = &s.ProgressMS
		}
	}
	return e
}

func track(i spotify.Item) *Track {
	return &Track{URI: i.URI, Name: i.Name, Artists: i.Artists}
}

type Journal struct {
	file *os.File
}

func (j *Journal) Close() error { return j.file.Close() }

func (j *Journal) Write(data []byte) (int, error) {
	info, err := j.file.Stat()
	if err != nil {
		return 0, err
	}
	if !ownerOnly(j.file, info) {
		return 0, fmt.Errorf("playback log must be owner-only: %s", j.file.Name())
	}
	if info.Size() > 0 {
		var last [1]byte
		if _, err := j.file.ReadAt(last[:], info.Size()-1); err != nil {
			return 0, err
		}
		if last[0] != '\n' {
			return 0, errors.New("playback log must end with a newline")
		}
	}
	return j.file.Write(data)
}

// Open allows appending to an owner-only regular file. Do not change the
// permissions of existing files or send any contents off-device.
func Open(path string) (*Journal, error) {
	before, err := os.Lstat(path)
	if err == nil && !before.Mode().IsRegular() {
		return nil, fmt.Errorf("playback log must be a regular file: %s", path)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	f, err := openJournal(path, before == nil)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && (!info.Mode().IsRegular() || (before != nil && !os.SameFile(before, info))) {
		err = fmt.Errorf("playback log is not the expected regular file: %s", path)
	}
	if err == nil && !ownerOnly(f, info) {
		err = fmt.Errorf("playback log must be owner-only: %s", path)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &Journal{file: f}, nil
}

// Write emits one record in one append, so a watcher and command processes can
// write the same local log without interleaving JSON bytes.
func Write(w io.Writer, e Event) error {
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	n, err := w.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}

type Tracker struct {
	last *observation
}

type observation struct {
	sample spotify.PlaybackSample
	at     time.Time
}

func (t *Tracker) Reset() { t.last = nil }

// Observe infers only what can be justified from two samples. An early track
// change can also be a direct manual selection, not a Next-button press.
func (t *Tracker) Observe(s spotify.PlaybackSample, at time.Time) []Event {
	if !Loggable(s) {
		t.Reset()
		return nil
	}
	prev := t.last
	t.last = &observation{sample: s, at: at}
	event := func(kind string) Event { return NewEvent(at, "observed", kind, s) }
	if prev == nil || !sameDevice(prev.sample.Device, s.Device) {
		return []Event{event("snapshot")}
	}
	p := prev.sample
	if p.Item.URI != s.Item.URI {
		kind := "track_changed"
		if s.IsPlaying && p.IsPlaying && p.ProgressMS >= 0 && p.Item.DurationMS > 0 {
			elapsed := at.Sub(prev.at).Milliseconds()
			remaining := int64(p.Item.DurationMS) - int64(p.ProgressMS)
			if elapsed >= 0 && remaining > elapsed+2000 {
				kind = "skip_likely"
			}
		}
		e := event(kind)
		e.PreviousTrack = track(p.Item)
		return []Event{e}
	}
	if p.IsPlaying != s.IsPlaying {
		if s.IsPlaying {
			return []Event{event("resume")}
		}
		return []Event{event("pause")}
	}
	return nil
}

func sameDevice(a, b spotify.Device) bool {
	if a.ID != "" && b.ID != "" {
		return a.ID == b.ID
	}
	return a.Name == b.Name
}
