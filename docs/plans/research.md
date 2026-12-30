# Plan: an expanded research tree

[Back to overview](README.md)

## Goals

1. Research should unlock **new things to do**, with only a few plain bonuses.
2. You earn it by playing, not only by paying.
3. Players specialise and need each other.
4. Late players can still finish it.

Before phase 4 there were 6 projects, bought instantly for 27,500 cr and 9 relics in total.

## What is built

Phase 4 built the queue, data, labs, ship tuning and **21 of the 48 projects**. Together they cost 108,000 cr, 1 relic (plus 3 to study) and about 16 hours of research time. The list is in `server/internal/catalog/data/research.json`.

What differs from the plan below:

- **Projects that need production wait for phase 5:** refining, component assembly, hull yards and freight handling.
- **Data is ordinary cargo**, so there are no data cores. It can be stored, sold on the player market, or lost with the ship. "Sell Hold" leaves it alone.
- **Labs go on stations only**, for now. Five labs give the most, 50% faster.
- **A project can need more than one other project.**
- **Three projects fit in the queue.** They are paid for when queued. Cancelling refunds everything except the time.
- **Six ship slots can be tuned** at any Exchange for 250 cr each: drive, shield, mining laser, weapon, ammunition and one auxiliary fitting. Every choice gives up something, except the auxiliary ones, where you pick one of three.
- **Destroyed drones return** after about 24 hours, without relics. Otherwise combat data would run out on a busy server.

| Data | How to get it |
|---|---|
| Industrial | 1 for every 50 units mined by hand |
| Survey | 1 for each system a ping charts, 3 for each close planet scan, and more from rover sites |
| Combat | 5 from a drone's wreck, 10 from a sentinel's |
| Precursor | Ruins and vaults, or 20 for studying a relic |

## How it works

A project needs three things: **credits, data and time**. It goes in a queue and runs while you're away.

**Data** comes from what you do:

| Data | Earned by |
|---|---|
| Survey | Charting systems, scanning planets, exploring surfaces |
| Industrial | Mining by hand, refining, manufacturing |
| Combat | Destroying drones, escort contracts |
| Precursor | Studying relics and ancient sites |

Data can be packed into data cores and sold. An explorer can fund themselves by selling survey data to industrialists.

**Labs** on stations and colonies speed research by 10% each, up to 50%. One project runs at a time, or two with an advanced lab.

| Tier | Credits | Data | Time | Relics |
|---|---|---|---|---|
| 1 | 1,000 | 20 | 5 min | – |
| 2 | 4,000 | 60 | 30 min | – |
| 3 | 14,000 | 160 | 2 hours | – |
| 4 | 45,000 | 400 | 8 hours | 1 |
| 5 (doctrine) | 120,000 | 1,000 | 24 hours | 3 |

There are six branches of eight projects. Everything below tier 5 costs 498,000 cr, 6 relics and 79 hours of research time. Two doctrines add 240,000 cr, 6 relics and 48 hours.

These sums are for the first plan of 48 projects. The [late game plan](late-game.md#the-research-tree-from-tier-3-up) has about 62, and a doctrine costs 2 relics there, not 3.

**Doctrines** are the tier 5 projects. You can hold two of the six. Switching one out is allowed, but you pay full price for the new one.

## The tree

**Tiers 3 to 5 below are out of date.** The [late game plan](late-game.md#the-research-tree-from-tier-3-up) has the newer version, with ship research up to tier 7. The [production](production.md#research) projects have moved too.

Each project needs one from the tier above it in the table, unless a different requirement is given. ★ marks a project that exists today.

### Industry: turning ore into goods

| Tier | Project | Unlocks |
|---|---|---|
| 1 | Basic Refining | Plates, glass and coolant |
| 1 | Deposit Analysis | See asteroid yields and refill times before mining |
| 2 | Autonomous Fleet Cores ★ | AI miners |
| 2 | Component Assembly | Hull frames, circuitry, life support, maintenance parts |
| 3 | Cryo-Catalytic Refining ★ | +35% outpost and AI miner output |
| 3 | Fusion Assembly | Fusion cores, power units, tier 2 modules |
| 4 | Grav-Forging | Aether lattice, grav coils, tier 3 modules (needs Fusion Assembly) |
| 5 | **Master Foundry** | Your manufactured modules carry your name and perform 8% better |

### Shipwright: better ships and fittings

| Tier | Project | Unlocks |
|---|---|---|
| 1 | Field Repairs | Repair hull in space using maintenance parts |
| 1 | Module Tuning | Trade one stat for another, such as range for fuel use |
| 2 | Light Hull Yards | Build Kestrel hulls |
| 2 | Auxiliary Slot | One extra slot for utility modules (tractor beam, cargo scanner, decoys) |
| 3 | Heavy Hull Yards | Build Aegis hulls |
| 3 | Shielded Holds | Protect 25% of cargo when your ship is destroyed |
| 4 | Explorer Hull Yards | Build Meridian hulls (needs Heavy Hull Yards) |
| 5 | **Prototype Bureau** | Design custom hull variants and sell the blueprints |

### Exploration: finding things first

| Tier | Project | Unlocks |
|---|---|---|
| 1 | Orbital Survey | Scan planets from orbit |
| 1 | Signal Triangulation | Pings hint at derelicts and rare sites |
| 2 | Survey Probes | Reveal parts of a planet surface remotely |
| 2 | Quiet Running | Drones notice you at 30% shorter range while you hold speed down |
| 3 | Expedition Rovers | Longer surface expeditions with more equipment |
| 3 | Anomaly Mapping | Find hidden sites, and sell their locations |
| 4 | Precursor Slipstream Matrix ★ | +20% jump range, +25% mining speed |
| 5 | **Pathfinder** | Open temporary jump lanes that others can use, with a toll |

### Defence: holding what you have

| Tier | Project | Unlocks |
|---|---|---|
| 1 | Target Analysis | See enemy shields, weapons and loot |
| 1 | Point Defence | Light automatic protection for ships and outposts |
| 2 | Patrol Escorts | AI escorts (needs Autonomous Fleet Cores; part of that project today) |
| 2 | Damage Types | Weapons suited to shields or to hull |
| 3 | Fortified Outposts | Outpost defence level 3 and surface turrets |
| 3 | Convoy Doctrine | Escorts guard moving haulers |
| 4 | Siege Shielding | Stations survive a first assault and get time to respond |
| 5 | **Warden** | Protect a whole system, and charge others for coverage |

### Planetary: living on other worlds

| Tier | Project | Unlocks |
|---|---|---|
| 1 | Automated Extraction Rigs ★ | Planetary outposts |
| 1 | Surface Engineering | Roads, power lines and terrain clearing |
| 2 | Closed-Loop Colony Domes ★ | Living colonies |
| 2 | Hostile Environment Suits | Land on toxic and high-radiation planets |
| 3 | Extreme Habitats | Settle high-gravity and volcanic planets |
| 3 | Colony Specialisation | Choose industry, science, farming or trade |
| 4 | Climate Works | Slowly improve one bad planet trait |
| 5 | **Worldshaper** | Turn one planet into a rare garden world |

### Commerce: moving and selling

| Tier | Project | Unlocks |
|---|---|---|
| 1 | Brokerage | 40 market orders instead of 20, and price history |
| 1 | Freight Handling | Load and unload in half the time |
| 2 | Phase-Fold Jump Relays ★ | Jump relays |
| 2 | Automated Freight | AI haulers (needs Autonomous Fleet Cores; part of that project today) |
| 3 | Franchise Markets | Set market tax on your stations |
| 3 | Relay Networks | Passes, member discounts and tolls by destination |
| 4 | Remote Trading | Place orders at any station where you own a warehouse |
| 5 | **Trade Magnate** | Run a regional exchange with your own fee schedule |

## Why this pushes players together

A Grav-Forger needs aetherite from a miner, survey data from an explorer and freight from a hauler. A Master Foundry player makes the best drives but can't also hold Pathfinder, Warden and Trade Magnate.

## The screen

- A zoomable tree with one lane per branch. Finished, available and locked projects look different at a glance.
- Pick any project and choose "plan route" to queue everything it needs.
- Each project says what it unlocks and which other players' goods it might need.
- On a phone, show one branch at a time as a vertical list.

## Existing players

- Existing project IDs stay the same, so nobody loses research.
- Anyone who already has Autonomous Fleet Cores also gets Patrol Escorts and Automated Freight.
- Projects already owned stay owned, even if their new requirement isn't met.

## Data changes

- Research definitions move to the shared data file: branch, tier, requirements (more than one allowed), costs, time and unlocks.
- Player save gains `researchQueue` and `tuning` (and later `doctrines`). Solo saves go from version 2 to 3.
- New commands: `QUEUE_RESEARCH`, `CANCEL_RESEARCH`, `STUDY_RELIC`, `TUNE_SHIP`, `FIELD_REPAIR`.
- The queue stores the work left and when it was saved, so time away and restarts both count.

## Build steps

1. Engine: shared data file, queue, data types and save upgrade, with the six existing projects. Done.
2. Tiers 1–2 and the new tree screen. Done.
3. The projects production needs, listed in the [production plan](production.md#research).
4. Tier 3 and up, in the [late game plan](late-game.md#build-order).

Tests check that every project can be reached, that there are no circular requirements, that every unlock exists in the game, and that solo and server agree.
