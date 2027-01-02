# Plan: an open galaxy

Phase **4B**, after [combat](combat.md). The map became a vast disc. **Built**, except for what waits for production. How it works for players is in the [wiki](../wiki/travel.md).

## Redrawn before production

The first version, described below, had arms that only came apart about 650 LY out, and 2 to 4 planets in every system. Both changed together, with map version 2:

| | Before | Now |
|---|---|---|
| Systems | 20,846 | 18,819 |
| Arms part | about 650 LY out | about 130 LY out |
| Changing arms | Any ship with a tier III drive | A Meridian with a tier III drive, at one thin crossing between each pair of arms, or relays |
| Planets in a system | 2 to 4 | 1 to 10, mostly 2 to 5, 8 or more in 1 of 25 |
| In reach of a tier II drive | 16 systems | 16 of hazard 1, and 10 of hazard 2 |
| In reach of a Meridian with a tier II drive | 25 systems, 2 with Aetherite | 44 up to hazard 2, 4 with Aetherite |
| In reach of a tier III drive | 68 systems | 209 systems |
| In reach of a Meridian with a tier III drive | 13,378 systems | 17,381 systems |
| Dead relays | 385 | 406 |

- **Early game:** Cradle Prime and the Core, Vela Reach, Kestrel Rim and Ashen Drift stay where they were. No system within 45 LY has more than 6 planets.
- **Orbits:** many planets keep a system from being stretched, so the outermost is at most about 2,200 units from the star.
- **Balance:** colonies are limited per player, ore reserves belong to the system, and asteroids do not depend on planets. A big system is convenient, not free income. The economy simulator gives the same results as before.
- **Worlds made on the old map cannot be opened.** Systems moved, so ships and stations would be in the wrong places. Servers need [a new world](../DEPLOYMENT.md#starting-a-new-world), and solo starts again.

## What was wrong

The map was a square, 9 cells wide, which reaches 243 LY from Cradle to each side. At full zoom-out a 1080p screen shows about 1,200 × 675 LY, so the whole square fits with empty space around it. The 1,120 systems planned before would reach 405 LY, and you would still see the edge.

## How big

To hide the edge, the galaxy must reach further than half the screen's diagonal in every direction. That is about **690 LY** at 1080p and 1,380 LY on a 4K screen at full size.

Measured with the current generator:

| Radius | Systems | Time to generate all | Size as data | Edge hidden from Cradle |
|---|---|---|---|---|
| 243 LY (now, square) | 408 | 4 ms | 0.2 MB | No |
| 405 LY (planned before, square) | 1,120 | 6 ms | 0.4 MB | No |
| 1,000 LY | about 5,000 | 20 ms | 2 MB | Yes at 1080p, no at 4K |
| **2,000 LY** | **about 21,000** | 80 ms | 8 MB | **Yes, on any screen** |

**Recommendation: a disc 2,000 LY in radius, with about 21,000 systems.** The best ship today jumps 53 LY, so the rim is at least 38 jumps and nearly 2 hours of flight away, plus stops for fuel. You would have to travel about 1,300 LY before the edge could appear on a 1080p screen, and the camera stays inside it. Zooming all the way out shows the whole disc on purpose, so that the spiral can be seen.

An endless universe is also possible with the same technique. It has no centre or rim to aim for, though, and nobody could ever chart it all, so a finite disc makes the better goal.

## Shape

- **A disc with spiral arms.** Clusters sit close together along the arms. The gaps between are wide and need a better drive or a relay.
- **Every existing system stays where it is.** The current square becomes the middle of the disc, so charts, stations and colonies survive.
- **The rim is a place**, not a wall: the last systems face empty space, with something worth finding there.

## Making it worth crossing

Today 379 of 408 systems share one hazard level and the same goods. More of the same would only be more to fly past, so distance and direction must change what you find.

| Ring | Distance | What it adds | Needs |
|---|---|---|---|
| Core and Frontier | 0–60 LY | As now | Tier 1–2 |
| Deep Void | 60–350 LY | As now, with regional differences | Tier 3 |
| Outer arms | 350–1,000 LY | Hazard 4, new ore, stronger enemies | A [Voidglass ward](wear-and-wards.md#wards) |
| Far reaches | 1,000–1,900 LY | Hazard 5, nests, rarest worlds | A Neutronium ward |
| The rim | 1,900–2,000 LY | The end of the Precursor story | A real expedition |

What ores each ring holds is set out in the [resources plan](resources.md).

**Regions** about 150 LY wide give each area a name and character: ore-rich, drone-held, full of ruins, stormy or unusually calm. The map shows a region's traits once you chart a system in it.

Landmarks break up the travel: black holes that fling you further, nebulae that shorten scans and hide you, dead relays that can be repaired, and lone traders.

## What it does to the rest of the game

| Area | Problem | Change |
|---|---|---|
| **Relays** | One relay links to Cradle at any distance, so a single station would cancel out the whole galaxy. Travel time also grows with the square of distance: 2,000 LY would take about 20 hours. | Links reach **150 LY**, so players build chains and roads. Time grows steadily with distance. Existing longer links keep working. |
| **Relics** | At today's rate, 50 times more systems means 50 times more relics | Outside the present map, relics appear mainly in ruin regions, tuned to keep about one a week (two since 2 January 2027) per player |
| **Players spread out** | A big empty galaxy feels lonely | Everyone still starts at Cradle, relay roads gather traffic, and the map shows busy systems |
| **Insurance** | "Any distance" cover for 48% is too cheap 1,500 LY away | Price rises with the furthest distance you choose |
| **AI ships and colonies** | Could be placed anywhere | Must be linked to your relay network, as colonies already are |

## Technical approach

As built:

- **The whole galaxy is made once from the seed**, in about 0.1 seconds, on the server and in the client. Making it cell by cell was not needed: the server uses about 70 MB of memory with it. An index by place keeps pings and nearby searches from looking at every system.
- **The browser makes the map itself.** Joining a server takes a 7 KB message instead of 255 KB (uncompressed, for a new pilot). Apps from before this still get the inner map from the server.
- **Visited systems stay in memory**, as before. Unloading them can wait until a server has thousands.
- **Map drawing** only touches the systems in view, and shows the rest as a painted glow. It holds 60 frames a second with 5,150 charted systems in a desktop browser at phone size. It has not been measured on a phone.
- **Matching maps.** The parity test compares every hundredth system across the disc, and a sum over all of them.
- **Positions are fixed once released.** A change to the generator needs a new `MAP_VERSION`, and that needs a new world on every server.

## Decisions made

| # | Question | Decision | What it means |
|---|---|---|---|
| 1 | How big? | **2,000 LY, about 21,000 systems** | 1,000 LY hides the edge on most screens but not the largest. Endless loses the rim as a goal. |
| 2 | Open all at once, or in stages? | **All visible and open, but deadly** | You can see and reach everything from day one. Hazards past 350 LY hold you back until better gear exists, so nothing needs a server reset. |
| 3 | Limit relay links to 150 LY? | **Yes** | Without it, distance means nothing. It makes far colonies harder and gives relay builders real income. |
| 4 | Spiral arms or an even disc? | **Spiral arms** | They look better and create natural roads and borders. An even disc is slightly simpler. |
| 5 | Should players be able to start elsewhere? | **No** | New pilots stay together. This can change once the server is busy. |

This replaces the earlier decision to grow the map to 1,120 systems.

## Build steps

1. **Foundations** (done): the generator in both engines and a smaller login.
2. **The disc** (done): arms, regions, map drawing, camera limits, search and route planning.
3. **New travel rules** (done): relay range and time, insurance and relic rates.
4. **Things to find**: regional traits are done. Landmarks (black holes, nebulae, dead relays, lone traders) are done.
5. **Outer rings**: hazards 4 and 5 and their drones are in. New ores and the gear that protects you there come with production.

## Relay roads in one go (built)

Pick a far system on the map and travel a whole chain of linked relays with one order, instead of pressing **Next** for each jump. It gives builders a reason to link their relays up.

The biggest tank covers only about 310 LY of relays, so the pilot chooses what to use when it runs short: nothing (the trip ends there), Deuterium from the hold, or 6 cr a unit of fuel.

| Rule | How it works |
|---|---|
| Route | The quickest chain of relays you can use, each within reach of the next. The map already finds it. **Change path** lets you pick relays to pass on the way. |
| Cost | The fuel and toll of every jump, shown as one total before you leave. No jump is cheaper than by hand. |
| Fuel | The tank first, then what the pilot chose. You need enough for the whole chain at the start, or the route ends at the last relay you can reach. |
| Time | The jump times added up. You only save the stops in between. |
| Owners | Each toll is paid as you pass that relay, so a cancelled trip pays only for what was used. |
| If something changes | If a relay is removed, closed or dearer than shown, you come out at the one before it. |
| Safety | You cannot be attacked between jumps. Ambushes can still meet you where you come out. |

The server checks each step as it does now, so this adds a list of stops to a jump, not a new kind of travel.
