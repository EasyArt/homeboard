package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

const keepMarker = "__KEEP__"

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type Icon struct {
	Type  string `json:"type"` // dashboard | url | upload
	Value string `json:"value"`
}

type StatusCheck struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	SkipTLS bool   `json:"skipTLS"`
}

type WidgetCfg struct {
	Type   string            `json:"type"`
	Config map[string]string `json:"config,omitempty"`
}

type Service struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Href        string      `json:"href"`
	Target      string      `json:"target"`
	Icon        Icon        `json:"icon"`
	Status      StatusCheck `json:"status"`
	Container   string      `json:"container"`
	Widget      *WidgetCfg  `json:"widget,omitempty"`
}

type Group struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Icon      Icon      `json:"icon"`
	Collapsed bool      `json:"collapsed"`
	Tab       string    `json:"tab"`     // Kategorie-Reiter, leer = ohne Reiter
	Columns   int       `json:"columns"` // Raster der Dienste in der Gruppe (1-4)
	Services  []Service `json:"services"`
}

type Link struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Href string `json:"href"`
	Icon Icon   `json:"icon"`
}

type BookmarkGroup struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Links []Link `json:"links"`
}

type InfoWidget struct {
	ID     string            `json:"id"`
	Type   string            `json:"type"`
	Config map[string]string `json:"config,omitempty"`
}

type Background struct {
	Type  string `json:"type"` // preset | color | image
	Value string `json:"value"`
}

type Settings struct {
	Title        string     `json:"title"`
	Subtitle     string     `json:"subtitle"`
	Theme        string     `json:"theme"` // dark | light | auto
	Accent       string     `json:"accent"`
	Background   Background `json:"background"`
	Columns      int        `json:"columns"` // 0 = automatisch
	PublicView   bool       `json:"publicView"`
	ShowStatus   bool       `json:"showStatus"`
	ShowDesc     bool       `json:"showDesc"`
	Refresh      int        `json:"refresh"`
	SearchEngine string     `json:"searchEngine"`
	ShowFooter   bool       `json:"showFooter"`
}

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Salt     string `json:"salt"`
	Hash     string `json:"hash"`
}

type Config struct {
	Secret    string          `json:"secret"`
	Settings  Settings        `json:"settings"`
	Users     []User          `json:"users"`
	Groups    []Group         `json:"groups"`
	Bookmarks []BookmarkGroup `json:"bookmarks"`
	Info      []InfoWidget    `json:"info"`
}

func defaultSettings() Settings {
	return Settings{
		Title: "Homeboard", Theme: "dark", Accent: "#6366f1",
		Background: Background{Type: "preset", Value: "aurora"},
		PublicView: true, ShowStatus: true, ShowDesc: true, Refresh: 30,
		SearchEngine: "duckduckgo", ShowFooter: true,
	}
}

// Store hält die Konfiguration unveränderlich im Speicher (Copy-on-Write).
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  *Config
}

func LoadStore(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	cfg := &Config{}
	switch {
	case err == nil:
		if err := json.Unmarshal(data, cfg); err != nil {
			return nil, errors.New("config.json ist beschädigt: " + err.Error())
		}
	case errors.Is(err, os.ErrNotExist):
		cfg.Settings = defaultSettings()
	default:
		return nil, err
	}
	if cfg.Secret == "" {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		cfg.Secret = base64.StdEncoding.EncodeToString(b)
	}
	if cfg.Settings.Title == "" {
		cfg.Settings.Title = "Homeboard"
	}
	s.cfg = cfg
	if err := writeAtomic(path, cfg); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Get() *Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func cloneConfig(c *Config) *Config {
	b, _ := json.Marshal(c)
	n := &Config{}
	_ = json.Unmarshal(b, n)
	return n
}

func (s *Store) Update(fn func(c *Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	nc := cloneConfig(s.cfg)
	if err := fn(nc); err != nil {
		return err
	}
	if err := writeAtomic(s.path, nc); err != nil {
		return err
	}
	s.cfg = nc
	return nil
}

func writeAtomic(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
