package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mockServer() *httptest.Server {
	mux := http.NewServeMux()
	js := func(s string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(s)) }
	}
	mux.HandleFunc("/admin/api.php", js(`{"dns_queries_today":12345,"ads_blocked_today":2345,"ads_percentage_today":19.0,"domains_being_blocked":99000}`))
	mux.HandleFunc("/api/auth", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"session":{"valid":true,"sid":"abc"}}`))
	})
	mux.HandleFunc("/api/stats/summary", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("sid") != "abc" {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"queries":{"total":500,"blocked":100,"percent_blocked":20},"gravity":{"domains_being_blocked":1234}}`))
	})
	mux.HandleFunc("/control/stats", func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := r.BasicAuth(); !ok {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"num_dns_queries":1000,"num_blocked_filtering":250,"avg_processing_time":0.0123}`))
	})
	mux.HandleFunc("/api/v3/series", js(`[{},{},{}]`))
	mux.HandleFunc("/api/v3/queue", js(`{"totalRecords":4}`))
	mux.HandleFunc("/api/v3/wanted/missing", js(`{"totalRecords":7}`))
	mux.HandleFunc("/api/status-page/heartbeat/main", js(`{"heartbeatList":{"1":[{"status":1}],"2":[{"status":0}],"3":[{"status":1}]},"uptimeList":{"1_24":1,"2_24":0.5}}`))
	mux.HandleFunc("/custom", js(`{"data":{"users":1234,"disk":{"used":5368709120},"list":[1,2,3],"ok":true}}`))
	mux.HandleFunc("/api/states", js(`[{"entity_id":"light.a","state":"on","attributes":{}},{"entity_id":"sensor.t","state":"21.5","attributes":{"unit_of_measurement":"°C","friendly_name":"Temp"}}]`))
	return httptest.NewServer(mux)
}

func TestWidgets(t *testing.T) {
	ms := mockServer()
	defer ms.Close()
	ctx := context.Background()
	cases := []struct {
		typ  string
		cfg  map[string]string
		want string
	}{
		{"pihole", map[string]string{"url": ms.URL, "version": "5", "key": "x"}, "12.345"},
		{"pihole", map[string]string{"url": ms.URL, "version": "6", "key": "pw"}, "500"},
		{"adguard", map[string]string{"url": ms.URL, "username": "a", "password": "b"}, "25,0 %"},
		{"sonarr", map[string]string{"url": ms.URL, "key": "k"}, "7"},
		{"uptimekuma", map[string]string{"url": ms.URL, "slug": "main"}, "75,0 %"},
		{"customapi", map[string]string{"url": ms.URL + "/custom", "mappings": "Benutzer | data.users | number\nDisk | data.disk.used | bytes\nListe | data.list | count\nOK | data.ok | bool"}, "5,0 GB"},
		{"homeassistant", map[string]string{"url": ms.URL, "key": "t", "entities": "sensor.t | Wohnzimmer\nlight.zz"}, "21.5 °C"},
	}
	for _, c := range cases {
		st, err := registry[c.typ].Fetch(ctx, c.cfg)
		if err != nil {
			t.Fatalf("%s: %v", c.typ, err)
		}
		b, _ := json.Marshal(st)
		if !strings.Contains(string(b), c.want) {
			t.Errorf("%s: erwartet %q in %s", c.typ, c.want, b)
		}
	}
	if _, err := registry["adguard"].Fetch(ctx, map[string]string{"url": ms.URL}); err == nil {
		t.Error("adguard ohne Login sollte fehlschlagen")
	}
}

func TestFormat(t *testing.T) {
	if fmtNum(1234567) != "1.234.567" || fmtBytes(1536) != "1,5 KB" || fmtDur(90061) != "1 T 1 Std" {
		t.Fatal(fmtNum(1234567), fmtBytes(1536), fmtDur(90061))
	}
}

type client struct {
	t  *testing.T
	c  *http.Client
	ts *httptest.Server
}

func (c *client) do(method, path string, body any) (int, map[string]any, []byte) {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, c.ts.URL+path, rd)
	req.Header.Set("X-Requested-With", "homeboard")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	buf.ReadFrom(resp.Body)
	var m map[string]any
	json.Unmarshal(buf.Bytes(), &m)
	return resp.StatusCode, m, buf.Bytes()
}

func TestFlow(t *testing.T) {
	dir := t.TempDir()
	st, err := LoadStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, "uploads"), 0o755)
	app := &App{store: st, auth: NewAuth(st, false), icons: &Icons{dir: dir, neg: map[string]time.Time{}, byName: map[string]*iconEntry{}, client: &http.Client{Timeout: time.Second}}, dir: dir, cache: NewTTLCache()}
	app.icons.setList(builtinIcons(), "builtin")
	ts := httptest.NewServer(app.handler())
	defer ts.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{t, &http.Client{Jar: jar}, ts}
	ms := mockServer()
	defer ms.Close()

	// CSRF-Schutz
	req, _ := http.NewRequest("POST", ts.URL+"/api/login", strings.NewReader("{}"))
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != 403 {
		t.Fatalf("CSRF: %d", resp.StatusCode)
	}

	code, m, _ := c.do("GET", "/api/state", nil)
	if code != 200 || m["needsSetup"] != true {
		t.Fatal("setup erwartet", m)
	}
	if code, _, _ = c.do("POST", "/api/setup", cred{"admin", "kurz"}); code != 400 {
		t.Fatal("kurzes Passwort muss abgelehnt werden")
	}
	if code, _, _ = c.do("POST", "/api/setup", cred{"admin", "geheim1234"}); code != 200 {
		t.Fatal("setup", code)
	}
	if code, _, _ = c.do("POST", "/api/setup", cred{"x2", "geheim1234"}); code != 409 {
		t.Fatal("zweites Setup muss scheitern")
	}

	cfg := map[string]any{
		"settings": defaultSettings(),
		"groups": []any{map[string]any{"name": "Netz", "services": []any{
			map[string]any{"name": "Pi-hole", "href": ms.URL, "icon": map[string]string{"type": "dashboard", "value": "Pi Hole"},
				"status": map[string]any{"enabled": true},
				"widget": map[string]any{"type": "pihole", "config": map[string]string{"url": ms.URL, "version": "5", "key": "geheim-token"}}},
		}}},
		"bookmarks": []any{}, "info": []any{map[string]any{"type": "resources", "config": map[string]string{}}},
	}
	if code, _, b := c.do("PUT", "/api/config", cfg); code != 200 {
		t.Fatal("config", code, string(b))
	}
	bad := map[string]any{"settings": defaultSettings(), "groups": []any{map[string]any{"name": "x", "services": []any{map[string]any{"name": "evil", "href": "javascript:alert(1)"}}}}}
	if code, _, _ := c.do("PUT", "/api/config", bad); code != 400 {
		t.Fatal("javascript:-URL muss abgelehnt werden")
	}

	// Admin sieht Platzhalter, nie das Geheimnis
	_, _, raw := c.do("GET", "/api/state", nil)
	if strings.Contains(string(raw), "geheim-token") || !strings.Contains(string(raw), keepMarker) {
		t.Fatal("Geheimnis darf nicht ausgeliefert werden:", string(raw))
	}
	var sr stateResp
	json.Unmarshal(raw, &sr)
	svc := sr.Groups[0].Services[0]
	if svc.Icon.Value != "pi-hole" {
		t.Fatal("Icon-Name nicht normalisiert:", svc.Icon.Value)
	}
	// erneutes Speichern mit Platzhalter behält das Geheimnis
	cfg["groups"] = sr.Groups
	if code, _, _ := c.do("PUT", "/api/config", cfg); code != 200 {
		t.Fatal("resave")
	}
	if app.store.Get().Groups[0].Services[0].Widget.Config["key"] != "geheim-token" {
		t.Fatal("Geheimnis verloren")
	}
	// Live
	_, m, _ = c.do("GET", "/api/live", nil)
	w := m["widgets"].(map[string]any)[svc.ID].(map[string]any)
	if w["stats"] == nil {
		t.Fatal("Widget-Daten fehlen", m)
	}
	if m["status"].(map[string]any)[svc.ID].(map[string]any)["state"] != "up" {
		t.Fatal("Status sollte up sein", m["status"])
	}
	// Widget-Test mit Platzhalter
	code, m, _ = c.do("POST", "/api/widgets/test", map[string]any{"id": svc.ID, "type": "pihole", "config": map[string]string{"url": ms.URL, "version": "5", "key": keepMarker}})
	if code != 200 || m["stats"] == nil {
		t.Fatal("test", m)
	}

	// Besucher ohne Login: keine Konfig / keine Secrets
	anon := &client{t, &http.Client{}, ts}
	_, _, raw = anon.do("GET", "/api/state", nil)
	if strings.Contains(string(raw), "geheim") || strings.Contains(string(raw), keepMarker) || strings.Contains(string(raw), "catalog") {
		t.Fatal("öffentliche Ansicht leakt:", string(raw))
	}
	if code, _, _ = anon.do("PUT", "/api/config", cfg); code != 401 {
		t.Fatal("anon PUT muss 401 liefern")
	}
	// Nicht-öffentlich
	s := defaultSettings()
	s.PublicView = false
	cfg["settings"] = s
	c.do("PUT", "/api/config", cfg)
	_, m, _ = anon.do("GET", "/api/state", nil)
	if m["locked"] != true || len(m["groups"].([]any)) != 0 {
		t.Fatal("locked erwartet", m)
	}
	if code, _, _ = anon.do("GET", "/api/live", nil); code != 401 {
		t.Fatal("live muss gesperrt sein")
	}
	// Login falsch / richtig
	if code, _, _ = anon.do("POST", "/api/login", cred{"admin", "falsch"}); code != 401 {
		t.Fatal("falsches Passwort")
	}
	if code, _, _ = anon.do("POST", "/api/login", cred{"ADMIN", "geheim1234"}); code != 200 {
		t.Fatal("login")
	}
	// Upload
	var body bytes.Buffer
	body.WriteString("--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.svg\"\r\nContent-Type: image/svg+xml\r\n\r\n<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>\r\n--b--\r\n")
	rq, _ := http.NewRequest("POST", ts.URL+"/api/upload", &body)
	rq.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	rq.Header.Set("X-Requested-With", "homeboard")
	rs, _ := c.c.Do(rq)
	var up map[string]string
	json.NewDecoder(rs.Body).Decode(&up)
	if !strings.HasPrefix(up["path"], "/uploads/") {
		t.Fatal("upload", up)
	}
	g, _ := http.Get(ts.URL + up["path"])
	if !strings.Contains(g.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatal("SVG ohne Sandbox-CSP")
	}
	// Icon-Suche
	_, _, raw = c.do("GET", "/api/icons/search?q=port", nil)
	if !strings.Contains(string(raw), "portainer") {
		t.Fatal("Suche:", string(raw))
	}
	// Benutzer
	if code, _, _ = c.do("POST", "/api/users", cred{"zweiter", "passwort123"}); code != 200 {
		t.Fatal("user add")
	}
	// Export / Import
	code, _, raw = c.do("GET", "/api/export", nil)
	var exp Incoming
	json.Unmarshal(raw, &exp)
	if code != 200 || exp.Groups[0].Services[0].Widget.Config["key"] != "geheim-token" {
		t.Fatal("export")
	}
	if code, _, _ = c.do("POST", "/api/import", exp); code != 200 {
		t.Fatal("import")
	}
}
