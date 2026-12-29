# Expansion plans

Three plans that are really one system:

- [Economy](economy.md): players make and trade almost everything, and the total money supply stays under control.
- [Research](research.md): grows from 6 projects to 48, and pushes players to specialise.
- [Colonisation](colonisation.md): survey, land on, explore and build on planets that differ from each other.

Nothing here is built yet. Prices, times and rates are starting points to be tuned with the economy simulator in phase 1.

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

## What the game does today

Rows marked ✅ were fixed in phase 0.

Measured by running the server code on the default map (seed 42077), or read from the code where marked.

| Finding | Why it matters |
|---|---|
| ✅ **A buy order with a huge price overflows and gives away credits.** One order took a pilot from 1,000 cr to 6,446,744,073,709,552,616 cr. | Any player could break the live economy. |
| ✅ Cancelling a sell order from another system puts the goods straight in your hold. | Free, instant, safe cargo transport. |
| ✅ Filling a buy order puts goods in the buyer's ship wherever it is, and neither side's hold size is checked (from the code). | Same problem, and it overfills ships. |
| One AI miner on deuterium in the starter system earns 39,355 cr/hour. Twenty earn 723,690. There is no fleet limit. | Income has no ceiling and needs no play. A miner costs 2,600 cr plus materials. |
| AI miners never use up the asteroids they mine (from the code). | Ore is unlimited. |
| One fully upgraded colony earns 73,242 cr/hour, even with its owner offline. | It needs no supplies, so colonies buy nothing from players. |
| The exchange pays its opening price for a whole sale, however large, and recovers half its price drop in about 2 minutes. | It is an unlimited buyer, so players have no reason to sell to each other. |
| Only 188 relics exist, and looted ones never come back. The full tree costs 9. | After about 20 players finish research, nobody else can. |
| Two players can each build an outpost on the same planet. | Territory means nothing. |
| ✅ Outposts on the server produce only their main resource. Solo produces both (from the code). | Server players get less than the planet panel promises. |

## Build order

Each phase is playable by itself and can be released separately.

| Phase | Contents | Size |
|---|---|---|
| **0. Close the holes** (done) | Fix the order overflow, remote cancel, remote delivery, hold checks and missing secondary resource. | Small |
| **1. Foundations** | One shared data file for items, recipes and research, used by both the browser and server. Economy report and simulator. | Medium |
| **2. Real markets** | Station warehouses, automatic order matching, limited NPC buying, AI fleet upkeep. | Large |
| **3. Planets worth visiting** | Traits, surveying, landing regions, surface map and expeditions. | Large |
| **4. Research engine** | Timed queue, data, and tiers 1–2 of the new tree. | Medium |
| **5. Production** | Refining, components, player-made modules and hulls, research tier 3. | Large |
| **6. Living colonies** | Surface building, supplies, crew, events. | Large |
| **7. Late game** | Station taxes, raids, research tiers 4–5. | Large |

Phase 1 matters because every rule currently exists twice, once in TypeScript for solo and once in Go for the server. Adding 48 projects and dozens of recipes by hand in both would guarantee mismatches. The data will live in JSON files that both sides load, with a test that runs the same scenario through each and compares results.

## Decisions for you

| # | Question | Recommendation |
|---|---|---|
| 1 | Reset player wallets when the new economy launches? | **Yes.** Existing balances come from the unlimited income above. Keep callsigns, ships, charts and research. |
| 2 | How much should an empire earn while its owner is offline? | **Up to 8 hours, then it pauses.** Rewards checking in without punishing a night's sleep. |
| 3 | Can one player learn everything? | **Almost.** Everyone can finish tiers 1–4, but may hold only 2 of the 6 tier 5 doctrines. |
| 4 | Can players attack each other's colonies? | **Not at first.** Start with drone raids. Add player raids in phase 7, outside the core, with defender-chosen time windows. |
| 5 | How hands-on should planet exploration be? | **Click-to-move on a tile map**, in line with how ships already work, rather than real-time driving. |
| 6 | Should solo follow the same rules? | **Yes**, with simulated traders standing in for other players. |
