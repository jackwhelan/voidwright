# Voidwright

A mobile-first (installable PWA, Capacitor-ready, desktop-compatible) tactical space exploration, economy, colony automation, and persistent multiplayer MMO simulator.

**Play:** https://voidwright.jackwhelan.dev

**Learn the game:** [player wiki](docs/wiki/README.md)

## Architecture

- [`src/sim-core/`](src/sim-core/) — **What the client works out itself**, without touching the page: the galaxy from its seed, and the prices, routes and ship stats that the map and menus preview. The rules are not here.
- [`src/client-view/`](src/client-view/) — Stylized aerospace Canvas 2D renderer (`TacticalRenderer`), `SimTransport` abstraction (`SoloRulesTransport` for solo + `RemoteWsTransport` for multiplayer), mobile-first thumb-nav & 5×5 tap-to-paint Builder (`empire-ui.ts`), multiplayer Shard/Orders/Contracts/Comms UI (`mp-ui.ts`), and zero-asset procedural Web Audio SFX (`audio.ts`), and music that follows what goes on (`music.ts`, with its tracks in [`src/music/`](src/music/README.md)).
- [`server/`](server/) — **The rules of the game**, in Go 1.24. They run as the persistent multiplayer server, and [in the browser for solo](docs/plans/one-engine.md) (WebAssembly). The server has (`gorilla/websocket`, pluggable zero-CGO SQLite WAL + PostgreSQL `pgx/v5`, double-entry ledger, bit-exact PRNG/universe parity with TypeScript, `IN_TRANSIT` restart persistence, player market orders, contracts, BPCs, chat, and Jump Relay tolls).
- [`docs/PROTOCOL.md`](docs/PROTOCOL.md) & [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md) — WebSocket v1 wire spec, Docker Compose + TLS `wss://` deployment, PostgreSQL option, and Capacitor iOS/Android packaging.

## Commands

### Web Client / PWA

```bash
npm install
npm run typecheck     # Strict TypeScript check
npm test              # Vitest unit tests (sim-core, transport, PWA/audio hygiene)
npm run build:solo    # The rules for solo play (needs Go or Docker). Run it before dev
npm run dev           # Local Vite dev server
npm run build         # Production PWA build (dist/) with SW asset injection
npm run test:browser  # after a build: offline and online play in a real browser
```

### Authoritative Go Server (Optional)

```bash
cd server
go vet ./...
go test -race ./...
AUTH_SECRET=$(openssl rand -hex 32) go run ./cmd/voidwright-server
```

Or run via Docker Compose — see [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md).

## Controls

- **Mobile / Touch**: Tap to select, tap empty space to fly there, tap quick-action bar (`Mine`, `Dock`, `Deploy`, `Jump`), drag to pan, pinch to zoom, exact 5-tab bottom bar (`System`, `Map`, `Contacts`, `Empire`, `Ship`), floating `Ping` button, and `Re-center` on the map.
- **Desktop**: Left-click select, Right-click / Double-click direct command (`Move`, `Mine`, `Dock`, `Orbit`, `Engage`, `Salvage`, `Jump`), `WASD`/Arrows manual thrust, scroll wheel or `M` (System ↔ Archipelago Map), `E` (Empire Command), `P` (Deep-Space Ping), `X` (All Stop), `Space` (Pause/Resume in Solo).
