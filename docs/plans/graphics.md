# Plan: a graphical overhaul

A new phase, **4C**: a better-looking game at next to no cost to the server. Requested, not designed in detail yet.

## Why the server barely notices

The server sends positions, health and events. Every pixel is drawn on the player's device, so better drawing changes nothing the server does. Three rules keep it that way:

- **Effects come from what is already sent.** A drone that vanishes and leaves a wreck means an explosion. A shield that drops means a flash. No "play this effect" messages.
- **Looks are worked out, not sent.** A planet's clouds or a nebula's shape come from its id, so every player sees the same one and nothing is stored.
- **Art is downloaded once.** It is packed in the Android app and kept by the browser. Hosting it adds a one-time download per player to the server's traffic, so the web version needs a size limit.

The real limit is **phones**: frame rate, heat and battery.

## Where it stands

Space is drawn in about 1,450 lines with the browser's basic 2D canvas: outlined ships, shaded circles for planets, plain lines for shots, and no explosions. That canvas gets slow with glows, particles and many layers.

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

**Recommendation: stay 2D, and draw with the graphics chip (WebGL).** It handles thousands of particles, glows and lighting, and works in current browsers and the Android app. Full 3D costs far more art and battery for a game played from above.

- Keep the old renderer as a fallback for devices without WebGL.
- **Three quality settings**: low, medium and high. The game starts on a guess and steps down if frames are slow.
- **Reduced motion**: a switch for shake and flashes, on by default for players whose device asks for it.
- Warnings, such as a Sentinel's red band, must stay the clearest thing on screen at every setting.

Targets: 60 frames a second on a mid-range phone at medium, 30 on an old one at low, no more than 5 MB of extra download, and no increase in what the server sends.

## Build steps

Each can be released on its own.

1. **Engine**: the new renderer with today's look, quality settings and a frame-rate test.
2. **Combat effects**: the biggest gain for the least art.
3. **Ships, drones and stations.**
4. **Stars, planets and space.**
5. **Map, jumps and menu icons.**

## When

It depends on nothing, so it can move. The suggested place is after combat's new enemies and before the open galaxy: enemies are then drawn once in the new style, and the larger map is built on the new engine.

## Questions to settle first

1. **Which style?** Clean and glowing like today but richer, realistic, or hand-painted?
2. **Where does the art come from?** Drawn by code (free, consistent, limited detail), bought packs, or a commissioned artist?
3. **How old a phone must run it well?**
4. **Should ship looks become something to earn or buy** with in-game credits, such as paint and engine colours? It would be one more thing to spend on.
