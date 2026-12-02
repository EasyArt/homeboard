# Homeboard

Modernes Dashboard im Stil von [homepage.dev](https://gethomepage.dev) – aber **ohne YAML**:
Dienste, Gruppen, Widgets und Lesezeichen werden komplett in der Oberfläche verwaltet (mit Login).
Läuft als einzelner Go-Container ohne Datenbank (Konfiguration in `/data/config.json`).

## Starten

```bash
docker compose up -d --build
```

Dann `http://SERVER:8080` öffnen. Beim ersten Aufruf legst du den Administrator an
(oder per `ADMIN_USER` / `ADMIN_PASSWORD` in der Compose-Datei).

## Funktionen

- **Verwaltung per GUI:** Gruppen und Dienste anlegen, bearbeiten, löschen, per Drag & Drop sortieren oder in andere Gruppen ziehen
- **Login:** mehrere Benutzer, PBKDF2-Passwörter, signierte Sitzungen, Sperre nach 5 Fehlversuchen
- **Ansicht ohne Login** (abschaltbar): Besucher sehen das Dashboard, nur Bearbeiten erfordert Anmeldung. API-Keys verlassen den Server nie.
- **Icons:** [Dashboard Icons](https://dashboardicons.com/) mit Live-Suche, direkte Eingabe des Namens, eigener Link oder Upload. Gewählte Dashboard-Icons werden im Container zwischengespeichert.
- **Statuspunkte:** Erreichbarkeitsprüfung (mit Antwortzeit) und optional Docker-Container-Status
- **Service-Widgets** (mit „Verbindung testen“-Knopf im Editor):
  Pi-hole (v5/v6), AdGuard Home, Traefik, Nginx Proxy Manager, Sonarr, Radarr, Lidarr, Prowlarr,
  Jellyfin/Emby, Plex, Overseerr/Jellyseerr, qBittorrent, Docker (lokal), Portainer, Dockhand, Proxmox VE,
  Uptime Kuma, Glances, Nextcloud, Home Assistant und **Eigene API (JSON)** für alles andere
- **Info-Widgets:** Begrüßung, Datum/Uhrzeit, Wetter (Open-Meteo, ohne API-Key), Systemressourcen (CPU, RAM, Disk, Laufzeit)
- **Reiter/Kategorien** mit Raster pro Gruppe, Suche (`/` fokussiert, Enter öffnet den ersten Treffer oder startet eine Websuche)
- Hell/Dunkel/Auto, Akzentfarbe, Hintergründe (Verläufe, Farbe, eigenes Bild), Spaltenanzahl
- Backup: Export/Import der gesamten Konfiguration
- **Import aus Homepage:** Einstellungen → Backup → `services.yaml` (oder `.json`) von gethomepage.dev einlesen (ersetzt alle bisherigen Gruppen und Dienste)

## Konfiguration (Umgebungsvariablen)

| Variable | Standard | Bedeutung |
|---|---|---|
| `PORT` | `8080` | HTTP-Port |
| `DATA_DIR` | `/data` | Konfiguration, Uploads, Icon-Cache |
| `ADMIN_USER` / `ADMIN_PASSWORD` | – | Erst-Administrator beim Start (nur wenn noch kein Benutzer existiert) |
| `TRUST_PROXY` | `false` | `X-Forwarded-For` für die Login-Sperre auswerten (hinter Reverse Proxy) |
| `DOCKER_SOCKET` | `/var/run/docker.sock` | Socket für Container-Status |
| `TZ` | `Europe/Berlin` | Zeitzone |

## Docker-Socket

Für das Docker-Widget und den Container-Status pro Dienst den Socket mounten
(`/var/run/docker.sock:/var/run/docker.sock:ro`). Er gibt weitreichenden Zugriff auf den Host –
nur aktivieren, wenn nötig, und das Dashboard dann nicht öffentlich erreichbar machen.

## Widget „Eigene API (JSON)“

Zeilenformat im Feld *Werte*: `Beschriftung | JSON-Pfad | Format`

```
Benutzer | data.users | number
Speicher | disk.used | bytes
Status   | status
```

Formate: `text`, `number`, `percent`, `bytes`, `rate`, `duration`, `count`, `bool`.
Pfade wie `data.items.0.name` oder `data.items[0].name`. Header (z. B. `Authorization: Bearer …`) werden im Editor maskiert und nie an den Browser ausgeliefert.

## Sicherheitshinweise

- `config.json` enthält API-Keys im Klartext – das Datenverzeichnis nur für den Container zugänglich halten.
- Hinter HTTPS betreiben (Reverse Proxy); das Sitzungs-Cookie wird dann automatisch als `Secure` gesetzt.
- Uploads (inkl. SVG) werden mit restriktiver Content-Security-Policy ausgeliefert.

## Entwicklung

```bash
go test ./...
DATA_DIR=./data go run .
```

Nur die Go-Standardbibliothek, keine externen Abhängigkeiten, kein Build-Schritt für das Frontend.
