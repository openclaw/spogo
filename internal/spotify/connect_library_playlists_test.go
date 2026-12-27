package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"
)

func libraryV3PlaylistPage(start, count, total int, notFound map[int]bool) map[string]any {
	items := make([]any, 0, count)
	for i := start; i < start+count; i++ {
		var data map[string]any
		if notFound[i] {
			data = map[string]any{"__typename": "NotFound"}
		} else {
			data = map[string]any{
				"__typename": "Playlist",
				"uri":        fmt.Sprintf("spotify:playlist:p%d", i),
				"name":       fmt.Sprintf("Playlist %d", i),
				"ownerV2":    map[string]any{"data": map[string]any{"name": "Owner"}},
			}
		}
		items = append(items, map[string]any{
			"item": map[string]any{"data": data},
		})
	}
	return map[string]any{
		"data": map[string]any{
			"me": map[string]any{
				"libraryV3": map[string]any{
					"totalCount": total,
					"items":      items,
				},
			},
		},
	}
}

func TestConnectPlaylistsFlattensAndPaginates(t *testing.T) {
	const total = 53
	notFound := map[int]bool{1: true, 51: true}
	var offsets []int
	var flatten, includeFolders any
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("operationName") != "libraryV3" {
			t.Fatalf("unexpected operation: %s", req.URL.Query().Get("operationName"))
		}
		var vars map[string]any
		if err := json.Unmarshal([]byte(req.URL.Query().Get("variables")), &vars); err != nil {
			t.Fatalf("decode variables: %v", err)
		}
		flatten = vars["flatten"]
		includeFolders = vars["includeFoldersWhenFlattening"]
		offset := getInt(vars, "offset")
		limit := getInt(vars, "limit")
		offsets = append(offsets, offset)
		count := min(limit, max(total-offset, 0))
		return jsonResponse(http.StatusOK, libraryV3PlaylistPage(offset, count, total, notFound)), nil
	})
	client := newConnectClientForTests(transport)
	client.hashes.hashes["libraryV3"] = "hash"

	items, gotTotal, err := client.playlists(context.Background(), 0, 0)
	if err != nil {
		t.Fatalf("playlists: %v", err)
	}
	if flatten != true || includeFolders != false {
		t.Fatalf("flatten=%v includeFoldersWhenFlattening=%v, want true/false", flatten, includeFolders)
	}
	if want := 51; len(items) != want || gotTotal != want {
		t.Fatalf("items=%d total=%d, want %d", len(items), gotTotal, want)
	}
	if want := []int{0, 50}; !reflect.DeepEqual(offsets, want) {
		t.Fatalf("offsets=%v, want %v", offsets, want)
	}
	if items[0].ID != "p0" || items[len(items)-1].ID != "p52" {
		t.Fatalf("unexpected items: first=%q last=%q", items[0].ID, items[len(items)-1].ID)
	}
}

func TestConnectPlaylistsSkipsNotFoundWhilePaging(t *testing.T) {
	const total = 4
	notFound := map[int]bool{0: true, 1: true}
	var offsets []int
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		var vars map[string]any
		if err := json.Unmarshal([]byte(req.URL.Query().Get("variables")), &vars); err != nil {
			t.Fatalf("decode variables: %v", err)
		}
		offset := getInt(vars, "offset")
		limit := getInt(vars, "limit")
		offsets = append(offsets, offset)
		count := min(limit, max(total-offset, 0))
		return jsonResponse(http.StatusOK, libraryV3PlaylistPage(offset, count, total, notFound)), nil
	})
	client := newConnectClientForTests(transport)
	client.hashes.hashes["libraryV3"] = "hash"

	items, _, err := client.playlists(context.Background(), 1, 0)
	if err != nil {
		t.Fatalf("playlists: %v", err)
	}
	if len(items) != 1 || items[0].ID != "p2" {
		t.Fatalf("items=%#v, want single p2", items)
	}
	if want := []int{0, 1, 2}; !reflect.DeepEqual(offsets, want) {
		t.Fatalf("offsets=%v, want %v", offsets, want)
	}
}

func TestConnectPlaylistsHonorsOffset(t *testing.T) {
	const total = 10
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		var vars map[string]any
		if err := json.Unmarshal([]byte(req.URL.Query().Get("variables")), &vars); err != nil {
			t.Fatalf("decode variables: %v", err)
		}
		offset := getInt(vars, "offset")
		limit := getInt(vars, "limit")
		count := min(limit, max(total-offset, 0))
		return jsonResponse(http.StatusOK, libraryV3PlaylistPage(offset, count, total, nil)), nil
	})
	client := newConnectClientForTests(transport)
	client.hashes.hashes["libraryV3"] = "hash"

	items, _, err := client.playlists(context.Background(), 3, 4)
	if err != nil {
		t.Fatalf("playlists: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("items=%d, want 3", len(items))
	}
	if items[0].ID != "p4" || items[2].ID != "p6" {
		t.Fatalf("unexpected items: first=%q last=%q", items[0].ID, items[2].ID)
	}
}
