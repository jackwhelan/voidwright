# Outposts and colonies

An **outpost** mines a planet by itself and needs no attention. A **colony** is an outpost with people. It produces more and earns credits, but asks for decisions.

| | Outpost | Colony |
|---|---|---|
| Cost | 1,600 cr in the Core, 2,320 elsewhere | 3,800 cr more, less or more depending on the planet |
| Output | Half | Full, changed by morale and location |
| Tax | None | Yes |
| Events | None | One every few hours |
| Limit | One for each planet | 2, up to 6 with research |

## Outposts

1. Research **Automated Extraction Rigs**.
2. Fly to the system.
3. Open **Empire → Outposts** and press **Deploy**.

A new outpost digs about **153** of its main ore and **63** of its second ore an hour, times richness and the planet's output. Storage holds 240 m³, so it fills in about an hour. Digging stops for an ore once there is no room for it.

To empty it, visit and press **Collect Ore**, or send an [AI hauler](fleet.md).

### Upgrades

You can upgrade from anywhere. Costs vary with the planet, and Surface Engineering cuts them by 15%.

| Upgrade | Each level gives | Price of each level | Levels |
|---|---|---|---|
| **Extractor** | +65% output (of the first level), +120 m³ storage | 1,100, 1,750, 2,800 cr | 1 to 4 |
| **Refinery** | +20% output, makes 24 fuel a minute, stores 120 fuel | 1,400, 2,250, 3,600 cr | 0 to 3 |
| **Defence** | Cancels 1 hazard level, 14 damage a second to drones, +12% tax | 1,250, 2,000, 3,200 cr | 0 to 3 |
| **Habitat (colonies)** | +350 people, +25% tax, +80 m³ storage, higher local prices | 3,500, 5,650, 9,000 cr | 1 to 4 |

**Hazards:** outside the Core, each hazard level cuts output by 15%. Each defence level or [AI escort](fleet.md) in the system cancels one.

## Founding a colony

You need all of these:

- An outpost on the planet
- **Closed-Loop Colony Domes** research
- A system in the Core, or one with a [jump relay](stations.md#jump-relays) you can use that is joined to Cradle Prime, directly or through other relays. Some near the Core have [one from the start](travel.md#relays-that-are-already-there)
- A buildable hex that your [rover](planets.md) has explored
- At least 6 hexes to the nearest colony, yours or anyone else's

Open the planet, tap a hex and press **Found colony**. You cannot move it later, so choose well. These count within 2 hexes, even if you have not found them yet:

| Nearby | Bonus |
|---|---|
| Ore deposit | +6% output for each size, 1 to 3 |
| Heat vent | +8% output |
| Fertile soil | +12% growth |
| Water | +6% growth |

Each total stops at 160%.

## Running a colony

**Population** starts at 50 and grows to 250, plus 350 for each habitat level. A comfortable planet raises that by up to half, and a harsh one lowers it by nearly half.

**Tax** is about 7 cr an hour for each 100 people, plus 25% for each habitat level and 12% for each defence level. The planet's wages and morale also change it. It goes straight to your wallet.

**Market:** colonies raise ore prices in their system.

### Morale

Morale starts at 70 and falls by 0.6 to 1.6 an hour, more slowly on comfortable planets. It stops falling by itself at 40.

| Morale | Output and tax |
|---|---|
| 100 | 120% |
| 71 | 100% |
| 40 | 78% |
| 0 | 50% |

Events are the only way to raise it.

### Events

Every 5 to 10 hours something happens, and you have **12 hours** to choose what to do. Restless planets have events more often. Answer in **Empire → Outposts**, from anywhere.

Spending credits or ore is usually the safe way to raise morale. Free options tend to risk it. If you don't answer, the colony picks for itself and loses 10 morale. All choices and odds are [listed here](sites-and-events.md) (spoilers).

## While you are away

Outposts and colonies work for **8 hours** after you leave, then pause until you return. Events wait too.
