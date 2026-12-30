# Plan: one set of rules for solo and online

[Back to overview](README.md). **Built.** "Play offline" runs the server's rules, and the old copy is gone.

**Decided by Jack, 2026-12-30:** keep the present technology (Go, PostgreSQL, TypeScript and Capacitor), and let solo run the server's rules instead of its own copy.

## Why

Every rule used to be written twice: in TypeScript for solo and in Go for the server. Wear, ship building, living colonies and raids would each have been built twice, and then kept the same. Now they are built once, in `server/internal/sim/`.

## How it works

The server's world is compiled to WebAssembly, a format that browsers run at close to full speed. The website, the Android app and a later iPhone app all show the same web client, so one build serves all three.

```mermaid
flowchart LR
    C["Game client"] -->|"same messages"| S["Online: the server"]
    C -->|"same messages"| W["Solo: a background thread on your device"]
    S --> G["One set of rules, in Go"]
    W --> G
    S --> P[("PostgreSQL")]
    W --> D[("The device's own storage")]
```

| Part | Where |
|---|---|
| One solo game: open, command, step, save | `server/internal/solo/` |
| The build for browsers | `server/cmd/voidwright-solo/`, `scripts/build-solo.mjs` |
| Saves | `server/internal/store/local.go`, written to IndexedDB |
| Time away, and what a server never saves (market prices, ore deposits) | `server/internal/sim/solo.go` |
| Background thread | `src/client-view/solo-worker.ts` |
| Connection, pause and 2× speed | `src/client-view/solo-transport.ts` |

The client can't tell the difference: it gets the same updates that a server sends, 20 a second, and smooths them in the same way.

## What was measured

On a development computer, in Chromium, on 30 December 2026:

| | |
|---|---|
| Extra download | 2.8 MB, only when the mode is first opened. The Android app has it built in. |
| Time to start | About 1 second, also after 3 days away |
| Drawing with the page slowed down 4× | 60 frames a second, with some at 30 |
| Without a network | Works, once it has been opened before |

Jack has since played it on a phone. No older phone has been tried.

## Picking this up

For anyone, or any Claude, continuing without the earlier conversation. Written 30 December 2026.

**State.** The trial came with [pull request 53](https://github.com/jackwhelan/voidwright/pull/53). Jack played it on 30 December 2026 and said it "works great". [Pull request 55](https://github.com/jackwhelan/voidwright/pull/55) made it the real offline mode, and the pull request that brought this text removes the old copy. Nothing is left to build. What to try is in the table below.

**What is still in TypeScript.** `src/sim-core/` holds what the client works out itself: the galaxy and its systems from the seed, planet profiles, and previews of ship stats, jumps, tolls, prices, recipes, station grids and refunds. When one of those formulas changes in Go, change it there too. `tests/parity.test.ts` compares most of them with what `TestRecordedResults` recorded on the server. Tolls, sale prices and job plans are not compared.

**Build and run**

```bash
npm ci
npm run build:solo   # writes public/solo/rules.bin and go.js, needs Go or Docker
npm run dev          # then choose "Play offline"
```

- Run `build:solo` again after any change under `server/`, then restart `npm run dev`: without the files, "Play offline" only shows a message.
- `public/solo/` is not in git. `npm run build` and `npm run android` make it themselves.
- Tests: `npm test`, and `go vet ./...` and `go test ./...` in `server/`. The ones for this are `server/internal/solo/solo_test.go`, `server/internal/sim/solo_test.go`, `server/internal/store/local_test.go` and `tests/solo-transport.test.ts`.
- After changing a rule on purpose, run `go test ./internal/sim -run TestRecordedResults -update` in `server/`, and check what differs in `testdata/parity_expected.json`.
- To look at a save, open the browser's developer tools: IndexedDB, `voidwright-solo`, `save`. Each key is one player, system, station or world value, as JSON.

**What was tested, and where**

| Where | What |
|---|---|
| Chromium on a development computer | Starting, flying, mining, pause, 2× speed, leaving and coming back, a reload, resetting the save, 3 days away, a second tab, no network |
| Go and TypeScript tests | Saving and continuing, a station, outpost and AI miner after a restart, the 8-hour limit, broken saves, commands between players |
| Chromium again, for the switch | A broken save and one from an old map, starting again, a server that is down, a browser that lacks what the rules need |
| Jack's phone | The trial version. Jack didn't say which phone, or answer the questions about heat and saving one by one. |
| Android emulator | `android/smoke-test.sh` plays offline in the packaged app, and fails if that isn't on the server's rules |
| **Not tried** | Safari or any iPhone, a phone about 5 years old, the Docker way of building, the live website, and the screens for colonies, stations, fights and nests in long solo play |

**Known problems**

- The website gets the new rules only if the machine that builds it has Go or Docker. The server is set up with Docker Compose on that same machine, so Docker should be there, but nobody has checked. If neither is, `voidwright-update` prints "The game is built WITHOUT offline play", and the website has none until one is installed.
- A save that can't be opened is kept in the same IndexedDB table under `set-aside`, and only the last one. Nothing in the game reads it back.
- If the browser kills the game suddenly, up to 10 seconds of flight are lost. Trades and other changes are saved within about 3 seconds.
- Every push to `main` that changes `server/internal/` now publishes a new Android version, because the app contains those rules.

## Steps

1. **A test beside the old mode** (built).
2. **Phone check** (done by Jack for one phone). A phone about 5 years old and Safari on an iPhone are left, for the [launch plan](launch.md#step-5-phones).
3. **Close the gaps** (built).
4. **Switch** (built). "Play offline" opens the new mode.
5. **Remove the copy** (built). The empty game behind the main menu is now a still picture (`src/sim-core/new-game.ts`). Tests that played through the old copy moved to Go where Go lacked them.

## Gaps

| Gap | Answer |
|---|---|
| **Old solo saves** | Decided by Jack on 30 December 2026: start fresh. The old save stays in the browser's storage (`localStorage`), but nothing reads it. |
| A save that can't be read | Built. The menu says so and offers a new game, which sets the old save aside. |
| A redrawn galaxy | The same (built) |
| Nests go back to sleep after 2 minutes, as online, not at once | The online rule stays |
| The single-file build (`npm run build:single`) | Dropped. It could not hold the rules. |
| Simulated traders for solo ([production](production.md)) | Later, in Go, where the simulator's scripted players already are |
| Browsers from before 2023 | Safari older than 16.4 can't unpack the rules. It gets a message. |

## Risks

| Risk | Answer |
|---|---|
| Slow or hot on older phones | Not tried yet. Solo needs far less work than the server does, as only one system is busy. |
| Players can cheat in solo by changing their save | Already true today. Solo and online never mix. |
| The website's server has neither Go nor Docker | The website then has no offline play, and the build says so. The Android build fails instead. |
