package main

import (
	"io/fs"
	"net/url"
	"strconv"
	"sync"

	"github.com/weakpixel/asset/httpfs"
)

// webSource is a game served over HTTP next to the page: game.gs at the base
// URL and the packed asset library (catalog and packs) under assets/. The
// browser build of wpix-runtime uses it; it has no js dependency, so tests
// run it against an httptest server.
//
// Changes arrive from the development server of `wpix run --web` as asset
// keys: the key gameKey means game.gs changed, every other key is an asset.
// Without a dev server nothing changes and the game never reloads.
type webSource struct {
	base   string // page directory URL, ending in "/"
	assets *httpfs.FS
	game   *httpfs.FS

	// dev is true when a change stream feeds the source.
	dev bool

	mu      sync.Mutex
	version int
	changes chan []string
}

// gameKey is the change-stream key that names game.gs itself.
const gameKey = "game.gs"

// newWebSource returns the source for the page directory base (a URL ending
// in "/"). With dev set it listens to the change stream at base's
// /_weakpixel/changes through watch, which returns the batches of changed
// keys (httpfs.WatchChanges in the browser).
func newWebSource(base string, watch func(url string) <-chan []string) (*webSource, error) {
	game, err := httpfs.New(base, nil)
	if err != nil {
		return nil, err
	}
	assetsURL, err := url.JoinPath(base, "assets")
	if err != nil {
		return nil, err
	}
	assets, err := httpfs.New(assetsURL, nil)
	if err != nil {
		return nil, err
	}
	s := &webSource{base: base, game: game, assets: assets}
	if watch != nil {
		s.dev = true
		s.changes = make(chan []string, 16)
		in := watch(base + "_weakpixel/changes")
		go s.forward(in)
	}
	return s, nil
}

// forward reads the change stream: a batch with gameKey bumps the game
// version, and the asset keys of a batch go on to the engine.
func (s *webSource) forward(in <-chan []string) {
	for batch := range in {
		var assets []string
		for _, key := range batch {
			if key == gameKey {
				s.mu.Lock()
				s.version++
				s.mu.Unlock()
				continue
			}
			assets = append(assets, key)
		}
		if len(assets) > 0 {
			s.changes <- assets
		}
	}
}

func (s *webSource) name() string { return gameKey }

func (s *webSource) readGame() ([]byte, string, error) {
	stamp, _ := s.gameStamp()
	src, err := s.game.ReadFile(gameKey)
	return src, stamp, err
}

func (s *webSource) gameStamp() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strconv.Itoa(s.version), nil
}

func (s *webSource) assetFS() fs.FS { return s.assets }

// watching reports whether a dev server feeds changes: only then does the
// player look for a new game.gs. Assets over HTTP are never polled.
func (s *webSource) watching() bool { return s.dev }

func (s *webSource) assetChanges() <-chan []string {
	if s.changes == nil {
		return nil
	}
	return s.changes
}
