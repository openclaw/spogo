package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"
)

func TestClientPlaylistsPaginates(t *testing.T) {
	const libraryTotal = 75
	var offsets []int
	client, closeFn := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/me/playlists" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		limit := 0
		offset := 0
		if _, err := fmt.Sscan(r.URL.Query().Get("limit"), &limit); err != nil {
			t.Errorf("limit: %v", err)
		}
		if _, err := fmt.Sscan(r.URL.Query().Get("offset"), &offset); err != nil {
			t.Errorf("offset: %v", err)
		}
		offsets = append(offsets, offset)
		end := min(offset+limit, libraryTotal)
		items := make([]playlistItem, 0, max(end-offset, 0))
		for i := offset; i < end; i++ {
			items = append(items, playlistItem{ID: fmt.Sprintf("p%d", i), Name: fmt.Sprintf("Playlist %d", i)})
		}
		_ = json.NewEncoder(w).Encode(playlistListResponse{Items: items, Total: libraryTotal})
	}))
	defer closeFn()

	cases := []struct {
		name       string
		limit      int
		wantItems  int
		wantOffset []int
	}{
		{name: "all", limit: 0, wantItems: libraryTotal, wantOffset: []int{0, 50}},
		{name: "over_page_size", limit: 60, wantItems: 60, wantOffset: []int{0, 50}},
		{name: "single_page", limit: 10, wantItems: 10, wantOffset: []int{0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			offsets = nil
			items, total, err := client.Playlists(context.Background(), tc.limit, 0)
			if err != nil {
				t.Fatalf("playlists: %v", err)
			}
			if len(items) != tc.wantItems || total != libraryTotal {
				t.Fatalf("items=%d total=%d, want %d/%d", len(items), total, tc.wantItems, libraryTotal)
			}
			if !reflect.DeepEqual(offsets, tc.wantOffset) {
				t.Fatalf("offsets=%v, want %v", offsets, tc.wantOffset)
			}
			last := items[len(items)-1]
			if want := fmt.Sprintf("p%d", tc.wantItems-1); last.ID != want {
				t.Fatalf("last item=%q, want %q", last.ID, want)
			}
		})
	}
}
