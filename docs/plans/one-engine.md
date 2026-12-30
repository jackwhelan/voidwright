# Plan: one set of rules for solo and online

[Back to overview](README.md). **Step 1 is built** as a test that players can try. The rest is not.

**Decided by Jack, 2026-12-30:** keep the present technology (Go, PostgreSQL, TypeScript and Capacitor), and let solo run the server's rules instead of its own copy.

## Why

Every rule is written twice: in TypeScript for solo (`src/sim-core/`) and in Go for the server (`server/internal/sim/`). Wear, ship building, living colonies and raids would each be built twice, and then kept the same. Afterwards they are built once.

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

**No phone has been tried yet.** That is what the test is for.

## Picking this up

For anyone, or any Claude, continuing without the earlier conversation. Written 30 December 2026.

**State.** Step 1 is in [pull request 53](https://github.com/jackwhelan/voidwright/pull/53). Next is step 2, which needs Jack to try the new mode on a phone. The old solo is untouched and still opens from "Play offline", so until step 5 every rule change must still be made in both `src/sim-core/` and `server/internal/sim/`.

**Build and run**

```bash
npm ci
npm run build:solo   # writes public/solo/rules.bin and go.js, needs Go or Docker
npm run dev          # then choose "Try the new offline mode"
```

- Run `build:solo` again after any change under `server/`, then restart `npm run dev`: the button only appears if the files were there when it started.
- `public/solo/` is not in git. `npm run build` and `npm run android` make it themselves.
- Tests: `npm test`, and `go vet ./...` and `go test ./...` in `server/`. The ones for this are `server/internal/solo/solo_test.go`, `server/internal/sim/solo_test.go`, `server/internal/store/local_test.go` and `tests/solo-transport.test.ts`.
- To look at a save, open the browser's developer tools: IndexedDB, `voidwright-solo`, `save`. Each key is one player, system, station or world value, as JSON.

**What was tested, and where**

| Where | What |
|---|---|
| Chromium on a development computer | Starting, flying, mining, pause, 2× speed, leaving and coming back, a reload, resetting the save, 3 days away, a second tab, no network |
| Go and TypeScript tests | Saving and continuing, the 8-hour limit, broken saves, commands between players |
| Android emulator | `android/smoke-test.sh` opens the mode in the packaged app. See the result of the "Android App" workflow. |
| **Not tried** | A real phone, Safari or any iPhone, the Docker way of building, the live website, and long play: colonies, stations, AI fleets, fights and nests in the new mode |

**Known problems**

- The website gets the mode only if the machine that builds it has Go or Docker. Nobody has checked that machine. If the button is missing after `voidwright-update`, look for "The new offline mode is left out" in its output.
- A save that can't be read, or one from an older galaxy map, stops the mode from opening, and there is no button to start again. Until there is, clear the site's data, which also erases the old solo save.
- If the browser kills the game suddenly, up to 10 seconds of flight are lost. Trades and other changes are saved within about 3 seconds.
- Every push to `main` that changes `server/internal/` now publishes a new Android version, because the app contains those rules.

## Steps

1. **A test beside the old mode** (built). "Try the new offline mode" in the main menu, with its own save.
2. **Phone check.** Jack plays it on a Galaxy S25 Ultra: start time, smoothness, heat, and whether progress survives closing the app. Then a phone about 5 years old, and Safari on an iPhone.
3. **Close the gaps** below.
4. **Switch.** "Play offline" opens the new mode, and the old one goes.
5. **Remove the copy.** `simulation.ts` alone is 4,300 lines. What the map and menus use to show routes, prices and previews stays in TypeScript, and the shared scenario test shrinks to those formulas.

Steps 2 to 5 come before the next big gameplay phase, because each phase built first adds to what must be moved.

## Gaps before the switch

| Gap | Proposal |
|---|---|
| **Old solo saves** | *Open.* Start fresh, or convert them. Phase 6 starts a fresh world in any case, so converting would help only until then. |
| A save that can't be read | The new mode refuses to open it and says so. It needs a "start again" button that keeps a copy, as the old mode has. |
| A redrawn galaxy | The same button |
| Nests go back to sleep after 2 minutes, as online, not at once | Keep the online rule |
| The single-file build (`npm run build:single`) | It can't hold the new mode. Drop that build, or pack the rules into it. |
| Simulated traders for solo ([production](production.md)) | Built in Go, where the simulator's scripted players already are |
| Browsers from before 2023 | Safari older than 16.4 can't unpack the rules. Say so in the menu. |

## Risks

| Risk | Answer |
|---|---|
| Slow or hot on older phones | Step 2 decides, before anything is removed. Solo needs far less work than the server does, as only one system is busy. |
| Players can cheat in solo by changing their save | Already true today. Solo and online never mix. |
| The website's server has neither Go nor Docker | The build then leaves the new mode out and says so. The Android build fails instead. |
