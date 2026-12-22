package playbacklog

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/steipete/spogo/internal/spotify"
)

func sample(id string, progress int, playing bool) spotify.PlaybackSample {
	private := false
	return spotify.PlaybackSample{
		Item:   spotify.Item{URI: "spotify:track:" + id, Name: id, DurationMS: 100_000},
		Device: spotify.Device{ID: "opaque-id", Name: "Phone"}, ProgressMS: progress,
		IsPlaying: playing, PrivateSession: &private, TimestampMS: 1730000000123,
	}
}

func TestTrackerPlaybackTransitions(t *testing.T) {
	start := time.Unix(1, 0)
	var tracker Tracker
	for _, step := range []struct {
		at   time.Duration
		s    spotify.PlaybackSample
		want string
		prev string
	}{
		{0, sample("a", 20_000, true), "snapshot", ""},
		{5 * time.Second, sample("a", 25_000, true), "", ""},
		{10 * time.Second, sample("a", 26_000, false), "pause", ""},
		{15 * time.Second, sample("a", 26_000, true), "resume", ""},
		{20 * time.Second, sample("b", 1_000, true), "skip_likely", "spotify:track:a"},
		{25 * time.Second, sample("b", 97_000, true), "", ""},
		{30 * time.Second, sample("c", 2_000, true), "track_changed", "spotify:track:b"},
	} {
		got := tracker.Observe(step.s, start.Add(step.at))
		if step.want == "" {
			if len(got) != 0 {
				t.Fatalf("duplicate/seek observation: %+v", got)
			}
			continue
		}
		if len(got) != 1 || got[0].Kind != step.want || got[0].Source != "observed" || got[0].Track.URI != step.s.Item.URI {
			t.Fatalf("want %s, got %+v", step.want, got)
		}
		if step.prev != "" && (got[0].PreviousTrack == nil || got[0].PreviousTrack.URI != step.prev) {
			t.Fatalf("missing previous track: %+v", got[0])
		}
	}
}

func TestTrackerDoesNotInferAcrossPrivacyIdleOrDeviceChanges(t *testing.T) {
	start := time.Unix(1, 0)
	private := true
	hidden := sample("private", 0, true)
	hidden.PrivateSession = &private
	unknown := hidden
	unknown.PrivateSession = nil
	episode := sample("episode", 0, true)
	episode.Item.URI = "spotify:episode:example"
	for _, gap := range []spotify.PlaybackSample{hidden, unknown, episode, {}} {
		var tracker Tracker
		tracker.Observe(sample("a", 20_000, true), start)
		if got := tracker.Observe(gap, start.Add(time.Second)); len(got) != 0 {
			t.Fatalf("logged a private, unknown or unavailable sample: %+v", got)
		}
		got := tracker.Observe(sample("b", 1, true), start.Add(2*time.Second))
		if len(got) != 1 || got[0].Kind != "snapshot" || got[0].PreviousTrack != nil {
			t.Fatalf("inferred a transition across an unobservable gap: %+v", got)
		}
	}
	var tracker Tracker
	tracker.Observe(sample("a", 10, true), start)
	moved := sample("b", 100, true)
	moved.Device.ID = "different-id"
	got := tracker.Observe(moved, start.Add(time.Second))
	if len(got) != 1 || got[0].Kind != "snapshot" {
		t.Fatalf("inferred a skip on device switch: %+v", got)
	}
}

func TestLogAppendAndPrivatePermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plays.ndjson")
	at := time.Unix(2, 0)
	s := sample("a", 0, false)
	for _, source := range []string{"command", "observed"} {
		f, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := Write(f, NewEvent(at, source, "pause", s)); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(body), []byte("\n"))
	if len(lines) != 2 {
		t.Fatalf("expected two NDJSON records: %s", body)
	}
	for _, line := range lines {
		var e Event
		if err := json.Unmarshal(line, &e); err != nil || e.SchemaVersion != 1 || e.Track == nil || e.ProgressMS == nil || *e.ProgressMS != 0 || e.Playing == nil || *e.Playing {
			t.Fatalf("bad event %s (%v)", line, err)
		}
		if strings.Contains(string(line), "opaque-id") {
			t.Fatal("logged opaque device ID")
		}
	}
	if runtime.GOOS != "windows" {
		i, err := os.Stat(path)
		if err != nil || i.Mode().Perm()&0077 != 0 {
			t.Fatalf("insecure mode on new log: %v %v", i, err)
		}
		log, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = log.Close() }()
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if err := Write(log, NewEvent(at, "observed", "pause", s)); err == nil {
			t.Fatal("appended after permissions changed")
		}
		if f, err := Open(path); err == nil {
			_ = f.Close()
			t.Fatal("accepted insecure existing log")
		}
		link := filepath.Join(dir, "link.ndjson")
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		if f, err := Open(link); err == nil {
			_ = f.Close()
			t.Fatal("accepted symlink")
		}
	}
}

func TestRejectUnterminatedJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plays.ndjson")
	log, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = log.Close() }()
	if _, err := log.file.WriteString(`{"schema_version":1}`); err != nil {
		t.Fatal(err)
	}
	if err := Write(log, NewEvent(time.Unix(1, 0), "observed", "snapshot", sample("a", 0, true))); err == nil {
		t.Fatal("appended to an unterminated record")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != `{"schema_version":1}` {
		t.Fatalf("journal changed: %q, %v", got, err)
	}
}
