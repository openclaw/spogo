package spotify

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/steipete/spogo/internal/cookies"
)

type ConnectOptions struct {
	Source    cookies.Source
	Market    string
	Language  string
	Device    string
	Timeout   time.Duration
	CachePath string
	WebClient *Client
}

type ConnectClient struct {
	source   cookies.Source
	market   string
	language string
	device   string
	client   *http.Client
	session  *connectSession
	hashes   *hashResolver
	webMu    sync.Mutex
	web      *Client

	cache *connectCacheStore

	routeMu              sync.RWMutex
	cachedActiveDeviceID string
	cachedOriginDeviceID string
	cachedRouteAt        time.Time
}

func NewConnectClient(opts ConnectOptions) (*ConnectClient, error) {
	if opts.Source == nil {
		return nil, errors.New("cookie source required")
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = defaultHTTPClientTimeout
	}
	httpClient := &http.Client{Timeout: timeout}
	cache := newConnectCacheStore(opts.CachePath)
	session := &connectSession{
		source: opts.Source,
		client: httpClient,
		cache:  cache,
	}
	return &ConnectClient{
		source:   opts.Source,
		market:   opts.Market,
		language: opts.Language,
		device:   opts.Device,
		client:   httpClient,
		session:  session,
		hashes:   newHashResolver(httpClient, session),
		cache:    cache,
		web:      opts.WebClient,
	}, nil
}

func (c *ConnectClient) LibraryTracks(ctx context.Context, limit, offset int) ([]Item, int, error) {
	return withWebCollectionFallback(c, func() ([]Item, int, error) {
		return c.libraryTracks(ctx, limit, offset)
	}, func(web *Client) ([]Item, int, error) {
		return web.LibraryTracks(ctx, limit, offset)
	})
}

func (c *ConnectClient) LibraryAlbums(ctx context.Context, limit, offset int) ([]Item, int, error) {
	return withWebCollectionFallback(c, func() ([]Item, int, error) {
		return c.libraryAlbums(ctx, limit, offset)
	}, func(web *Client) ([]Item, int, error) {
		return web.LibraryAlbums(ctx, limit, offset)
	})
}

func (c *ConnectClient) LibraryModify(ctx context.Context, kind string, ids []string, method string) error {
	return withWebFallback(c, func(web *Client) error {
		return web.LibraryModify(ctx, kind, ids, method)
	})
}

func (c *ConnectClient) FollowArtists(ctx context.Context, ids []string, method string) error {
	return withWebFallback(c, func(web *Client) error {
		return web.FollowArtists(ctx, ids, method)
	})
}

func (c *ConnectClient) FollowedArtists(ctx context.Context, limit int, after string) ([]Item, int, string, error) {
	items, total, next, err := c.followedArtists(ctx, limit, after)
	if err == nil || isAuthenticationError(err) {
		return items, total, next, err
	}
	web, err := c.webClient()
	if err != nil {
		return nil, 0, "", err
	}
	return web.FollowedArtists(ctx, limit, after)
}

func (c *ConnectClient) Playlists(ctx context.Context, limit, offset int) ([]Item, int, error) {
	return withWebCollectionFallback(c, func() ([]Item, int, error) {
		return c.playlists(ctx, limit, offset)
	}, func(web *Client) ([]Item, int, error) {
		return web.Playlists(ctx, limit, offset)
	})
}

func (c *ConnectClient) PlaylistTracks(ctx context.Context, id string, limit, offset int) ([]Item, int, error) {
	return withWebCollectionFallback(c, func() ([]Item, int, error) {
		return c.playlistTracks(ctx, id, limit, offset)
	}, func(web *Client) ([]Item, int, error) {
		return web.PlaylistTracks(ctx, id, limit, offset)
	})
}

func (c *ConnectClient) CreatePlaylist(ctx context.Context, name string, public, collaborative bool) (Item, error) {
	web, err := c.webClient()
	if err != nil {
		return Item{}, err
	}
	return web.CreatePlaylist(ctx, name, public, collaborative)
}

func (c *ConnectClient) AddTracks(ctx context.Context, playlistID string, uris []string) error {
	if err := c.addTracks(ctx, playlistID, uris); err == nil {
		return nil
	} else if errors.Is(err, errPlaylistNotWritable) || isAuthenticationError(err) {
		return err
	}
	return withWebFallback(c, func(web *Client) error {
		return web.AddTracks(ctx, playlistID, uris)
	})
}

func (c *ConnectClient) RemoveTracks(ctx context.Context, playlistID string, uris []string) error {
	if err := c.removeTracks(ctx, playlistID, uris); err == nil {
		return nil
	} else if errors.Is(err, errPlaylistNotWritable) || isAuthenticationError(err) {
		return err
	}
	return withWebFallback(c, func(web *Client) error {
		return web.RemoveTracks(ctx, playlistID, uris)
	})
}

func (c *ConnectClient) FollowPlaylist(ctx context.Context, id string) error {
	return withWebFallback(c, func(web *Client) error {
		return web.FollowPlaylist(ctx, id)
	})
}

func (c *ConnectClient) UnfollowPlaylist(ctx context.Context, id string) error {
	return withWebFallback(c, func(web *Client) error {
		return web.UnfollowPlaylist(ctx, id)
	})
}

func (c *ConnectClient) IsFollowingPlaylist(ctx context.Context, id string) (bool, error) {
	web, err := c.webClient()
	if err != nil {
		return false, err
	}
	return web.IsFollowingPlaylist(ctx, id)
}

func withWebCollectionFallback(c *ConnectClient, primary func() ([]Item, int, error), fallback func(*Client) ([]Item, int, error)) ([]Item, int, error) {
	items, total, err := primary()
	if err == nil || isAuthenticationError(err) {
		return items, total, err
	}
	web, werr := c.webClient()
	if werr != nil {
		return nil, 0, err
	}
	fallbackItems, fallbackTotal, fallbackErr := fallback(web)
	return fallbackItems, fallbackTotal, preserveRateLimitHint(err, fallbackErr)
}

func withWebFallback(c *ConnectClient, fallback func(*Client) error) error {
	web, err := c.webClient()
	if err != nil {
		return err
	}
	return fallback(web)
}
