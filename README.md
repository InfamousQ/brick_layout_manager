# Brick Layout Manager

A browser tool for designing LEGO layout modules. Members draw a module as coloured, ordered plates on a stud grid; modules are saved on the server, can be kept hidden or made public, and public ones appear in a gallery and on the builder's profile page. Admins manage members, roles and sign-ups.

This repository is a proof of concept of the app written in Go, deployed to apply.build.

## Architecture
- **One Go binary in one container.** It serves the static frontend and the JSON API under `/api` from the same origin.
- **Frontend:** plain HTML, CSS and JavaScript as native ES modules – no libraries, no build step. A small client-side router renders the screens and calls `/api`. The interface is in English, Finnish and Swedish: the texts live in `js/i18n/`, and the API sends error codes that the frontend words in the member's language.
- **Backend:** HTTP routing with `chi`, server-side sessions with `scs` stored in PostgreSQL, argon2id password hashing, rate limits for sign-up and sign-in, security headers (CSP) and cross-site request checks.
- **Database:** PostgreSQL 17 through `pgx`, with explicit SQL and no ORM. Migrations are embedded in the binary and run at start-up.
- **Hosting:** apply.build builds the root `Dockerfile` and runs it behind its HTTPS edge. Locally, `compose.yaml` copies that setup: a Caddy edge, the app, PostgreSQL and Mailpit.

## Repository
```
cmd/app/            main: starts the server (default) or runs the container health check
internal/web/       HTTP layer: routes, API handlers, sessions, rate limits, middleware, static files
internal/domain/    business rules without the database: validation, who may see what, the colours
internal/picture/   module and layout pictures as SVG files (/m/<id>.svg, /l/<id>.svg)
internal/auth/      IDs, session limits, password hashing
internal/db/        data layer: connection, migrations (migrations/*.sql), all SQL
internal/seed/      demo data loaded into an empty database in test mode
frontend/public/    the static frontend
  js/core/          API client, session, router, store, undo history, autosave, language (i18n.js)
  js/i18n/          the interface texts: en.js (main), fi.js, sv.js – the same keys in each
  js/model/         pure functions: colours, module edits, grid geometry
  js/render/        draws module and layout pictures on a canvas; loads the server's SVG pictures
  js/ui/            shared components: dialogs, menus, colour picker, toasts
  js/screens/       one file per screen; editor/ holds the module editor
  css/              design tokens, base styles, components, per-screen styles
Dockerfile          the production image
compose.yaml        local environment (edge, app, PostgreSQL, Mailpit); dev/edge/ holds the edge config
Makefile            tests and checks run in the Go Docker image (`make` lists the targets)
.github/workflows/  CI: formatting, vet, unit and integration tests, image build
.env.example        environment variables the app reads
```
