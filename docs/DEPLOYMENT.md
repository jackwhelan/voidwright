# Voidwright Deployment Guide

Voidwright ships in three modes from the same repository:

1. **Website** — static files, playable solo with no server.
2. **Persistent Multiplayer Shard (Go 1.24 Server + Docker Compose)** — optional authoritative MMO backend with PostgreSQL (Compose) or SQLite (standalone binary).
3. **Native Mobile Packaging (Capacitor iOS / Android)** — wraps `./dist` using `capacitor.config.json`.

---

## 1. Website

`npm run build` puts the website in `./dist`. Any web server can host it as static files, over HTTPS.

- It opens on the main menu, where players sign in to a server or play offline. Solo games save in the player's browser.
- Add `?server=wss://shard.example.com/ws` to the address to fill in the server. Without it, the menu offers `wss://voidwright.jackwhelan.dev/ws`, unless you build with `VITE_SERVER_URL`.
- A site on HTTPS can only connect to a `wss://` server.

https://voidwright.jackwhelan.dev is served by the same machine as the game server: Caddy sends `/ws`, `/healthz`, `/api/status` and `/api/auth/*` to port `8080`, serves `dist` for everything else, and redirects `/` to the address with this server filled in. Running `voidwright-update` on that machine updates both.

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
   - Set `CORS_ORIGINS` to your website's address (e.g. `https://voidwright.jackwhelan.dev`) in production.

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

## 3. Android App

The app is the same client in a native shell ([Capacitor](https://capacitorjs.com)), in `android/`. It opens on the same main menu, for `wss://voidwright.jackwhelan.dev/ws`, or plays offline. It needs Android 8 or newer.

`.github/workflows/android.yml` builds it on every change to the client and starts it on an emulator. On `main` it also publishes `voidwright.apk` as a GitHub release, once the signing key below exists. The newest version is always at:

https://github.com/jackwhelan/voidwright/releases/latest/download/voidwright.apk

Update the server whenever a new app is published, so both understand the same commands. The app tells players when a newer version is out.

### Signing Key

Android only installs an update signed with the same key as the version it replaces. **Keep the key and its password safe: without them, players have to uninstall the app before they can install a new version.** Anyone who has them can publish updates that look like yours.

Make the key once, on any Linux machine:
```bash
mkdir -m 700 ~/app-key && cd ~/app-key
openssl rand -hex 16 > password.txt
openssl req -x509 -newkey rsa:2048 -nodes -days 10000 -subj "/CN=Voidwright" -keyout key.pem -out cert.pem
openssl pkcs12 -export -inkey key.pem -in cert.pem -name voidwright -passout file:password.txt -out voidwright.p12
```
On GitHub, open Settings → Secrets and variables → Actions, and add two repository secrets:

| Name | Value |
| :--- | :--- |
| `ANDROID_KEYSTORE` | Output of `base64 -w0 voidwright.p12` |
| `ANDROID_KEYSTORE_PASSWORD` | Contents of `password.txt` |

Then copy `voidwright.p12` and `password.txt` somewhere safe and delete the folder.

### Building It Yourself

This needs the Android SDK and Java 21. The result is a debug app for testing:
```bash
npm ci
npm run android
cd android && ./gradlew assembleDebug
```
Set `VITE_SERVER_URL` during `npm run android` to use another server.

### iPhone

Not built yet. It needs a Mac to build and a paid Apple developer account to share. Until then, iPhone players can open the website and use Share → Add to Home Screen.
