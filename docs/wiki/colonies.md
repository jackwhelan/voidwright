# Outposts and colonies

An **outpost** mines a planet by itself and needs no attention. A **colony** is an outpost with people. It produces more and earns credits, but asks for decisions.

| | Outpost | Colony |
|---|---|---|
| Cost | 1,600 cr in the Core, 2,320 elsewhere | [3,800 cr more](#what-more-colonies-cost), changed by the planet |
| Output | Half | Full, changed by morale and location |
| Tax | None | Yes |
| Events | None | One every few hours |
| Upkeep | Your first 2 are free, each further one costs 60 cr an hour | Your first 2 are free, then [administration](#what-more-colonies-cost) |
| Limit | One for each planet | One for each planet |

## Outposts

1. Research **Automated Extraction Rigs**.
2. Fly to the system.
3. Open **Empire → Outposts** and press **Deploy**.

Your first two outposts cost nothing to keep. Each further one costs **60 cr an hour**, wherever it is.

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
- [Room near Cradle](#what-more-colonies-cost), if you already have a colony there

Open the planet, tap a hex and press **Found colony**. You cannot move it later, so choose well. These count within 2 hexes, even if you have not found them yet:

| Nearby | Bonus |
|---|---|
| Ore deposit | +6% output for each size, 1 to 3 |
| Heat vent | +8% output |
| Fertile soil | +12% growth |
| Water | +6% growth |

Each total stops at 160%.

## What more colonies cost

You can have as many colonies as you can pay for. Each one costs more than the last:

- **Founding:** 15% more for each colony you already have.
- **Administration:** the first two cost nothing. The third costs 30 cr an hour, the fourth 60, and so on, up to 180 for the eighth and each one after.
- **Distance** raises both: by a tenth at 100 LY from Cradle, and to twice as much at 1,000 LY.

| Colony | Founding, near Cradle | Administration of all, an hour |
|---|---|---|
| 1st | 3,800 cr | – |
| 2nd | 4,370 cr | – |
| 3rd | 5,025 cr | 30 cr |
| 6th | 7,643 cr | 300 cr |
| 12th | 17,679 cr | 1,350 cr |

- **From the seventh on, a colony digs half as much ore.** Its taxes are not halved.
- Administration also rises and falls with what the [exchange](trading.md) is paying everyone. Cryo-Catalytic Refining and Precursor Slipstream Matrix each take 15% off.
- Administration and [outpost](#outposts) upkeep are taken every 10 minutes while you play, and for 8 hours after. **Empire → Outposts** shows what yours cost.
- **If you can't pay**, the two colonies you founded first and your first two outposts work on. The others stop until you can. You never go into debt, and nothing is lost.

**Land near Cradle is kept for new pilots.** You can found 1 colony in the Core and Frontier together, and 2 within 60 LY of Cradle. Further out you can have as many as you like, up to 100 in all.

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
