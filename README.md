# Go proof of concept – local setup shaped like apply.build

A proof of concept for **implementation option 2** of Brick Layout Manager, a browser tool for designing LEGO layout modules. The specifications (`docs/`, cited below as spec/NN, ui/NN, tech/NN and implementation-option/NN) are kept outside this repository, next to it in the owner's working folder. The backend language (PHP or Go) is still **Open**; this code exists to try the Go option and its local setup, not to decide it. The libraries used here (listed below) don't settle the Open library list either.

## What it proves
- **One Go binary** serves the static frontend from a folder and the JSON API under `/api` (tech/01, tech/02).
- **Sign up, sign in and sign out** with server-side sessions handled by the `scs` library (tech/01): a 256-bit random token in an `HttpOnly`, `Secure`, `SameSite=Lax`, `__Host-` cookie and the session in PostgreSQL; a new token at every sign-in; a 30-day idle limit extended on every use, and an absolute limit of 2 months after sign-in (`SESSION_ABSOLUTE_DAYS`, default 60); blocked members are signed out at once. All of one member's sessions can be ended together, ready for blocking and password reset (`internal/web/sessions.go`). Passwords are hashed with argon2id (OWASP settings), and a wrong email takes as long as a wrong password.
- **Profiles:** a public page per member (`/u/:id`) with bio, website and public modules – never the email (rules 42, 65) – and `/account` to edit your own display name, bio and website.
- **Gallery** (`/gallery`): public, non-empty modules of active members, newest change first, with search by module or builder name and "Load more" (rules 51, 57–58, 64). Thumbnails are drawn on a canvas from the rectangles, in the 42 colours of spec/05.
- **Module view** (`/m/:id`) with the visibility rules: hidden modules are "not found" for others, and rectangle notes are only sent to the owner (rules 4, 43, 49, 51). The owner gets an **Edit** button.
- **The look from Claude Design:** the front page and the editor follow the canvases "LEGO Layout Manager – Front page" and "LEGO Module Editor – mobile design"; their colours and shapes are the tokens in `frontend/public/css/tokens.css`. System fonts, no font files (ui/01).
- **Front page** (`/`): a hero for visitors, "Welcome back" with **New module** for members, and the six most recently changed public modules. Events are left for phase 2.
- **My modules** (`/modules`): search, sort and visibility filter; each module's ⋯ menu has Rename, Duplicate, Make public / Hide (disabled with "Draw something first" when empty, rule 64), Copy link and Delete. Modules hidden by an admin are locked cards with only Delete (rule 46). **New module** asks for a name and size and opens the editor; new modules are Hidden (rule 44).
- **Module editor** (`/modules/:id/edit`), as in ui/02:
  - the grid with stud rulers, – / + / fit, pinch zoom and two-finger pan, wheel zoom and Space or middle-button pan on desktop; LEGO studs drawn over the module, as in every module picture;
  - drawing by tapping two corners (the same stud twice gives 1×1, rule 13), plus click-and-drag with a mouse; selecting by tapping; moving and resizing by tapping a handle (or **Move on grid**) and then a stud, or by dragging with a mouse;
  - the rectangle list (top of the list drawn on top) with the selected row expanded: recent colours and **All colours**, note, X / Y / Width / Height steppers, Top / Up / Down / Bottom, Duplicate, Move on grid, Delete;
  - **Module details**: name, Public switch, description, Project URL, module size with a trim warning, rectangle count, history, Copy link, Delete;
  - undo / redo, keyboard shortcuts (ui/01), **autosave** about a second after each change with "Saving… / Saved / Not saved – retrying" (rules 14–16), and a confirmation before leaving with unsaved changes;
  - the **changed-elsewhere** check: every save names the version it started from; if the module changed meanwhile, the save is refused and the editor shows **Reload** (rule 59).
- **Module history:** the activity log records created, edited (at most once per 15 minutes, rule 67), renamed, made public, hidden, duplicated and deleted; the owner sees it in Module details (rule 66).
- **Demo data in test mode:** an empty database is filled with four members and eight modules (see below).
- **App routes** such as `/m/abc123` load `index.html`; a missing file such as `/js/missing.js` is 404; directories are never listed.
- **`/api/health`** (GET and HEAD) checks the database and reports test mode, as apply.build's health check needs (tech/03, tech/04).
- **Migrations run at start-up** from embedded SQL files; if they fail, the app doesn't start.
- **Security headers** (CSP and the rest from tech/02), **`Cache-Control: no-cache` + ETag** on static files, **`no-store`** on API answers, the **1 MiB body limit** (413) and the **cross-site request check** (Go 1.25+ `http.CrossOriginProtection`, 403).
- **Access log** with the forwarding headers, so the first deploy shows what apply.build's edge actually sends (open question in tech/04).
- **A small image** that runs as a non-root user, with no shell, and works read-only.

Libraries besides the standard library, all on the Go option's shortlist:
- `jackc/pgx/v5` – PostgreSQL
- `alexedwards/scs/v2` with its `pgxstore` – sessions; its background clean-up is turned off, and expired sessions are deleted at start-up instead
- `go-chi/chi/v5` – routing and middleware (route groups such as "signed-in members only", crash recovery, HEAD for GET routes)
- `golang.org/x/crypto` – argon2id password hashing

## Demo accounts (test mode only)
All use the password `brick-demo-password`.

| Email | Display name | What it shows |
|---|---|---|
| anna@example.com | Anna Admin | Admin (first account, rule 28); can open hidden modules and see blocked members' modules |
| ben@example.com | Ben Builder | Owns a hidden module ("Secret project") only he and admins can open |
| cleo@example.com | Cleo Crafter | An ordinary member |
| bob@example.com | Blocked Bob | Blocked: can't sign in; his public module appears nowhere |

The demo data is added only when the database has no users. `docker compose down -v` wipes the database, so the next start adds it again.

## Layout
```
Dockerfile               the image apply.build builds – it needs the Dockerfile at the repository root
.dockerignore            sends only go.mod, go.sum, cmd/, internal/ and frontend/ to the build, without tests or .env
.github/workflows/ci.yml CI: formatting, vet, unit and integration tests against PostgreSQL 17, and an image build
go.mod, go.sum           Go 1.27.4; module github.com/InfamousQ/brick_layout_manager
cmd/app/main.go          the binary: serve (default) and healthcheck
internal/web/            HTTP layer: routes (chi), static files, /api, sessions (scs), middleware – with tests
internal/domain/         rules without the database: validation of accounts and modules, who may see what – with tests
internal/auth/           IDs, session limits, argon2id password hashing – with tests
internal/db/             data layer: connection, migrations, every SQL statement
  migrations/*.sql
internal/seed/           demo data for test mode
frontend/public/         the static frontend: index.html, css/, js/ (ES modules, no libraries)
  css/                   tokens.css (design tokens), base.css, components.css, screens/*.css
  js/core/               dom helper, API client, session, router (with a leave guard), store, undo history, autosave
  js/model/              pure functions: colours.js (the 42 colours, generated from docs/spec/05-colours.md),
                         module.js (rectangle edits, resize trimming), geometry.js (zoom, pan, stud hit testing)
  js/render/             draws module pictures on a canvas, with LEGO studs (thumbnails, module view, front page); the editor grid uses the same studs
  js/ui/                 dialogs and sheets, menus, steppers, colour picker, toasts, icons, module cards
  js/screens/            one file per screen; editor/ holds the editor's grid, list, details sheet and conflict message
Makefile                 tests and checks in the Go image: make test, make test-all, make check
compose.yaml             local environment: edge + app + PostgreSQL 17 + Mailpit
dev/edge/Caddyfile       the local stand-in for apply.build's edge
.env.example             the environment variables to set on apply.build
```

## Running it locally
Needs Docker with Compose v2 (`docker compose`). From the repository root:

| | Command |
|---|---|
| Start, rebuilding the app on every Go change | `docker compose up --build --watch` |
| Start in the background (no automatic rebuilds) | `docker compose up -d --build --wait` |
| Rebuild the app by hand | `docker compose up -d --build app` |
| Logs | `docker compose logs -f app` |
| Stop | `docker compose down` |
| Stop and wipe the database | `docker compose down -v` |

- **App through the edge:** https://localhost:9443 (accept Caddy's local certificate once)
- **App directly:** http://localhost:9080
- **Mail:** http://localhost:9025
- Host ports can be changed with `EDGE_PORT`, `APP_PORT` and `MAIL_PORT` if something else uses them.
- **Frontend changes** show up on reload: `frontend/public/` is mounted into the container.
- **Go changes** (`cmd/`, `internal/`, `go.mod`, `go.sum`) rebuild the image and restart the app when `--watch` is on; it takes about 20 seconds.

The local environment copies apply.build's shape: HTTPS ends at the edge, plain HTTP goes to the app on port 8080, bodies are limited to 1 MiB and requests to 60 s, the app gets the Tiny size (0.25 vCPU, 256 MiB) and a read-only disk, and PostgreSQL is version 17.

### Tests
Go doesn't need to be installed: the `Makefile` runs Go in its Docker image. From the repository root:

| Command | What it does |
|---|---|
| `make test` | Unit tests. No database needed; the integration tests are skipped, not failed. |
| `make test-all` | Unit and **integration tests** (sign-up, sessions and their limits, profile updates, gallery, visibility and notes, the module lifecycle with conflicts, auto-hide and history) against the real PostgreSQL. Starts the `db` service if it isn't running; each test creates its own database and drops it afterwards, so the demo data isn't touched. |
| `make check` | Formatting check, `go vet` and all tests – what CI runs (`.github/workflows/ci.yml`). |
| `make fmt-fix` | Formats the Go files. |
| `make` | Lists the targets. |

Add `RUN=<name pattern>` to run only some tests and `V=1` to list each one, e.g. `make test-all RUN=Session V=1`. Go's build and module caches are kept in `.cache/` (ignored by git and the image build), which makes repeated runs fast; `make clean-cache` deletes them. With Go 1.27.4 installed locally, `go test ./...` works too (with `TEST_DATABASE_URL` for the integration tests).

The screens were also checked in headless Chrome at phone (390 × 844, touch) and desktop (1280 × 860) size: front page, menus, My modules, New module, drawing by tap and by drag, 1×1, corner moves, steppers, notes, undo / redo, colours, Module details with publishing and a trimming resize, the changed-elsewhere dialog, keyboard shortcuts, deleting, gallery, module view, profile and account, with no console errors or CSP violations. That browser test isn't part of the repository yet, and neither are unit tests for `js/model/` (tech/02 plans a browser test page for them).

## Deploying to apply.build
apply.build builds from a fresh clone of the GitHub repository (`InfamousQ/brick_layout_manager`), using the `Dockerfile` at the repository root. Its docs describe no setting for a Dockerfile in a subfolder, which is why this folder is the repository root.

1. **Push** to the `main` branch on GitHub; every push to `main` deploys, so changes go through pull requests with CI passing.
2. **Create a database:** PostgreSQL 17, Tiny.
3. **Deploy App:** select the repository and the `main` branch, build mode **Dockerfile**.
4. **App settings:**
   - **Container port:** `8080` (the port the app listens on).
   - **Health Check Path:** `/api/health` (the default `/` would only prove the static files are served).
   - **Environment variables** (see `.env.example`):
     - `DATABASE_URL` – copy the **Connection URI** from the database's Credentials tab;
     - `TEST_MODE` – `on` for the test server;
     - `SESSION_ABSOLUTE_DAYS` – days from sign-in until a session ends however much it's used; `60` (2 months) when not set;
     - `GOMEMLIMIT` – `200MiB` for Tiny (`450MiB` for Small).
   - **Resource package:** Tiny.
5. **Connect the database to the app** on the database's **Connections** tab; databases only accept connections from apps connected to them.
6. **Redeploy** after changing settings: apply.build applies them on the next deployment.

### Things the first deploy should confirm
- The **access log** shows which forwarding headers the edge sends (`x_forwarded_for`, `x_forwarded_proto`, `x_real_ip`).
- Whether the database's connection URI requires SSL; pgx follows whatever the URI says.
- The 1 MiB limit (413) and the health check status in the dashboard.
- Memory use under real traffic, to confirm the Tiny size.

## Not in this proof of concept
Email confirmation (rule 55 – members can create modules without confirming) and password reset, email sending, rate limits on sign-in and sign-up, account deletion, admin screens (including the admin activity log and admins deleting other members' modules), reordering rectangles by dragging on desktop (the buttons work everywhere), the daily clean-up and compression of responses. Mailpit is in the local environment for when email is added.

Values chosen for the proof of concept, not yet in the specs: display names 2–40 characters, passwords at least 10 characters, 24 modules per gallery page, at most 1 000 rectangles per module (Proposed in tech/03), the starter set of recent colours, and that changing visibility doesn't count as an edit (Proposed in tech/03).

API paths (tech/03 lists the endpoints without fixing paths):

| Endpoint | Path |
|---|---|
| Sign up / sign in / sign out | `POST /api/auth/sign-up`, `/api/auth/sign-in`, `/api/auth/sign-out` |
| Current user, update account | `GET /api/me`, `PATCH /api/me` |
| Gallery, profile | `GET /api/gallery?q=&owner=&offset=`, `GET /api/profiles/:id` |
| Get module | `GET /api/modules/:id` |
| List my modules | `GET /api/modules?q=&sort=changed\|name\|created&visibility=` |
| Create module | `POST /api/modules` – `{name, width, height}` |
| Save module (autosave) | `PUT /api/modules/:id` – the whole module plus `baseUpdatedAt`; 409 on conflict; answers `{module, madeHidden}` |
| Rename | `PATCH /api/modules/:id` – `{name}` |
| Set visibility | `PUT /api/modules/:id/visibility` – `{visibility}` |
| Duplicate | `POST /api/modules/:id/duplicate` |
| Delete | `DELETE /api/modules/:id` (204) |
| Module history | `GET /api/modules/:id/history` |
