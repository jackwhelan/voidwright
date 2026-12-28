# Voidwright Deployment Guide

Voidwright ships in three modes from the same repository:

1. **Solo Offline PWA (GitHub Pages)** — default, zero backend required.
2. **Persistent Multiplayer Shard (Go 1.24 Server + Docker Compose)** — optional authoritative MMO backend with SQLite (default) or PostgreSQL.
3. **Native Mobile Packaging (Capacitor iOS / Android)** — wraps `./dist` using `capacitor.config.json`.

---

## 1. GitHub Pages (Solo Offline + Optional Shard URL)

Pushes to `main` automatically run `.github/workflows/deploy-pages.yml` (`npm ci`, `npm test`, `npm run build`) and publish `./dist` to GitHub Pages.

- Launches in **Solo Offline** by default with local persistence (`localStorage`).
- Players can tap **SOLO** in the top bar to open **Shard & Settings** and connect to any `wss://` Voidwright server, or launch directly with `?server=wss://shard.example.com/ws`.
- Because GitHub Pages serves over HTTPS, browsers require `wss://` (TLS) for live WebSocket shards.

---

## 2. Authoritative Go Server (Docker Compose)

1. Copy `.env.example` to `.env` and set a strong `AUTH_SECRET`:
   ```bash
   cp .env.example .env
   openssl rand -hex 32
   ```
2. Start the server (SQLite WAL stored in a persistent Docker volume):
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

### PostgreSQL Option

To scale beyond single-node SQLite, set:
```env
DB_DRIVER=postgres
DATABASE_URL=postgres://voidwright:secret@postgres:5432/voidwright?sslmode=disable
```
Both `sqlite` (`modernc.org/sqlite`, zero-CGO) and `postgres` (`pgx/v5`) implement the same `store.Store` interface with double-entry ledger validation.

### Local Dev (No Docker)

```bash
cd server
go vet ./...
go test -race ./...
go run ./cmd/voidwright-server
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
