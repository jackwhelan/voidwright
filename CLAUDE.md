# Working on Voidwright

**New here? Start with [docs/HANDOVER.md](docs/HANDOVER.md)**: what is open, what comes next, and what Jack has decided. Update it in the same pull request when you start or finish a piece of work.

- **Keep the player wiki up to date.** Any change to what players can see or do must update the matching pages in `docs/wiki/` in the same commit: new features, changed numbers, renamed buttons and removed limits. Write it for a new player, and describe only what is in the game now. Plans belong in `docs/plans/`.
- The rules exist twice: solo in `src/sim-core/` and the server in `server/internal/sim/`. Change both, and extend the shared scenario in `server/internal/sim/testdata/`.
- "Play offline" runs the server's rules in the browser (`docs/plans/one-engine.md`). The copy in `src/sim-core/` still runs the old offline game, the map and the menus. Code under `server/internal/sim/` must therefore also build with `GOOS=js GOARCH=wasm`, which `npm run build:solo` checks.
- Commands and messages between client and server are described in `docs/PROTOCOL.md`.
- Checks: `npm test` and `npm run build`, then `go vet ./...` and `go test ./...` in `server/`.
