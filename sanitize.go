package main

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

type Incoming struct {
	Settings  Settings        `json:"settings"`
	Groups    []Group         `json:"groups"`
	Bookmarks []BookmarkGroup `json:"bookmarks"`
	Info      []InfoWidget    `json:"info"`
}

var (
	accentRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	uploadRe = regexp.MustCompile(`^/uploads/[a-f0-9]{8,32}\.[a-z0-9]{2,5}$`)
	presets  = map[string]bool{"aurora": true, "midnight": true, "sunset": true, "forest": true, "ocean": true, "graphite": true}
	engines  = map[string]bool{"duckduckgo": true, "google": true, "bing": true, "brave": true, "startpage": true, "ecosia": true}
)

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func safeHref(s string) string {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(s) > 2000 {
		return ""
	}
	return s
}

func sanitizeIcon(ic Icon) Icon {
	switch ic.Type {
	case "dashboard":
		n := normalizeIconName(ic.Value)
		if iconNameRe.MatchString(n) {
			return Icon{Type: "dashboard", Value: n}
		}
	case "url":
		if h := safeHref(ic.Value); h != "" {
			return Icon{Type: "url", Value: h}
		}
	case "upload":
		if uploadRe.MatchString(ic.Value) {
			return Icon{Type: "upload", Value: ic.Value}
		}
	}
	return Icon{}
}

func sanitizeSettings(s Settings) Settings {
	d := defaultSettings()
	s.Title = clip(s.Title, 60)
	if s.Title == "" {
		s.Title = d.Title
	}
	s.Subtitle = clip(s.Subtitle, 120)
	if s.Theme != "dark" && s.Theme != "light" && s.Theme != "auto" {
		s.Theme = d.Theme
	}
	if !accentRe.MatchString(s.Accent) {
		s.Accent = d.Accent
	}
	switch s.Background.Type {
	case "preset":
		if !presets[s.Background.Value] {
			s.Background = d.Background
		}
	case "color":
		if !accentRe.MatchString(s.Background.Value) {
			s.Background = d.Background
		}
	case "image":
		v := s.Background.Value
		if !uploadRe.MatchString(v) && safeHref(v) == "" {
			s.Background = d.Background
		}
	default:
		s.Background = d.Background
	}
	if s.Columns < 0 || s.Columns > 6 {
		s.Columns = 0
	}
	if s.Refresh < 10 || s.Refresh > 600 {
		s.Refresh = d.Refresh
	}
	if !engines[s.SearchEngine] {
		s.SearchEngine = d.SearchEngine
	}
	return s
}

// sanitizeWidgetCfg filtert unbekannte Felder und löst __KEEP__-Platzhalter auf.
func sanitizeWidgetCfg(typ, kind string, in, old map[string]string) (map[string]string, bool) {
	def := registry[typ]
	if def == nil || def.Kind != kind {
		return nil, false
	}
	out := map[string]string{}
	for _, f := range def.Fields {
		v, present := in[f.Key]
		if v == keepMarker {
			v = old[f.Key]
		} else {
			v = clip(v, 4000)
		}
		if f.Type == "select" && v != "" {
			ok := false
			for _, o := range f.Options {
				if o.Value == v {
					ok = true
				}
			}
			if !ok {
				v = f.Default
			}
		}
		if f.Type == "bool" && v != "" && v != "true" && v != "false" {
			v = "false"
		}
		if !present && v == "" {
			continue
		}
		if v != "" {
			out[f.Key] = v
		}
	}
	return out, true
}

type uniq map[string]bool

func (u uniq) id(id string) string {
	id = clip(id, 24)
	if id == "" || u[id] {
		id = newID()
	}
	u[id] = true
	return id
}

func buildFromIncoming(in *Incoming, old *Config) (*Incoming, error) {
	if len(in.Groups) > 100 || len(in.Bookmarks) > 100 || len(in.Info) > 30 {
		return nil, errors.New("Zu viele Einträge")
	}
	oldSvc := map[string]*Service{}
	for gi := range old.Groups {
		for si := range old.Groups[gi].Services {
			s := &old.Groups[gi].Services[si]
			oldSvc[s.ID] = s
		}
	}
	oldInfo := map[string]*InfoWidget{}
	for i := range old.Info {
		oldInfo[old.Info[i].ID] = &old.Info[i]
	}
	ids := uniq{}
	out := &Incoming{Settings: sanitizeSettings(in.Settings)}
	for _, g := range in.Groups {
		ng := Group{ID: ids.id(g.ID), Name: clip(g.Name, 60), Icon: sanitizeIcon(g.Icon), Collapsed: g.Collapsed, Tab: clip(g.Tab, 40), Columns: max(1, min(6, g.Columns)), Services: []Service{}}
		if ng.Name == "" {
			ng.Name = "Gruppe"
		}
		if len(g.Services) > 200 {
			return nil, errors.New("Zu viele Dienste in einer Gruppe")
		}
		for _, s := range g.Services {
			ns := Service{ID: ids.id(s.ID), Name: clip(s.Name, 60), Description: clip(s.Description, 160), Href: safeHref(s.Href),
				Icon: sanitizeIcon(s.Icon), Container: clip(s.Container, 120)}
			if ns.Name == "" {
				return nil, errors.New("Ein Dienst hat keinen Namen")
			}
			if ns.Href == "" {
				return nil, errors.New("„" + ns.Name + "“: URL muss mit http:// oder https:// beginnen")
			}
			ns.Target = "_blank"
			if s.Target == "_self" {
				ns.Target = "_self"
			}
			ns.Status = StatusCheck{Enabled: s.Status.Enabled, SkipTLS: s.Status.SkipTLS}
			if su := strings.TrimSpace(s.Status.URL); su != "" {
				if ns.Status.URL = safeHref(su); ns.Status.URL == "" {
					return nil, errors.New("„" + ns.Name + "“: Status-URL ungültig")
				}
			}
			if s.Widget != nil && s.Widget.Type != "" {
				var oc map[string]string
				if o := oldSvc[s.ID]; o != nil && o.Widget != nil && o.Widget.Type == s.Widget.Type {
					oc = o.Widget.Config
				}
				cfg, ok := sanitizeWidgetCfg(s.Widget.Type, "service", s.Widget.Config, oc)
				if !ok {
					return nil, errors.New("„" + ns.Name + "“: unbekanntes Widget")
				}
				ns.Widget = &WidgetCfg{Type: s.Widget.Type, Config: cfg}
			}
			ng.Services = append(ng.Services, ns)
		}
		out.Groups = append(out.Groups, ng)
	}
	for _, b := range in.Bookmarks {
		nb := BookmarkGroup{ID: ids.id(b.ID), Name: clip(b.Name, 60), Links: []Link{}}
		if nb.Name == "" {
			nb.Name = "Lesezeichen"
		}
		for _, l := range b.Links {
			nl := Link{ID: ids.id(l.ID), Name: clip(l.Name, 60), Href: safeHref(l.Href), Icon: sanitizeIcon(l.Icon)}
			if nl.Name == "" || nl.Href == "" {
				return nil, errors.New("Lesezeichen brauchen Name und gültige URL")
			}
			nb.Links = append(nb.Links, nl)
		}
		out.Bookmarks = append(out.Bookmarks, nb)
	}
	for _, iw := range in.Info {
		var oc map[string]string
		if o := oldInfo[iw.ID]; o != nil && o.Type == iw.Type {
			oc = o.Config
		}
		cfg, ok := sanitizeWidgetCfg(iw.Type, "info", iw.Config, oc)
		if !ok {
			return nil, errors.New("Unbekanntes Info-Widget")
		}
		out.Info = append(out.Info, InfoWidget{ID: ids.id(iw.ID), Type: iw.Type, Config: cfg})
	}
	if out.Groups == nil {
		out.Groups = []Group{}
	}
	if out.Bookmarks == nil {
		out.Bookmarks = []BookmarkGroup{}
	}
	if out.Info == nil {
		out.Info = []InfoWidget{}
	}
	return out, nil
}

// maskedCopy ersetzt Geheimnisse durch den __KEEP__-Platzhalter (für den Editor).
func maskConfig(typ string, c map[string]string) map[string]string {
	def := registry[typ]
	out := map[string]string{}
	for k, v := range c {
		out[k] = v
	}
	if def == nil {
		return out
	}
	for _, f := range def.Fields {
		if f.Secret && out[f.Key] != "" {
			out[f.Key] = keepMarker
		}
	}
	return out
}

func maskedGroups(gs []Group) []Group {
	out := make([]Group, len(gs))
	for i, g := range gs {
		g.Services = append([]Service{}, g.Services...)
		for j, s := range g.Services {
			if s.Widget != nil {
				g.Services[j].Widget = &WidgetCfg{Type: s.Widget.Type, Config: maskConfig(s.Widget.Type, s.Widget.Config)}
			}
		}
		out[i] = g
	}
	return out
}

func maskedInfo(in []InfoWidget) []InfoWidget {
	out := make([]InfoWidget, len(in))
	for i, w := range in {
		out[i] = InfoWidget{ID: w.ID, Type: w.Type, Config: maskConfig(w.Type, w.Config)}
	}
	return out
}

// publicGroups entfernt Konfiguration, Status-URLs und Container-Namen für Betrachter ohne Login.
func publicGroups(gs []Group) []Group {
	out := make([]Group, len(gs))
	for i, g := range gs {
		g.Services = append([]Service{}, g.Services...)
		for j, s := range g.Services {
			g.Services[j].Status.URL = ""
			g.Services[j].Container = ""
			if s.Widget != nil {
				g.Services[j].Widget = &WidgetCfg{Type: s.Widget.Type}
			}
		}
		out[i] = g
	}
	return out
}

func publicInfo(in []InfoWidget) []InfoWidget {
	out := make([]InfoWidget, len(in))
	for i, w := range in {
		cfg := map[string]string{}
		if def := registry[w.Type]; def != nil {
			for _, f := range def.Fields {
				if !f.Secret {
					cfg[f.Key] = w.Config[f.Key]
				}
			}
		}
		out[i] = InfoWidget{ID: w.ID, Type: w.Type, Config: cfg}
	}
	return out
}
