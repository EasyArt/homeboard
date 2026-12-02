package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var errIconMissing = errors.New("icon nicht gefunden")

var iconNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,80}$`)

const (
	iconCDN = "https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons"
	iconRaw = "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main"
)

type iconEntry struct {
	Name    string   `json:"name"`
	Base    string   `json:"base"`
	Aliases []string `json:"aliases,omitempty"`
}

type Icons struct {
	dir    string
	client *http.Client
	mu     sync.RWMutex
	list   []iconEntry
	byName map[string]*iconEntry
	source string
	neg    map[string]time.Time
	down   time.Time // letzter Netzwerkfehler: kurz nicht erneut versuchen
}

func NewIcons(dataDir string) *Icons {
	ic := &Icons{dir: dataDir, client: &http.Client{Timeout: 5 * time.Second}, neg: map[string]time.Time{}}
	_ = os.MkdirAll(filepath.Join(dataDir, "icon-cache"), 0o755)
	ic.setList(builtinIcons(), "builtin")
	idx := filepath.Join(dataDir, "icons-index.json")
	fresh := false
	if st, err := os.Stat(idx); err == nil {
		if b, err := os.ReadFile(idx); err == nil {
			var l []iconEntry
			if json.Unmarshal(b, &l) == nil && len(l) > 100 {
				ic.setList(l, "cache")
				fresh = time.Since(st.ModTime()) < 72*time.Hour
			}
		}
	}
	if !fresh {
		go ic.refresh(idx)
	}
	return ic
}

func builtinIcons() []iconEntry {
	out := make([]iconEntry, 0, len(popularIcons))
	for _, n := range popularIcons {
		out = append(out, iconEntry{Name: n})
	}
	return out
}

func (ic *Icons) setList(l []iconEntry, src string) {
	m := make(map[string]*iconEntry, len(l))
	for i := range l {
		m[l[i].Name] = &l[i]
	}
	ic.mu.Lock()
	ic.list, ic.byName, ic.source = l, m, src
	ic.mu.Unlock()
}

func (ic *Icons) fetchBody(u string, limit int64) ([]byte, error) {
	resp, err := ic.client.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil, errIconMissing
	}
	if resp.StatusCode != 200 {
		return nil, io.ErrUnexpectedEOF
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

func (ic *Icons) refresh(idxPath string) {
	var list []iconEntry
	for _, u := range []string{iconRaw + "/metadata.json", iconCDN + "@main/metadata.json"} {
		b, err := ic.fetchBody(u, 16<<20)
		if err != nil {
			continue
		}
		var raw map[string]struct {
			Base    string   `json:"base"`
			Aliases []string `json:"aliases"`
		}
		if json.Unmarshal(b, &raw) != nil {
			continue
		}
		for n, v := range raw {
			if iconNameRe.MatchString(n) {
				list = append(list, iconEntry{Name: n, Base: v.Base, Aliases: v.Aliases})
			}
		}
		if len(list) > 100 {
			break
		}
	}
	if len(list) <= 100 { // Fallback: GitHub-Tree
		b, err := ic.fetchBody("https://api.github.com/repos/homarr-labs/dashboard-icons/git/trees/main?recursive=1", 16<<20)
		if err == nil {
			var t struct {
				Tree []struct {
					Path string `json:"path"`
				} `json:"tree"`
			}
			if json.Unmarshal(b, &t) == nil {
				seen := map[string]bool{}
				for _, e := range t.Tree {
					p := strings.SplitN(e.Path, "/", 2)
					if len(p) != 2 || (p[0] != "svg" && p[0] != "png") {
						continue
					}
					n := strings.TrimSuffix(strings.TrimSuffix(p[1], ".svg"), ".png")
					if iconNameRe.MatchString(n) && !seen[n] {
						seen[n] = true
						list = append(list, iconEntry{Name: n, Base: p[0]})
					}
				}
			}
		}
	}
	if len(list) > 100 {
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		ic.setList(list, "live")
		if b, err := json.Marshal(list); err == nil {
			_ = os.WriteFile(idxPath, b, 0o644)
		}
	}
}

func (ic *Icons) Search(q string) []string {
	q = strings.ToLower(strings.TrimSpace(q))
	ic.mu.RLock()
	defer ic.mu.RUnlock()
	if q == "" {
		out := []string{}
		for _, n := range popularIcons {
			if _, ok := ic.byName[n]; ok {
				out = append(out, n)
			}
			if len(out) >= 60 {
				break
			}
		}
		return out
	}
	dq := strings.NewReplacer(" ", "-", "_", "-").Replace(q)
	type sc struct {
		n string
		s int
	}
	var res []sc
	for _, e := range ic.list {
		s := 0
		switch {
		case e.Name == dq:
			s = 100
		case strings.HasPrefix(e.Name, dq):
			s = 80
		case strings.Contains(e.Name, "-"+dq):
			s = 60
		case strings.Contains(e.Name, dq):
			s = 40
		default:
			for _, al := range e.Aliases {
				al = strings.ToLower(al)
				if al == q {
					s = 70
					break
				}
				if strings.Contains(al, q) && s < 30 {
					s = 30
				}
			}
		}
		if s > 0 {
			res = append(res, sc{e.Name, s})
		}
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].s != res[j].s {
			return res[i].s > res[j].s
		}
		if len(res[i].n) != len(res[j].n) {
			return len(res[i].n) < len(res[j].n)
		}
		return res[i].n < res[j].n
	})
	out := []string{}
	for _, r := range res {
		out = append(out, r.n)
		if len(out) >= 72 {
			break
		}
	}
	return out
}

func normalizeIconName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer(" ", "-", "_", "-").Replace(s)
	for _, ext := range []string{".svg", ".png", ".webp"} {
		s = strings.TrimSuffix(s, ext)
	}
	return s
}

func iconCType(ext string) string {
	switch ext {
	case "svg":
		return "image/svg+xml"
	case "png":
		return "image/png"
	case "webp":
		return "image/webp"
	}
	return "application/octet-stream"
}

// Get liefert den lokalen Cache-Pfad (lädt bei Bedarf vom CDN nach).
func (ic *Icons) Get(name string) (path, ext string, ok bool) {
	if !iconNameRe.MatchString(name) {
		return "", "", false
	}
	exts := []string{"svg", "png", "webp"}
	for _, e := range exts {
		p := filepath.Join(ic.dir, "icon-cache", name+"."+e)
		if _, err := os.Stat(p); err == nil {
			return p, e, true
		}
	}
	ic.mu.Lock()
	if t, found := ic.neg[name]; found && time.Since(t) < 10*time.Minute {
		ic.mu.Unlock()
		return "", "", false
	}
	if time.Since(ic.down) < 60*time.Second { // Internet nicht erreichbar: sofort aufgeben statt warten
		ic.mu.Unlock()
		return "", "", false
	}
	var order []string
	if en := ic.byName[name]; en != nil && en.Base != "" {
		order = append(order, en.Base)
	}
	ic.mu.Unlock()
	for _, e := range exts {
		if len(order) == 0 || order[0] != e {
			order = append(order, e)
		}
	}
	for _, base := range order {
		u := iconCDN + "/" + base + "/" + name + "." + base
		b, err := ic.fetchBody(u, 2<<20)
		if err != nil && err != errIconMissing { // Netzwerkfehler: direkt bei GitHub probieren
			b, err = ic.fetchBody(iconRaw+"/"+base+"/"+name+"."+base, 2<<20)
		}
		if err != nil && err != errIconMissing && err != io.ErrUnexpectedEOF { // reiner Netzwerkfehler: Internet nicht erreichbar
			ic.mu.Lock()
			ic.down = time.Now()
			ic.mu.Unlock()
			return "", "", false
		}
		if err != nil || len(b) == 0 {
			continue
		}
		if base == "svg" && !strings.Contains(string(b), "<svg") {
			continue
		}
		p := filepath.Join(ic.dir, "icon-cache", name+"."+base)
		if os.WriteFile(p, b, 0o644) == nil {
			return p, base, true
		}
	}
	ic.mu.Lock()
	ic.neg[name] = time.Now()
	ic.mu.Unlock()
	return "", "", false
}

func setImageHeaders(w http.ResponseWriter, ext string) {
	w.Header().Set("Content-Type", iconCType(ext))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
}

func serveFileWithExt(w http.ResponseWriter, r *http.Request, p, ext string, maxAge int) {
	f, err := os.Open(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	setImageHeaders(w, ext)
	w.Header().Set("Cache-Control", "public, max-age="+itoa(maxAge))
	http.ServeContent(w, r, "", st.ModTime(), f)
}

var popularIcons = []string{"portainer", "plex", "jellyfin", "sonarr", "radarr", "lidarr", "prowlarr", "bazarr", "qbittorrent", "transmission", "deluge", "sabnzbd", "nzbget", "overseerr", "jellyseerr", "tautulli", "emby", "pi-hole", "adguard-home", "nginx-proxy-manager", "traefik", "nginx", "caddy", "cloudflare", "home-assistant", "nextcloud", "grafana", "prometheus", "proxmox", "truenas", "unraid", "synology", "openmediavault", "vaultwarden", "bitwarden", "authentik", "authelia", "keycloak", "gitea", "github", "gitlab", "docker", "kubernetes", "rancher", "uptime-kuma", "netdata", "glances", "immich", "photoprism", "paperless-ngx", "audiobookshelf", "calibre-web", "navidrome", "homepage", "heimdall", "dashy", "homarr", "syncthing", "filebrowser", "minio", "mariadb", "mysql", "postgres", "redis", "mongodb", "phpmyadmin", "adminer", "wireguard", "tailscale", "zerotier", "pfsense", "opnsense", "unifi", "openwrt", "grocy", "mealie", "freshrss", "miniflux", "ghost", "wordpress", "joplin", "bookstack", "n8n", "node-red", "mosquitto", "zigbee2mqtt", "esphome", "frigate", "octoprint", "mainsail", "fluidd", "zoraxy", "pterodactyl", "discord", "youtube", "google", "gmail", "microsoft-outlook", "ubuntu", "debian", "linux", "windows", "apple", "android", "raspberry-pi", "steam", "spotify", "netflix", "amazon", "reddit", "twitter", "telegram", "whatsapp", "visual-studio-code", "jenkins", "sonarqube", "speedtest-tracker", "changedetection", "stirling-pdf", "it-tools", "ollama", "open-webui", "searxng", "wallabag", "linkwarden", "hoarder", "tandoor-recipes", "firefly-iii", "actual-budget", "kavita", "komga", "lazylibrarian", "readarr", "whisparr", "unmanic", "tdarr", "handbrake", "makemkv", "duplicati", "restic", "borgmatic", "rclone", "seafile", "owncloud", "collabora-online", "onlyoffice", "gotify", "ntfy", "apprise", "healthchecks", "dozzle", "watchtower", "diun", "cockpit", "webmin", "guacamole", "apache-guacamole"}
