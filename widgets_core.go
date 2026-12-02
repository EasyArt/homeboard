package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type Field struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"` // text|password|select|textarea|bool|number
	Placeholder string   `json:"placeholder,omitempty"`
	Help        string   `json:"help,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Secret      bool     `json:"secret,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Default     string   `json:"default,omitempty"`
}

type Stat struct {
	Label string   `json:"label"`
	Value string   `json:"value"`
	Sub   string   `json:"sub,omitempty"`
	Icon  string   `json:"icon,omitempty"`
	Pct   *float64 `json:"pct,omitempty"`
	Tone  string   `json:"tone,omitempty"` // ok|warn|bad
}

type FetchFn func(ctx context.Context, c map[string]string) ([]Stat, error)

type WidgetDef struct {
	Type   string  `json:"type"`
	Name   string  `json:"name"`
	Group  string  `json:"group"`
	Kind   string  `json:"kind"` // service | info
	Desc   string  `json:"desc"`
	Fields []Field `json:"fields"`
	Fetch  FetchFn `json:"-"`
}

var registry = map[string]*WidgetDef{}
var registryOrder []string

func reg(d *WidgetDef) {
	registry[d.Type] = d
	registryOrder = append(registryOrder, d.Type)
}

func catalog() []*WidgetDef {
	out := make([]*WidgetDef, 0, len(registryOrder))
	for _, t := range registryOrder {
		out = append(out, registry[t])
	}
	return out
}

// ---------- Felder-Helfer ----------

func fURL(ph string) Field {
	return Field{Key: "url", Label: "URL", Type: "text", Placeholder: ph, Required: true}
}
func fInsecure() Field {
	return Field{Key: "insecure", Label: "TLS-Zertifikat nicht prüfen", Type: "bool", Help: "Für selbstsignierte Zertifikate"}
}
func fSecret(key, label, help string) Field {
	return Field{Key: key, Label: label, Type: "password", Secret: true, Required: true, Help: help}
}

// ---------- HTTP-Helfer ----------

var (
	clientSecure   = &http.Client{Timeout: 8 * time.Second}
	clientInsecure = &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
)

func httpClient(insecure bool) *http.Client {
	if insecure {
		return clientInsecure
	}
	return clientSecure
}

func baseURL(c map[string]string) (string, error) {
	u := strings.TrimRight(strings.TrimSpace(c["url"]), "/")
	if u == "" {
		return "", fmt.Errorf("URL fehlt")
	}
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
		return "", fmt.Errorf("URL muss mit http:// oder https:// beginnen")
	}
	return u, nil
}

func doRaw(ctx context.Context, cl *http.Client, method, u string, hdr map[string]string, body io.Reader) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	return data, resp.StatusCode, nil
}

func getJSON(ctx context.Context, cl *http.Client, method, u string, hdr map[string]string, body io.Reader) (any, error) {
	data, code, err := doRaw(ctx, cl, method, u, hdr, body)
	if err != nil {
		return nil, err
	}
	if code == 401 || code == 403 {
		return nil, fmt.Errorf("Zugriff verweigert (HTTP %d) – API-Key/Zugangsdaten prüfen", code)
	}
	if code >= 300 {
		return nil, fmt.Errorf("HTTP %d", code)
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("Antwort ist kein gültiges JSON")
	}
	return v, nil
}

func get(ctx context.Context, c map[string]string, path string, hdr map[string]string) (any, error) {
	b, err := baseURL(c)
	if err != nil {
		return nil, err
	}
	return getJSON(ctx, httpClient(c["insecure"] == "true"), "GET", b+path, hdr, nil)
}

func newJarClient(insecure bool) *http.Client {
	jar, _ := cookiejar.New(nil)
	cl := &http.Client{Timeout: 8 * time.Second, Jar: jar}
	if insecure {
		cl.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	}
	return cl
}

// ---------- JSON-Zugriff ----------

func jpath(v any, path string) any {
	path = strings.TrimPrefix(strings.TrimSpace(path), "$")
	path = strings.TrimPrefix(path, ".")
	path = strings.ReplaceAll(strings.ReplaceAll(path, "[", "."), "]", "")
	for _, p := range strings.Split(path, ".") {
		if p == "" {
			continue
		}
		switch t := v.(type) {
		case map[string]any:
			v = t[p]
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(t) {
				return nil
			}
			v = t[i]
		default:
			return nil
		}
	}
	return v
}

func toF(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case bool:
		if t {
			return 1, true
		}
		return 0, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	}
	return 0, false
}

func nf(v any) float64 { f, _ := toF(v); return f }

func count(v any) int {
	switch t := v.(type) {
	case []any:
		return len(t)
	case map[string]any:
		return len(t)
	}
	return 0
}

func str(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// ---------- Formatierung (deutsch) ----------

func fmtNum(f float64) string {
	neg := f < 0
	if neg {
		f = -f
	}
	s := strconv.FormatFloat(math.Round(f), 'f', 0, 64)
	var out []byte
	for i := 0; i < len(s); i++ {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, s[i])
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

// fmtCompact kürzt große Zahlen (ab 1 Mio.) für schmale Kacheln.
func fmtCompact(f float64) string {
	if f >= 1e6 {
		return fmtDec(f/1e6, 1) + " Mio"
	}
	return fmtNum(f)
}

func fmtDec(f float64, d int) string {
	return strings.Replace(strconv.FormatFloat(f, 'f', d, 64), ".", ",", 1)
}

func fmtPct(f float64) string { return fmtDec(f, 1) + " %" }

func fmtBytes(f float64) string {
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	d := 1
	if f >= 100 || i == 0 {
		d = 0
	}
	return fmtDec(f, d) + " " + units[i]
}

func fmtDur(sec float64) string {
	s := int64(sec)
	d, h, m := s/86400, (s%86400)/3600, (s%3600)/60
	switch {
	case d > 0:
		return fmt.Sprintf("%d T %d Std", d, h)
	case h > 0:
		return fmt.Sprintf("%d Std %d Min", h, m)
	}
	return fmt.Sprintf("%d Min", m)
}

func pctPtr(f float64) *float64 {
	if f < 0 {
		f = 0
	}
	if f > 100 {
		f = 100
	}
	return &f
}

func tone(f, warn, bad float64) string {
	switch {
	case f >= bad:
		return "bad"
	case f >= warn:
		return "warn"
	}
	return "ok"
}
