# Voidwright Deployment Guide

Voidwright ships in three modes from the same repository:

1. **Solo Offline PWA (GitHub Pages)** — default, zero backend required.
2. **Persistent Multiplayer Shard (Go 1.24 Server + Docker Compose)** — optional authoritative MMO backend with PostgreSQL (Compose) or SQLite (standalone binary).
3. **Native Mobile Packaging (Capacitor iOS / Android)** — wraps `./dist` using `capacitor.config.json`.

---

## 1. GitHub Pages (Solo Offline + Optional Shard URL)

Pushes to `main` automatically run `.github/workflows/deploy-pages.yml` (`npm ci`, `npm test`, `npm run build`) and publish `./dist` to GitHub Pages.

- Launches in **Solo Offline** by default with local persistence (`localStorage`).
- Players can tap **SOLO** in the top bar to open **Shard & Settings** and connect to any `wss://` Voidwright server, or launch directly with `?server=wss://shard.example.com/ws`.
- Because GitHub Pages serves over HTTPS, browsers require `wss://` (TLS) for live WebSocket shards.

---

## 2. Authoritative Go Server (Docker Compose)

1. Copy `.env.example` to `.env`, generate a secret and set it as `AUTH_SECRET`:
   ```bash
   cp .env.example .env
   openssl rand -hex 32
   ```
   The server refuses to start without one. Anyone who knows it can log in as any player, so keep it private.
   Changing it logs everyone out: registered players can log back in, but **guests lose access to their characters**.
2. Set `POSTGRES_PASSWORD` in `.env` before the first start. It only takes effect when the database volume is created.
   Then start the server and PostgreSQL (data lives in the `pgdata` volume):
   ```bash
   docker compose up --build -d
   ```
3. Verify health:
   ```bash
   curl http://localhost:8080/healthz
   curl http://localhost:8080/api/status
   ```
4. Terminate TLS in front of port `8080` (Caddy, Nginx, or Cloudflare Tunnel) so WebSocket clients can connect via `wss://your-domain/ws`.
   - Ensure the reverse proxy forwards `Upgrade` and `Connection: upgrade` headers for `/ws`.
   - Set `CORS_ORIGINS` to your Pages origin (e.g. `https://jackwhelan.github.io`) in production.

### Updating

Rebuild from the latest code. Existing data is kept:
```bash
git pull
docker compose up --build -d
```

### Giving Players Credits

Run this on the server's machine while it is up. It works whether or not the player is online, and callsigns ignore case:
```bash
docker compose exec voidwright-server /app/voidwright-server give-credits <callsign> <amount>
```
Without Docker, run `voidwright-server give-credits <callsign> <amount>` with the same `AUTH_SECRET` and `PORT` as the server. Grants are recorded in the ledger as `admin_grant`.

### Checking the Economy

See where credits came from and went, by day and by reason, on the running server (last 7 days unless you give another number, up to 90):
```bash
docker compose exec voidwright-server /app/voidwright-server economy-report
```

Test the game's prices and costs with scripted players. This never touches the live game or its database. It runs 3, 20 and 50 players for 30 days, which takes a few minutes and up to three CPU cores, so prefer your own machine over a busy server:
```bash
docker compose exec voidwright-server /app/voidwright-server simulate-economy
```
Add a player count and a number of days for one quicker run, such as `simulate-economy 20 14`.

### Without Docker

The server stores data in SQLite unless told otherwise:

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `AUTH_SECRET` | none, required | Signs login tokens (16+ characters). It also decides what lies on every planet, so changing it signs everyone out and redraws the ground under existing colonies. |
| `DB_DRIVER` | `sqlite` | `sqlite` or `postgres` |
| `DB_PATH` | `./voidwright.db` | SQLite file |
| `DATABASE_URL` | none | Required with `DB_DRIVER=postgres` |

```bash
cd server
AUTH_SECRET=$(openssl rand -hex 32) go run ./cmd/voidwright-server
```
Reuse the same secret between runs to keep players logged in.

### Tests

Tests use SQLite. Set `TEST_DATABASE_URL` to run the same tests on PostgreSQL; each test gets its own temporary schema. CI runs both.
```bash
cd server
go vet ./...
go test -race ./...
TEST_DATABASE_URL='postgres://user:password@127.0.0.1:5432/postgres?sslmode=disable' go test -race ./...
```

---

## 3. Mobile App Packaging (Capacitor)

The repository includes `capacitor.config.json` (`com.voidwright.app`, `webDir: "dist"`, `androidScheme: "https"`). Service worker registration in `src/main.ts` automatically skips inside native Capacitor WebViews.

```bash
npm ci
npm run build
npm install -D @capacitor/cli @capacitor/core @capacitor/android @capacitor/ios
npx cap add android   # or ios on macOS
npx cap sync
npx cap open android  # opens Android Studio for APK / AAB build
```
