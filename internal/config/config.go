// Package config holds settings that survive a restart: library folders
// and the last selected renderer. The file lives in the user config directory.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/panedrone/go-upnp-player/internal/services"
)

type Config struct {
	Roots    []string            `json:"roots"`
	Renderer string              `json:"renderer"` // UDN
	EQ       services.EQSettings `json:"eq"`
	Playlist Playlist            `json:"playlist"`
	// Starred: library folders marked with a star, by path
	Starred []string `json:"starred,omitempty"`
	// CheckUpdate: ask GitHub for a newer version once at start; off unless the user turns it on
	CheckUpdate bool `json:"checkUpdate,omitempty"`
	// Window: where the player's own window was when it closed (ADR-018); nil until then
	Window *Window `json:"window,omitempty"`
	// UI: what the Qt window remembers (ADR-027), the page keeping the same in its
	// browser's storage; nil until the Qt window first saves it
	UI *UI `json:"ui,omitempty"`
}

// UI is the Qt window's look and layout as it was left.
type UI struct {
	Theme string `json:"theme,omitempty"` // "dark" (the default) or "light"
	// Geometry: the window's place and size, maximized or not, as Qt saves it
	Geometry []byte `json:"geometry,omitempty"`
	// Splitters: the sizes of each splitter's parts, by splitter name
	Splitters map[string][]int `json:"splitters,omitempty"`
	// Folded: the cards whose body is hidden, by card name
	Folded map[string]bool `json:"folded,omitempty"`
	// Expanded: the library tree's open nodes, by path. nil: nothing saved yet, the roots
	// open; empty: all closed.
	Expanded []string `json:"expanded"`
}

// Window is the own window's restored (normal) rectangle in screen pixels, and whether it
// was maximized.
type Window struct {
	Left      int32 `json:"left"`
	Top       int32 `json:"top"`
	Right     int32 `json:"right"`
	Bottom    int32 `json:"bottom"`
	Maximized bool  `json:"maximized,omitempty"`
}

// Playlist is the playlist and the current track (library track IDs; an ID is stable
// as long as the file/cue path and the track layout do not change).
type Playlist struct {
	IDs   []string `json:"ids"`
	Index int      `json:"index"`
	// Source: the library tree node (folder, cue or file) the playlist was built
	// from; empty for a playlist built from search results
	Source string `json:"source,omitempty"`
	// Position: where Play resumes the current track after a restart (the player was
	// closed or updated while playing or paused); 0 starts it over
	Position float64 `json:"position,omitempty"`
}

var (
	mu  sync.Mutex
	cur Config
)

// appDir is the folder name under the user config/cache directories. The Qt player is an
// application of its own and keeps its files apart (UseAppDir), so neither touches the
// other's settings, cache or log. legacyAppDir is the web player's name before the project
// was renamed (2026-11-09); its files are still read from there once, so settings are not lost.
const (
	webAppDir    = "go-upnp-player"
	legacyAppDir = "upnp-player"
)

// appDir is set once at start, before anything reads it.
var appDir = webAppDir

// UseAppDir names the folder of this application's files; called first thing in main.
func UseAppDir(name string) { appDir = name }

// AppDir is the folder name of this application's files.
func AppDir() string { return appDir }

// LegacyAppDir is the pre-rename folder to read once, "" when there is none (the Qt player
// never had one).
func LegacyAppDir() string {
	if appDir != webAppDir {
		return ""
	}
	return legacyAppDir
}

// CacheDir is this application's folder under the user cache directory (the log, the
// library cache), "" when there is no such directory.
func CacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, appDir)
}

func path() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return appDir + ".json"
	}
	return filepath.Join(dir, appDir, "config.json")
}

func legacyPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || LegacyAppDir() == "" {
		return ""
	}
	return filepath.Join(dir, LegacyAppDir(), "config.json")
}

// Load reads the file; a missing file is not an error but an empty config.
// If only the pre-rename file exists, it is read instead; the next Update
// writes the new location.
func Load() (Config, error) {
	mu.Lock()
	defer mu.Unlock()
	data, err := os.ReadFile(path())
	if os.IsNotExist(err) && legacyPath() != "" {
		data, err = os.ReadFile(legacyPath())
	}
	if os.IsNotExist(err) {
		return cur, nil
	}
	if err != nil {
		return cur, err
	}
	if err := json.Unmarshal(data, &cur); err != nil {
		return cur, err
	}
	return cur, nil
}

// Get returns the current settings.
func Get() Config {
	mu.Lock()
	defer mu.Unlock()
	c := cur
	c.Roots = append([]string(nil), cur.Roots...)
	return c
}

// Update changes the settings and saves the file.
func Update(fn func(*Config)) error {
	mu.Lock()
	defer mu.Unlock()
	fn(&cur)
	p := path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cur, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// dsdPath is the DSD settings' own file beside config.json (ADR-028).
func dsdPath() string {
	return filepath.Join(filepath.Dir(path()), "dsd.json")
}

// LoadDSD reads how DSD is converted; a missing or broken file gives the defaults.
func LoadDSD() services.DSDSettings {
	data, err := os.ReadFile(dsdPath())
	if err != nil {
		return services.DefaultDSD()
	}
	var s services.DSDSettings
	if err := json.Unmarshal(data, &s); err != nil {
		return services.DefaultDSD()
	}
	return s.Normalize()
}

// SaveDSD writes how DSD is converted.
func SaveDSD(s services.DSDSettings) error {
	p := dsdPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.Normalize(), "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}
