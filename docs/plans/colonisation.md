# Plan: planets worth colonising

[Back to overview](README.md)

## Goals

1. Two planets should never feel the same.
2. Settling one is something you **do**: find it, scan it, land, explore, build.
3. Running a colony means making choices, not waiting for a number to rise.
4. A session can last 5 minutes, and a colony never needs constant babysitting.

Steps 1–3 below are built, along with morale and a first set of 12 colony events. The rest is still a plan.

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

Different from the plan below: colonies are kept with the player's record instead of in new tables, borders don't grow yet, and older colonies choose their own site for free instead of being placed automatically.

## 1. What makes planets different

**Six types**, using the names already in the game:

| Type | Good at | Problem |
|---|---|---|
| Iron Core | Ferrite, heavy industry | High gravity: building costs +25% |
| Rocky Barren | Cheap, easy building | Few people want to live there |
| Silicate Rim | Glass, electronics | Sandstorms halt work |
| Tidal Arid | Constant solar power on the day side | Only the strip between day and night is comfortable |
| Cryo-Crust | Deuterium, water | Heating uses extra power |
| Gas Dwarf | Helion-3, fuel | No ground: floating platforms only, few building spaces |

**Rare worlds**, roughly 1 in 12 planets: Garden (fast population growth), Volcanic (rich but dangerous), Ocean (food and research) and Precursor (ancient sites and relics).

**Conditions**, set for each planet: gravity, temperature, atmosphere, water, radiation and stability. Each affects something you can see, such as build cost, power use, population growth or event risk.

**Traits.** Every planet gets 1–3, some hidden until surveyed:

| Trait | Effect |
|---|---|
| Rich veins | +40% from one resource, but it runs down |
| Geothermal vents | Free power on certain tiles |
| Fertile basins | Farms produce double |
| Magnetic storms | Shields and scanners drop during storms |
| Unstable crust | Quakes, but deep minerals come to the surface |
| Ancient ruins | Precursor data and relics |
| Native organisms | Medicine to sell. Overbuilding causes trouble. |
| Low orbit debris | Free salvage, but landing is risky |

All of this comes from the planet's seed, like the rest of the map, so it needs no storage. It uses its own random sequence so existing planets keep their type and resources.

## 2. Settling a planet, step by step

**Survey from orbit.** Fly into orbit and run a scan. You see a rough map and must choose where to focus three detailed passes: minerals, terrain or signals. You can't cover everything, so what you learn depends on your choices. Results can be sold as a survey report.

**Land.** Each planet has one hex map, shared by everyone on it. Small planets have about 150 hexes and large ones about 400. It wraps around from east to west, like a globe. Pick a hex to land on, using what your survey revealed.

**Explore on the ground.** The map starts mostly hidden, and each player uncovers it for themselves.

- Click a hex to send your rover. Each step uses power, and rough terrain costs more. There are no turns to wait for.
- Discover deposits, ruins, wreckage, caves and hazards.
- Sites offer a choice. *A buried hatch: cut it open (fast, may destroy the contents), or spend 3 power to open it carefully?*
- Return with samples, data and salvage, or push on and risk losing the haul.
- An expedition takes about 3–6 minutes. New sites appear over time, so planets stay worth visiting.

**Found a settlement.** Choose any free hex you have explored. This is the big decision: near rich deposits, water, vents or ruins, but rarely all of them.

- The settlement claims every hex within 2 steps, 19 in total. Its borders grow by one step at the Town and City stages.
- Borders never overlap. New settlements must be at least 6 hexes from another player's, so there is always room to grow.
- Neighbours on one planet can trade by road, or race for the best remaining land.

## 3. Building on the surface

Buildings go on hexes you own, one per hex. Each hex touches six others, so what you put next to what matters:

| Building | Placement |
|---|---|
| Extractor | On a deposit. Better beside another extractor of the same type. |
| Generator | Bonus on vents or sunny tiles |
| Refinery / factory | Bonus next to extractors, pollutes nearby homes |
| Habitat | Bonus near water or parks, penalty near industry |
| Farm | Needs water or fertile ground |
| Lab | Bonus beside ruins or unusual terrain |
| Warehouse, landing pad | Work faster when close together |
| Shield, turret | Protect tiles within range |

Power and roads must connect buildings. The rules follow the existing station builder, which already checks power and connections, but on hexes instead of squares.

Today's extractor, refinery, habitat and defence levels become these buildings.

## 4. Life in a colony

**People need supplies.** Colonies move through four stages:

| Stage | Population | Needs |
|---|---|---|
| Camp | up to 100 | Life support |
| Settlement | up to 500 | Food as well |
| Town | up to 1,500 | Consumer goods as well |
| City | up to 5,000 | Medicine and luxuries as well |

Meeting needs grows the population and earns wages. Missing them slows growth, then shrinks it. A colony never dies outright. It falls back to a camp and waits.

These goods come from other players or your own colonies. That demand is what holds up the [economy](economy.md). Food, consumer goods, medicine and luxuries are new items, with recipes to be added in phase 6.

**Jobs.** Assign people to mining, industry, science or services. A colony can later specialise in one.

**Leaders.** Hire a governor with strengths and a flaw, such as *+20% mining, dislikes pollution*. They can run the colony by standing orders when you're busy.

**Events.** One every day or so, with a real choice and no perfect answer:

> **Dust storm in 20 minutes.** Shut the extractors down and lose the output, or run through it and risk damage?

> **Miners found a sealed chamber.** Hand it to the scientists for data, sell access to another player, or leave it alone?

Events wait up to 24 hours. After that the governor chooses the safe option, so being away costs a little and never causes a disaster.

**Raids.** Drones attack rich colonies outside the core. You get a warning, your buildings defend, and you can fly in to help. Damage needs repair, but buildings aren't lost.

## More impressive planets (requested, not designed yet)

Planets are too basic as they stand and must become a lot more impressive in phase 6. **Settle these questions before starting the phase:**

1. **What matters most?** How planets look, what there is to do on them, or how grand a colony can become?
2. **How should the surface look?** A richer hex map with drawn terrain, buildings, weather and day and night, or a 3D globe you can turn? 3D needs a graphics library and more from phones, and section 6 currently rules one out.
3. **How big should a planet be?** Maps now have 160, 260 or 416 hexes. Bigger maps leave room for regions and more players, but also need more to find.
4. **Should there be life?** Creatures and native peoples could react to you, trade or fight back. This adds the most character and the most writing.
5. **How deep should exploring go?** Today it is one rover trip of a few minutes. It could become expeditions with a crew, equipment and underground levels.
6. **Should each world have a landmark?** One big sight or mystery per planet makes it memorable, but needs many hand-made pieces to avoid repeats.
7. **Should the planet change visibly?** Cities, roads, lights and pollution could be seen by everyone, from orbit too.

## 5. Keeping it manageable

- The Empire screen stays as a summary, and shows which colonies need attention.
- Start with 2 colonies. Research raises the limit to 6, so each one matters.
- Repeat supply orders so a stable colony looks after itself.

## 6. Technical approach

- **A third view** beside System and Map, using the same drawing code, pan, zoom and touch controls. No new graphics library.
- **The server decides everything.** The client sends "move to hex" or "place building", and the server checks and replies. Hidden hexes aren't sent to the client, so they can't be revealed by cheating.
- **Little server load.** Expeditions are step based, so nothing runs 20 times a second. Colonies update once a second, as outposts do now.
- **Storage.** Only changes are saved: explored hexes, settlements, buildings and used sites. New tables: `settlements`, `colony_buildings`, `expeditions`, `colony_events`.
- **Commands.** `SURVEY_PLANET`, `START_EXPEDITION`, `MOVE_ROVER`, `RESOLVE_SITE`, `FOUND_SETTLEMENT`, `PLACE_BUILDING`, `ASSIGN_WORKERS`, `RESOLVE_EVENT`.

**Existing outposts** each become a settlement on a good free hex, oldest first. Upgrade levels become ready-placed buildings.

## 7. Build steps

1. **Different planets.** Types, conditions and traits, shown in the planet panel, with effects on current outposts.
2. **Hex maps and surveying.** Terrain, deposits and the orbital scan.
3. **Expeditions.** Rover, about 20 site encounters, and founding settlements.
4. **Surface building.** Placing buildings on hexes replaces upgrade buttons.
5. **Living colonies.** Supplies, jobs, stages and about 25 events.
6. **Governors, raids and specialisation.**

Steps 1–3 are the test: if surveying and exploring a planet is fun by itself, the rest is worth building.
