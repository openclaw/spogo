package spotify

import (
	"cmp"
	"context"
)

// PlaybackSample reads existing Connect state without hydrating track
// metadata or sending a playback command.
func (c *ConnectClient) PlaybackSample(ctx context.Context) (PlaybackSample, error) {
	return withConnectState(ctx, c, func(state connectState) (PlaybackSample, error) {
		return connectPlaybackSample(state), nil
	})
}

func connectPlaybackSample(state connectState) PlaybackSample {
	mapped := mapPlaybackStatus(state)
	active, ok := state.devices[state.activeDeviceID].(map[string]any)
	if !ok || mapped.Device.ID == "" || mapped.Device.Type == "" || mapped.Item == nil {
		return PlaybackSample{}
	}
	// Connect DeviceInfo.is_private_session is a non-optional proto3 bool.
	// Unset means false for a recognized DeviceInfo, unlike a missing field
	// in the public Web API contract. Reject unexpected field types.
	private := false
	if value, exists := active["is_private_session"]; exists {
		private, ok = value.(bool)
		if !ok {
			return PlaybackSample{}
		}
	}
	// These keys follow Connect's JSON player state conventions. Position
	// as of timestamp is an offset, not the current live playhead.
	progress := -1
	if value, exists := state.playerState["position_as_of_timestamp"]; exists && value != nil {
		progress = getInt(state.playerState, "position_as_of_timestamp")
	} else if value, exists := state.playerState["position_ms"]; exists && value != nil {
		progress = getInt(state.playerState, "position_ms")
	}
	timestamp := int64(getInt(state.playerState, "timestamp"))
	serverTimestamp := int64(getInt(state.raw, "server_timestamp_ms"))
	if mapped.IsPlaying && progress >= 0 && timestamp > 0 && serverTimestamp > timestamp {
		elapsed := serverTimestamp - timestamp
		if duration := mapped.Item.DurationMS; duration > 0 {
			if progress >= duration || elapsed >= int64(duration-progress) {
				progress = duration
			} else {
				progress += int(elapsed)
			}
		}
	}
	return PlaybackSample{
		ContextURI: cmp.Or(getString(state.playerState, "context_uri"), getString(state.playerState, "context_uri_string")),
		Item:       *mapped.Item, Device: mapped.Device, IsPlaying: mapped.IsPlaying,
		ProgressMS: progress, TimestampMS: timestamp, PrivateSession: &private,
	}
}
