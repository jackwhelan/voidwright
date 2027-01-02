# Plan: planets worth colonising

[Back to overview](README.md)

## Goals

1. Two planets should never feel the same.
2. Settling one is something you **do**: find it, scan it, land, explore, build.
3. Running a colony means making choices, not waiting for a number to rise.
4. A session can last 5 minutes, and a colony never needs constant babysitting.

Surveying, hex maps, the rover, vaults, founding colonies, morale and 12 colony events are built. The rest is phase 6, planned on these pages:

| Page | What it covers |
|---|---|
| [Living colonies](living-colonies.md) | Buildings on hexes, supplies, growing from camp to city, governors, grand projects |
| [Planets](planets.md) | Sizes, regions, how the ground looks, creatures, landmarks |
| [Expeditions](expeditions.md) | Crew, equipment, camps, going underground |
| [Expanding without a limit](expansion.md) | Many colonies, provinces, land for new players, owners who stop playing, server limits |
| [Governors](governors.md) | Three types, from demanding with high margins to hands-off with thin ones |
| [Maintenance, revolt and ruin](maintenance.md) | What colonies need, what can be automated, decline, winning back, ruins |
| [NPC colonies and relays](npcs.md) | Where they are, protection, trade, taking over from deleted players |

This page holds what is built, the decisions, the build order and what other plans must provide. **Decided** means Jack chose it. Everything else, and every number, is a proposal to tune with the economy simulator.

## What is built

The numbers are in `server/internal/catalog/data/planets.json`.

- **Planets.** 6 types, 4 rare worlds, 6 conditions and 10 traits. The first trait is visible and the others must be found. Maps have 160, 260 or 416 hexes.
- **Scans.** One rough scan, then 3 close passes, each on one third of the planet. Sites move and passes refill every 3 days.
- **Rover.** 30 power (less in radiation and magnetic storms), 3 hull and a 45 m³ haul. It must drive back to its lander to keep the haul. Your ship can't jump while it is out, and losing the ship loses the rover.
- **Sites.** 20 kinds, each with choices. They give ore and Survey Data, which phase 4 research will use.
- **Vaults.** Four rooms behind powered doors, two guards and 60 turns. Power cells can be taken back out of doors. The first player to reach the core empties the vault for everyone. Outside the core each holds one relic.
- **Colonies.** Found one on an explored hex, on a planet where you have an outpost. The land within 2 hexes sets its output and growth. You can run 2, and research raises that to 6.
- **Morale.** It falls slowly by itself and changes output, growth and wages. An event comes every 5–10 hours. You have 12 hours to answer, from anywhere. If nobody does, the colony takes the safe option and loses 10 morale. All of this pauses once you've been offline for 8 hours.
- **Secrecy.** The server works out the ground from `AUTH_SECRET`, because players know the map's seed. It never sends ground a player hasn't seen.

Outposts, colonies and explored ground each have a row of their own, in the table `player_parts` (step 1 below). Borders don't grow yet.

## More impressive planets

Decided by Jack on 2026-12-30:

| # | Question | Decision |
|---|---|---|
| 1 | What matters most? | **How grand a colony can become.** |
| 2 | How should the surface look? | **A richer hex map**, drawn by the [graphics engine](graphics.md) the game has. No 3D globe. |
| 3 | How big should a planet be? | **It varies with the planet.** Today's maps become the small end, and the biggest are several times as wide and as tall. |
| 4 | Should there be life? | **Creatures on some worlds.** No native peoples. |
| 5 | How deep should exploring go? | **Full expeditions**, with a crew and equipment chosen before landing. |
| 6 | Should each world have a landmark? | **Only rare worlds**, about 1 planet in 12. |
| 7 | Should the planet change visibly? | **Yes, for everyone**: buildings and roads on the ground, city lights from orbit. No pollution stains. |
| 8 | How common are NPC colonies and relays? | **Common near the Core, rare far out**, and always protected to suit where they are. |
| 9 | What does an NPC take over from a deleted player? | **Stations, relays, and colonies with over 100 people.** |
| 10 | Start a new world when bigger planets and NPCs arrive? | **Yes, once, solo too.** |
| 11 | How long should a camp take to become a city? | **About two weeks** for a regular player. |
| 12 | What happens to expedition crew when things go badly? | **They are injured and recover, with a small chance of dying.** |
| 13 | Is there a limit on colonies? | Wealth should go into **further expansion**, with near endless space. See [the plan](expansion.md). |
| 14 | What happens to neglected colonies? | They need **maintenance**, partly automated. Without it they fall into disarray, then **revolt or fall into ruin**. See [the rules](maintenance.md). |
| 15 | How do governors differ? | **The most active owners get the highest margins**, through a type that needs much care, and the least active the smallest. See [governors](governors.md). |

## A week in phase 6

What a casual player with 15 minutes a day might do:

| Day | Session |
|---|---|
| 1 | Scan a planet, send the rover, find a size 3 Cobalt deposit beside water. Found a camp there. |
| 2 | Place a mine, a farm and two habitats. Buy life support from an NPC colony next door. |
| 3 | Answer an event. The camp has become a settlement. |
| 4 | Sell the Cobalt to a pilot whose factory needs it. Set a repeat order for supplies. |
| 5 | Take three crew on an expedition, and stop at a camp halfway. |
| 6 | Finish it, and find a cave with a Precursor hall under it. |
| 7 | Do nothing. The colony has worked for 8 hours, and its parts last for weeks. |

## Build order

Each step can be released by itself. **Only step 4 needs the new world**, so everything that moves or resizes things goes into it.

| Step | Contents | Needs | Size |
|---|---|---|---|
| **1. Groundwork** (built) | Colonies and explored maps get their own tables. Maps are sent in parts. Nothing changes for players. | – | Medium |
| **2. NPC owner** (built) | An owner that is not a player. It takes over ownerless stations. | 1 | Small |
| **3. The ground, drawn** (built) | Terrain, weather, day and night on today's maps. | – | Medium |
| **4. The new world** (built) | Big planets with regions, building on hexes, stages up to Town, Extreme Habitats research, NPC relays. | 1, 2, 3 | Large |
| **5. Supplies** (begun) | Five supplies, maintenance parts, City stage, repeat orders, morale that follows needs. | 4, colony goods from production | Large |
| **6. NPC colonies** ([placed, and trading supplies](npcs.md#npc-colonies)) | They buy and sell, and take over from deleted players. Neglected colonies revolt or collapse. | 5. Revolt and collapse also need phone notifications, from the launch plan. | Medium |
| **7. City lights and spaceports** | Colonies seen from orbit, and docking at a colony. | 4 | Medium |
| **8. Expeditions** ([built](expeditions.md#what-was-built), and step 9 too) | Crew, equipment, camps, Expedition Rovers research. | 4, food and life support from 5 | Large |
| **9. Underground, creatures and landmarks** | | 8 | Large |
| **10. Governors** ([built](governors.md#what-was-built)), **specialisation, grand projects** ([built](living-colonies.md#grand-projects-as-built)) | Colony Specialisation research first | 5 | Medium |

Jack decided on 2026-12-30 that strangers join after living colonies, so this phase, with its new world, comes before launch.

**How step 1 was built** differs a little from the first plan: one table, `player_parts` (owner, kind, ID, JSON), holds colonies and explored ground. A player and the parts that changed are saved together or not at all. Pilots, not single colonies, take turns within each second. Explored ground is one row for each planet, not each region, because a giant's is under 4 KB and written only when it changes.

**How step 2 was built** differs in one way: a station keeps its ID when the Free Settlers take it over. The ID is only a counter and says nothing about its first owner, and pilots docked there or making things there stay where they are. Numbers and names are in `npcs.json`.

**How step 3 was built:** as [planned](planets.md#how-the-ground-looks), in `src/client-view/art/ground.ts`, for today's maps. The far zoom, with one picture for each region, was not needed for the bigger maps of step 4: a whole giant is drawn hex by hex in plain colours, at 23 frames a second even without a graphics chip. The high level's moving shadows are those of clouds.

**How step 4 was built:** the NPC relays and two faster server loops came first, in releases of their own. Hexes near a point are found without looking at the whole map, and the ground of a planet leaves memory 10 minutes after anyone looked at it. The rest came in one release that raised `MAP_VERSION` to 3: planet sizes and regions, buildings on hexes, stages up to Town, borders and Extreme Habitats. Numbers follow [the plan](living-colonies.md#buildings) and are in `buildings.json` and `planets.json`. Claude chose these where the plan was silent or could not be followed yet:

- **Left for later:** Farm (step 5, with food), Factory (it needs a place to work in), Market Hall and Spaceport (steps 5 and 7), work orders, and [land kept for first colonies](expansion.md).
- **Stages need only people** until there are supplies. The plan also asks for 12 hours with all needs met.
- **Morale rests at 40** plus parks, clinics and homes in good places, 25 at most. The plan's target of 45 plus needs comes with supplies.
- **Contested land** goes to the nearer Hub, and at equal distance to whoever builds first. The plan gave it to whoever grew first.
- **Outposts dig far less**: 20, 5 or 1.5 an hour of a common, uncommon or rare ore, where it was 153 of any. Upgrades add half as much as before. A full one stays below one good mine, as planned.
- **Wages are 4 cr an hour for each 100 people**, less 1 cr for each building level.
- **Founding on an upgraded outpost** pays half of its upgrades back.
- **Closed-Loop Colony Domes also needs Component Assembly**, because nothing can be built without plate and circuitry. In the simulator, pilots without it had an empty camp for days.
- **A founder sees all ground** the colony may ever build on, without scanning it.
- **Building needs a visit** to the system, because goods come from your hold and stores there.

In the [simulator](simulator.md), with 10 pilots and 30 days over 3 runs, credits grew by 37, 22 and 12% in the last week, against 16, 29 and 26% before. Both are far from the 5% target, and about equal on average. Colonies paid about 11,000 cr in wages where they had paid 175,000. A camp became a full town in 15 to 20 days for simulated pilots who come once a day, and in under 4 days if it never lacks anything. The City stage of step 5 comes after that, so two weeks from camp to city is not met for such pilots yet.

**Step 5 so far:** the first three supplies, and Farms. They raise the point where morale rests by up to 30. At first lacking them cost nothing else, because the plan's penalties (growth stops, people leave) would be a chore until supplies can come by themselves. Jack was asked, and chose on 31 December 2026 that **people leave, as first planned**, after deliveries are built. Both are in. What Claude chose for the penalties:

- **A colony can always hold** 50 people without life support, 100 without food and 500 without consumer goods. It can't grow past that without the supply, and after 12 running hours without, 1% leave each hour, down to that number.
- **No faster if two are missing.** The 12 hours count back while the supply is there, so one unit now and then is not enough. If farms feed most people, fewer leave.
- **Founders bring one life support**, so a first camp has days to arrange more.
- **A message** about 10 running hours before something runs out, and another when people start to leave.
- Only running hours count, so time away costs at most the hours that a colony runs without its owner.

Other choices:

- **One unit is bigger than planned** and costs the same for each person: 1 life support lasts 100 people 100 hours, and 1 consumer goods 120 hours. Recipes always make one of a thing.
- **No separate store.** People use what the colony stores, then the owner's warehouse in the system. So a market order there already works as a repeat order, one at a time.
- **Moving up a stage does not ask for supplies.**
- **Deliveries instead of repeat orders**, so that supplies are no chore. Once less than half of 50 hours is left, a colony joined to Cradle by relays is filled up from its owner's other warehouses, for freight of 10% of the value and 10% for each 100 LY. If the owner turns it on, the rest is bought at twice its value plus freight, down to a balance they choose. They arrive at once and always fit. Warehouses keep what colonies beside them need, and less than about 12 hours' worth is not sent. They don't place market orders: a pilot who wants a better price still sets one by hand in the system.
- The exchange does not buy supplies, so they make no new credits.

In the [simulator](simulator.md), with 10 pilots and 30 days over 4 runs, and 4 more later, credits grew by between -7 and 26% in the last week, 10% on average, where the new world alone had 24%. Runs differ a lot, so take this as no worse, not as solved: the target is under 5%. The simulated Mayors had their Towns supplied with 2 or 3 of 3 supplies.

With deliveries, 8 runs where Mayors only had their own goods sent gave 5% on average, against 6% in 20 runs without deliveries. In 28 runs where Mayors also bought what they lacked, half stayed at 8% or less, but four went up by 65 to 132%. Those Mayors no longer make supplies, so they sell more ore, and they end with little more than the balance they keep. Buying takes credits out of the game, but saves more of a Mayor's time than it costs. Now that people leave without supplies, 12 more runs gave 18% on average, from -1 to 60%, so the penalties change little for Mayors who buy. The target of 5% is still missed.

**The City stage** has the plan's numbers: 5,000 people, 36 buildings, 4 mines, borders of 4 hexes, for 25,000 cr, 20 heavy frames and 10 power units. What differs:

- **It wants the same three supplies as a Town.** Medicine and luxuries came later, as [extras](living-colonies.md#supplies). To become a City, a Town must have all three at that moment, not for 12 hours.
- **There is room for everything.** Homes, food, power, storage and 4 mines take 21 of the 36 places at level 3. A test builds a full City that houses, feeds and powers everyone.
- **No Cities of NPCs**, which would change where things stand in worlds that exist.

In the simulator, both Mayors' Towns became Cities within 30 days in 7 of 8 runs, with research that they now go on to. Credits grew by 15% on average in the last week, from -5 to 27%, and by -1 and 9% in 2 runs of 60 days. The target is under 5%.

**Left of step 5:** order groups for workers, and 18 events.

**Step 7 so far:** the lights of colonies on the dark side of their planet, seen from orbit by everyone in the system. They are drawn over the planet's picture, so they cost no new picture. [How towns are drawn](#how-towns-are-drawn) says more. [Spaceports](spaceports.md#what-was-built) are built too, so step 7 is done.

Steps 7 to 10 can move without breaking anything. If production's colony goods are late, step 8's trips can use ore in place of food until they arrive.

## What other plans must provide

| Plan | What phase 6 needs |
|---|---|
| **Production and economy** | Recipes and prices for life support, consumer goods, medicine and luxuries ([draft values](living-colonies.md#supplies)). Food and biosamples as new goods. Outposts that dig [less than one good colony mine](living-colonies.md#buildings). Colony wages, NPC buying and administration that follow the automatic allowance. [The cost of each further colony](expansion.md#what-each-further-colony-costs) and the price of [maintenance parts](maintenance.md#goods-and-credits) are settled in the [ledger](ledger.md#expansion). Wards that a colony can use. |
| **Ship building** | How many lander slots each hull has (this plan assumes 8 to 16), and what a city's [crew and Orbital Berth](living-colonies.md#crew-and-large-ships) add to building capital ships. |
| **Late game** | When raids happen, how strong they are, and what they take. Phase 6 supplies [defence levels, wards and damage shown on the ground](living-colonies.md#defence-and-damage). The research tree keeps the projects below open to every pilot, except the doctrine. |
| **App stores and launch** | **Phone notifications, before colonies can revolt or collapse.** Deletion text and privacy policy that say stations and bigger colonies stay under new names. A way to report colony names typed by players. A load test of [20,000 running colonies](expansion.md#how-much-the-server-can-carry). |

Research this phase needs. Places are those in the late game plan, which also sets the costs:

| Project | Branch and tier | Unlocks here |
|---|---|---|
| Surface Engineering | Planetary 1 | Cheaper buildings and roads, as now |
| Hostile Environment Suits | Planetary 2 | Less power lost in expeditions too |
| Survey Probes | Exploration 2 | 2 more close passes, as now |
| Expedition Rovers | Exploration 3 | 4 more lander slots, 6 crew on the roster, camp number 3 |
| Extreme Habitats | Planetary 3 | Towns and cities on [heavy and volcanic worlds](living-colonies.md#changing-a-planet) |
| Colony Specialisation | Planetary 3 | Specialities, governors |
| Caretaker Systems (new) | Planetary 4 | Fewer parts, a reserve fund, [60 days](maintenance.md#what-can-be-automated) without you |
| Climate Works | Planetary 4 | Removes one bad trait, slowly. Comes with the late game. |
| Worldshaper | Planetary, a doctrine | Turns one planet into a garden world. Comes with the late game. |

## Data

Game rules are in `server/internal/sim/`, and numbers live in `server/internal/catalog/data/`. New data files: `buildings.json`, `expeditions.json`, `npcs.json`. `planets.json` gains regions, creatures and landmarks.

The tables below were the first plan. The first two became `player_parts`.

| New table | Holds | Saved |
|---|---|---|
| `colonies` | Id, owner, planet, hex, name, and one JSON column for people, stores, buildings and events | When changed, at most every 30 seconds |
| `planet_records` | Player, planet, explored hexes by region | When changed |
| `expeditions` | Player, crew, equipment, position, haul | At every camp and when leaving |
| `npc_state` | What differs from the seed for each NPC holding | When changed |

- Colonies leave the player's record because one must outlive its owner, and because all of a player's data is written each time any of it changes.
- Explored ground is stored only for regions a player has touched. A giant planet has 3,744 hexes, so a hundred of them in every player's record would be about 370 KB written on each save.
- **The new world** needs `MAP_VERSION` raised by one. The server already refuses to open an old map, and solo starts again. The start screen explains why.
- Steps 5 to 10 only add fields, so they need no further restart. New things on the ground, such as landmarks, must be laid over what the seed makes now. What a colony's buildings add up to is saved with it, so a release that changes numbers in `buildings.json` must call `planet.Rebuild` for existing colonies. Colonies that exist when supplies arrive get 7 days of stock.

## Server cost and new text, for the launch plan

These are estimates, to be measured in step 1 and again in step 6:

| | Estimate |
|---|---|
| Ground of a giant planet in memory | About 60 KB, dropped after 10 minutes unseen |
| First view of a giant | Under 10 KB, then under 2 KB for each step |
| One colony saved | 2 to 4 KB, at most every 30 seconds while it changes |
| Colonies | 0.6 ms a second for 1,000 today, measured. [Limits and changes](expansion.md#how-much-the-server-can-carry). |
| Explored ground | About 0.2 KB for each region a player has touched |

**Colony names** are the only new text a player can type: up to 24 characters, seen by everyone. They need the same filter and reporting as station names. Governors, crew, regions and NPCs get made-up names that can't be changed. Names of packing lists are seen only by their owner.

## How we know it works

- **Recorded results:** the shared scenario gains founding, building, a supply shortage, a stage change, a full expedition and an NPC sale.
- **Simulator:** the scripted colonists build to a plan, buy supplies and sell ore. Targets after 30 days with 20 players:

| Measure | Now | Target |
|---|---|---|
| Growth in credits, last week | 138% | under 30% from this phase alone, 5% in the end |
| Trade between players | under 1% | over 20% |
| Credits destroyed against created | 90% | 95–110% |
| First city, playing 2 hours a day | – | 12–18 days |
| First town, playing 15 minutes a day | – | 12–18 days |
| Colonies in shortage for over a day | – | under 10% |

- **Load:** 20,000 running colonies add about 5 ms to a server step of 50 ms. A rover step on a giant planet sends under 2 KB.
- **Phones:** 60 frames a second at medium on the biggest map, on a phone about 5 years old.
- **People:** three testers who have not seen the plan can found a camp and place three buildings without help.

## Risks

| Risk | Answer |
|---|---|
| It becomes a chore | Work pauses after 8 hours away, two weeks away never lose a colony, and stocks, repeat orders and governors do the routine work. |
| Too much for new players | A camp has 4 building places and one need. Each stage adds one or two ideas. |
| Nobody sells supplies on a quiet server | NPC colonies and Cradle sell the first three at twice their value. |
| Cities create too many credits | Upkeep takes most of the wages. [Six ordinary cities](living-colonies.md#what-a-city-does-to-the-money-supply) cost more credits than they earn, and an empire more still. Wages also follow the automatic allowance. |
| Large maps feel empty | Regions, creatures and landmarks arrive with them or soon after. If step 4 feels empty in testing, giants wait for step 9. |
| It is a very large phase | Each step stands alone, and stopping after step 6 still leaves a complete game. |

## How towns are drawn

Built on 31 December 2026, from the models Jack approved ([item 4](next-ten.md#4-cities-that-look-like-cities)). The player's device draws everything.

- **Models:** `src/client-view/art/town-models.ts` is one shader with all 11 buildings and the lamps at street corners, each in two styles and three levels (the Hub has one for each stage). `Art.building` traces a model into a picture once, by day and at night, and keeps it. A picture costs about four times the work of others, so few are made in each frame. Until one is ready, the plain drawing in `buildings.ts` stands in. Devices without a graphics chip, and hexes under 11 pixels, keep the plain drawing.
- **The town:** `town.ts` puts plots, streets and buildings together from north to south and keeps the result as one layer. Only traffic and steam are drawn in every frame.
- **Worlds:** `TOWN_LOOKS` has the style and colours of each world. Accent colours never change, because players know buildings by them.
- **How a colony is doing:** `planet.Look` in Go turns condition, morale and shortages into 0 to 3. That number goes to everyone who sees the colony, and not the exact condition. NPC colonies send none yet. `darkPlots` chooses the dark districts as a slice around the Hub that grows, so buildings don't flicker between lit and dark.
- **Ruins** are rubble, which Jack chose on 2 January 2027 (C12). `RUBBLE` in `town-models.ts` turns any model into its own ruin: hollow walls broken off at uneven heights, a heap, slabs and girders. So every building, project, monument and spaceport has one in both styles without a model of its own, and a new building gets one too. They are programs of their own, built only when a ruin is in sight. Plants are dead, and sand, snow, moss or ash covers what lies flat.
- **From orbit:** `townWeb` makes 4, 20, 64 or 170 lights joined by streets.
- **Measured** without a graphics chip only: a full City and the ground around it take about 8 MB of pictures at 2 pixels a point. **No phone has been tried**, neither for frame rate and battery nor for how long the first drawing takes.
