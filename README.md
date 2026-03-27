# rezervo-htmx

Server-rendered alternative frontend for [rezervo](https://github.com/mathias/rezervo), built with Go and HTMX.

## Prerequisites

- Go 1.23+
- Docker (for containerised dev/deployment)

## Setup

Copy `.env.example` to `.env` and fill in the values:

```sh
cp .env.example .env
```

| Variable | Description |
|---|---|
| `FUSIONAUTH_URL` | FusionAuth base URL (e.g. `http://localhost:9011`) |
| `FUSIONAUTH_CLIENT_ID` | OAuth2 client ID |
| `APP_URL` | Public URL of this app (e.g. `http://localhost:3000`) |
| `REZERVO_API_URL` | Rezervo backend API URL (e.g. `http://localhost:8000`) |
| `SECRET_KEY` | 32-byte AES key as 64 hex chars — generate with `openssl rand -hex 32` |
| `PORT` | Port to listen on (default: `3000`) |

### FusionAuth setup

The OAuth2 client must be configured as a **public client** (no client secret). Add `{APP_URL}/callback` as an authorised redirect URI and enable `offline_access` scope.

## Local development

```sh
# Run directly
go run .

# Or with Docker Compose
docker compose up --build
```

Visit http://localhost:3000.

## Deployment

The GitHub Actions workflow builds and pushes a multi-arch image (`linux/amd64`, `linux/arm64`) to GHCR on every push to `main`.
