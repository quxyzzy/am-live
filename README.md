# am-live

Real-time Adelaide Metro vehicle tracker — a self-contained Go service that polls GTFS-Realtime feeds, enriches them with static schedule data, and serves both a JSON/GeoJSON API and a mobile-first Leaflet map from a single binary.

## Why it exists

The Adelaide Metro Open Data Portal exposes GTFS-Realtime feeds for vehicle positions and trip updates, but all the Home Assistant integrations that ingest it are stop-centric.
What started as a way to display the data in a vehicle-centric way turned into discovering how to display and filter every live vehicle position.

## Architecture

```mermaid
flowchart LR
    A[GTFS-RT Vehicle Positions] -->|poll every 15s| S[am-live]
    B[GTFS-RT Trip Updates]      -->|poll every 15s| S
    C[Static GTFS ZIP]           -->|refresh every 12h| S
    D[Home Assistant SQLite DB]  -->|read on poll| S
    S -->|JSON + GeoJSON| E[API clients / automations]
    S -->|Leaflet map| F[Browser / mobile]
```

The service holds the current snapshot in memory — no database required. Static GTFS data is loaded from a ZIP URL and refreshed on a configurable interval.

## Quick Start

```bash
# Build
go build -o am-live ./cmd/am-live

# Run (minimum required vars — get URLs from the Adelaide Metro Open Data Portal)
AM_LIVE_VEHICLE_POSITIONS_URL="https://..." \
AM_LIVE_TRIP_UPDATES_URL="https://..." \
AM_LIVE_STATIC_GTFS_URL="https://..." \
./am-live

# Open http://localhost:8080
```

Or with Docker Compose:

```yaml
services:
  am-live:
    image: ghcr.io/Quxyzzy/am-live:latest
    ports:
      - "8080:8080"
    environment:
      AM_LIVE_VEHICLE_POSITIONS_URL: "https://..."
      AM_LIVE_TRIP_UPDATES_URL: "https://..."
      AM_LIVE_STATIC_GTFS_URL: "https://..."
    restart: unless-stopped
```

With the optional Home Assistant integration:

```yaml
services:
  am-live:
    image: ghcr.io/Quxyzzy/am-live:latest
    ports:
      - "8080:8080"
    volumes:
      - /path/to/home-assistant_v2.db:/data/home-assistant_v2.db:ro
      - ./config:/config:ro
    environment:
      AM_LIVE_VEHICLE_POSITIONS_URL: "https://..."
      AM_LIVE_TRIP_UPDATES_URL: "https://..."
      AM_LIVE_STATIC_GTFS_URL: "https://..."
      AM_LIVE_HA_STATE_DB_PATH: /data/home-assistant_v2.db
      AM_LIVE_PEOPLE_CONFIG_PATH: /config/people.yaml
      AM_LIVE_ZONES_CONFIG_PATH: /config/zones.yaml
      AM_LIVE_BOARDS_CONFIG_PATH: /config/boards.yaml
    restart: unless-stopped
```

## Endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/healthz` | Liveness/readiness probe |
| GET | `/api/routes` | All routes |
| GET | `/api/groups` | Route groups |
| GET | `/api/vehicles` | Live vehicle positions (JSON) |
| GET | `/api/vehicles.geojson` | Live vehicle positions (GeoJSON) |
| GET | `/api/stops/{stop_id}/arrivals` | Upcoming arrivals at a stop |
| GET | `/api/boards` | All departure boards |
| GET | `/api/boards/{board_id}` | Single departure board |
| GET | `/api/triggers` | HA automation triggers |
| GET | `/api/triggers/{trigger_id}` | Single trigger state |
| GET | `/api/people` | Tracked people and their transit context |
| GET | `/api/people.geojson` | People positions (GeoJSON) |
| GET | `/api/people/{person_id}/context` | Full context for one person |
| GET | `/api/zones` | Configured zones |
| GET | `/api/zones.geojson` | Zone boundaries (GeoJSON) |
| GET | `/api/routes/{route_id}.geojson` | Route shape (GeoJSON) |
| GET | `/api/groups/{group_id}.geojson` | Group shape (GeoJSON) |

Relevant list endpoints accept `group`, `route`, `mode` (comma-separated), and `direction` query parameters.

## Configuration

All configuration is via environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `AM_LIVE_LISTEN_ADDR` | `:8080` | Listen address |
| `AM_LIVE_VEHICLE_POSITIONS_URL` | — | GTFS-RT vehicle positions feed URL |
| `AM_LIVE_TRIP_UPDATES_URL` | — | GTFS-RT trip updates feed URL |
| `AM_LIVE_STATIC_GTFS_URL` | — | Static GTFS ZIP URL |
| `AM_LIVE_POLL_INTERVAL` | `15s` | How often to poll live feeds |
| `AM_LIVE_STATIC_REFRESH_INTERVAL` | `12h` | How often to refresh static GTFS |
| `AM_LIVE_REQUEST_TIMEOUT` | `10s` | HTTP client timeout |
| `AM_LIVE_USER_AGENT` | `am-live/0.1` | User-Agent sent to upstream feeds |
| `AM_LIVE_HA_STATE_DB_PATH` | — | Path to Home Assistant `home-assistant_v2.db` (optional) |
| `AM_LIVE_HA_FOCUS_HELPER_ENTITY` | — | HA input_select entity for focus target (optional) |
| `AM_LIVE_PEOPLE_CONFIG_PATH` | — | Path to people config YAML (optional) |
| `AM_LIVE_ZONES_CONFIG_PATH` | — | Path to zones config YAML (optional) |
| `AM_LIVE_BOARDS_CONFIG_PATH` | — | Path to boards config YAML (optional) |

The HA integration variables are all optional. Without them, `am-live` works as a pure GTFS-RT enrichment service.

## Adelaide Metro specifics

Route groups (the `/api/groups` endpoints) are currently hardcoded for the Adelaide Metro network in `internal/domain/types.go`. All other entities — boards, zones, people — are config-file-driven. Adapting this to another transit network means updating that file; a config-file-driven groups loader is a natural next step.

## Kubernetes

The `deploy/` directory contains a Kustomize base with a Deployment, Service, and Gateway API HTTPRoute. Update `deploy/httproute.yaml` with your hostname and `deploy/deployment.yaml` with your environment-specific values.

```bash
kubectl kustomize deploy/ | kubectl apply -f -
```

## Development

```bash
go test ./...
go build -o am-live ./cmd/am-live
```

## Verification

Once running:

```bash
curl http://localhost:8080/healthz
curl http://localhost:8080/api/vehicles | jq 'length'
```

The vehicle count will be 0 if polled outside service hours or if the upstream feed is down.
