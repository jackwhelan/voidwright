# Expansion plans

Ten plans that are really one system, and one for publishing the game:

- [Economy](economy.md): players make and trade almost everything, and the total money supply stays under control.
- [Research](research.md): grows from 6 projects to 48 (26 are built), and pushes players to specialise.
- [Colonisation](colonisation.md): survey, land on, explore and build on planets that differ from each other.
- [NPC colonies and relays](npcs.md): customers and first roads run by the game, which also take over what deleted players leave behind. Not built.
- [Combat](combat.md): fights with decisions in them, varied enemies and reasons to fight.
- [Open galaxy](galaxy.md): a disc of about 19,000 systems whose edge you never see.
- [Resources](resources.md): 8 new ores, spread unevenly, with a few found in 5% of systems or fewer.
- [Production](production.md): refining, components, player-built gear, wear, and protection for the outer galaxy.
- [Ship building](shipyard.md): buy a chassis and fill its slots with the parts you want. Not built.
- [Graphics](graphics.md): a much better-looking game, drawn on the player's device at almost no cost to the server.
- [App stores](app-stores.md): what Google Play and Apple's App Store need. Account deletion and chat reporting are built.

Phases 0 to 4, 4A and 4C are built, and so is most of 4B. Prices, times and rates are starting points to be tuned with the economy simulator in phase 1.

## How they fit together

```mermaid
flowchart LR
    P["Planets: different deposits and traits"] -->|raw goods| M["Refining and manufacturing"]
    M -->|ships, modules, parts| T["Player markets"]
    T -->|colony goods, building parts| P
    P -->|survey data, lab time| R["Research"]
    R -->|unlocks recipes| M
    R -->|unlocks habitats, landing gear| P
```

No planet has everything and no player can research everything, so players need each other.

## What the audit found

What was found before phase 0. Rows marked ✅ are fixed.

Measured by running the server code on the default map (seed 42077), or read from the code where marked.

| Finding | Why it matters |
|---|---|
| ✅ **A buy order with a huge price overflows and gives away credits.** One order took a pilot from 1,000 cr to 6,446,744,073,709,552,616 cr. | Any player could break the live economy. |
| ✅ Cancelling a sell order from another system puts the goods straight in your hold. | Free, instant, safe cargo transport. |
| ✅ Filling a buy order puts goods in the buyer's ship wherever it is, and neither side's hold size is checked (from the code). | Same problem, and it overfills ships. |
| ✅ One AI miner on deuterium in the starter system earns 39,355 cr/hour. Twenty earn 723,690. There is no fleet limit. | Income has no ceiling and needs no play. A miner costs 2,600 cr plus materials. |
| ✅ AI miners never use up the asteroids they mine (from the code). | Ore is unlimited. |
| ✅ One fully upgraded colony earns 73,242 cr/hour, even with its owner offline. | It needs no supplies, so colonies buy nothing from players. |
| ✅ The exchange pays its opening price for a whole sale, however large, and recovers half its price drop in about 2 minutes. | It is an unlimited buyer, so players have no reason to sell to each other. |
| ✅ Only 151 relics exist, and looted ones never come back. The full tree costs 9. | In the simulator, 20 players take all of them within a week. After that nobody can finish research. |
| ✅ Two players can each build an outpost on the same planet. | Territory means nothing. Colonies now claim a place on the map, at least 6 hexes apart. |
| ✅ Outposts on the server produce only their main resource. Solo produces both (from the code). | Server players get less than the planet panel promises. |

## Build order

Each phase is playable by itself and can be released separately.

| Phase | Contents | Size |
|---|---|---|
| **0. Close the holes** (done) | Fix the order overflow, remote cancel, remote delivery, hold checks and missing secondary resource. | Small |
| **1. Foundations** (done) | One shared data file for items, recipes and research, used by both the browser and server. Economy report and simulator. | Medium |
| **2. Real markets** (done) | Station warehouses, automatic order matching, limited NPC buying, AI fleet upkeep. | Large |
| **3. Planets worth visiting** (done) | Traits, surveying, hex surface maps, expeditions, vaults, founding settlements, and colony morale and events. | Large |
| **4. Research engine** (done) | Timed queue, data, and tiers 1–2 of the new tree. | Medium |
| **4A. Combat** (done) | Manual flying, aiming, four weapon types, eight kinds of drone, ambushes, distress calls, daily bounties and Hive nests. | Large |
| **4C. Graphical overhaul** (built) | A picture engine with quality settings, combat effects, and detailed ships, drones, stations, planets and space are in, with a glowing map, jump tunnels, menu icons, visible ship damage and modelled station tiles. Left over: a shape for each weapon. | Large |
| **4B. Open galaxy** (built) | A disc 2,000 LY in radius with arms and regions, relay roads, route planning, ore spread unevenly, and landmarks to find: black holes, nebulae, dead relays and lone traders. You can also [travel a chain of relays in one go](galaxy.md#relay-roads-in-one-go-built). | Large |
| **5. Production** (steps 1 and 2 of 5 built, [plan](production.md)) | 8 new ores, refining, components, player-made modules and hulls, wear, insurance in credits, wards for hazards 4 and 5, and the research they need. | Large |
| **5A. Ship building** ([plan](shipyard.md)) | Chassis with their own look and slots, a shipyard screen, and parts for cargo, fuel, weapons and armour that show on the ship. | Large |
| **6. Living colonies** | Much more impressive planets ([decisions](colonisation.md#more-impressive-planets)), surface building, supplies, expeditions with a crew, more events, and [NPC colonies and relays](npcs.md). | Large |
| **7. Late game** | Station taxes, raids, research tiers 4–5, and [much bigger ships](shipyard.md#later-much-bigger-ships). | Large |
| **8. App stores** ([plan](app-stores.md)) | Account deletion and chat reporting (both built), a privacy policy, then Google Play and Apple's App Store. | Large |

Phase 1 matters because every rule currently exists twice, once in TypeScript for solo and once in Go for the server. Adding 48 projects and dozens of recipes by hand in both would guarantee mismatches. The data will live in JSON files that both sides load, with a test that runs the same scenario through each and compares results.

## Where the rules live

`server/internal/catalog/data/*.json` holds every item, price, rate and research project. The browser and the server both read it, and the server refuses to start if an id, prerequisite or rule is missing or misspelled. They sit under `server/` because the Docker image is built from that folder alone.

`tests/parity.test.ts` plays `server/internal/sim/testdata/parity_scenario.json` in the browser's engine and records the result. `TestSoloParity` plays it on the server and must match. After changing a rule on purpose, record it again with `npx vitest run tests/parity.test.ts -u`.

## The economy, simulated

`voidwright-server simulate-economy` plays scripted players against the real rules. After 30 days, before phase 2 and after phase 4:

| Measure | 3 players | 20 players | 50 players | Target |
|---|---|---|---|---|
| Credits in the game | 2.0bn → 0.8m | 12.4bn → 5.0m | 25.5bn → 5.8m | |
| Credits destroyed vs created | <1% → 64% | <1% → 69% | <1% → 79% | 70–100% |
| Playing time to a tier 2 drive | 18 → 46 min | 27 → 70 min | 30 → 91 min | 45–90 min |
| Held by richest 10% | n/a | 13% → 19% | 16% → 31% | under 50% |
| Growth in credits, last week | 35% → 77% | 36% → 76% | 42% → 103% | under 5% |
| Trade between players | n/a | <1% → <1% | <1% → <1% | over 60% |
| Relics left outside vaults (81 at the start, and some return) | 79 | 104 | 79 | |
| Projects finished per player | 9 of 21 | 14 of 21 | 14 of 21 | |

Two targets are still missed, and cannot be met until there is more to make and spend on:

- **Growth** is high because the total is now small. Income per player is capped, but once a player owns everything there is nothing left to buy. One scripted miner playing 2 hours a day finishes 19 of the 21 projects in 12 days.
- **Trade** is near zero because nobody needs another player's ore. Phase 5 (production) and phase 6 (colony supplies) create that demand.

### The automatic allowance

The same 30 days on today's map, before and after the exchange's allowance began to [follow the money supply](economy.md#1-cap-the-money-supply):

| Measure | 3 players | 20 players | 50 players | Target |
|---|---|---|---|---|
| Credits in the game | 0.81m → 0.26m | 5.1m → 1.1m | 5.4m → 2.0m | |
| Credits added in the last week | 0.37m → 0.16m | 2.3m → 0.63m | 2.5m → 1.0m | |
| Growth in credits, last week | 82% → 158% | 79% → 138% | 90% → 105% | under 5% |
| Credits destroyed vs created | 65% → 84% | 69% → 90% | 81% → 91% | 70–100% |
| Playing time to a tier 2 drive | 46 → 46 min | 67 → 67 min | 113 → 113 min | 45–90 min |
| Projects finished per player | 9.3 → 9.3 of 26 | 13.8 → 13.8 | 13.8 → 13.8 | |

**The growth target is still missed.** Far fewer credits pile up, but the percentage is higher because it is measured against a much smaller total. The allowance falls to its lowest, half of normal, by day 12 and cannot go further, while players who own everything stop spending.

A lower limit was tried with 20 players. At 10% of normal, growth in the last week fell to 24%, still a miss. The allowance swung between 10% and 40%, and a pilot could then sell as little as 2,400 cr of ore at a time. So the limit stays at half, and the rest has to come from more to spend on.

Scripted players found colonies and answer their events, but never explore for loot or open vaults. They never lose a fight, so repairs and losses are understated. Results vary slightly between runs.

## Decisions made

| # | Question | Decision |
|---|---|---|
| 1 | Reset player wallets when the new economy launches? | **No.** There are no active players yet. |
| 2 | How much should an empire earn while its owner is offline? | **Up to 8 hours**, then it pauses. |
| 3 | Can one player learn everything? | **Almost.** Tiers 1–4 are open to all, but each player holds only 2 of the 6 doctrines, to encourage different builds. |
| 4 | Can players attack each other's colonies? | **Not at first.** Drone raids first. Player raids may come in phase 7. |
| 5 | How does planet exploration work? | **A hex map**, in the style of Civilization, with settlements founded on hexes. |
| 6 | Does solo follow the same rules? | **Yes**, with simulated traders standing in for other players. |
| 7 | Do AI ships have a hard limit as well as running costs? | **Yes, both.** |
| 8 | Do relics come back? | **Yes, very slowly.** |
| 9 | How hard is it to reach the best gear? | **A grind.** A tier 2 drive takes 45–90 minutes of play. Tiers above 3 come later. |
| 10 | How big is the map? | **About 19,000 systems, all open.** Hazards past 350 LY keep you out until better gear arrives. See [open galaxy](galaxy.md). |
| 11 | How do vaults work? | **A turn-based puzzle with guards**, emptied once for everyone. |
| 12 | What if a rover is wrecked or runs out of power? | **You lose its haul and pay 150 cr.** The map stays explored. |
| 13 | Outposts or colonies? | **Both.** Outposts need no care but produce half. Colonies produce more and need decisions. |
| 14 | Do players share a planet? | **Yes, several to a planet.** |
| 15 | What is research data? | **Cargo.** It takes hold space, can be stored and sold, and is lost with the ship. |
| 16 | Does research run while its owner is offline? | **Yes, for as long as it takes.** Only 3 projects fit in the queue, and all are paid for first. |
| 17 | What do the first 6 projects cost now? | **The same as others of their tier.** Players who own them keep them. |
| 18 | Does morale depend on the planet? | **Yes.** It falls by about 0.6 an hour on a garden world and up to 1.6 on the harshest. |
| 19 | Can AI miners and outposts dig very rare ores? | **No, only by hand.** This covers Voidglass, Chronite and Neutronium. |
| 20 | Does Cradle keep selling the best gear? | **No.** Once players can build tier III modules, the Aegis and the Meridian, it stops. |
| 21 | How do ships survive hazards 4 and 5? | **With a ward**, a new slot that only adds protection. |
| 22 | Does gear wear out? | **Yes, gently**: never below 70%, and it never breaks. |
| 23 | What does insurance give back? | **Credits**, 60% of the ship's value. |
| 24 | How do players build ships? | **By filling slots on a chassis** with parts, after production. Each chassis keeps one strength of its own. |
| 25 | What matters most in living colonies? | **How grand a colony can become**, on a richer hex map, with the biggest planets several times today's size. See [all the answers](colonisation.md#more-impressive-planets). |
| 26 | What happens to a deleted player's holdings? | **An NPC takes over** stations, relays and colonies with over 100 people, under new names. See [NPCs](npcs.md). |
| 27 | How common are NPC colonies and relays? | **Common near the Core, rare far out**, and always protected to suit where they are. |

## Design notes for later phases

- **Planetary conflict comes later.** Players share planets peacefully for now. Fighting over them fits with raids in phase 7.
- **AI miners spread out.** Miners working the same resource in the same system each take their own asteroid. They double up only when there are more miners than asteroids of that resource. This is visual only: all miners keep drawing on one shared deposit per resource, by decision.

## Map size

These measurements are from the first square map, before the [open galaxy](galaxy.md), and still show what each explored system costs. Measured on the server code with one player online and no database writes. The server has 50 ms for each step. "Explored" means every system has been visited, since a visited system stays loaded.

| Systems | Average step, all explored | Longest step | Map sent at login, compressed |
|---|---|---|---|
| 53 (before) | 0.003 ms | 0.5 ms | 7 KB |
| 133 | 0.006 ms | 1.0 ms | 14 KB |
| 408 (open now) | 0.019 ms | 3.0 ms | 38 KB |
| 1,120 (full map) | 0.056 ms | 10 ms | 101 KB |
| 2,202 | 0.13 ms | 20 ms | 198 KB |

The longest step came from refilling every asteroid belt at once every 30 seconds. Phase 2 spreads this out, so these figures are now a worst case. New systems are added around the edge, so existing ones keep their place. Outer rings suit the higher tiers of gear.

How far a ship can get on today's map without relays, refuelling on the way and ignoring hazards:

| Jump range | Ship | Systems in reach |
|---|---|---|
| 23 LY | Tier 2 drive | 26 |
| 30 LY | Meridian, tier 2 drive | 83 |
| 40 LY | Tier 3 drive | 209 |
| 53 LY | Meridian, tier 3 drive | 17,381 |
