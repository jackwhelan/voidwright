# Plan: more resources, spread unevenly

[Back to overview](README.md). Part of the [open galaxy](galaxy.md) phase, with uses for the new ores coming from [production](production.md).

10 of the 13 ores are **built**. The three very rare ones are not, and have [a plan of their own](wear-and-wards.md#very-rare-ores).

## What was wrong

Checked against the map generator:

| Finding | Effect |
|---|---|
| Every Deep Void system has Aetherite, Helion-3 and Deuterium, and nothing else | 392 of 408 systems hold the same three ores |
| Aetherite is 60% or more of the asteroids there | The dearest ore is also the commonest |
| Ferrite is mined only in the Core, and Silicate stops at the Frontier | Far-out builders must haul basics from home |
| Asteroids regain 30% every 30 seconds | One system never runs out, so there is no reason to look for another |
| There are only 5 ores | Few reasons to trade or explore |

## Goals

- Rare ores become more likely the further out you go.
- Common ores can still turn up anywhere.
- The rarest ores are a real discovery.
- Nobody is stranded: **every system keeps some Deuterium.**

## The ores

Share of systems that hold each one. Rings are those in the [open galaxy](galaxy.md) plan.

| Ore | Rarity | Core | Frontier | Deep Void | Outer arms | Far reaches | Whole galaxy |
|---|---|---|---|---|---|---|---|
| Deuterium | Common | 100% | 100% | 100% | 100% | 100% | 100% |
| Ferrite | Common | 100% | 60% | 45% | 40% | 35% | 36% |
| Silicate | Common | 100% | 60% | 45% | 40% | 35% | 36% |
| **Carbon** (new) | Common | 100% | 60% | 45% | 40% | 35% | 36% |
| **Titanite** (new) | Uncommon | 20% | 60% | 50% | 45% | 40% | 41% |
| **Cobalt** (new) | Uncommon | – | 69% | 45% | 45% | 45% | 45% |
| Helion-3 | Uncommon | – | 80% | 50% | 50% | 50% | 50% |
| Aetherite | Rare | – | – | 15% | 22% | 30% | 28% |
| **Iridium** (new) | Rare | – | – | 12% | 18% | 25% | 23% |
| **Thorium** (new) | Rare | – | – | 12% | 18% | 22% | 21% |
| **Voidglass** (new) | Very rare | – | – | 2% | 4% | 6% | **5%** |
| **Chronite** (new) | Very rare | – | – | 1% | 3% | 4% | **4%** |
| **Neutronium** (new) | Legendary | – | – | – | 0.5% | 1.2% | **1%** |

On today's map this leaves Aetherite in about 59 systems instead of 392, and Voidglass in about 8.

Uncommon ores can look more widespread than common ones because most of the galaxy is far out. Common ores win on vein size near home, and on price.

## Vein size and refill

| Rarity | Units in a vein | Refills in | Rough price |
|---|---|---|---|
| Common | 45–75 near the Core, 20–40 far out | Minutes, as now | 8–20 cr |
| Uncommon | 30–48 | About 1 hour | 40–75 cr |
| Rare | 20–35 | About 1 day | 150–260 cr |
| Very rare | 8–15 | About 1 week | 900–1,400 cr |
| Legendary | 3–6 | About 1 month, in a different system | 4,000 cr |

Slow refills are what make rarity last. Otherwise one good find would supply everyone forever.

## What the new ores are for

Each ore needs a use, or it is only another thing to sell. The exchange allowance also caps what players can earn from the game, so the value of rare ores must come from other players wanting them.

| Ore | Used for |
|---|---|
| Carbon | Hull frames, colony supplies |
| Titanite | Tier 2 hulls and armour |
| Cobalt | Weapons, batteries, tools |
| Iridium | Tier 3 electronics and scanners |
| Thorium | Reactors, tier 3 power units |
| Voidglass | Wards against hazard 4 |
| Chronite | Wards against hazard 5 |
| Neutronium | Wards against hazard 5, and the hulls of [capital ships](capital-ships.md#cost-and-time) |

The recipes are in the [production plan](production.md#recipes).

## Finding them

- **Regions** lean towards certain ores, so one find hints at more nearby.
- **Pings** report "unusual readings" for very rare ores in range, without naming them.
- **Star type** gives a clue. Chronite, for example, forms near dying stars.
- **Planets** can hold rare ores too, shown by a mineral scan.
- The location is worth money: sell it with a Chart contract.

## Decisions made

| # | Question | Decision | What it means |
|---|---|---|---|
| 1 | Is 8 new ores right? | **Yes, 13 in total** | Fewer is simpler to learn. More would need uses that don't exist yet. |
| 2 | Can AI miners and outposts dig very rare ores? | **Decided: only by hand** | Exploring in person stays worthwhile. AI miners and outposts can still dig every ore up to rare. |
| 3 | Should very rare finds be shared by everyone? | **Yes** | The first to arrive wins, as with vaults. Private veins would be fairer but put far more ore into the game. |
| 4 | What about existing outposts on Aetherite planets? | **Keep what they dig** | Nobody loses income. Early players hold an advantage, but only new outposts follow the new rules. |
| 5 | When should the new ores appear? | **With the things that use them** | The new spread of today's ores comes with the open galaxy. New ores arrive alongside production, so none is useless on day one. |

## Technical approach

- **Data.** `resources.json` has a chance for each ring (`spread`), vein sizes and `refillHours`.
- **Generation.** Each system rolls its ores from the seed, using a separate random sequence so planets and stars don't move. The client's map must agree, and the parity test covers it.
- **Existing systems** got new asteroids. An asteroid that was partly mined keeps what was left, up to its new size.
- **Secrecy.** Players know the map's seed, so very rare ores must be placed with the server's secret, as planet surfaces are. Otherwise anyone could look them up.
- **Cost.** Slow refills need a saved time for each used-up vein. That is small, and only for visited systems.
- **Interface.** The market, orders and cargo lists need grouping by rarity once there are 13 ores.

## Build steps

1. (Done) Uneven spread and new refill times for today's 5 ores, with common ores further out.
2. (Done) Carbon, Titanite, Cobalt, Iridium and Thorium, together with production recipes.
3. Very rare ores, their hints, and wards. [Plan](wear-and-wards.md#build-steps).
