# Plan: planets worth colonising

[Back to overview](README.md)

## Goals

1. Two planets should never feel the same.
2. Settling one is something you **do**: find it, scan it, land, explore, build.
3. Running a colony means making choices, not waiting for a number to rise.
4. A session can last 5 minutes, and a colony never needs constant babysitting.

Today a planet has a type, two resources and a richness figure from 0.85–1.45. You press Deploy, then buy upgrades from a list.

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

**Choose a landing site.** Each planet has 1–4 regions depending on its size. Each has its own terrain, deposits and dangers. One region belongs to one player, so neighbours share a planet but not a plot.

**Explore on the ground.** Landing opens a tile map, 16 × 12 to start, mostly hidden.

- Click to send your rover. Each move uses power, and rough terrain costs more.
- Discover deposits, ruins, wreckage, caves and hazards.
- Sites offer a choice. *A buried hatch: cut it open (fast, may destroy the contents), or spend 3 power to open it carefully?*
- Return with samples, data and salvage, or push on and risk losing the haul.
- An expedition takes about 3–6 minutes. New sites appear over time, so planets stay worth visiting.

**Place the base.** Put your landing pad on the map you explored. Its position matters because everything builds outward from it.

## 3. Building on the surface

Buildings go on tiles, and placement matters:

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

Power and roads must connect buildings. This extends the existing station builder, which already checks power and connections.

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

## 5. Keeping it manageable

- The Empire screen stays as a summary, and shows which colonies need attention.
- Start with 2 colonies. Research raises the limit to 6, so each one matters.
- Repeat supply orders so a stable colony looks after itself.

## 6. Technical approach

- **A third view** beside System and Map, using the same drawing code, pan, zoom and touch controls. No new graphics library.
- **The server decides everything.** The client sends "move to tile" or "place building", and the server checks and replies. Hidden tiles aren't sent to the client, so they can't be revealed by cheating.
- **Little server load.** Expeditions are step based, so nothing runs 20 times a second. Colonies update once a second, as outposts do now.
- **Storage.** Only changes are saved: explored tiles, buildings and used sites. New tables: `planet_regions`, `colony_buildings`, `expeditions`, `colony_events`.
- **Commands.** `SURVEY_PLANET`, `CLAIM_REGION`, `START_EXPEDITION`, `MOVE_ROVER`, `RESOLVE_SITE`, `PLACE_BUILDING`, `ASSIGN_WORKERS`, `RESOLVE_EVENT`.

**Existing outposts** each get a region, oldest first. If a planet has more owners than regions, it gains extra regions so nobody loses anything. Upgrade levels become ready-placed buildings.

## 7. Build steps

1. **Different planets.** Types, conditions and traits, shown in the planet panel, with effects on current outposts.
2. **Survey and regions.** Orbital scan, landing site choice and ownership.
3. **Expeditions.** Surface map, rover and about 20 site encounters.
4. **Surface building.** Tile placement replaces upgrade buttons.
5. **Living colonies.** Supplies, jobs, stages and about 25 events.
6. **Governors, raids and specialisation.**

Steps 1–3 are the test: if surveying and exploring a planet is fun by itself, the rest is worth building.
