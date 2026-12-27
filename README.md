# Voidwright — Phase 0 ("One-Gulf Vertical Slice")

A command-first tactical space exploration, mining, ship-fitting, and Star-Cluster Archipelago prototype built with a strict headless-simulation / presentation split.

## Architecture

- [`src/sim-core/`](src/sim-core/) — **Zero-DOM authoritative simulation engine** (`20 Hz` tick loop, deterministic seeded Star-Cluster Archipelago generator, sparse system delta persistence, flight/mining/combat/salvage orders, four-layer Void Gulf travel gates, Deuterium fuel synthesis, and distance-scaled insurance + persistent wrecks). Designed to extract cleanly into Phase 2+ dedicated Star System Workers.
- [`src/client-view/`](src/client-view/) — Stylized minimalist aerospace Canvas 2D renderer (`TacticalRenderer`), seamless Local System ↔ Archipelago Strategic Map zoom, command-first HUD, and Cradle Exchange station interface (`VoidwrightApp`).
- [`tests/sim-core.test.ts`](tests/sim-core.test.ts) — Vitest invariants verifying determinism, Core economy loop, Void Gulf travel gates, hazards, Deuterium refining, and insured/persistent wreck mechanics.

## Commands

```bash
npm install
npm test            # Run headless sim-core unit tests
npm run dev         # Start local Vite dev server
npm run build       # Typecheck and build standard bundle (dist/)
npm run build:single # Build self-contained single-file HTML bundle (dist-single/index.html)
```

## Controls

- **Left-click**: Select asteroid, station, drone, derelict, wreck, or charted star
- **Right-click / Double-click**: Context command (`Move`, `Mine`, `Dock`, `Engage`, `Salvage`, or `Jump`)
- **WASD / Arrow keys**: Manual flight thruster override
- **Scroll wheel / `M`**: Seamless zoom between Local System View and Star-Cluster Archipelago Map
- **`P`**: Run Deep-Space Scanner Ping
- **`X`**: All Stop · **`Space`**: Pause / Resume
