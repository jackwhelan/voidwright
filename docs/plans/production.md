# Plan: production

[Back to overview](README.md). Phase **5**. **Steps 1, 2 and 4 are built**, see [Making things](../wiki/crafting.md) for how it works now. The rest is not. [Ship building](shipyard.md#what-production-should-leave-ready) follows and reuses its recipes. **The remaining steps have plans of their own:** [maintenance parts, wards and very rare ores](wear-and-wards.md), [markets and simulated traders](markets.md), and [the ledger](ledger.md), which holds all shared prices. It joins up the [economy](economy.md#4-things-to-make), [resources](resources.md) and [research](research.md) plans, and replaces their recipes. All numbers are starting points for the economy simulator.

## Goals

1. Players build the best gear, and need each other's ore, goods and work.
2. A patient player can still make everything alone, in solo too.
3. Reaching the top is a grind with clear steps.
4. The outer arms and far reaches become places you can live in.

## Decisions made

| # | Question | Decision |
|---|---|---|
| 1 | Does Cradle keep selling the best gear? | **No.** It stops selling tier III modules, the Aegis and the Meridian once players can build them. Everything already owned stays. Tier I and II and the Kestrel stay on sale. |
| 2 | How do ships survive hazards 4 and 5? | **With a ward** that only adds hazard protection. It takes a bay. |
| 3 | Does gear wear out? | **No.** Jack first chose gentle wear, and dropped it on 31 December 2026 because it would frustrate players. |
| 4 | What does insurance give back? | **Credits**, 60% of the ship's value, instead of the ship. It was 80% until step 2, when losing a built ship on purpose turned out to pay better than selling its ore. |

## What was checked first

Measured on map version 2 (seed 42077).

| Finding | What it changes |
|---|---|
| **With a tier II drive and shield you can reach only 16 systems, and none has Aetherite.** The old recipe for the tier III drive needed Aetherite. | New players would have been stuck for good. The Meridian must be buildable from Core and Frontier ore. With a tier II drive it reaches 44 systems up to hazard 2, 4 of them with Aetherite. |
| The old recipe for a tier III drive took 10 Aetherite, less than one asteroid. | Recipes now use more, and rarer, ore. |
| The dearest insurance costs 90% of a ship's value. | If it pays 80%, buying it always loses money. Premiums must fall. |
| Insurance in credits can create money: build a ship cheaply, lose it on purpose, collect. | See [insurance](#insurance). |
| Buying tier III gear destroys a lot of credits today. | Job fees, premiums and parts must replace that. |

## The ladder

The rule: **nothing may need an ore that you can only reach by already owning it.** A test will walk the real map with only shop gear and fail if any step is out of reach.

| Step | You have | You can reach | You can build |
|---|---|---|---|
| 1 | Shop gear: tier II, Kestrel | Core and Frontier, hazard 1 | Shield III, Aegis, **Meridian** |
| 2 | Meridian, tier II drive | The nearest hazard 2 systems: Aetherite, Iridium, Thorium | **Drive III** and the rest of tier III |
| 3 | Meridian, drive III, shield III | About 500 systems, up to hazard 3 | **Voidglass ward** |
| 4 | The same, with a Voidglass ward | Outer arms, hazard 4 | **Neutronium ward** |
| 5 | The same, with a Neutronium ward | Far reaches, hazard 5 | Everything |

Step 2 has only 28 new systems. On the usual map they hold all three rare ores. On other seeds chance leaves one out about three times in ten, so the generator then adds it to one of the furthest systems in reach.

## Ore

Five new ores arrive with the first recipes: **Carbon, Titanite, Cobalt, Iridium** and **Thorium**. Three very rare ones follow with the wards: **Voidglass, Chronite** and **Neutronium**, mined only by hand. Where they are is in the [resources plan](resources.md#the-ores).

Very rare ores are placed with the server's secret, not the map seed, so nobody can look them up. A ping reports "unusual readings" without naming them.

## Recipes

| Refined goods | Made from | Ore value |
|---|---|---|
| Ferrite plate | 4 Ferrite | 32 |
| Optical glass | 4 Silicate | 56 |
| Coolant | 3 Deuterium | 60 |
| Titan alloy | 3 Titanite, 4 Carbon | 175 |
| Fusion core | 4 Helion-3, 1 coolant | 348 |
| Aether lattice | 3 Aetherite, 1 glass | 551 |

| Components | Made from | Ore value |
|---|---|---|
| Hull frame | 4 plate, 4 Carbon, 1 glass | 224 |
| Circuitry | 2 glass, 1 Cobalt | 167 |
| Maintenance parts (makes 2) | 1 plate, 1 circuitry, 1 Carbon | 209 |
| Keel section ([big ships](capital-ships.md#cost-and-time)) | 12 heavy frames, 2 reactor cells, 6 circuitry | 9,760 |
| Main reactor | 8 reactor cells, 2 grav coils, 10 coolant | 10,572 |
| Armour belt | 36 alloy, 4 heavy frames | 8,596 |
| Power unit | 1 fusion core, 1 circuitry | 515 |
| Heavy frame | 1 hull frame, 2 alloy | 574 |
| Reactor cell | 1 power unit, 2 Thorium | 935 |
| Grav coil | 1 lattice, 1 power unit, 1 Iridium | 1,246 |

| Finished item | Made from | Ore value | Shop price today |
|---|---|---|---|
| Phase-Slip Drive II | 2 power units, 2 circuitry | 1,364 | 2,400 |
| Kestrel | 10 frames, 3 circuitry | 2,741 | 4,500 |
| Shield III | 8 power units, 6 heavy frames, 8 circuitry | 8,900 | 14,500 |
| Aegis | 16 heavy frames, 6 power units, 4 circuitry | 12,942 | 14,000 |
| **Meridian** | 24 heavy frames, 12 power units, 12 circuitry | 21,960 | 28,000 |
| **Drive III** | 6 grav coils, 2 reactor cells, 4 circuitry | 10,014 | 12,500 |
| Tank III | 12 alloy, 2 reactor cells | 3,970 | 7,500 |
| Scanner III | 3 grav coils, 10 circuitry | 5,408 | 9,000 |
| Mining laser III | 3 grav coils, 3 reactor cells | 6,543 | 10,500 |
| Weapon III | 6 reactor cells, 10 alloy, 2 grav coils | 9,852 | 16,000 |
| **Voidglass ward** | 12 Voidglass, 4 grav coils, 6 heavy frames | 19,228 | built |
| **Neutronium ward** | 6 Neutronium, 10 Chronite, 8 Voidglass, 8 grav coils, 6 reactor cells | 60,778 | built |

**Colony supplies**, with living colonies. The [colony plan](colonisation.md) drafted these, and their values add up:

| Supply | Made from | Value each |
|---|---|---|
| Life support (makes 4) | 2 coolant, 1 glass, 1 plate | 52 |
| Consumer goods (makes 3) | 1 circuitry, 1 plate, 1 glass | 85 |
| Medicine (makes 2) | 2 biosamples, 4 food, 1 coolant | 120 |
| Luxuries | 2 biosamples, 4 food, 1 Cobalt, 1 glass | 290 |

Food is worth 25 and biosamples 60. Component Assembly unlocks the first two, and living colonies the others.

Other tier II modules get recipes in the same style. Tier IV modules still come from Hive cores and a tier III module.

The exchange does not buy refined goods, components or modules. Making things is for yourself or other players, so it adds no new credits.

## Where things are made

| Place | Makes | Speed |
|---|---|---|
| **Rented line at Cradle** | Anything you have researched | Slow |
| **Refinery** tile (new) | Refined goods | Fast |
| **Assembly Plant** tile (new) | Components and modules | Fast |
| **Shipyard** tile | Hulls | Fast |

- Goods come from your hold and your warehouse in that system. Finished ones go to the warehouse.
- Everything is paid for at the start, including a job fee. It is 5% of the value at each step, so about 15% of the ore value in all. **Proposed:** half of that at a station you own, see [the ledger](ledger.md#prices-for-making-things).
- Each player has their own line in each place, with up to 3 jobs waiting, so nobody can block anyone.
- Jobs finish while you are offline, like research.
- Owners of public stations can add a fee of up to 10%, which gives a well-placed factory customers.
- Aim: minutes for refined goods, about an hour for a tier II module, and most of a day for a Meridian.

## Wards

**Built.** The full plan is in [maintenance parts, wards and very rare ores](wear-and-wards.md#wards). A ward only adds to the hazard rating: Voidglass 1, Neutronium 2. With both shield III and the right ward, the Meridian reaches hazard 5 and other small hulls hazard 4.

## Maintenance parts

Parts on ships never wear out. AI ships use 1 maintenance part for every 4 hours of work, and colonies and raid repairs use them too. The full plan is in [the same place](wear-and-wards.md#maintenance-parts).

## Insurance

- (Built) A policy pays **60% of the value** of the hull and fitted modules, wards included, straight to your wallet. You wake in the free Vesper, or can switch to another hull you own.
- Value is that of the goods a thing is made of, from the fixed list in the game's data. Market prices would be easy to rig, and shop prices are up to twice as high, so they would pay for losing ships.
- Cover is limited to the ship's value when the policy was bought. Otherwise a policy for a cheap ship would pay for a dear one. Raising it costs the difference.
- Premiums roughly halve: from 12 / 28 / 48 / 70 / 90% to **6 / 14 / 24 / 35 / 45%**.
- **Each ship has its own policy** (Jack, 31 December 2026). It stays with the ship and is gone with it.
- One claim a day for each kind of ship. Another of that kind only gives back its premium. This limit and the refund are Claude's choice: insurance pays for any amount of ore, unlike the exchange, so losing ships must not become a trade.
- `tests/ladder.test.ts` checks that losing ships on purpose never pays better than selling the ore at Cradle. At 80% it paid up to 45% better.
- Policies bought before the change still give back the whole ship, once.

## Research

These arrive with the recipes that need them, at the usual price of their tier. The projects on the way to a Meridian take less data than usual, see [the results](#how-we-know-it-works).

| Tier | Project | Unlocks |
|---|---|---|
| 1 | Basic Refining | Plate, glass, coolant, alloy |
| 1 | Freight Handling | Hauler trips are shorter |
| 2 | Component Assembly | Hull frames, circuitry, maintenance parts |
| 2 | Light Hull Yards | Kestrel |
| 3 | Fusion Assembly | Fusion cores, power units, tier II modules, shield III |
| 3 | Heavy Hull Yards | Heavy frames, Aegis |
| 3 | Explorer Hull Yards | Meridian. Moved down from tier 4, because the ladder depends on it. |
| 3 | Anomaly Mapping | Pings point towards unusual readings |
| 4 | Grav-Forging | Lattice, grav coils, reactor cells, the rest of tier III |
| 4 | Deep Wards | Both wards |

The other tier 3 projects belong to exploring, defence, colonies and trade, and wait for phases 6 and 7.

## Screens

- A new **Workshop** tab: choose an item, see what you have and what is missing, and start it. "Make everything it needs" queues the steps in between.
- Cargo, market and order lists are grouped into ore, refined goods, components and other. They would otherwise grow from 11 entries to 32.

## Build steps

Each step is playable and released by itself.

1. (Done) **Refining and components**: the 5 new ores, Refinery and Assembly Plant tiles, jobs, the Workshop tab, the first research, and recipes for tier II and the Kestrel. Lattice, heavy frames, reactor cells and grav coils come with step 2, and maintenance parts with step 3, because nothing uses them before. Finished modules and ships are crates, so pilots can trade them.
2. (Done) **Big gear**: tier III, Aegis and Meridian recipes, the ladder test, Cradle stops selling them, and the new insurance. The four tier III weapons have recipes of their own, close to the one above.
3. (Claude proposes to drop this, [measured on 2 January 2027](what-is-left.md#2-a-quicker-tier-iii)) **Maintenance parts** for AI fleets, with cheaper AI ship upkeep. [Plan](wear-and-wards.md#build-steps).
4. (Done) **Wards**: the 3 very rare ores, their hints with **Anomaly Mapping**, and both wards with **Deep Wards**. [What was built](wear-and-wards.md#what-was-built).
5. **Simulated traders** for solo and quiet servers. [Plan](markets.md#simulated-traders). Not needed before launch.

Around them come the [ledger](ledger.md#build-steps) steps, whose simulator work goes first, and haul contracts and the guest gift limit from [markets](markets.md#build-steps). Suggested order: ledger 1, [ship slots](shipyard.md#steps) (built), ledger 2 with maintenance parts, guest gift limit, wards (built), ledger 3 and 4, haul contracts. Ledger 5 comes with living colonies, and public works after that.

Cradle stops selling in the same release that adds the recipes, never before.

## How we know it works

The economy simulator has scripted builders since step 2. Besides the [usual targets](economy.md#how-we-know-it-works):

| Measure | Target |
|---|---|
| Playing time for one player alone to a Meridian | 8–12 hours |
| Playing time alone from there to a tier III drive | 4–6 hours |
| Tier III gear bought from other players, with 20 online | Over half |
| Credits destroyed vs created, without shop sales of tier III | Still 70–100% |

After step 2, over 30 days:

| Measure | 1 player | 3 players | 20 players |
|---|---|---|---|
| Playing time to a Meridian | 12 h | 10 h | 12 h |
| From there to a tier III drive | 14 h | 12 h | 16 h |
| The same, with the [planned changes](ledger.md#relics-and-grav-forging) | 4 h | 2 h (5 players) | 6 h |
| Credits destroyed vs created | 89% | 82% | 85% |

**A Meridian took 16 to 24 hours at first.** Most of that went into Industrial Data for the research, at about 75 an hour of mining, so the five projects after Basic Refining now take 150 instead of 460, and less survey and combat data.

**In the game today, the tier III drive is still slower than planned.** The planned changes, cheaper Grav-Forging and faster relics, bring it to 2 to 6 hours in a test. They are not built. Today Grav-Forging keeps its usual price, 340 Industrial Data, 60 Precursor Data and a relic, and pilots now reach it with less data saved up. From the start of the game, the drive comes as soon as before or sooner.

The scripted players do not sell crates to each other yet, so the third target is not measured.

## Risks

- **A quiet server.** With two or three players, most gear is built alone. Recipes are sized for that, and step 5 helps.
- **Complexity.** 21 new goods is a lot. The Workshop has to plan the steps for you, on a phone too.
- **Slow start of the big gear.** Someone who has saved credits for a tier III drive when Cradle stops selling must build it. The release before should announce it in the game.
