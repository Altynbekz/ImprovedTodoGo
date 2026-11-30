# Frontend Specification — ImprovedTodoGo

This document is a complete specification for any AI or developer building the frontend for **ImprovedTodoGo**. Follow the visual direction and exact backend API contract below.

---

## 1. Visual Direction & Aesthetic

Inspired by **Jakobsen Copenhagen** (`https://jakobsencopenhagen.com/en/`): calm, high-craft Scandinavian editorial minimalism adapted for a focused personal todo workspace.

### Core Principles
- **Editorial Calm**: Generous negative space, unhurried proportions, and zero visual clutter. Avoid generic SaaS templates, neon gradients, heavy drop shadows, or overly rounded pill-heavy dashboards.
- **Tactile Warmth**: Use warm off-whites and stone tones instead of stark `#FFFFFF` and `#000000`.
- **Asymmetric Split-Screen & Hairline Grids**: Pair structured typography and forms with tall, calm minimalist photography (e.g., an uncluttered wooden desk, open linen notebook, morning light on architectural concrete, or minimal ceramic/stationery still life).
- **Subtle Motion**: Gentle opacity/translate reveals (250–400ms, `ease-out`) and quiet hover states (underline draws, subtle border darkening).

### Color Palette
| Token | Hex | Usage |
| :--- | :--- | :--- |
| `--bg-canvas` | `#F6F4EF` | Primary page background (warm ecru / paper) |
| `--bg-surface` | `#EFECE5` | Secondary panels, subtle input fills, hover surfaces |
| `--bg-elevated` | `#FAF9F6` | Modals, drawers, focused cards |
| `--text-primary` | `#1C1B19` | Headings, primary copy, active states (warm charcoal) |
| `--text-secondary` | `#6E6A62` | Descriptions, metadata, timestamps |
| `--text-muted` | `#9C968B` | Placeholders, micro-labels |
| `--border-hairline` | `#DCD7CC` | 1px dividers, table/list rules, input borders |
| `--accent-primary` | `#2C3539` | Primary CTA buttons (deep Nordic slate) |
| `--accent-warm` | `#9A5B44` | Overdue deadlines, destructive actions (muted terracotta) |
| `--accent-ok` | `#4F6354` | Success feedback (muted sage) |

### Typography
- **Primary Font**: Clean geometric / neo-grotesque sans-serif (`Inter`, `DM Sans`, or `Plus Jakarta Sans`).
- **Display / Statement Headings**: Light to regular weight (`300`–`400`), tight-to-neutral tracking, generous scale (`2rem`–`3rem`).
- **Editorial Micro-Labels**: Uppercase, `0.7rem`–`0.75rem`, wide letter-spacing (`0.14em`–`0.18em`), `--text-secondary` (e.g., `DAILY FOCUS`, `ACCOUNT`, `NEW ENTRY`).
- **Body & Metadata**: `0.95rem`–`1rem`, `1.6` line-height; use `tabular-nums` for dates and deadlines.

### Imagery & Visual Composition
- **Auth View (Split-Screen)**: 50/50 asymmetric split on desktop. Left: clean brand wordmark, uppercase eyebrow, spacious sign-in / sign-up form with bottom-border or 1px hairline inputs. Right: full-bleed minimalist still-life image (calm Scandinavian workspace, linen paper, soft shadows) with a subtle caption. Collapses cleanly on mobile.
- **Todo Workspace**:
  - **Minimal Top Bar**: Brand title on the left, subtle navigation (`Tasks`, `Search`, `Account`) and signed-in username / sign-out on the right, separated by a 1px hairline rule.
  - **Editorial Header**: Large quiet greeting or section title (e.g., *"Today's Index"*) paired with a small minimalist visual banner or framed still-life thumbnail that grounds the page without crowding the task list.
  - **Two-Column Layout**:
    - Left column (~35%): Calm "New Task" composer (title optional — note backend auto-numbers untitled tasks, description required, optional deadline picker).
    - Right column (~65%): Search-by-name bar + hairline-divided editorial task list showing task name, description, formatted deadline, and created/updated metadata.

---

## 2. Backend API Contract

- **Base URL**: `http://localhost:8082` (configurable via env/constant)
- **CORS**: Server allows `GET, POST, PUT, DELETE, OPTIONS` and headers `Authorization, Content-Type`.
- **Auth Header**: Protected endpoints require:
  ```http
  Authorization: Bearer <jwt_token>
  ```

### Standard Response Envelope
All JSON responses (success and error) use this structure:
```json
{
  "code": 200,
  "comment": "Human-readable status message",
  "data": {}
}
```
- On errors, `data` is omitted (`code` + `comment` only).
- On `204 No Content` (`PUT /api/user`, `DELETE /api/user`), the response body is **empty** — do **not** call `response.json()` when `response.status === 204`.

---

### Endpoints

#### 1. Create User (Sign Up)
- **Request**: `POST /api/user` (Public)
- **Body**:
  ```json
  {
    "first_name": "Altyn",
    "last_name": "Bek",
    "username": "altyn",
    "email": "altyn@example.com",
    "password": "password123"
  }
  ```
- **Validation**: `username` required, `email` required, `password` ≥ 8 characters (trimmed).
- **Responses**:
  - `201 Created`: User created.
  - `400 Bad Request`: Missing fields, short password, or invalid JSON.
  - `409 Conflict`: Email or username already exists.
- **Note**: After signup, redirect or prompt the user to log in via `POST /api/login` to obtain a JWT.

---

#### 2. Login
- **Request**: `POST /api/login` (Public)
- **Body**:
  ```json
  {
    "email": "altyn@example.com",
    "password": "password123"
  }
  ```
- **Validation**: `email` must contain `@`; `password` ≥ 8 characters.
- **Response (`200 OK`)**:
  ```json
  {
    "code": 200,
    "comment": "User logged in successfully",
    "data": {
      "first_name": "Altyn",
      "last_name": "Bek",
      "username": "altyn",
      "email": "altyn@example.com",
      "token": "<jwt_string>",
      "created_at": "2026-11-28T10:00:00Z",
      "updated_at": "2026-11-28T10:00:00Z"
    }
  }
  ```
- **Error Responses**: `400 Bad Request`, `401 Unauthorized` (`"Wrong password or email"`).
- **Client State**: Persist `data.token` and `data.username` (plus profile fields) — `username` is required as a query parameter by `GET /api/todo`, `PUT /api/user`, and `DELETE /api/user`. JWT expires after **1 hour**; on any `401`, clear session and return to login.

---

#### 3. Update User Profile
- **Request**: `PUT /api/user?username=<current_username>` (Bearer JWT required)
- **Body** (partial updates supported — empty/omitted fields keep existing values):
  ```json
  {
    "first_name": "NewFirst",
    "last_name": "NewLast",
    "username": "newusername",
    "email": "new@example.com",
    "password": "newpassword123"
  }
  ```
- **Rules**:
  - `username` query param must match the authenticated user's current username (`403 Forbidden` if mismatched).
  - If `password` is provided, it must be ≥ 8 characters and **different** from the current password (`400 Bad Request` if same).
- **Responses**:
  - `204 No Content` (empty body — if `username` was changed, update stored `username` in client state).
  - `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`, `409 Conflict` (duplicate email/username).

---

#### 4. Delete User Account
- **Request**: `DELETE /api/user?username=<current_username>` (Bearer JWT required)
- **Responses**:
  - `204 No Content` (empty body — cascades and deletes all user tasks; clear local session and redirect to login).
  - `400 Bad Request` (missing username), `401 Unauthorized`, `403 Forbidden` (username mismatch).

---

#### 5. Create Todo
- **Request**: `POST /api/todo` (Bearer JWT required)
- **Body**:
  ```json
  {
    "task_name": "Draft architecture notes",
    "task_desc": "Outline endpoints and response schemas",
    "deadline": "2026-12-01T18:00:00Z"
  }
  ```
- **Rules**:
  - `task_desc` is **required** (non-empty after trim).
  - `task_name` is **optional** — if omitted or blank, the backend automatically assigns `"untitled"`, `"untitled1"`, `"untitled2"`, etc.
  - `deadline` is **optional** — when provided, send an **RFC 3339** ISO timestamp (`new Date(val).toISOString()`). If no deadline is selected, **omit `deadline`** from the JSON payload (do not send `""`).
- **Response (`201 Created`)**:
  ```json
  {
    "code": 201,
    "comment": "Task was created successfully",
    "data": {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "created_at": "2026-11-28T12:00:00Z",
      "updated_at": "2026-11-28T12:00:00Z",
      "task_name": "Draft architecture notes",
      "task_desc": "Outline endpoints and response schemas",
      "deadline": "2026-12-01T18:00:00Z",
      "user_id": "111e8400-e29b-41d4-a716-446655440000"
    }
  }
  ```
  *(Note: `deadline` is omitted from `data` when no deadline was set.)*

---

#### 6. Get All Todos
- **Request**: `GET /api/todo?username=<current_username>` (Bearer JWT required)
- **Response (`200 OK`)**:
  ```json
  {
    "code": 200,
    "comment": "The tasks were successfully retrieved",
    "data": [
      {
        "id": "...",
        "created_at": "...",
        "updated_at": "...",
        "task_name": "...",
        "task_desc": "...",
        "deadline": "...",
        "user_id": "..."
      }
    ]
  }
  ```
- Returns `data: []` when the user has no tasks yet.
- **Error Responses**: `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`.

---

#### 7. Get Todo By Exact Name
- **Request**: `GET /api/todo/{name}` (Bearer JWT required; URL-encode `{name}` with `encodeURIComponent(name)`)
- **Response (`200 OK`)**: Single `TaskResponse` object in `data`.
- **Error Responses**: `400 Bad Request`, `401 Unauthorized`, `404 Not Found`.

---

#### 8. Update Todo
- **Request**: `PUT /api/todo` (Bearer JWT required)
- **Body** (`id` required; `task_name`, `task_desc`, and `deadline` are optional — omitted/empty fields keep existing values):
  ```json
  {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "task_name": "Updated task title",
    "task_desc": "Updated description",
    "deadline": "2026-12-05T18:00:00Z"
  }
  ```
- **Rules**:
  - `id` is automatically supplied from the task object returned by `GET /api/todo`.
  - If `task_name` changes to a name already used by another task of the same user, returns `409 Conflict`.
  - Omit `deadline` when not changing it (do not send `""`).
- **Response (`200 OK`)**: Updated `TaskResponse` object in `data`.
- **Error Responses**: `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`, `409 Conflict`.

---

#### 9. Delete Todo
- **Request**: `DELETE /api/todo/{id}` (Bearer JWT required; `{id}` is the task UUID)
- **Responses**:
  - `204 No Content` (empty body — do not call `response.json()`).
  - `400 Bad Request` (invalid UUID), `401 Unauthorized`, `404 Not Found` (task does not exist or belongs to another user).

---

## 3. Tech Stack — Go (`html/template`) + HTMX

Build the frontend using **Go server-rendered HTML templates + HTMX** (no React/Vue/Node build toolchain):

- **Templates**: Standard Go `html/template` (e.g. `web/templates/` embedded via `//go:embed` or loaded on startup) with a base layout and reusable HTML partials (`task_list.html`, `task_item.html`, `task_edit_form.html`, `notice.html`, `account.html`).
- **Interactivity**: Load HTMX (e.g. `https://unpkg.com/htmx.org@2.0.4`) and use `hx-get`, `hx-post`, `hx-put`, `hx-delete`, `hx-target`, and `hx-swap` for partial page updates without full reloads.
- **Keep `/api/*` JSON endpoints untouched**: Mount HTMX UI routes under `/ui/*` (and `/` for the main page) in Go, reusing `api.ApiConfig` (`cfg.Db`, `cfg.SecretKey`) or calling the same business logic, so the existing JSON API contract in Section 2 stays 100% intact.
- **Session / Auth for HTMX**: Store the JWT in an `HttpOnly`, `SameSite=Lax` cookie (`http.SetCookie`) on login from the HTMX UI (or attach `Authorization: Bearer` via `htmx:configRequest` if calling `/api/*` directly), and redirect to login (`HX-Redirect: /`) on `401 Unauthorized`.
- **Static Assets**: Serve minimalist imagery (such as `assets/editorial-still.jpg`) and stylesheets cleanly alongside the Go templates.

---

## 4. Implementation Guidelines for AI Builders

1. **Only wire implemented capabilities**: Support Sign Up, Login, Update Profile, Delete Account (with confirmation modal), Create Todo, List Todos, Lookup Todo by Exact Name, and Update Todo (`PUT /api/todo`). Do not wire `DELETE /api/todo` yet (not implemented on the backend).
2. **Display backend `comment` messages**: Surface `response.comment` cleanly in subtle inline banners/toasts rather than `alert()`.
3. **Graceful Empty & Loading States**: Show calm editorial empty states (e.g., *"No entries yet — begin with a single note."*) and subtle loading indicators.
4. **Account Deletion Guard**: Require an explicit confirmation modal before calling `DELETE /api/user?username=...`.
5. **Responsive Design**: Ensure the split-screen auth view and two-column workspace stack cleanly on mobile viewports (`< 768px`) with comfortable padding and touch-friendly controls.
