# Portfolio API

A small Go backend for a personal portfolio site. SQLite storage, OpenAPI docs served from the binary,
simple-but-solid admin security, and one dependency (the SQLite driver).

## Quick start

```bash
go mod tidy            # first time only: fetches modernc.org/sqlite and writes go.sum
make seed              # optional: sample profile, projects, skills
make run               # http://localhost:8080
```

With no config in development, a random admin password is printed at startup.
Then open **http://localhost:8080/docs** (Swagger UI; click *Authorize* after logging in), or from a terminal:

```bash
curl localhost:8080                      # <- the surprise: a business card
curl -s -X POST localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
     -d '{"password":"<printed password>"}'
```

## What it serves

| Area | Endpoints | Access |
|---|---|---|
| Projects | `GET/POST /api/v1/projects`, `GET/PUT/PATCH/DELETE /api/v1/projects/{slug}` | read public, write admin |
| Connections (contact form) | `POST /api/v1/connections` public; list/get/patch/delete admin | see below |
| Profile | `GET/PUT /api/v1/profile` (singleton) | read public, write admin |
| Experience, Skills | `GET/POST`, `PUT/DELETE /{id}` | read public, write admin |
| Auth | `POST /api/v1/auth/login` | public, rate limited |
| System | `/healthz`, `/api/v1/stats` (admin), `/docs`, `/openapi.yaml`, `/card` | |

**Project fields:** `name`, `role`, `status` (`planned`, `in_development`, `beta`, `deployed`, `maintenance`, `paused`, `archived`),
`architecture` (list of languages/tools), `license`, `is_public` + `code_url` (required together), `live_url`, `summary`, `overview`,
`featured`, `visible` (false = draft, admin-only), `sort_order`, `started_at`. Filter with `?status=&tech=&featured=&q=&limit=&offset=`.

## Security model

- **Login**: `POST /auth/login` checks the admin password (PBKDF2-HMAC-SHA256, 600k iterations, constant-time compare) and returns a
  1-hour HS256 token. Send `Authorization: Bearer <token>`. The token header is pinned (no `alg` confusion), issuer/subject/expiry are checked.
- **Rate limits** per client IP: login 5 burst then ~5/min; contact form 3 burst then 1/min. In-memory, single instance.
- **Contact form**: honeypot field `website`, validation, IPs stored only as a salted truncated hash, optional webhook ping.
- **Hardening**: 1 MiB body cap, strict JSON (unknown fields rejected), http(s)-only URLs, security headers, CORS allow-list,
  production refuses to start without a password hash and a 32+ char token secret.
- **Behind a proxy?** Set `PORTFOLIO_TRUST_PROXY=true` only if your proxy overwrites `X-Forwarded-For`; otherwise rate limits see the proxy's IP.

Production setup:

```bash
printf '%s' 'a-long-passphrase' | ./bin/server hashpw     # -> PORTFOLIO_ADMIN_PASSWORD_HASH
openssl rand -base64 48                                   # -> PORTFOLIO_TOKEN_SECRET
```
Rotating `PORTFOLIO_TOKEN_SECRET` invalidates all issued tokens. See `.env.example` for every setting.

## Errors

Every error, including 404/405 for unknown routes, uses one shape:

```json
{"error": {"code": "validation_failed", "message": "one or more fields are invalid",
           "details": [{"field": "email", "message": "must be a valid email address"}], "request_id": "..."}}
```
Lists are `{"data": [...], "meta": {"total", "limit", "offset"}}`. Full table of codes is in the docs.

## The extras

- `curl <host>/` prints a colourful terminal business card (profile, projects with status, links, and a copy-paste command to message you).
  `?format=json` / `/card?color=false` to override.
- `GET /api/v1/projects/{slug}/badge.svg` is an embeddable status badge for READMEs.

## Layout

```
cmd/server        main: serve | seed | hashpw
internal/api      routes + handlers (one file per resource)
internal/httpx    error type, JSON helpers, validation, context
internal/middleware  request id, logging, recover, headers, CORS, body limit, rate limit, auth
internal/auth     password hashing + tokens (stdlib only)
internal/store    SQLite access + embedded migrations (add NNNN_name.sql to evolve the schema)
internal/model    domain types      internal/config  env loading
internal/docs     openapi.yaml (embedded) + docs page
internal/card, notify, seed
```

## Development

`make test` runs the suite with the race detector. One test fails if `openapi.yaml` and the registered routes ever drift apart,
so update the spec whenever you add a route. `make build` produces a static binary (no CGO); the Dockerfile builds a distroless image
(mount a volume at `/data`).
