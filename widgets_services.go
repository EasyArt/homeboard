package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

func init() {
	// ---------- DNS / Netzwerk ----------
	reg(&WidgetDef{Type: "pihole", Name: "Pi-hole", Group: "Netzwerk", Kind: "service",
		Desc: "Anfragen, Blockrate und Blocklisten (v5 und v6)",
		Fields: []Field{fURL("http://pi.hole"),
			{Key: "version", Label: "Version", Type: "select", Default: "6", Options: []Option{{"6", "Pi-hole v6"}, {"5", "Pi-hole v5"}}},
			{Key: "key", Label: "Passwort (v6) / API-Token (v5)", Type: "password", Secret: true, Help: "Bei v6 das Web-Passwort, bei v5 der API-Token. Leer lassen, falls keins gesetzt ist."},
			fInsecure()},
		Fetch: fetchPihole})

	reg(&WidgetDef{Type: "adguard", Name: "AdGuard Home", Group: "Netzwerk", Kind: "service",
		Desc: "DNS-Anfragen, Blockrate, Antwortzeit",
		Fields: []Field{fURL("http://adguard:3000"),
			{Key: "username", Label: "Benutzername", Type: "text"},
			{Key: "password", Label: "Passwort", Type: "password", Secret: true}, fInsecure()},
		Fetch: fetchAdguard})

	reg(&WidgetDef{Type: "traefik", Name: "Traefik", Group: "Netzwerk", Kind: "service",
		Desc: "Router, Services und Middlewares",
		Fields: []Field{fURL("http://traefik:8080"),
			{Key: "username", Label: "Benutzername (optional)", Type: "text"},
			{Key: "password", Label: "Passwort (optional)", Type: "password", Secret: true}, fInsecure()},
		Fetch: fetchTraefik})

	reg(&WidgetDef{Type: "npm", Name: "Nginx Proxy Manager", Group: "Netzwerk", Kind: "service",
		Desc: "Proxy-Hosts und Zertifikate",
		Fields: []Field{fURL("http://npm:81"),
			{Key: "username", Label: "E-Mail", Type: "text", Required: true},
			{Key: "password", Label: "Passwort", Type: "password", Secret: true, Required: true}, fInsecure()},
		Fetch: fetchNPM})

	// ---------- Medien ----------
	reg(&WidgetDef{Type: "sonarr", Name: "Sonarr", Group: "Medien", Kind: "service", Desc: "Serien, Warteschlange, fehlende Episoden",
		Fields: []Field{fURL("http://sonarr:8989"), fSecret("key", "API-Key", "Einstellungen → Allgemein"), fInsecure()},
		Fetch:  arrFetch("v3", "series", "Serien")})
	reg(&WidgetDef{Type: "radarr", Name: "Radarr", Group: "Medien", Kind: "service", Desc: "Filme, Warteschlange, fehlende Filme",
		Fields: []Field{fURL("http://radarr:7878"), fSecret("key", "API-Key", "Einstellungen → Allgemein"), fInsecure()},
		Fetch:  arrFetch("v3", "movie", "Filme")})
	reg(&WidgetDef{Type: "lidarr", Name: "Lidarr", Group: "Medien", Kind: "service", Desc: "Künstler, Warteschlange, fehlende Alben",
		Fields: []Field{fURL("http://lidarr:8686"), fSecret("key", "API-Key", "Einstellungen → Allgemein"), fInsecure()},
		Fetch:  arrFetch("v1", "artist", "Künstler")})
	reg(&WidgetDef{Type: "prowlarr", Name: "Prowlarr", Group: "Medien", Kind: "service", Desc: "Indexer-Übersicht",
		Fields: []Field{fURL("http://prowlarr:9696"), fSecret("key", "API-Key", "Einstellungen → Allgemein"), fInsecure()},
		Fetch:  fetchProwlarr})

	reg(&WidgetDef{Type: "jellyfin", Name: "Jellyfin / Emby", Group: "Medien", Kind: "service", Desc: "Streams und Bibliothek",
		Fields: []Field{fURL("http://jellyfin:8096"), fSecret("key", "API-Key", "Dashboard → API-Schlüssel"), fInsecure()},
		Fetch:  fetchJellyfin})
	reg(&WidgetDef{Type: "plex", Name: "Plex", Group: "Medien", Kind: "service", Desc: "Aktive Streams und Bibliothek",
		Fields: []Field{fURL("http://plex:32400"), fSecret("key", "X-Plex-Token", ""), fInsecure()},
		Fetch:  fetchPlex})
	reg(&WidgetDef{Type: "overseerr", Name: "Overseerr / Jellyseerr", Group: "Medien", Kind: "service", Desc: "Anfragen (offen, genehmigt, verfügbar)",
		Fields: []Field{fURL("http://overseerr:5055"), fSecret("key", "API-Key", "Einstellungen → Allgemein"), fInsecure()},
		Fetch:  fetchOverseerr})
	reg(&WidgetDef{Type: "qbittorrent", Name: "qBittorrent", Group: "Medien", Kind: "service", Desc: "Geschwindigkeit und Torrents",
		Fields: []Field{fURL("http://qbittorrent:8080"),
			{Key: "username", Label: "Benutzername", Type: "text"},
			{Key: "password", Label: "Passwort", Type: "password", Secret: true}, fInsecure()},
		Fetch: fetchQbit})

	// ---------- Infrastruktur ----------
	reg(&WidgetDef{Type: "docker", Name: "Docker (lokal)", Group: "Infrastruktur", Kind: "service", Desc: "Container-Status über den Docker-Socket",
		Fields: []Field{{Key: "socket", Label: "Socket-Pfad", Type: "text", Default: "/var/run/docker.sock", Placeholder: "/var/run/docker.sock", Help: "Socket muss in den Container gemountet sein"}},
		Fetch:  fetchDocker})
	reg(&WidgetDef{Type: "portainer", Name: "Portainer", Group: "Infrastruktur", Kind: "service", Desc: "Container laufend/gestoppt",
		Fields: []Field{fURL("http://portainer:9000"), fSecret("key", "API-Token", "Mein Konto → Zugriffstoken"),
			{Key: "env", Label: "Umgebungs-ID (optional)", Type: "number", Help: "Leer = alle Umgebungen zusammen"}, fInsecure()},
		Fetch: fetchPortainer})
	reg(&WidgetDef{Type: "dockhand", Name: "Dockhand", Group: "Infrastruktur", Kind: "service", Desc: "Container laufend/gestoppt (per API-Token)",
		Fields: []Field{fURL("http://dockhand:3000"),
			fSecret("key", "API-Token", "In Dockhand erzeugter API-Token"),
			{Key: "env", Label: "Umgebungs-ID", Type: "number", Default: "1", Help: "Standard 1 = lokale Docker-Umgebung"}, fInsecure()},
		Fetch: fetchDockhand})
	reg(&WidgetDef{Type: "proxmox", Name: "Proxmox VE", Group: "Infrastruktur", Kind: "service", Desc: "VMs, Container, CPU und RAM",
		Fields: []Field{fURL("https://pve:8006"),
			{Key: "tokenid", Label: "API-Token-ID", Type: "text", Required: true, Placeholder: "user@pam!homeboard"},
			fSecret("tokensecret", "API-Token-Secret", ""), fInsecure()},
		Fetch: fetchProxmox})
	reg(&WidgetDef{Type: "uptimekuma", Name: "Uptime Kuma", Group: "Infrastruktur", Kind: "service", Desc: "Monitore einer öffentlichen Status-Seite",
		Fields: []Field{fURL("http://kuma:3001"), {Key: "slug", Label: "Status-Seiten-Slug", Type: "text", Required: true, Placeholder: "default"}, fInsecure()},
		Fetch:  fetchKuma})
	reg(&WidgetDef{Type: "glances", Name: "Glances", Group: "Infrastruktur", Kind: "service", Desc: "CPU, RAM, Swap",
		Fields: []Field{fURL("http://glances:61208"),
			{Key: "version", Label: "API-Version", Type: "select", Default: "4", Options: []Option{{"4", "Glances 4"}, {"3", "Glances 3"}}}, fInsecure()},
		Fetch: fetchGlances})
	reg(&WidgetDef{Type: "nextcloud", Name: "Nextcloud", Group: "Infrastruktur", Kind: "service", Desc: "Benutzer, Dateien, freier Speicher",
		Fields: []Field{fURL("https://cloud.example.com"),
			{Key: "username", Label: "Benutzername", Type: "text", Required: true},
			{Key: "password", Label: "App-Passwort", Type: "password", Secret: true, Required: true, Help: "Erfordert die App „Serverinfo“ (Admin-Konto)"}, fInsecure()},
		Fetch: fetchNextcloud})
	reg(&WidgetDef{Type: "homeassistant", Name: "Home Assistant", Group: "Infrastruktur", Kind: "service", Desc: "Entitäten und Zustände",
		Fields: []Field{fURL("http://homeassistant:8123"), fSecret("key", "Long-Lived Access Token", "Profil → Sicherheit"),
			{Key: "entities", Label: "Entitäten (optional)", Type: "textarea", Placeholder: "sensor.wohnzimmer_temperatur | Wohnzimmer\nlight.flur", Help: "Eine pro Zeile: entity_id | Beschriftung. Leer = Übersicht."}, fInsecure()},
		Fetch: fetchHA})

	// ---------- Universell ----------
	reg(&WidgetDef{Type: "customapi", Name: "Eigene API (JSON)", Group: "Universell", Kind: "service",
		Desc: "Beliebige JSON-API abfragen und Werte anzeigen",
		Fields: []Field{fURL("https://api.example.com/stats"),
			{Key: "method", Label: "Methode", Type: "select", Default: "GET", Options: []Option{{"GET", "GET"}, {"POST", "POST"}}},
			{Key: "headers", Label: "Header (optional)", Type: "textarea", Secret: true, Placeholder: "Authorization: Bearer abc\nX-Api-Key: xyz", Help: "Eine Zeile pro Header"},
			{Key: "body", Label: "Body (POST)", Type: "textarea"},
			{Key: "mappings", Label: "Werte", Type: "textarea", Required: true, Placeholder: "Benutzer | data.users | number\nSpeicher | disk.used | bytes\nStatus | status", Help: "Zeile: Beschriftung | JSON-Pfad | Format. Formate: text, number, percent, bytes, rate, duration, count, bool"},
			fInsecure()},
		Fetch: fetchCustom})
}

// ---------- Pi-hole ----------

func fetchPihole(ctx context.Context, c map[string]string) ([]Stat, error) {
	base, err := baseURL(c)
	if err != nil {
		return nil, err
	}
	cl := httpClient(c["insecure"] == "true")
	if c["version"] == "5" {
		v, err := getJSON(ctx, cl, "GET", base+"/admin/api.php?summaryRaw&auth="+url.QueryEscape(c["key"]), nil, nil)
		if err != nil {
			return nil, err
		}
		if _, ok := v.(map[string]any); !ok {
			return nil, fmt.Errorf("Unerwartete Antwort – API-Token prüfen")
		}
		return []Stat{
			{Label: "Anfragen", Value: fmtNum(nf(jpath(v, "dns_queries_today")))},
			{Label: "Blockiert", Value: fmtNum(nf(jpath(v, "ads_blocked_today")))},
			{Label: "Blockrate", Value: fmtPct(nf(jpath(v, "ads_percentage_today")))},
			{Label: "Gravity", Value: fmtCompact(nf(jpath(v, "domains_being_blocked")))},
		}, nil
	}
	hdr := map[string]string{"Content-Type": "application/json"}
	body, _ := json.Marshal(map[string]string{"password": c["key"]})
	a, err := getJSON(ctx, cl, "POST", base+"/api/auth", hdr, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	sid := str(jpath(a, "session.sid"))
	h2 := map[string]string{}
	if sid != "" {
		h2["sid"] = sid
		defer func() { _, _, _ = doRaw(context.Background(), cl, "DELETE", base+"/api/auth", h2, nil) }()
	} else if v := jpath(a, "session.valid"); v == false {
		return nil, fmt.Errorf("Anmeldung fehlgeschlagen – Passwort prüfen")
	}
	v, err := getJSON(ctx, cl, "GET", base+"/api/stats/summary", h2, nil)
	if err != nil {
		return nil, err
	}
	return []Stat{
		{Label: "Anfragen", Value: fmtNum(nf(jpath(v, "queries.total")))},
		{Label: "Blockiert", Value: fmtNum(nf(jpath(v, "queries.blocked")))},
		{Label: "Blockrate", Value: fmtPct(nf(jpath(v, "queries.percent_blocked")))},
		{Label: "Gravity", Value: fmtCompact(nf(jpath(v, "gravity.domains_being_blocked")))},
	}, nil
}

func basicHdr(u, p string) map[string]string {
	if u == "" && p == "" {
		return nil
	}
	return map[string]string{"Authorization": "Basic " + b64(u+":"+p)}
}

func fetchAdguard(ctx context.Context, c map[string]string) ([]Stat, error) {
	v, err := get(ctx, c, "/control/stats", basicHdr(c["username"], c["password"]))
	if err != nil {
		return nil, err
	}
	q, bl := nf(jpath(v, "num_dns_queries")), nf(jpath(v, "num_blocked_filtering"))
	rate := 0.0
	if q > 0 {
		rate = bl / q * 100
	}
	return []Stat{
		{Label: "Anfragen", Value: fmtNum(q)},
		{Label: "Blockiert", Value: fmtNum(bl)},
		{Label: "Blockrate", Value: fmtPct(rate)},
		{Label: "Ø Antwort", Value: fmtDec(nf(jpath(v, "avg_processing_time"))*1000, 0) + " ms"},
	}, nil
}

func fetchTraefik(ctx context.Context, c map[string]string) ([]Stat, error) {
	v, err := get(ctx, c, "/api/overview", basicHdr(c["username"], c["password"]))
	if err != nil {
		return nil, err
	}
	return []Stat{
		{Label: "Router", Value: fmtNum(nf(jpath(v, "http.routers.total")))},
		{Label: "Services", Value: fmtNum(nf(jpath(v, "http.services.total")))},
		{Label: "Middlewares", Value: fmtNum(nf(jpath(v, "http.middlewares.total")))},
	}, nil
}

func fetchNPM(ctx context.Context, c map[string]string) ([]Stat, error) {
	base, err := baseURL(c)
	if err != nil {
		return nil, err
	}
	cl := httpClient(c["insecure"] == "true")
	body, _ := json.Marshal(map[string]string{"identity": c["username"], "secret": c["password"]})
	t, err := getJSON(ctx, cl, "POST", base+"/api/tokens", map[string]string{"Content-Type": "application/json"}, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	h := map[string]string{"Authorization": "Bearer " + str(jpath(t, "token"))}
	hosts, err := getJSON(ctx, cl, "GET", base+"/api/nginx/proxy-hosts", h, nil)
	if err != nil {
		return nil, err
	}
	enabled := 0
	if arr, ok := hosts.([]any); ok {
		for _, x := range arr {
			if e := jpath(x, "enabled"); e == true || nf(e) == 1 {
				enabled++
			}
		}
	}
	certs, _ := getJSON(ctx, cl, "GET", base+"/api/nginx/certificates", h, nil)
	return []Stat{
		{Label: "Aktiv", Value: fmtNum(float64(enabled))},
		{Label: "Hosts", Value: fmtNum(float64(count(hosts)))},
		{Label: "Zertifikate", Value: fmtNum(float64(count(certs)))},
	}, nil
}

// ---------- *arr ----------

func arrFetch(api, lib, libLabel string) FetchFn {
	return func(ctx context.Context, c map[string]string) ([]Stat, error) {
		h := map[string]string{"X-Api-Key": c["key"]}
		l, err := get(ctx, c, "/api/"+api+"/"+lib, h)
		if err != nil {
			return nil, err
		}
		q, err := get(ctx, c, "/api/"+api+"/queue?pageSize=1", h)
		if err != nil {
			return nil, err
		}
		m, err := get(ctx, c, "/api/"+api+"/wanted/missing?pageSize=1", h)
		if err != nil {
			return nil, err
		}
		return []Stat{
			{Label: libLabel, Value: fmtNum(float64(count(l)))},
			{Label: "Warteschlange", Value: fmtNum(nf(jpath(q, "totalRecords")))},
			{Label: "Fehlend", Value: fmtNum(nf(jpath(m, "totalRecords")))},
		}, nil
	}
}

func fetchProwlarr(ctx context.Context, c map[string]string) ([]Stat, error) {
	v, err := get(ctx, c, "/api/v1/indexer", map[string]string{"X-Api-Key": c["key"]})
	if err != nil {
		return nil, err
	}
	on := 0
	if arr, ok := v.([]any); ok {
		for _, x := range arr {
			if jpath(x, "enable") == true {
				on++
			}
		}
	}
	return []Stat{{Label: "Indexer", Value: fmtNum(float64(count(v)))}, {Label: "Aktiv", Value: fmtNum(float64(on))}}, nil
}

func fetchJellyfin(ctx context.Context, c map[string]string) ([]Stat, error) {
	h := map[string]string{"X-Emby-Token": c["key"]}
	cnt, err := get(ctx, c, "/Items/Counts", h)
	if err != nil {
		return nil, err
	}
	streams := 0
	if s, err := get(ctx, c, "/Sessions", h); err == nil {
		if arr, ok := s.([]any); ok {
			for _, x := range arr {
				if jpath(x, "NowPlayingItem") != nil {
					streams++
				}
			}
		}
	}
	return []Stat{
		{Label: "Streams", Value: fmtNum(float64(streams))},
		{Label: "Filme", Value: fmtNum(nf(jpath(cnt, "MovieCount")))},
		{Label: "Serien", Value: fmtNum(nf(jpath(cnt, "SeriesCount")))},
		{Label: "Episoden", Value: fmtNum(nf(jpath(cnt, "EpisodeCount")))},
	}, nil
}

func fetchPlex(ctx context.Context, c map[string]string) ([]Stat, error) {
	h := map[string]string{"X-Plex-Token": c["key"]}
	s, err := get(ctx, c, "/status/sessions", h)
	if err != nil {
		return nil, err
	}
	secs, err := get(ctx, c, "/library/sections", h)
	if err != nil {
		return nil, err
	}
	var movies, shows float64
	if dirs, ok := jpath(secs, "MediaContainer.Directory").([]any); ok {
		for _, d := range dirs {
			t, k := str(jpath(d, "type")), str(jpath(d, "key"))
			if (t != "movie" && t != "show") || k == "" {
				continue
			}
			h2 := map[string]string{"X-Plex-Token": c["key"], "X-Plex-Container-Start": "0", "X-Plex-Container-Size": "0"}
			r, err := get(ctx, c, "/library/sections/"+url.PathEscape(k)+"/all", h2)
			if err != nil {
				continue
			}
			if t == "movie" {
				movies += nf(jpath(r, "MediaContainer.totalSize"))
			} else {
				shows += nf(jpath(r, "MediaContainer.totalSize"))
			}
		}
	}
	return []Stat{
		{Label: "Streams", Value: fmtNum(nf(jpath(s, "MediaContainer.size")))},
		{Label: "Filme", Value: fmtNum(movies)},
		{Label: "Serien", Value: fmtNum(shows)},
	}, nil
}

func fetchOverseerr(ctx context.Context, c map[string]string) ([]Stat, error) {
	v, err := get(ctx, c, "/api/v1/request/count", map[string]string{"X-Api-Key": c["key"]})
	if err != nil {
		return nil, err
	}
	return []Stat{
		{Label: "Offen", Value: fmtNum(nf(jpath(v, "pending")))},
		{Label: "Genehmigt", Value: fmtNum(nf(jpath(v, "approved")))},
		{Label: "In Arbeit", Value: fmtNum(nf(jpath(v, "processing")))},
		{Label: "Verfügbar", Value: fmtNum(nf(jpath(v, "available")))},
	}, nil
}

func fetchQbit(ctx context.Context, c map[string]string) ([]Stat, error) {
	base, err := baseURL(c)
	if err != nil {
		return nil, err
	}
	cl := newJarClient(c["insecure"] == "true")
	form := url.Values{"username": {c["username"]}, "password": {c["password"]}}.Encode()
	data, code, err := doRaw(ctx, cl, "POST", base+"/api/v2/auth/login",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Referer": base}, strings.NewReader(form))
	if err != nil {
		return nil, err
	}
	if code != 200 || strings.Contains(string(data), "Fails") {
		return nil, fmt.Errorf("Anmeldung fehlgeschlagen")
	}
	info, err := getJSON(ctx, cl, "GET", base+"/api/v2/transfer/info", map[string]string{"Referer": base}, nil)
	if err != nil {
		return nil, err
	}
	tors, _ := getJSON(ctx, cl, "GET", base+"/api/v2/torrents/info", map[string]string{"Referer": base}, nil)
	active := 0
	if arr, ok := tors.([]any); ok {
		for _, t := range arr {
			switch str(jpath(t, "state")) {
			case "downloading", "forcedDL", "metaDL", "stalledDL":
				active++
			}
		}
	}
	return []Stat{
		{Label: "Download", Value: fmtBytes(nf(jpath(info, "dl_info_speed"))) + "/s"},
		{Label: "Upload", Value: fmtBytes(nf(jpath(info, "up_info_speed"))) + "/s"},
		{Label: "Lädt", Value: fmtNum(float64(active))},
		{Label: "Torrents", Value: fmtNum(float64(count(tors)))},
	}, nil
}

// ---------- Docker ----------

func dockerHTTP(sock string) *http.Client {
	return &http.Client{Timeout: 5 * 1e9, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		}}}
}

func fetchDocker(ctx context.Context, c map[string]string) ([]Stat, error) {
	sock := c["socket"]
	if sock == "" {
		sock = "/var/run/docker.sock"
	}
	v, err := getJSON(ctx, dockerHTTP(sock), "GET", "http://docker/containers/json?all=1", nil, nil)
	if err != nil {
		return nil, fmt.Errorf("Docker-Socket nicht erreichbar (%v)", err)
	}
	var run, stop, bad float64
	if arr, ok := v.([]any); ok {
		for _, x := range arr {
			if str(jpath(x, "State")) == "running" {
				run++
				if strings.Contains(str(jpath(x, "Status")), "unhealthy") {
					bad++
				}
			} else {
				stop++
			}
		}
	}
	out := []Stat{{Label: "Läuft", Value: fmtNum(run)}, {Label: "Gestoppt", Value: fmtNum(stop)}}
	if bad > 0 {
		out = append(out, Stat{Label: "Unhealthy", Value: fmtNum(bad), Tone: "bad"})
	}
	return out, nil
}

func fetchPortainer(ctx context.Context, c map[string]string) ([]Stat, error) {
	h := map[string]string{"X-API-Key": c["key"]}
	if env := strings.TrimSpace(c["env"]); env != "" {
		v, err := get(ctx, c, "/api/endpoints/"+url.PathEscape(env)+"/docker/containers/json?all=1", h)
		if err != nil {
			return nil, err
		}
		var run, stop float64
		if arr, ok := v.([]any); ok {
			for _, x := range arr {
				if str(jpath(x, "State")) == "running" {
					run++
				} else {
					stop++
				}
			}
		}
		return []Stat{{Label: "Läuft", Value: fmtNum(run)}, {Label: "Gestoppt", Value: fmtNum(stop)}, {Label: "Gesamt", Value: fmtNum(run + stop)}}, nil
	}
	v, err := get(ctx, c, "/api/endpoints", h)
	if err != nil {
		return nil, err
	}
	var run, stop float64
	if arr, ok := v.([]any); ok {
		for _, e := range arr {
			run += nf(jpath(e, "Snapshots.0.RunningContainerCount"))
			stop += nf(jpath(e, "Snapshots.0.StoppedContainerCount"))
		}
	}
	return []Stat{{Label: "Läuft", Value: fmtNum(run)}, {Label: "Gestoppt", Value: fmtNum(stop)}, {Label: "Gesamt", Value: fmtNum(run + stop)}}, nil
}

// fetchDockhand zählt die Container über die Dockhand-API (Authentifizierung per API-Token).
func fetchDockhand(ctx context.Context, c map[string]string) ([]Stat, error) {
	base, err := baseURL(c)
	if err != nil {
		return nil, err
	}
	cl := httpClient(c["insecure"] == "true")
	hdr := map[string]string{}
	if tok := strings.TrimSpace(c["key"]); tok != "" {
		hdr["Authorization"] = "Bearer " + tok
		hdr["X-API-Key"] = tok
	}
	env := strings.TrimSpace(c["env"])
	if env == "" {
		env = "1"
	}
	v, err := getJSON(ctx, cl, "GET", base+"/api/containers?env="+url.QueryEscape(env), hdr, nil)
	if err != nil {
		return nil, err
	}
	arr, ok := v.([]any)
	if !ok {
		arr, _ = jpath(v, "containers").([]any)
	}
	var run, stop, bad float64
	for _, x := range arr {
		st := strings.ToLower(str(jpath(x, "state")))
		if st == "" {
			st = strings.ToLower(str(jpath(x, "State")))
		}
		switch {
		case st == "running":
			run++
		default:
			stop++
		}
		if h := strings.ToLower(str(jpath(x, "health"))); h == "unhealthy" {
			bad++
		}
	}
	out := []Stat{{Label: "Läuft", Value: fmtNum(run)}, {Label: "Gestoppt", Value: fmtNum(stop)}, {Label: "Gesamt", Value: fmtNum(run + stop)}}
	if bad > 0 {
		out = append(out, Stat{Label: "Unhealthy", Value: fmtNum(bad), Tone: "bad"})
	}
	return out, nil
}

func fetchProxmox(ctx context.Context, c map[string]string) ([]Stat, error) {
	h := map[string]string{"Authorization": "PVEAPIToken=" + c["tokenid"] + "=" + c["tokensecret"]}
	v, err := get(ctx, c, "/api2/json/cluster/resources", h)
	if err != nil {
		return nil, err
	}
	var vmRun, vmAll, ctRun, ctAll, cpuSum, nodes, mem, maxmem float64
	if arr, ok := jpath(v, "data").([]any); ok {
		for _, r := range arr {
			running := str(jpath(r, "status")) == "running"
			switch str(jpath(r, "type")) {
			case "qemu":
				vmAll++
				if running {
					vmRun++
				}
			case "lxc":
				ctAll++
				if running {
					ctRun++
				}
			case "node":
				if str(jpath(r, "status")) == "online" {
					nodes++
					cpuSum += nf(jpath(r, "cpu"))
					mem += nf(jpath(r, "mem"))
					maxmem += nf(jpath(r, "maxmem"))
				}
			}
		}
	}
	cpu, ram := 0.0, 0.0
	if nodes > 0 {
		cpu = cpuSum / nodes * 100
	}
	if maxmem > 0 {
		ram = mem / maxmem * 100
	}
	return []Stat{
		{Label: "VMs", Value: fmt.Sprintf("%.0f / %.0f", vmRun, vmAll)},
		{Label: "LXC", Value: fmt.Sprintf("%.0f / %.0f", ctRun, ctAll)},
		{Label: "CPU", Value: fmtPct(cpu), Pct: pctPtr(cpu), Tone: tone(cpu, 70, 90)},
		{Label: "RAM", Value: fmtPct(ram), Pct: pctPtr(ram), Tone: tone(ram, 80, 92)},
	}, nil
}

func fetchKuma(ctx context.Context, c map[string]string) ([]Stat, error) {
	slug := url.PathEscape(strings.TrimSpace(c["slug"]))
	if slug == "" {
		return nil, fmt.Errorf("Slug fehlt")
	}
	v, err := get(ctx, c, "/api/status-page/heartbeat/"+slug, nil)
	if err != nil {
		return nil, err
	}
	var up, down, other float64
	if m, ok := jpath(v, "heartbeatList").(map[string]any); ok {
		for _, list := range m {
			arr, _ := list.([]any)
			if len(arr) == 0 {
				continue
			}
			switch int(nf(jpath(arr[len(arr)-1], "status"))) {
			case 1:
				up++
			case 0:
				down++
			default:
				other++
			}
		}
	}
	var sum, n float64
	if m, ok := jpath(v, "uptimeList").(map[string]any); ok {
		for _, u := range m {
			sum += nf(u)
			n++
		}
	}
	out := []Stat{{Label: "Online", Value: fmtNum(up), Tone: "ok"}}
	t := ""
	if down > 0 {
		t = "bad"
	}
	out = append(out, Stat{Label: "Offline", Value: fmtNum(down), Tone: t})
	if other > 0 {
		out = append(out, Stat{Label: "Sonstige", Value: fmtNum(other), Tone: "warn"})
	}
	if n > 0 {
		out = append(out, Stat{Label: "Uptime 24h", Value: fmtPct(sum / n * 100)})
	}
	return out, nil
}

func fetchGlances(ctx context.Context, c map[string]string) ([]Stat, error) {
	ver := c["version"]
	if ver != "3" {
		ver = "4"
	}
	v, err := get(ctx, c, "/api/"+ver+"/quicklook", nil)
	if err != nil {
		return nil, err
	}
	out := []Stat{}
	for _, it := range []struct{ k, l string }{{"cpu", "CPU"}, {"mem", "RAM"}, {"swap", "Swap"}} {
		f := nf(jpath(v, it.k))
		out = append(out, Stat{Label: it.l, Value: fmtPct(f), Pct: pctPtr(f), Tone: tone(f, 75, 90)})
	}
	return out, nil
}

func fetchNextcloud(ctx context.Context, c map[string]string) ([]Stat, error) {
	h := basicHdr(c["username"], c["password"])
	h["OCS-APIRequest"] = "true"
	v, err := get(ctx, c, "/ocs/v2.php/apps/serverinfo/api/v1/info?format=json", h)
	if err != nil {
		return nil, err
	}
	return []Stat{
		{Label: "Benutzer", Value: fmtNum(nf(jpath(v, "ocs.data.nextcloud.storage.num_users")))},
		{Label: "Dateien", Value: fmtNum(nf(jpath(v, "ocs.data.nextcloud.storage.num_files")))},
		{Label: "Aktiv 24h", Value: fmtNum(nf(jpath(v, "ocs.data.activeUsers.last24hours")))},
		{Label: "Frei", Value: fmtBytes(nf(jpath(v, "ocs.data.nextcloud.system.freespace")))},
	}, nil
}

func fetchHA(ctx context.Context, c map[string]string) ([]Stat, error) {
	v, err := get(ctx, c, "/api/states", map[string]string{"Authorization": "Bearer " + c["key"]})
	if err != nil {
		return nil, err
	}
	arr, _ := v.([]any)
	byID := map[string]any{}
	var lightsOn, switchesOn, autos float64
	for _, e := range arr {
		id := str(jpath(e, "entity_id"))
		byID[id] = e
		st := str(jpath(e, "state"))
		switch {
		case strings.HasPrefix(id, "light.") && st == "on":
			lightsOn++
		case strings.HasPrefix(id, "switch.") && st == "on":
			switchesOn++
		case strings.HasPrefix(id, "automation.") && st == "on":
			autos++
		}
	}
	if lines := strings.TrimSpace(c["entities"]); lines != "" {
		var out []Stat
		for _, ln := range strings.Split(lines, "\n") {
			p := strings.SplitN(ln, "|", 2)
			id := strings.TrimSpace(p[0])
			if id == "" {
				continue
			}
			e, ok := byID[id]
			if !ok {
				out = append(out, Stat{Label: id, Value: "?", Tone: "warn"})
				continue
			}
			label := str(jpath(e, "attributes.friendly_name"))
			if len(p) == 2 && strings.TrimSpace(p[1]) != "" {
				label = strings.TrimSpace(p[1])
			}
			if label == "" {
				label = id
			}
			val := str(jpath(e, "state"))
			switch val {
			case "on":
				val = "An"
			case "off":
				val = "Aus"
			}
			if u := str(jpath(e, "attributes.unit_of_measurement")); u != "" {
				val += " " + u
			}
			out = append(out, Stat{Label: label, Value: val})
		}
		return out, nil
	}
	return []Stat{
		{Label: "Entitäten", Value: fmtNum(float64(len(arr)))},
		{Label: "Lichter an", Value: fmtNum(lightsOn)},
		{Label: "Schalter an", Value: fmtNum(switchesOn)},
		{Label: "Automationen", Value: fmtNum(autos)},
	}, nil
}

// ---------- Eigene API ----------

func fetchCustom(ctx context.Context, c map[string]string) ([]Stat, error) {
	base, err := baseURL(c)
	if err != nil {
		return nil, err
	}
	hdr := map[string]string{}
	for _, ln := range strings.Split(c["headers"], "\n") {
		if k, v, ok := strings.Cut(ln, ":"); ok && strings.TrimSpace(k) != "" {
			hdr[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	method := "GET"
	var body *strings.Reader
	if c["method"] == "POST" {
		method = "POST"
		body = strings.NewReader(c["body"])
		if _, ok := hdr["Content-Type"]; !ok {
			hdr["Content-Type"] = "application/json"
		}
	}
	var rd = strings.NewReader("")
	if body != nil {
		rd = body
	}
	v, err := getJSON(ctx, httpClient(c["insecure"] == "true"), method, base, hdr, rd)
	if err != nil {
		return nil, err
	}
	var out []Stat
	for _, ln := range strings.Split(c["mappings"], "\n") {
		p := strings.Split(ln, "|")
		if len(p) < 2 || strings.TrimSpace(p[0]) == "" {
			continue
		}
		format := "text"
		if len(p) > 2 && strings.TrimSpace(p[2]) != "" {
			format = strings.ToLower(strings.TrimSpace(p[2]))
		}
		raw := jpath(v, p[1])
		out = append(out, Stat{Label: strings.TrimSpace(p[0]), Value: formatValue(raw, format)})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("Keine Werte definiert")
	}
	return out, nil
}

func formatValue(v any, format string) string {
	if v == nil {
		return "–"
	}
	switch format {
	case "number":
		if f, ok := toF(v); ok {
			if f == float64(int64(f)) {
				return fmtNum(f)
			}
			return fmtDec(f, 2)
		}
	case "percent":
		if f, ok := toF(v); ok {
			return fmtPct(f)
		}
	case "bytes":
		if f, ok := toF(v); ok {
			return fmtBytes(f)
		}
	case "rate":
		if f, ok := toF(v); ok {
			return fmtBytes(f) + "/s"
		}
	case "duration":
		if f, ok := toF(v); ok {
			return fmtDur(f)
		}
	case "count":
		return fmtNum(float64(count(v)))
	case "bool":
		if f, ok := toF(v); ok {
			if f != 0 {
				return "Ja"
			}
			return "Nein"
		}
	}
	return str(v)
}
