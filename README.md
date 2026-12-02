# ImprovedTodoGo

[![CI](https://github.com/Altynbekz/ImprovedTodoGo/actions/workflows/ci.yml/badge.svg)](https://github.com/Altynbekz/ImprovedTodoGo/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-sqlc-336791?logo=postgresql&logoColor=white)
![HTMX](https://img.shields.io/badge/UI-Go%20%2B%20HTMX-3366CC)

A full-stack, production-styled Todo REST API and server-rendered HTMX web app built in **Go** and **PostgreSQL** — featuring type-safe SQL with `sqlc`, Argon2id password hashing, HS256 JWT authentication, composable HTTP middleware, and graceful shutdown.

## Highlights

- **Full CRUD for Users & Tasks** with ownership enforcement and automatic numbering for untitled tasks (`untitled`, `untitled1`, ...).
- **Security & Auth**: Argon2id password hashing (`alexedwards/argon2id`), HS256 JWTs (`golang-jwt/jwt/v5`), Bearer token auth for the JSON API, and `HttpOnly` `SameSite=Lax` cookies for the HTMX web UI.
- **Composable Middleware Pipeline**: CORS handling, custom `http.ResponseWriter` status/latency logging (`LoggingMiddleware`), and per-request `context.WithTimeout` cancellation (`TimeOutContext`).
- **Production Server Lifecycle**: Configured `http.Server` timeouts (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`) and graceful shutdown on `SIGINT`/`SIGTERM` via `signal.NotifyContext`.
- **Embedded Go + HTMX UI**: Minimalist Scandinavian editorial interface rendered with Go `html/template`, `embed.FS`, and HTMX partial swaps — zero Node/JS build toolchain.
- **Unit Tested**: Table-driven tests across `internal/auth`, `internal/todos`, and `internal/ui` using `httptest`, dependency-injected interfaces, and in-memory `database/sql/driver` mocks.

## Architecture

```mermaid
flowchart LR
    Client["Client / Browser"] --> CORS["CORS Middleware"]
    CORS --> Log["LoggingMiddleware (statusRecorder)"]
    Log --> Timeout["TimeOutContext (10s)"]
    Timeout --> Mux["http.ServeMux"]
    Mux --> API["/api/* JSON Handlers (internal/todos)"]
    Mux --> UI["/ & /ui/* HTMX Handlers (internal/ui)"]
    API --> SQLC["sqlc Queries (internal/database)"]
    UI --> SQLC
    SQLC --> PG[("PostgreSQL")]
```

## Tech Stack

- **Backend:** Go (`net/http`, `html/template`, `embed`)
- **Database:** PostgreSQL + [`sqlc`](https://sqlc.dev/) + [`goose`](https://github.com/pressly/goose) migrations
- **Auth:** Argon2id (`alexedwards/argon2id`) + JWT (`golang-jwt/jwt/v5`)
- **Frontend:** HTMX 2.0 + server-rendered HTML templates

## Project Structure

```text
.
├── cmd/api/                 # Entrypoint: env loading, Postgres ping, timeouts, graceful shutdown
├── internal/
│   ├── api/                 # ApiConfig (sqlc Queries + JWT secret)
│   ├── auth/                # Argon2id hashing, HS256 JWT issue/verify, Bearer parsing
│   ├── database/            # sqlc-generated PostgreSQL queries and models
│   ├── todos/               # JSON API handlers, models, helpers, and unit tests
│   ├── ui/                  # Embedded html/template + HTMX handlers and tests
│   ├── utils/               # Standard JSON response envelope helpers
│   └── routes.go            # Router, CORS, LoggingMiddleware, and TimeOutContext
├── sql/
│   ├── schema/              # Goose SQL migrations (users, tasks)
│   └── queries/             # SQL queries compiled by sqlc
├── assets/                  # Static editorial assets
├── FRONTEND.md              # Frontend design & API contract specification
└── sqlc.yaml                # sqlc configuration
```

## API Endpoints

All JSON responses follow `{ "code": <status>, "comment": "<message>", "data": <payload> }` (except `204 No Content`, which returns an empty body).

### Users & Auth
| Method | Path | Auth | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/user` | Public | Register a new user |
| `POST` | `/api/login` | Public | Authenticate and receive a JWT |
| `PUT` | `/api/user?username=...` | Bearer JWT | Partially update user profile |
| `DELETE` | `/api/user?username=...` | Bearer JWT | Delete user account (cascades tasks) |

### Todos
| Method | Path | Auth | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/todo` | Bearer JWT | Create a task (blank title auto-numbers) |
| `GET` | `/api/todo?username=...` | Bearer JWT | List all tasks for the user |
| `GET` | `/api/todo/{name}` | Bearer JWT | Fetch a task by exact name |
| `PUT` | `/api/todo` | Bearer JWT | Partially update a task by `id` |
| `DELETE` | `/api/todo/{id}` | Bearer JWT | Delete a task by `id` |

### Web UI (Go + HTMX)
- `GET /` — Serves the split-screen Auth page or the Todo Workspace (`HttpOnly` cookie session)
- `/ui/*` — HTMX partial endpoints for auth, task CRUD, exact-name lookup, and account settings

## Getting Started

### 1. Configure environment variables
Create a `.env` file in the project root:
```env
DB_URL="postgres://<user>:<password>@127.0.0.1:5432/<dbname>?sslmode=disable"
SECRET_KEY="your-secret-key"
```

### 2. Run database migrations
```bash
goose -dir sql/schema postgres "$DB_URL" up
```

### 3. Run the server
```bash
go run ./cmd/api
```
Open **http://localhost:8082** in your browser, or call the JSON API at `http://localhost:8082/api/*`.

## Development

```bash
# Static analysis & unit tests
go vet ./...
go test -v ./...

# Regenerate Go code after editing sql/queries/ or sql/schema/
sqlc generate
```
