# BazarakBackend

A minimal Go + Gin + GORM + PostgreSQL backend for Bazarak: authentication,
job posts, and applications.

## Project structure

```
BazarakBackend/
├── cmd/api/main.go              # entry point
├── internal/
│   ├── config/                  # env config loading
│   ├── database/                # DB connection + auto-migration
│   ├── handlers/                 # HTTP handlers (auth, jobs, profile)
│   ├── middleware/               # JWT auth + role guard
│   ├── models/                   # GORM models
│   └── routes/                   # route registration + CORS
├── pkg/
│   ├── auth/                     # JWT generate/validate
│   └── utils/                    # password hashing
├── .env.example
└── go.mod
```

## Setup

### 1. Create the database

```bash
psql postgres
```
```sql
CREATE USER bazarak_user WITH PASSWORD 'bazarak_pass';
CREATE DATABASE bazarak_db OWNER bazarak_user;
GRANT ALL PRIVILEGES ON DATABASE bazarak_db TO bazarak_user;
```

### 2. Configure environment variables

```bash
cp .env.example .env
```

Edit `.env` and set `DB_URL`, `JWT_SECRET`, etc. The app loads `.env`
automatically on startup (no need to `export` manually).

### 3. Install dependencies

```bash
go mod tidy
```

### 4. Run the server

```bash
go run ./cmd/api
```

Tables are created automatically on startup (`AutoMigrate`). You should see:
```
🚀 Server running on port 8080
```

## API

All `/api/*` routes (except `GET /api/jobs` and `GET /api/jobs/:id`) require:
```
Authorization: Bearer <access_token>
```

### Auth

| Method | Path            | Body                                                              | Notes |
|--------|-----------------|--------------------------------------------------------------------|-------|
| POST   | `/auth/signup`  | `{ email, password, name, position, role }`                       | `role` is `"candidate"` (default) or `"employer"`. Returns `access_token`, `refresh_token`, `user`. |
| POST   | `/auth/login`   | `{ email, password }`                                              | Returns `access_token`, `refresh_token`, `user`. |
| POST   | `/auth/refresh` | `{ refresh_token }`                                                | Returns new token pair. |

### Profile

| Method | Path           | Body                                              |
|--------|----------------|---------------------------------------------------|
| GET    | `/api/profile` | —                                                   |
| PATCH  | `/api/profile` | `{ name, position, email, password }` (all optional) |

### Jobs (public)

| Method | Path             | Query params                  |
|--------|------------------|--------------------------------|
| GET    | `/api/jobs`      | `q`, `location`, `type`        |
| GET    | `/api/jobs/:id`  | —                               |

### Jobs (authenticated)

| Method | Path                                  | Role required     | Body |
|--------|---------------------------------------|--------------------|------|
| POST   | `/api/jobs`                            | employer or admin | `{ title, description, salary, skills: [string], location, type }` |
| GET    | `/api/my-jobs`                         | employer or admin | — (job posts created by current user) |
| POST   | `/api/jobs/:id/apply`                  | any user           | `{ resume_url, cover_letter }` |
| GET    | `/api/my-applications`                 | any user           | — (applications submitted by current user) |
| GET    | `/api/jobs/:id/applications`           | job owner or admin | — (applicants for that job) |
| PUT    | `/api/jobs/applications/:app_id/status`| job owner or admin | `{ status }` — one of `pending, viewed, shortlisted, rejected, hired` |

## Frontend compatibility notes

This backend matches the endpoints your existing `JobBoard.jsx` / `CreateJobForm.jsx`
already call (`GET/POST /api/jobs`, `POST /api/jobs/:id/apply`, `GET /api/my-applications`).

Two small things to update on the frontend side:

1. **Signup needs a `role`.** Only users with `role: "employer"` (or `"admin"`)
   can create job posts (`POST /api/jobs` now enforces this server-side).
   Add a role choice to your signup form — e.g. a toggle "I'm hiring" vs
   "I'm looking for a job" — and send `role: "employer"` or `role: "candidate"`.

2. **Store the role directly from the login/signup response.** Both endpoints
   now return a `user` object including `role`, so you can do:
   ```js
   localStorage.setItem('user_role', res.data.user.role);
   ```
   instead of making a separate `/api/profile` request after login.

3. **Application status update path changed slightly** — it's now
   `PUT /api/jobs/applications/:app_id/status` (not nested under `/jobs/:id/...`),
   since the application ID alone is enough to identify it.
