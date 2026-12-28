package main

import (
	"io/fs"
	"net/url"
	"strconv"
	"sync"

	"github.com/weakpixel/asset/httpfs"
	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/support/gameconfig"
)

// webSource is a game served over HTTP next to the page: game.gs and game.json (when it
// has one) at the base URL and the packed asset library (catalog and packs) under assets/. The
// browser build of wpix-runtime uses it; it has no js dependency, so tests
// run it against an httptest server.
//
// Changes arrive from the development server of `wpix run --web` as asset
// keys: game.gs and game.json name those files, every other key is an asset.
// Without a dev server nothing changes and the game never reloads.
type webSource struct {
	base   string // page directory URL, ending in "/"
	assets *httpfs.FS
	game   *httpfs.FS

	// dev is true when a change stream feeds the source.
	dev bool

	mu sync.Mutex
	// gameVersion and configVersion count the changes of the two files.
	gameVersion   int
	configVersion int
	changes       chan []string
}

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

// forward reads the change stream: game.gs and game.json bump their
// versions, and the asset keys of a batch go on to the engine.
func (s *webSource) forward(in <-chan []string) {
	for batch := range in {
		var assets []string
		for _, key := range batch {
			switch key {
			case scriptgame.GameFile:
				s.mu.Lock()
				s.gameVersion++
				s.mu.Unlock()
			case gameconfig.FileName:
				s.mu.Lock()
				s.configVersion++
				s.mu.Unlock()
			default:
				assets = append(assets, key)
			}
		}
		if len(assets) > 0 {
			s.changes <- assets
		}
	}
}

func (s *webSource) readGame() (scriptgame.Source, stamp, error) {
	version, _ := s.gameStamp()
	src, err := scriptgame.ReadSource(s.game)
	return src, version, err
}

func (s *webSource) gameStamp() (stamp, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return stamp{game: strconv.Itoa(s.gameVersion), config: strconv.Itoa(s.configVersion)}, nil
}

func (s *webSource) assetFS() fs.FS { return s.assets }

// watching reports whether a dev server feeds changes: only then does the
// player look for a new version of the game. Assets over HTTP are never polled.
func (s *webSource) watching() bool { return s.dev }

func (s *webSource) assetChanges() <-chan []string {
	if s.changes == nil {
		return nil
	}
	return s.changes
}
