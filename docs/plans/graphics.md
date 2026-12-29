# Plan: a graphical overhaul

A new phase, **4C**: a better-looking game at next to no cost to the server. All five steps are built, apart from the leftovers below.

## Why the server barely notices

The server sends positions, health and events. Every pixel is drawn on the player's device, so better drawing changes nothing the server does. Three rules keep it that way:

- **Effects come from what is already sent.** A drone that vanishes and leaves a wreck means an explosion. A shield that drops means a flash. No "play this effect" messages.
- **Looks are worked out, not sent.** A planet's clouds or a nebula's shape come from its id, so every player sees the same one and nothing is stored.
- **Art is downloaded once.** It is packed in the Android app and kept by the browser. Hosting it adds a one-time download per player to the server's traffic, so the web version needs a size limit.

The real limit is **phones**: frame rate, heat and battery.

## Where it started

Space was drawn in about 1,450 lines with the browser's basic 2D canvas: outlined ships, shaded circles for planets, plain lines for shots, and no explosions. That canvas gets slow with glows, particles and many layers.

## What would change

| Part | From | To |
|---|---|---|
| Ships and drones | Outlines | Detailed hulls with lights, engine trails and visible damage, a different shape for each hull and weapon |
| Combat | Lines | Muzzle flashes, impacts, shield ripples, explosions, debris, slight camera shake |
| Stars and planets | Shaded circles | Surfaces, atmospheres, moving clouds, light from the star, rings with shadows |
| Space | Dots | Nebulae and star fields with depth, in colours that belong to a region |
| Stations | Tiles | Lit structures that show what was built, with ships coming and going |
| Travel | A progress bar and a flash | A proper jump effect |
| Map | Dots and rings | Glowing clusters and arms, ready for the [open galaxy](galaxy.md) |
| Menus | Plain panels | Icons for goods, modules and ships |

Planet **surfaces** stay in phase 6, with [their own questions](colonisation.md#more-impressive-planets-requested-not-designed-yet). This phase builds the drawing engine that they will use.

## Technical approach

**Built: the graphics chip draws each picture once, and the game copies it.** Every ship, drone, planet, station, rock and sky is a small WebGL program in `src/client-view/art/shaders.ts`. `art.ts` runs it when the thing is first seen, keeps the result, and the ordinary 2D canvas copies it each frame. There are no image files.

- A ship is drawn in 12 to 36 directions, so that the light stays in place as it turns.
- New pictures are limited per frame. Until one is ready, the thing keeps its plain shape or its nearest direction.
- `effects.ts` compares two frames to find hits, shots and explosions, so the server sends nothing for them.
- **Fallback**: devices without a graphics chip keep the plain shapes everywhere.
- **Quality**: low, medium and high, or automatic, which steps down when frames average under 40 a second.
- Warnings, such as a Sentinel's red band, are drawn over the background and stay the clearest thing on screen.

This was chosen over moving the whole view to WebGL because it keeps every overlay and label as it was. In a test on a computer without a graphics chip, with 24 drones and 40 shots, drawing a frame from finished pictures took 3.2 ms at high, against 2.6 ms for the plain shapes. On a Galaxy S25 Ultra, version `android-30` (steps 1 to 4) ran on medium without stutter and got warm, but not excessively. **A phone of the target age has not been tried yet.**

Targets: 60 frames a second at medium on a phone about 5 years old, 30 on an older one at low, and no increase in what the server sends. The download grew by about 15 KB.

## Build steps

1. **Engine** and quality settings: built.
2. **Combat effects**: built. Flashes, sparks, shield hits, explosions, trails and shake.
3. **Ships, drones and stations**: built. Player-built stations only got shaded tiles so far. Visible damage and weapon shapes are still to come.
4. **Stars, planets and space**: built.
5. **Map, jumps and menu icons**: built. The jump tunnel is one picture drawn over itself at growing sizes, so it costs no shader work while you travel. Menu icons live in `src/client-view/icons.ts`: line drawings, replaced by the pictures of ships and ore once those are drawn.

Built after that:

- **Ship damage**: four looks for each hull, by the share of hull left. The shader spreads soot and glowing holes over the same model. Smoke and fire are effects, for drones too.
- **Player-built stations**: a model for each tile. The guns turn towards the drone they fire at, and the builder shows the same pictures.

Left over: a shape for each weapon.

## When

It depends on nothing, so it can move. The suggested place is after combat's new enemies and before the open galaxy: enemies are then drawn once in the new style, and the larger map is built on the new engine.

## Decisions

| Question | Decision |
|---|---|
| Which style? | Clean and glowing, with planets and skies in realistic detail. "For now", so the style can still change. |
| Where does the art come from? | All drawn by code. |
| How old a phone must run it well? | About 5 years. |
| Should ship looks be earned or bought? | Not now. |
