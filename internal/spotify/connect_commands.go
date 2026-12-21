package spotify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

const queueHydrationConcurrency = 8

func (c *ConnectClient) Playback(ctx context.Context) (PlaybackStatus, error) {
	return withConnectState(ctx, c, func(state connectState) (PlaybackStatus, error) {
		status := mapPlaybackStatus(state)
		if itemNeedsTrackMetadata(status.Item) {
			if full, err := c.GetTrack(ctx, status.Item.ID); err == nil {
				mergeItemMetadata(status.Item, full)
			}
		}
		return status, nil
	})
}

func (c *ConnectClient) Devices(ctx context.Context) ([]Device, error) {
	return withConnectState(ctx, c, func(state connectState) ([]Device, error) {
		return mapDevices(state), nil
	})
}

func (c *ConnectClient) Transfer(ctx context.Context, deviceID string) error {
	return withConnectStateErr(ctx, c, func(state connectState) error {
		fromID := connectTransferSourceID(state)
		if fromID == "" {
			return c.transferViaWebAPI(ctx, deviceID)
		}
		return c.sendConnectCommand(ctx, fmt.Sprintf("%s/connect/transfer/from/%s/to/%s", connectStateBase, fromID, deviceID), map[string]any{
			"transfer_options": map[string]any{
				"restore_paused": "resume",
			},
			"command_id": randomHex(32),
		})
	})
}

func (c *ConnectClient) transferViaWebAPI(ctx context.Context, deviceID string) error {
	return withWebFallback(c, func(web *Client) error {
		return web.Transfer(ctx, deviceID)
	})
}

func (c *ConnectClient) Play(ctx context.Context, uri string) error {
	return withConnectStateErr(ctx, c, func(state connectState) error {
		if state.activeDeviceID == "" {
			if targetID := resolveConnectTargetDeviceID(state, c.device); targetID != "" {
				state.activeDeviceID = targetID
			} else {
				return c.playViaWebAPI(ctx, uri)
			}
		}
		if uri == "" {
			return c.sendPlayerCommand(ctx, state, "resume", nil)
		}
		return c.sendPlayerCommand(ctx, state, "play", playCommandPayload(uri))
	})
}

func (c *ConnectClient) playViaWebAPI(ctx context.Context, uri string) error {
	return withWebFallback(c, func(web *Client) error {
		return web.Play(ctx, uri)
	})
}

func (c *ConnectClient) Pause(ctx context.Context) error {
	return c.sendDirectCommand(ctx, "pause", nil)
}

func (c *ConnectClient) Next(ctx context.Context) error {
	return c.sendDirectCommand(ctx, "skip_next", nil)
}

func (c *ConnectClient) Previous(ctx context.Context) error {
	return c.sendDirectCommand(ctx, "skip_prev", nil)
}

func (c *ConnectClient) Seek(ctx context.Context, positionMS int) error {
	return c.sendDirectCommand(ctx, "seek_to", map[string]any{"value": max(0, positionMS)})
}

func (c *ConnectClient) Volume(ctx context.Context, volume int) error {
	volume = clampVolume(volume)
	return withConnectStateErr(ctx, c, func(state connectState) error {
		fromID := connectTransferSourceID(state)
		if fromID == "" || state.activeDeviceID == "" {
			return errors.New("missing device id")
		}
		url := fmt.Sprintf("%s/connect/volume/from/%s/to/%s", connectStateBase, fromID, state.activeDeviceID)
		return c.sendConnectRequest(ctx, http.MethodPut, url, map[string]any{
			"volume": int(float64(volume) / 100 * 65535),
		})
	})
}

func (c *ConnectClient) Shuffle(ctx context.Context, enabled bool) error {
	return c.sendDirectCommand(ctx, "set_shuffling_context", map[string]any{"value": enabled})
}

func (c *ConnectClient) Repeat(ctx context.Context, mode string) error {
	track, repeatContext := repeatFlags(mode)
	return c.sendDirectCommand(ctx, "set_options", map[string]any{
		"repeating_track":   track,
		"repeating_context": repeatContext,
	})
}

func (c *ConnectClient) QueueAdd(ctx context.Context, uri string) error {
	return c.sendDirectCommand(ctx, "add_to_queue", map[string]any{"track": map[string]any{"uri": uri}})
}

func (c *ConnectClient) Queue(ctx context.Context) (Queue, error) {
	return withConnectState(ctx, c, func(state connectState) (Queue, error) {
		queue := mapQueue(state)
		c.hydrateQueue(ctx, &queue)
		return queue, nil
	})
}

func (c *ConnectClient) hydrateQueue(ctx context.Context, queue *Queue) {
	items := make([]*Item, 0, len(queue.Queue)+1)
	if itemNeedsTrackMetadata(queue.CurrentlyPlaying) {
		items = append(items, queue.CurrentlyPlaying)
	}
	for index := range queue.Queue {
		if itemNeedsTrackMetadata(&queue.Queue[index]) {
			items = append(items, &queue.Queue[index])
		}
	}
	if len(items) == 0 || c.hashes == nil {
		return
	}
	if _, err := c.hashes.Hash(ctx, "getTrack"); err != nil {
		return
	}
	jobs := make(chan *Item)
	var workers sync.WaitGroup
	for range min(queueHydrationConcurrency, len(items)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for item := range jobs {
				full, err := c.infoByOperation(ctx, "getTrack", map[string]any{"uri": item.URI}, "track")
				if err == nil {
					mergeItemMetadata(item, full)
				}
			}
		}()
	}
	for _, item := range items {
		select {
		case jobs <- item:
		case <-ctx.Done():
			close(jobs)
			workers.Wait()
			return
		}
	}
	close(jobs)
	workers.Wait()
}

func (c *ConnectClient) sendStateCommand(ctx context.Context, endpoint string, payload map[string]any) error {
	return withConnectStateErr(ctx, c, func(state connectState) error {
		return c.sendPlayerCommand(ctx, state, endpoint, payload)
	})
}

func playerCommand(endpoint string, fields map[string]any) map[string]any {
	if fields == nil {
		fields = make(map[string]any)
	}
	fields["endpoint"] = endpoint
	fields["logging_params"] = map[string]any{"command_id": randomHex(32)}
	return map[string]any{"command": fields}
}

func (c *ConnectClient) sendDirectCommand(ctx context.Context, endpoint string, fields map[string]any) error {
	payload := playerCommand(endpoint, fields)
	fromID, toID, ok := c.commandRoute()
	if !ok {
		return c.sendStateCommand(ctx, endpoint, payload)
	}
	url := fmt.Sprintf("%s/player/command/from/%s/to/%s", connectStateBase, fromID, toID)
	if err := c.sendConnectCommand(ctx, url, payload); err != nil {
		if !isRouteStaleError(err) {
			return err
		}
		return c.sendStateCommand(ctx, endpoint, payload)
	}
	return nil
}

func isRouteStaleError(err error) bool {
	if err == nil {
		return false
	}
	var apiErr APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.Status {
	case http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusGone:
		return true
	default:
		return false
	}
}

func withConnectState[T any](ctx context.Context, c *ConnectClient, fn func(connectState) (T, error)) (T, error) {
	state, err := c.connectState(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	return fn(state)
}

func withConnectStateErr(ctx context.Context, c *ConnectClient, fn func(connectState) error) error {
	_, err := withConnectState(ctx, c, func(state connectState) (struct{}, error) {
		return struct{}{}, fn(state)
	})
	return err
}

func connectTransferSourceID(state connectState) string {
	fromID := state.originDeviceID
	if fromID == "" {
		fromID = state.activeDeviceID
	}
	return fromID
}

func resolveConnectTargetDeviceID(state connectState, selector string) string {
	device, _ := FindDevice(mapDevices(state), selector)
	return device.ID
}

func playCommandPayload(uri string) map[string]any {
	command := map[string]any{}
	command["context"] = map[string]any{"uri": uri, "url": "context://" + uri}
	if !isContextURI(uri) {
		command["options"] = map[string]any{
			"skip_to": map[string]any{"track_uri": uri},
		}
	}
	return playerCommand("play", command)
}

func clampVolume(volume int) int {
	if volume < 0 {
		return 0
	}
	if volume > 100 {
		return 100
	}
	return volume
}

func repeatFlags(mode string) (bool, bool) {
	switch strings.ToLower(mode) {
	case "track":
		return true, false
	case "context":
		return false, true
	default:
		return false, false
	}
}
