---
title: Playback
description: "Play, pause, seek, volume, shuffle, repeat — drive Spotify playback from the terminal."
---

# Playback

Connect controls normally act on the currently active device. Use [`spogo device list`](devices.md) to see what's available and `spogo device set <name|id>` to switch.

## play

```bash
spogo play [<id|url>] [--type <track|album|playlist|show|episode>] [--shuffle]
```

Accepts:

- A Spotify URI: `spotify:track:7hQJA50XrCWABAu5v6QZ4i`, `spotify:album:...`, `spotify:playlist:...`, `spotify:show:...`, `spotify:episode:...`, `spotify:artist:...`.
- A web URL: `https://open.spotify.com/track/7hQJA50XrCWABAu5v6QZ4i`. Locale-prefixed (`/intl-de/track/...`) and embedded (`/embed/track/...`) Spotify URLs work too.
- A bare ID — combine with `--type` to disambiguate.
- No argument — resumes the current item.

Behavior:

- **Tracks** start immediately.
- **Albums / playlists / shows** start a context — `spogo next` walks through items.
- **Artists** start with the artist's top tracks (first track first).
- `--shuffle` enables shuffle on the device before play, randomizing the first track for context URIs.

Examples:

```bash
spogo play                                                      # resume
spogo play spotify:track:7hQJA50XrCWABAu5v6QZ4i                 # one track
spogo play https://open.spotify.com/album/4aawyAB9vmqN3uQ7FjRGTy
spogo play 37i9dQZF1DXcBWIGoYBM5M --type playlist               # bare ID
spogo play spotify:playlist:37i9dQZF1DXcBWIGoYBM5M --shuffle    # shuffle on
spogo play spotify:artist:6sFIWsNpZYqfjUpaCgueju                # top tracks
```

## pause / resume

```bash
spogo pause
spogo play              # no argument resumes
```

## next / prev

```bash
spogo next
spogo prev              # restart current track if past ~3s, else previous
```

## seek

```bash
spogo seek 90000        # milliseconds
spogo seek 1:30         # mm:ss
spogo seek 0            # back to start
```

Positions must be non-negative. In `mm:ss` form, seconds must be `0` through `59`; positions that exceed the CLI's integer range are rejected before playback. Large valid values are converted directly to milliseconds without duration overflow.

## volume

```bash
spogo volume 60         # 0-100
spogo volume 0          # mute
```

Some devices ignore volume changes (e.g. Spotify Connect on hardware that exposes its own volume).

## shuffle / repeat

```bash
spogo shuffle on
spogo shuffle off

spogo repeat off
spogo repeat track       # loop current track
spogo repeat context     # loop current album/playlist
```

## status

```bash
spogo status             # human, color
spogo status --plain     # tab-separated key value
spogo status --json      # full payload
```

JSON shape includes `is_playing`, `progress_ms`, `device`, `item`, `repeat`, `shuffle`. Use `jq` to pluck what you need:

```bash
spogo status --json | jq -r '.item.name + " — " + (.item.artists|join(", "))'
```

## watch

Watch the account's active Spotify Connect playback, including changes made
on an iPhone or another player. This is opt-in. It uses Connect by default,
or the Web playback-state endpoint with `--engine web` or OAuth. It does not
start or control playback, and does not support the local AppleScript engine.

```bash
spogo watch                                        # human-readable events
spogo watch --json                                 # one NDJSON event per line
spogo watch --duration 30s --interval 2s --json    # bounded test run
spogo watch --log "$HOME/spotify-playback.ndjson"    # append private local file
```

The playback journal format is **experimental**. Every NDJSON line in the
file and in `watch --json` includes an integer `schema_version`, currently
`1`. Check it before reading the event fields.

The default interval is 5 seconds, minimum 2 seconds. Stop with Ctrl-C.
The first visible state (and the first after a gap or device handoff) is a
`snapshot`, not a claimed play. Subsequent samples can produce `pause`,
`resume`, `track_changed`, and `skip_likely`. An early track change is marked
`skip_likely` only when the prior track was playing and could not reasonably
have ended yet. That could also be a manual selection; the state endpoint does
not expose the button that was tapped. Private or unknown-privacy playback is
not logged and breaks the comparison baseline. The watcher honors rate-limit
cooldowns and writes warnings to stderr.

For successful **spogo commands** as well as observed player activity, use
the same opt-in file in the environment of the watcher and of each command:

```bash
export SPOGO_PLAYBACK_LOG="$HOME/spotify-playback.ndjson"
spogo watch --quiet  # leave running in this terminal
# In another shell with the same environment variable:
spogo play spotify:track:7hQJA50XrCWABAu5v6QZ4i
spogo pause
spogo next
```

`source: "command"` means spogo's playback request succeeded; it is distinct
from any corresponding `source: "observed"` change. For play, an explicit
target is recorded as `requested_uri`, separate from the observed song.
spogo skips the record if the player is paused or the sampled track or
playback context does not match the request. A match does not prove that
playback restarted.
Command records are best-effort and require readable, non-private playback
on the intended device; logging failures do not retry or fail a successful
playback action. Use the two sources separately when counting events.

Logging is off by default. spogo creates an owner-only local file (mode
`0600` on Unix, a private access list on Windows) and refuses shared files.
Choose a local path outside network drives and synced folders. Existing
journals must end in a newline so each append starts a new record. The journal
contains song names, device names and timestamps. spogo never uploads it.
There is no always-on service or reconstruction of events outside the
sampling window. A fast pause and resume,
rapid skips, offline listening, or an unchanged repeat can be invisible between
polls. Spotify's `spogo user history` is a separate source for recently played
tracks; it is not a pause/skip history.

## Targeting a specific device

Use `device set` to select a device before playback controls. The Web API accepts a device ID via `--device`; Connect uses that selector for `play` when no device is active. See [Devices](devices.md).

```bash
spogo play spotify:track:... --device "Kitchen"
spogo device set "MacBook Pro"
spogo volume 30
```

When Connect state has no origin device, `spogo` falls back to the Web API transfer endpoint instead of failing.

## Engine notes

- **`connect`** (default) — playback control via Spotify's internal Connect endpoints. Best fidelity for transitions, queueing, and device transfer; auto-falls-back to Web API for transfers when no origin device exists.
- **`web`** — the public Web API. Slower, rate-limited, but the only option for accounts with restrictive Connect availability.
- **`auto`** — Connect first, then Web; on macOS, playback status/control finally fall back to Spotify.app through AppleScript if both remote engines fail.
- **`applescript`** (macOS only) — playback controls drive the local Spotify.app. Other commands may use a remote fallback.

See [Engines](engines.md) for the full breakdown.

## Errors

- `no active device` — open Spotify on a phone/desktop/Connect speaker first, or pass `--device`.
- `403 PREMIUM_REQUIRED` — playback requires a Spotify Premium account.
- `429 too many requests` — prefer `connect` for supported playback; Web-API-only fallback paths can still be limited, so honor the reported `retry-after hint`.
