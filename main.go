package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

//go:embed web
var webFS embed.FS

const version = "1.0.0"

var dockerSocket = env("DOCKER_SOCKET", "/var/run/docker.sock")

type App struct {
	store *Store
	auth  *Auth
	icons *Icons
	dir   string
	cache *TTLCache
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	dir := env("DATA_DIR", "./data")
	if err := os.MkdirAll(filepath.Join(dir, "uploads"), 0o755); err != nil {
		log.Fatal(err)
	}
	store, err := LoadStore(filepath.Join(dir, "config.json"))
	if err != nil {
		log.Fatal(err)
	}
	app := &App{store: store, auth: NewAuth(store, env("TRUST_PROXY", "false") == "true"),
		icons: NewIcons(dir), dir: dir, cache: NewTTLCache()}
	app.bootstrapAdmin()
	startSampler()
	srv := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: app.handler(),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second}
	log.Printf("Homeboard %s läuft auf %s (Daten: %s)", version, srv.Addr, dir)
	log.Fatal(srv.ListenAndServe())
}

func (a *App) bootstrapAdmin() {
	u, p := os.Getenv("ADMIN_USER"), os.Getenv("ADMIN_PASSWORD")
	if u == "" || p == "" || len(a.store.Get().Users) > 0 {
		return
	}
	_ = a.store.Update(func(c *Config) error {
		c.Users = append(c.Users, newUser(u, p))
		return nil
	})
	log.Printf("Admin-Benutzer %q aus Umgebungsvariablen angelegt", u)
}

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("GET /api/state", a.apiState)
	mux.HandleFunc("POST /api/setup", a.apiSetup)
	mux.HandleFunc("POST /api/login", a.apiLogin)
	mux.HandleFunc("POST /api/logout", a.apiLogout)
	mux.HandleFunc("GET /api/live", a.viewer(a.apiLive))
	mux.HandleFunc("PUT /api/config", a.admin(a.apiPutConfig))
	mux.HandleFunc("POST /api/widgets/test", a.admin(a.apiWidgetTest))
	mux.HandleFunc("GET /api/icons/search", a.admin(a.apiIconSearch))
	mux.HandleFunc("GET /api/icons/resolve", a.admin(a.apiIconResolve))
	mux.HandleFunc("GET /icons/{name}", a.serveIcon)
	mux.HandleFunc("POST /api/upload", a.admin(a.apiUpload))
	mux.HandleFunc("GET /uploads/{file}", a.serveUpload)
	mux.HandleFunc("GET /api/users", a.admin(a.apiUsers))
	mux.HandleFunc("POST /api/users", a.admin(a.apiUserAdd))
	mux.HandleFunc("DELETE /api/users/{id}", a.admin(a.apiUserDelete))
	mux.HandleFunc("POST /api/users/{id}/password", a.admin(a.apiUserPassword))
	mux.HandleFunc("GET /api/export", a.admin(a.apiExport))
	mux.HandleFunc("POST /api/import", a.admin(a.apiImport))
	sub, _ := fs.Sub(webFS, "web")
	static := http.FileServer(http.FS(sub))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		static.ServeHTTP(w, r)
	}))
	return a.secure(mux)
}

func (a *App) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https: http:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != "GET" && r.Method != "HEAD" {
			if r.Header.Get("X-Requested-With") != "homeboard" {
				writeErr(w, 403, "Ungültige Anfrage")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) admin(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.auth.UserFrom(r) == nil {
			writeErr(w, 401, "Bitte anmelden")
			return
		}
		fn(w, r)
	}
}

func (a *App) viewer(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.store.Get().Settings.PublicView && a.auth.UserFrom(r) == nil {
			writeErr(w, 401, "Bitte anmelden")
			return
		}
		fn(w, r)
	}
}

// ---------- State / Login ----------

type stateResp struct {
	Version    string          `json:"version"`
	NeedsSetup bool            `json:"needsSetup"`
	Authed     bool            `json:"authed"`
	Locked     bool            `json:"locked"`
	User       string          `json:"user,omitempty"`
	Settings   Settings        `json:"settings"`
	Groups     []Group         `json:"groups"`
	Bookmarks  []BookmarkGroup `json:"bookmarks"`
	Info       []InfoWidget    `json:"info"`
	Catalog    []*WidgetDef    `json:"catalog,omitempty"`
}

func (a *App) apiState(w http.ResponseWriter, r *http.Request) {
	cfg := a.store.Get()
	u := a.auth.UserFrom(r)
	s := stateResp{Version: version, NeedsSetup: len(cfg.Users) == 0, Settings: cfg.Settings, Groups: []Group{}, Bookmarks: []BookmarkGroup{}, Info: []InfoWidget{}}
	switch {
	case u != nil:
		s.Authed, s.User = true, u.Username
		s.Groups, s.Bookmarks, s.Info = maskedGroups(cfg.Groups), append([]BookmarkGroup{}, cfg.Bookmarks...), maskedInfo(cfg.Info)
		s.Catalog = catalog()
	case cfg.Settings.PublicView && !s.NeedsSetup:
		s.Groups, s.Bookmarks, s.Info = publicGroups(cfg.Groups), append([]BookmarkGroup{}, cfg.Bookmarks...), publicInfo(cfg.Info)
	default:
		s.Locked = !s.NeedsSetup
	}
	writeJSON(w, 200, s)
}

type cred struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

var userRe = regexp.MustCompile(`^[\p{L}\p{N}._@-]{2,40}$`)

func checkCred(c cred) string {
	if !userRe.MatchString(c.Username) {
		return "Benutzername: 2–40 Zeichen (Buchstaben, Zahlen, . _ - @)"
	}
	if len([]rune(c.Password)) < 8 {
		return "Das Passwort muss mindestens 8 Zeichen lang sein"
	}
	return ""
}

func (a *App) apiSetup(w http.ResponseWriter, r *http.Request) {
	var c cred
	if !readJSON(w, r, &c) {
		return
	}
	if msg := checkCred(c); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	var created User
	err := a.store.Update(func(cfg *Config) error {
		if len(cfg.Users) > 0 {
			return errors.New("Die Einrichtung ist bereits abgeschlossen")
		}
		created = newUser(c.Username, c.Password)
		cfg.Users = append(cfg.Users, created)
		return nil
	})
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	a.auth.SetCookie(w, r, created)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) apiLogin(w http.ResponseWriter, r *http.Request) {
	ip := a.auth.clientIP(r)
	if a.auth.Blocked(ip) {
		writeErr(w, 429, "Zu viele Fehlversuche – bitte eine Minute warten")
		return
	}
	var c cred
	if !readJSON(w, r, &c) {
		return
	}
	var found *User
	for _, u := range a.store.Get().Users {
		if strings.EqualFold(u.Username, c.Username) {
			uu := u
			found = &uu
		}
	}
	ok := false
	if found != nil {
		ok = found.check(c.Password)
	} else {
		dummy := User{Salt: "00", Hash: "00"}
		dummy.check(c.Password) // Zeitverhalten angleichen
	}
	if !ok {
		a.auth.Fail(ip)
		writeErr(w, 401, "Benutzername oder Passwort falsch")
		return
	}
	a.auth.Success(ip)
	a.auth.SetCookie(w, r, *found)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) apiLogout(w http.ResponseWriter, r *http.Request) {
	a.auth.ClearCookie(w, r)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- Live / Config ----------

func (a *App) apiLive(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, a.live(r.Context(), a.store.Get()))
}

func (a *App) apiPutConfig(w http.ResponseWriter, r *http.Request) {
	var in Incoming
	if !readJSON(w, r, &in) {
		return
	}
	a.saveIncoming(w, &in)
}

func (a *App) saveIncoming(w http.ResponseWriter, in *Incoming) {
	var res *Incoming
	err := a.store.Update(func(c *Config) error {
		o, err := buildFromIncoming(in, c)
		if err != nil {
			return err
		}
		res = o
		c.Settings, c.Groups, c.Bookmarks, c.Info = o.Settings, o.Groups, o.Bookmarks, o.Info
		return nil
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	cfg := a.store.Get()
	writeJSON(w, 200, map[string]any{"settings": res.Settings, "groups": maskedGroups(cfg.Groups), "bookmarks": cfg.Bookmarks, "info": maskedInfo(cfg.Info)})
}

type testReq struct {
	ID     string            `json:"id"`
	Type   string            `json:"type"`
	Kind   string            `json:"kind"`
	Config map[string]string `json:"config"`
}

func (a *App) apiWidgetTest(w http.ResponseWriter, r *http.Request) {
	var t testReq
	if !readJSON(w, r, &t) {
		return
	}
	if t.Kind != "info" {
		t.Kind = "service"
	}
	var old map[string]string
	cfg := a.store.Get()
	for _, g := range cfg.Groups {
		for _, s := range g.Services {
			if s.ID == t.ID && s.Widget != nil && s.Widget.Type == t.Type {
				old = s.Widget.Config
			}
		}
	}
	for _, iw := range cfg.Info {
		if iw.ID == t.ID && iw.Type == t.Type {
			old = iw.Config
		}
	}
	c, ok := sanitizeWidgetCfg(t.Type, t.Kind, t.Config, old)
	if !ok || registry[t.Type].Fetch == nil {
		writeErr(w, 400, "Dieses Widget braucht keine Verbindung")
		return
	}
	res := a.runWidget(r.Context(), t.ID, &WidgetCfg{Type: t.Type, Config: c}, 0, true)
	writeJSON(w, 200, res)
}

// ---------- Icons / Upload ----------

func (a *App) apiIconSearch(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"names": a.icons.Search(r.URL.Query().Get("q")), "source": a.icons.source})
}

func (a *App) apiIconResolve(w http.ResponseWriter, r *http.Request) {
	n := normalizeIconName(r.URL.Query().Get("name"))
	if _, _, ok := a.icons.Get(n); !ok {
		writeJSON(w, 200, map[string]any{"ok": false})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "name": n})
}

func (a *App) serveIcon(w http.ResponseWriter, r *http.Request) {
	p, ext, ok := a.icons.Get(r.PathValue("name"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	serveFileWithExt(w, r, p, ext, 86400)
}

var uploadNameRe = regexp.MustCompile(`^[a-f0-9]{8,32}\.[a-z0-9]{2,5}$`)

func (a *App) serveUpload(w http.ResponseWriter, r *http.Request) {
	n := r.PathValue("file")
	if !uploadNameRe.MatchString(n) {
		http.NotFound(w, r)
		return
	}
	ext := n[strings.LastIndex(n, ".")+1:]
	ctype := map[string]string{"png": "image/png", "jpg": "image/jpeg", "gif": "image/gif", "webp": "image/webp", "svg": "image/svg+xml", "ico": "image/x-icon"}[ext]
	if ctype == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(a.dir, "uploads", n))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("Cache-Control", "public, max-age=604800")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

func (a *App) apiUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 6<<20)
	if err := r.ParseMultipartForm(6 << 20); err != nil {
		writeErr(w, 400, "Datei zu groß (max. 5 MB) oder ungültig")
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, "Keine Datei erhalten")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 5<<20+1))
	if err != nil || len(data) == 0 || len(data) > 5<<20 {
		writeErr(w, 400, "Datei leer oder größer als 5 MB")
		return
	}
	ext := ""
	head := strings.ToLower(strings.TrimSpace(string(data[:min(len(data), 512)])))
	switch ct := http.DetectContentType(data); {
	case ct == "image/png":
		ext = "png"
	case ct == "image/jpeg":
		ext = "jpg"
	case ct == "image/gif":
		ext = "gif"
	case ct == "image/webp":
		ext = "webp"
	case ct == "image/x-icon" || ct == "image/vnd.microsoft.icon":
		ext = "ico"
	case strings.Contains(head, "<svg") || (strings.HasPrefix(head, "<?xml") && strings.Contains(strings.ToLower(string(data)), "<svg")):
		ext = "svg"
	}
	if ext == "" {
		writeErr(w, 400, "Nur PNG, JPG, GIF, WebP, SVG oder ICO erlaubt")
		return
	}
	name := newID() + newID()[:4] + "." + ext
	if err := os.WriteFile(filepath.Join(a.dir, "uploads", name), data, 0o644); err != nil {
		writeErr(w, 500, "Speichern fehlgeschlagen")
		return
	}
	writeJSON(w, 200, map[string]string{"path": "/uploads/" + name})
}

// ---------- Benutzer ----------

func (a *App) apiUsers(w http.ResponseWriter, r *http.Request) {
	type uv struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}
	out := []uv{}
	for _, u := range a.store.Get().Users {
		out = append(out, uv{u.ID, u.Username})
	}
	writeJSON(w, 200, out)
}

func (a *App) apiUserAdd(w http.ResponseWriter, r *http.Request) {
	var c cred
	if !readJSON(w, r, &c) {
		return
	}
	if msg := checkCred(c); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	err := a.store.Update(func(cfg *Config) error {
		for _, u := range cfg.Users {
			if strings.EqualFold(u.Username, c.Username) {
				return errors.New("Benutzername existiert bereits")
			}
		}
		cfg.Users = append(cfg.Users, newUser(c.Username, c.Password))
		return nil
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) apiUserDelete(w http.ResponseWriter, r *http.Request) {
	id, me := r.PathValue("id"), a.auth.UserFrom(r)
	err := a.store.Update(func(cfg *Config) error {
		if me != nil && me.ID == id {
			return errors.New("Du kannst dich nicht selbst löschen")
		}
		var keep []User
		for _, u := range cfg.Users {
			if u.ID != id {
				keep = append(keep, u)
			}
		}
		if len(keep) == len(cfg.Users) {
			return errors.New("Benutzer nicht gefunden")
		}
		cfg.Users = keep
		return nil
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) apiUserPassword(w http.ResponseWriter, r *http.Request) {
	var c cred
	if !readJSON(w, r, &c) {
		return
	}
	if len([]rune(c.Password)) < 8 {
		writeErr(w, 400, "Das Passwort muss mindestens 8 Zeichen lang sein")
		return
	}
	id, me := r.PathValue("id"), a.auth.UserFrom(r)
	var updated User
	err := a.store.Update(func(cfg *Config) error {
		for i := range cfg.Users {
			if cfg.Users[i].ID == id {
				nu := newUser(cfg.Users[i].Username, c.Password)
				nu.ID = id
				cfg.Users[i] = nu
				updated = nu
				return nil
			}
		}
		return errors.New("Benutzer nicht gefunden")
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if me != nil && me.ID == id {
		a.auth.SetCookie(w, r, updated)
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- Backup ----------

func (a *App) apiExport(w http.ResponseWriter, r *http.Request) {
	cfg := a.store.Get()
	w.Header().Set("Content-Disposition", `attachment; filename="homeboard-backup.json"`)
	writeJSON(w, 200, Incoming{Settings: cfg.Settings, Groups: cfg.Groups, Bookmarks: cfg.Bookmarks, Info: cfg.Info})
}

func (a *App) apiImport(w http.ResponseWriter, r *http.Request) {
	var in Incoming
	if !readJSON(w, r, &in) {
		return
	}
	// Importierte Konfiguration enthält echte Werte – Platzhalter dürfen nicht auftauchen.
	b, _ := json.Marshal(in)
	if strings.Contains(string(b), keepMarker) {
		writeErr(w, 400, "Ungültiges Backup")
		return
	}
	a.saveIncoming(w, &in)
}
