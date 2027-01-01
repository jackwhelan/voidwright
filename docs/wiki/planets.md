# Exploring planets

Every planet has its own hex map. Scan it from orbit, land a rover, and bring back what you find. Select a planet and press **Explore**. The card at the top always shows what to do next: fly closer, scan, land a rover, put an [outpost](colonies.md) there or found a colony.

Once you know the ground, you can also [send a crew](crew.md). They stay out longer, camp and go underground.

## 1. Scan

Fly within 220 units of the planet and press **Scan the planet**. This rough scan shows land, high ground and liquid.

Then you get a few **close scans**. Tap **Close scans** to see them. Each covers one region of the planet and one subject:

| Scan | Shows |
|---|---|
| Terrain | The exact ground, heat vents, fertile soil, and one hidden trait |
| Minerals | Ore deposits |
| Signals | Places worth visiting |

Each close scan also gives 3 Survey Data. You get 3 on small and medium planets, 5 on large ones and 8 on giants. Scans refill, and sites move, every **3 days**. Survey Probes research adds 2 scans on planets with more than one region and removes the need to fly close.

### Sizes and regions

| Size | Map | Regions | Close scans |
|---|---|---|---|
| Tiny | 16 × 10 hexes | 1 | 3 |
| Small | 20 × 13 | 1 | 3 |
| Medium | 26 × 16 | 2 | 3 |
| Large | 52 × 32 | 8 | 5 |
| Giant | 78 × 48 | 18 | 8 |

The planet's size is shown before you scan it. Medium planets and bigger ones are split into regions, each with a name and a character:

| Region | What it is like |
|---|---|
| **Highlands** | Mountains and hills, with many deposits, some of them large |
| **Lowlands** | Open ground with fertile soil and few deposits. Good to build on |
| **Sea** | Mostly liquid, with some deposits along its coasts |
| **Badlands** | Broken ground, with twice as many sites as most regions |
| **Rift** | Heat vents, and some deposits |
| **Wilds** | Thick forest, and little flat ground |
| **Calm Belt** (Gas Dwarfs) | Still air, good to build in |
| **Storm Belt** (Gas Dwarfs) | Storm walls, with many deposits, some of them large |
| **Deep Well** (Gas Dwarfs) | Heat vents, and many sites |

Zoom out to see the names of the regions. Pick one from the list under **Close scans** to go there.

## 2. Land

Pick flat, solid ground and press **Land a rover**. *Show me where to land* picks a good place. (**Send a crew** is [another kind of trip](crew.md).) The rover has:

- **30 power**, less 2 for each level of radiation and 4 under Magnetic Storms
- **3 hull**
- room for **45 m³**

You have one rover, and you cannot jump while it is on the ground. You can't land it while a crew is out.

## 3. Drive

Tap a hex to see what the trip costs and what it takes to get back. Tap again to go.

| Ground | Power to cross | Can land | Can build |
|---|---|---|---|
| Plains | 1 | Yes | Yes |
| Barrens | 1 | Yes | Yes |
| Dunes | 2 | Yes | Yes |
| Ice field | 1 | Yes | Yes |
| Fungal forest | 2 | Yes | Yes |
| Hills | 2 | No | Yes |
| Mountains | 4 | No | No |
| Liquid | 3 | No | No |
| Lava | 4 | No | No |
| Calm cloud | 1 | Yes | Yes |
| Storm wall | 3 | No | No |

The rover sees one hex around it, or two from hills, mountains and storm walls. The map wraps around from east to west.

### Night and weather

Night crosses each planet once every 20 minutes, and everyone sees it at the same time. On Tidal Arid worlds it never moves. Colonies are lit at night, unless they are [neglected](colonies.md#seeing-how-a-colony-is-doing). Planets with air also have weather that suits them: rain, snow, ash or dust. A colony with a **storm warning** has the storm over it.

Night and weather are only for looks, and never change what the rover can do. On **Low** [graphics](controls.md) the map shows plain hexes without them, and towns without traffic or steam.

**Bring it home.** Drive back to the landing site and press **Bring the rover aboard** to keep the haul. If there is not enough power left for the way back, the game asks before it drives off with your haul. If it runs out of power or hull, or you use **Emergency recall**, you lose the haul and pay **150 cr**. What you explored stays explored.

## 4. Stop at sites

Sites offer a choice: usually one safe option and one that risks more for more. They give ore, data or power, or cost you hull. Each site works once until the sites move. Some signals are places that only a [crew](crew.md) can deal with, and a rover drives past those. The [odds are listed here](sites-and-events.md) if you don't mind spoilers.

## Vaults

Planets with the **Ancient ruins** trait hide one sealed vault. All Precursor Worlds have one.

Opening the outer door costs 4 power. Inside is a turn-based puzzle:

- Reach the **core** (◆) within **60 turns**. Moving, using power and waiting each take a turn.
- Rooms are separated by **doors** that need **power cells** (●). The first two take 1 cell and the last takes 2.
- You can take a cell back out of an open door and use it on the next one.
- **Guards** (▲) move every second turn. They chase you when you are within 2 hexes, and one beside you takes 1 hull instead of moving.
- One cell overloads a guard for good.
- **Leave** whenever you like. The vault resets, and coming back costs another 4 power.

The panel tells you whether guards will move next turn, so step past them on their rest turn.

| Vault | Reward |
|---|---|
| In the Core | 12–18 Precursor Data, 6–10 Deuterium |
| Elsewhere | 12–18 Precursor Data, 3–6 Aetherite, 1 relic |

**Each vault pays out once.** In multiplayer that is once for everyone, so the first pilot to the core wins. Leave space in the rover, because the reward must fit, and you still have to drive it home.

## Worlds

One planet in 12 is a rare world. The percentages apply to [outposts and colonies](colonies.md).

| World | Output | Growth | Building cost | Wages | Notes |
|---|---|---|---|---|---|
| **Rocky Barren** | 100% | 80% | 80% | 100% | Cheap to build on, but few people want to live here. |
| **Silicate Rim** | 110% | 95% | 100% | 100% | Bright glass plains. Sandstorms stop work. |
| **Cryo-Crust** | 110% | 85% | 110% | 100% | Plenty of ice, and a constant need for heat. |
| **Gas Dwarf** | 125% | 75% | 125% | 110% | No ground. Colonies float in the calm layers. |
| **Iron Core** | 120% | 80% | 100% | 100% | Rich metal under crushing gravity. |
| **Tidal Arid** | 100% | 105% | 100% | 105% | Only the strip between day and night is comfortable. |
| **Garden World** (rare) | 90% | 140% | 95% | 120% | Mild air, open water and soil that grows things. |
| **Volcanic World** (rare) | 145% | 65% | 125% | 110% | Rich and restless. The ground does not stay still. |
| **Ocean World** (rare) | 85% | 125% | 110% | 115% | Islands in an endless sea. |
| **Precursor World** (rare) | 105% | 100% | 105% | 115% | Someone lived here long before us. |

## Traits

Each planet has 1–3 traits. You can see the first. Find the others with terrain scans or by exploring 40 hexes.

| Trait | Effect | Colony output, growth, building cost, wages |
|---|---|---|
| **Rich veins** | Mines produce 25% more. | 125%, 100%, 100%, 100% |
| **Geothermal vents** | Heat vents dot the surface. A [Generator](colonies.md#building) on one makes half as much power again. | 100%, 100%, 100%, 100% |
| **Fertile basins** | Good soil. A colony next to it grows faster. | 100%, 100%, 100%, 100% |
| **Magnetic storms** | Rovers carry 4 less power. More colony events. | 100%, 100%, 100%, 100% |
| **Unstable crust** | Mines produce 15% more, with more colony events. | 115%, 100%, 100%, 100% |
| **Ancient ruins** | Precursor sites, and somewhere a sealed vault. | 100%, 100%, 100%, 105% |
| **Native organisms** | Odd things to find. Settlers are paid extra to study them. | 100%, 100%, 100%, 112% |
| **Low orbit debris** | Wreckage to salvage on the ground. | 100%, 100%, 100%, 100% |
| **Scattered seams** | Mines produce 10% less, but building is cheap. | 90%, 100%, 85%, 100% |
| **Calm skies** | Fewer colony events, and people like it here. | 100%, 110%, 100%, 100% |

## Comfort

Comfort runs from 5 to 100. It is best near 15 °C with breathable air, some water and no radiation. Comfortable planets keep morale up for longer.
