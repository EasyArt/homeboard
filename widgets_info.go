package main

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

func init() {
	reg(&WidgetDef{Type: "greeting", Name: "Begrüßung", Group: "Info", Kind: "info", Desc: "Freundliche Begrüßung je nach Tageszeit",
		Fields: []Field{{Key: "name", Label: "Name (optional)", Type: "text", Placeholder: "Raphael"}}})
	reg(&WidgetDef{Type: "datetime", Name: "Datum & Uhrzeit", Group: "Info", Kind: "info", Desc: "Uhr mit Datum",
		Fields: []Field{
			{Key: "seconds", Label: "Sekunden anzeigen", Type: "bool"},
			{Key: "hour12", Label: "12-Stunden-Format", Type: "bool"},
			{Key: "date", Label: "Datum anzeigen", Type: "bool", Default: "true"}}})
	reg(&WidgetDef{Type: "resources", Name: "Systemressourcen", Group: "Info", Kind: "info", Desc: "CPU, RAM, Datenträger und Laufzeit des Hosts",
		Fields: []Field{
			{Key: "cpu", Label: "CPU", Type: "bool", Default: "true"},
			{Key: "memory", Label: "Arbeitsspeicher", Type: "bool", Default: "true"},
			{Key: "disk", Label: "Datenträger", Type: "bool", Default: "true"},
			{Key: "path", Label: "Pfad für Datenträger", Type: "text", Default: "/", Placeholder: "/"},
			{Key: "uptime", Label: "Laufzeit", Type: "bool", Default: "true"}},
		Fetch: fetchResources})
	reg(&WidgetDef{Type: "weather", Name: "Wetter", Group: "Info", Kind: "info", Desc: "Aktuelles Wetter über Open-Meteo (ohne API-Key)",
		Fields: []Field{
			{Key: "city", Label: "Ort", Type: "text", Placeholder: "Sigmaringen", Help: "Oder Breiten-/Längengrad unten angeben"},
			{Key: "lat", Label: "Breitengrad", Type: "text", Placeholder: "48.08"},
			{Key: "lon", Label: "Längengrad", Type: "text", Placeholder: "9.21"},
			{Key: "unit", Label: "Einheit", Type: "select", Default: "celsius", Options: []Option{{"celsius", "°C"}, {"fahrenheit", "°F"}}}},
		Fetch: fetchWeather})
}

// ---------- Ressourcen ----------

var cpuBits atomic.Uint64
var samplerOnce sync.Once

func readCPU() (idle, total float64, ok bool) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return
	}
	line := strings.SplitN(string(b), "\n", 2)[0]
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return
	}
	for i, s := range f[1:] {
		v, _ := strconv.ParseFloat(s, 64)
		if i < 8 {
			total += v
		}
		if i == 3 || i == 4 {
			idle += v
		}
	}
	return idle, total, true
}

func startSampler() {
	samplerOnce.Do(func() {
		go func() {
			pi, pt, ok := readCPU()
			if !ok {
				return
			}
			for range time.Tick(2 * time.Second) {
				i, t, ok := readCPU()
				if !ok {
					continue
				}
				if t > pt {
					cpuBits.Store(math.Float64bits((1 - (i-pi)/(t-pt)) * 100))
				}
				pi, pt = i, t
			}
		}()
	})
}

func memInfo() (total, avail float64) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return
	}
	for _, ln := range strings.Split(string(b), "\n") {
		f := strings.Fields(ln)
		if len(f) < 2 {
			continue
		}
		v, _ := strconv.ParseFloat(f[1], 64)
		switch f[0] {
		case "MemTotal:":
			total = v * 1024
		case "MemAvailable:":
			avail = v * 1024
		}
	}
	return
}

func on(c map[string]string, key string) bool { return c[key] != "false" }

func fetchResources(ctx context.Context, c map[string]string) ([]Stat, error) {
	var out []Stat
	if on(c, "cpu") {
		f := math.Float64frombits(cpuBits.Load())
		out = append(out, Stat{Label: "CPU", Value: fmtPct(f), Pct: pctPtr(f), Tone: tone(f, 70, 90)})
	}
	if on(c, "memory") {
		t, a := memInfo()
		if t > 0 {
			used := (t - a) / t * 100
			out = append(out, Stat{Label: "RAM", Value: fmtPct(used), Sub: fmtBytes(t-a) + " / " + fmtBytes(t), Pct: pctPtr(used), Tone: tone(used, 80, 92)})
		}
	}
	if on(c, "disk") {
		p := c["path"]
		if p == "" {
			p = "/"
		}
		var st syscall.Statfs_t
		if err := syscall.Statfs(p, &st); err == nil {
			total := float64(st.Blocks) * float64(st.Bsize)
			free := float64(st.Bavail) * float64(st.Bsize)
			if total > 0 {
				used := (total - free) / total * 100
				out = append(out, Stat{Label: "Disk", Value: fmtPct(used), Sub: fmtBytes(total-free) + " / " + fmtBytes(total), Pct: pctPtr(used), Tone: tone(used, 80, 92)})
			}
		}
	}
	if on(c, "uptime") {
		if b, err := os.ReadFile("/proc/uptime"); err == nil {
			if f := strings.Fields(string(b)); len(f) > 0 {
				v, _ := strconv.ParseFloat(f[0], 64)
				out = append(out, Stat{Label: "Laufzeit", Value: fmtDur(v)})
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("Keine Daten verfügbar")
	}
	return out, nil
}

// ---------- Wetter ----------

func weatherText(code int, day bool) (string, string) {
	switch {
	case code == 0:
		if day {
			return "☀️", "Klar"
		}
		return "🌙", "Klar"
	case code == 1:
		return "🌤️", "Überwiegend klar"
	case code == 2:
		return "⛅", "Teils bewölkt"
	case code == 3:
		return "☁️", "Bedeckt"
	case code == 45 || code == 48:
		return "🌫️", "Nebel"
	case code >= 51 && code <= 57:
		return "🌦️", "Nieselregen"
	case code >= 61 && code <= 67:
		return "🌧️", "Regen"
	case code >= 71 && code <= 77:
		return "❄️", "Schnee"
	case code >= 80 && code <= 82:
		return "🌦️", "Schauer"
	case code == 85 || code == 86:
		return "🌨️", "Schneeschauer"
	case code >= 95:
		return "⛈️", "Gewitter"
	}
	return "🌡️", "Wetter"
}

func fetchWeather(ctx context.Context, c map[string]string) ([]Stat, error) {
	lat, lon, name := strings.TrimSpace(c["lat"]), strings.TrimSpace(c["lon"]), strings.TrimSpace(c["city"])
	cl := httpClient(false)
	if lat == "" || lon == "" {
		if name == "" {
			return nil, fmt.Errorf("Ort oder Koordinaten angeben")
		}
		g, err := getJSON(ctx, cl, "GET", "https://geocoding-api.open-meteo.com/v1/search?count=1&language=de&name="+url.QueryEscape(name), nil, nil)
		if err != nil {
			return nil, err
		}
		r := jpath(g, "results.0")
		if r == nil {
			return nil, fmt.Errorf("Ort „%s“ nicht gefunden", name)
		}
		lat, lon = str(jpath(r, "latitude")), str(jpath(r, "longitude"))
		name = str(jpath(r, "name"))
	}
	unit, sym, wind := "celsius", "°C", "km/h"
	if c["unit"] == "fahrenheit" {
		unit, sym, wind = "fahrenheit", "°F", "km/h"
	}
	u := "https://api.open-meteo.com/v1/forecast?current=temperature_2m,weather_code,is_day,wind_speed_10m,apparent_temperature&temperature_unit=" + unit +
		"&latitude=" + url.QueryEscape(lat) + "&longitude=" + url.QueryEscape(lon)
	v, err := getJSON(ctx, cl, "GET", u, nil, nil)
	if err != nil {
		return nil, err
	}
	icon, text := weatherText(int(nf(jpath(v, "current.weather_code"))), nf(jpath(v, "current.is_day")) != 0)
	if name == "" {
		name = "Wetter"
	}
	return []Stat{{Label: name, Icon: icon, Value: fmtDec(nf(jpath(v, "current.temperature_2m")), 0) + " " + sym,
		Sub: fmt.Sprintf("%s · gefühlt %s %s · Wind %s %s", text, fmtDec(nf(jpath(v, "current.apparent_temperature")), 0), sym, fmtDec(nf(jpath(v, "current.wind_speed_10m")), 0), wind)}}, nil
}
