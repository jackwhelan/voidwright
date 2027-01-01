# Working on Voidwright

**New here? Start with [docs/HANDOVER.md](docs/HANDOVER.md)**: what is open, what comes next, and what Jack has decided. Update it in the same pull request when you start or finish a piece of work.

- **Keep the player wiki up to date.** Any change to what players can see or do must update the matching pages in `docs/wiki/` in the same commit: new features, changed numbers, renamed buttons and removed limits. Write it for a new player, and describe only what is in the game now. Plans belong in `docs/plans/`.
- The rules exist once, in Go, in `server/internal/sim/`. The server runs them online, and the browser runs them for solo (`docs/plans/one-engine.md`). They must therefore also build with `GOOS=js GOARCH=wasm`, which `npm run build:solo` checks.
- `src/sim-core/` is only what the client works out itself: the galaxy from its seed, and previews of prices, routes and ship stats. When you change one of those formulas in Go, change it there too. `tests/parity.test.ts` fails if they differ.
- Extend the scenario in `server/internal/sim/testdata/` with new rules. After changing a rule on purpose, record its results with `go test ./internal/sim -run TestRecordedResults -update` in `server/`, and check what differs.
- `tests/messages.test.ts` replays real server messages through the client, and `tests/previews.test.ts` holds its previews of trips and jobs to what they really cost. Record both again in the same way, with `-run TestRecorded`, after changing messages, routes or workshops.
- Commands and messages between client and server are described in `docs/PROTOCOL.md`.
- Checks: `npm test` and `npm run build`, then `npm run test:browser` after changes to offline play or its save, touch, the start screen or the connection, then `go vet ./...` and `go test ./...` in `server/`.
