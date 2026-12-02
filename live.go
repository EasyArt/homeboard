package main

import (
	"context"
	"crypto/sha1"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"sync"
	"time"
)

type cacheEntry struct {
	at  time.Time
	val any
	err string
}

type TTLCache struct {
	mu sync.Mutex
	m  map[string]*cacheEntry
}

func NewTTLCache() *TTLCache { return &TTLCache{m: map[string]*cacheEntry{}} }

func (c *TTLCache) Do(key string, ttl time.Duration, fn func() (any, error)) (any, error) {
	c.mu.Lock()
	e := c.m[key]
	c.mu.Unlock()
	if e != nil && time.Since(e.at) < ttl {
		if e.err != "" {
			return nil, errString(e.err)
		}
		return e.val, nil
	}
	v, err := fn()
	ne := &cacheEntry{at: time.Now(), val: v}
	if err != nil {
		ne.err = err.Error()
	}
	c.mu.Lock()
	c.m[key] = ne
	if len(c.m) > 2000 { // einfache Begrenzung
		for k, x := range c.m {
			if time.Since(x.at) > time.Hour {
				delete(c.m, k)
			}
		}
	}
	c.mu.Unlock()
	return v, err
}

type errString string

func (e errString) Error() string { return string(e) }

type StatusInfo struct {
	State     string `json:"state"` // up | down | unknown
	MS        int64  `json:"ms,omitempty"`
	Code      int    `json:"code,omitempty"`
	Container string `json:"container,omitempty"`
}

type WidgetResult struct {
	Stats []Stat `json:"stats,omitempty"`
	Error string `json:"error,omitempty"`
}

type LiveResp struct {
	Status  map[string]StatusInfo   `json:"status"`
	Widgets map[string]WidgetResult `json:"widgets"`
	Info    map[string]WidgetResult `json:"info"`
	TS      int64                   `json:"ts"`
}

func cfgKey(id, typ string, c map[string]string) string {
	b, _ := json.Marshal(c) // Maps werden sortiert serialisiert
	h := sha1.Sum(b)
	return id + "|" + typ + "|" + hex.EncodeToString(h[:6])
}

func (a *App) runWidget(parent context.Context, id string, w *WidgetCfg, ttl time.Duration, force bool) WidgetResult {
	def := registry[w.Type]
	if def == nil || def.Fetch == nil {
		return WidgetResult{}
	}
	ctx, cancel := context.WithTimeout(parent, 9*time.Second)
	defer cancel()
	fn := func() (any, error) { return def.Fetch(ctx, w.Config) }
	var v any
	var err error
	if force {
		v, err = fn()
	} else {
		v, err = a.cache.Do(cfgKey(id, w.Type, w.Config), ttl, fn)
	}
	if err != nil {
		return WidgetResult{Error: err.Error()}
	}
	stats, _ := v.([]Stat)
	return WidgetResult{Stats: stats}
}

func (a *App) checkStatus(ctx context.Context, s Service) StatusInfo {
	info := StatusInfo{State: "unknown"}
	if s.Status.Enabled {
		target := s.Status.URL
		if target == "" {
			target = s.Href
		}
		info = httpCheck(ctx, target, s.Status.SkipTLS)
	}
	if s.Container != "" {
		st := dockerState(ctx, s.Container)
		info.Container = st
		if !s.Status.Enabled {
			switch st {
			case "running", "healthy":
				info.State = "up"
			case "":
				info.State = "unknown"
			default:
				info.State = "down"
			}
		}
	}
	return info
}

func httpCheck(ctx context.Context, target string, skipTLS bool) StatusInfo {
	cl := &http.Client{Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if skipTLS {
		cl.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	}
	do := func(method string) (int, int64, error) {
		req, err := http.NewRequestWithContext(ctx, method, target, nil)
		if err != nil {
			return 0, 0, err
		}
		req.Header.Set("User-Agent", "Homeboard-StatusCheck/1.0")
		t := time.Now()
		resp, err := cl.Do(req)
		if err != nil {
			return 0, 0, err
		}
		resp.Body.Close()
		return resp.StatusCode, time.Since(t).Milliseconds(), nil
	}
	code, ms, err := do("HEAD")
	if err == nil && (code == 405 || code == 501 || code == 400) {
		code, ms, err = do("GET")
	}
	if err != nil {
		return StatusInfo{State: "down"}
	}
	st := "up"
	if code >= 500 {
		st = "down"
	}
	return StatusInfo{State: st, MS: ms, Code: code}
}

func dockerState(ctx context.Context, name string) string {
	v, err := getJSON(ctx, dockerHTTP(dockerSocket), "GET", "http://docker/containers/"+url.PathEscape(name)+"/json", nil, nil)
	if err != nil {
		return ""
	}
	if h := str(jpath(v, "State.Health.Status")); h != "" && h != "none" {
		if h == "unhealthy" {
			return "unhealthy"
		}
	}
	return str(jpath(v, "State.Status"))
}

func (a *App) live(ctx context.Context, cfg *Config) LiveResp {
	resp := LiveResp{Status: map[string]StatusInfo{}, Widgets: map[string]WidgetResult{}, Info: map[string]WidgetResult{}, TS: time.Now().Unix()}
	ttl := time.Duration(max(cfg.Settings.Refresh, 10)) * time.Second / 2
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 12)
	run := func(fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			fn()
		}()
	}
	for _, g := range cfg.Groups {
		for _, s := range g.Services {
			s := s
			if cfg.Settings.ShowStatus && (s.Status.Enabled || s.Container != "") {
				run(func() {
					k := "st|" + s.ID + "|" + s.Status.URL + s.Href + s.Container
					v, _ := a.cache.Do(k, ttl, func() (any, error) { return a.checkStatus(ctx, s), nil })
					mu.Lock()
					resp.Status[s.ID] = v.(StatusInfo)
					mu.Unlock()
				})
			}
			if s.Widget != nil && s.Widget.Type != "" {
				run(func() {
					r := a.runWidget(ctx, s.ID, s.Widget, ttl, false)
					mu.Lock()
					resp.Widgets[s.ID] = r
					mu.Unlock()
				})
			}
		}
	}
	for _, iw := range cfg.Info {
		iw := iw
		if def := registry[iw.Type]; def != nil && def.Fetch != nil {
			run(func() {
				ittl := ttl
				if iw.Type == "weather" {
					ittl = 10 * time.Minute
				}
				r := a.runWidget(ctx, iw.ID, &WidgetCfg{Type: iw.Type, Config: iw.Config}, ittl, false)
				mu.Lock()
				resp.Info[iw.ID] = r
				mu.Unlock()
			})
		}
	}
	wg.Wait()
	return resp
}
