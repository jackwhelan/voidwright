# Plan: ship building

[Back to overview](README.md). Phase **5A**, after [production](production.md), except step 1, slots, which came first. **Everything here is built except wards.** This page covers today's ships: slots, parts and the shipyard screen (steps 1 to 5). [Bigger ships](capital-ships.md), from frigates to a flagship, follow in steps 6 to 10.

What Jack decided is marked as such. Everything else is a proposal, and all numbers are starting points for the combat and economy simulators.

## Goals

1. You buy a **chassis** for its look and its slots, then decide what the ship is for.
2. No ship can do everything. Room for cargo is room not used for fuel or armour.
3. You can tell a ship's job by looking at it.
4. Easy on a phone: tap a slot, pick a part.

## Decided by Jack

| # | Question | Decision |
|---|---|---|
| 1 | Before or after production? | **After.** New ores and crafting come first. |
| 2 | How are parts placed? | **In slots on a picture of the ship.** Tap a slot, pick a part. |
| 3 | What does a chassis decide? | **A specialty and its slots**: base hull, speed and one strength. Parts do the rest. |
| 4 | Which parts show? | **Weapons and bays**: guns, mining lasers, cargo, tanks and armour. |

## How it worked before

Every hull had the same six places: drive, tank, scanner, shield, mining laser and weapon. Hulls differed only in fixed bonuses, so two Meridians with tier III gear were the same ship, apart from their tuning.

## Slots

| Slot | Takes | How many |
|---|---|---|
| **Core** | Drive, shield, scanner | One of each, on every chassis |
| **Mount** | A weapon or a mining laser | 2 to 4 |
| **Bay** | Cargo hold, fuel tank, armour, shield booster, thrusters, ward | 2 to 8 |

A chassis brings a basic hull, a hold and 110 fuel, so a ship with empty bays still flies.

| Chassis | Mounts | Bays | What it is good at |
|---|---|---|---|
| Vesper | 2 | 2 | Quick and free |
| Kestrel | 3 | 5 | Mining |
| Aegis | 4 | 3 | Fighting |
| Meridian | 3 | 5 | Distance and hazards |
| **Freighter** | 2 | 8 | Hauling: slow and weakly armed |

The Freighter (built): hull 260, speed 130, turning 2.2, hold 160 m³, 20% less fuel use, 30% less weapon damage. It is made in a Shipyard from 18 heavy frames, 8 hull frames, 4 power units and 4 circuitry (14,900 cr of ore, 4 hours).

## Parts

Drives, shields, scanners, weapons, mining lasers and tanks are today's modules. The first tank replaces the basic one, and each one after adds its whole size.

New bay parts come in three tiers. Tier I is sold, tier II is sold and made, tier III is only made:

| Part | I | II | III | Cost to the ship |
|---|---|---|---|---|
| Cargo hold | +20 m³ | +35 m³ | +55 m³ | 2% speed each |
| Armour | +40 hull | +80 | +140 | 4% speed and turning each |
| Shield booster | +30 shield | +60 | +100 | – |
| Thrusters | +8% speed and turning | +13% | +18% | 5% more fuel each |
| Ward | – | – | [Voidglass, Neutronium](production.md#wards) | Only the best one counts |

Recipes, with the value of their ore:

| Part | Tier I | Tier II | Tier III |
|---|---|---|---|
| Cargo hold | 1 hull frame, 1 alloy (399) | 3 hull frames, 2 alloy (1,022) | 5 heavy frames, 6 alloy (3,920) |
| Armour | 1 hull frame, 1 alloy, 1 plate (431) | 1 hull frame, 6 alloy (1,274) | 3 heavy frames, 14 alloy (4,172) |
| Shield booster | 1 circuitry, 3 coolant (347) | 1 power unit, 3 circuitry (1,016) | 3 reactor cells, 1 grav coil, 4 circuitry (4,719) |
| Thrusters | 1 circuitry, 5 plate (327) | 1 power unit, 3 alloy (1,040) | 2 reactor cells, 2 grav coils (4,362) |

They need no research of their own: Component Assembly unlocks tier I, Fusion Assembly tier II and Grav-Forging tier III. The Freighter needs a new project, [Freight Hull Yards](capital-ships.md#ship-research).

## Rules

- **Extra parts of a kind give less.** The best one counts in full, the second 35%, the third 20% and any more 10%. This covers mining lasers, armour, shield boosters and thrusters. Weapons after the first add 25%, 15% and 10%. Cargo holds and tanks always count in full.
- **All weapons count as one kind**, so four equal guns do 1.5 times the damage of one. On an Aegis at tier III that is about 140 a second, against 92 for a single gun: less than one tier better, for four times the price.
- **Heat is shared.** The gauge fills at the average rate of the fitted guns, weighed by their damage, so a pilot still watches one ring.
- **Weapons fire together** at the point you aim at, each with its own range and rate. Mixing types covers shields and hull.
- **Slowing down has a limit.** Bay parts never take more than 25% of speed or turning.
- **Parts are real items.** Two tier II tanks means owning two. Parts move freely between ships you own.
- **Changing parts** needs a market or a shipyard tile, as now. A ship whose hold is too full for the new layout is refused.
- **Tuning stays per slot type**, as now, and works on every part of that type. The auxiliary slot stays too.
- **Saved builds:** up to 3 for each chassis, fitted with one tap if you own the parts.
- **Losing a ship** follows the same rules as now: you lose the hull and everything fitted, and insurance counts every fitted part.

## The shipyard screen

- The upper half shows the ship from above, nose up, with its slots marked where the parts sit. Marks are at least 44 pixels wide. Where they would touch, tapping zooms in on that half of the ship.
- Tapping a slot opens a sheet from the bottom with the parts that fit: yours first, then those you can buy, then those you can make.
- Each part shows what would change before you fit it: range, hold, fuel, speed, damage, shield and hull, in green or red.
- **Try it:** fit parts you do not own to see the numbers and the price of what is missing. One button plans the missing ones in the Workshop.
- An empty slot shows one suggested part, chosen by what the chassis is good at, so nobody has to understand every number.
- Boarding another ship offers **Board** or **Board and bring my parts**. The second is what happens today, and stays the default.

## Look

The ships in the game are drawn as chassis (the "Ironclads"), with places for mounts and bays that can be drawn empty or filled. Weapons, cargo holds, tanks and armour show on the hull, for other pilots' ships too. Pictures are drawn once and reused, so a new fitting costs one drawing and nothing after that. The server sends each ship's fitted parts once, not every tick.

## Data

Today a pilot has one `hullId`, a list of `ownedHulls`, one set of `equipped` modules, and a list of `ownedModules` without counts. Instead:

- `ships`: a list of `{ id, chassis, core, mounts, bays, tuning, hull }`. The position in `mounts` and `bays` is the place on the hull. `shipId` says which one is flown.
- `parts`: how many of each part lie spare.
- `builds`: saved layouts, by chassis and name.
- `ships.json` gains `mounts` and `bays` for each hull, with their positions, and a list of bay parts.

| Command | Does |
|---|---|
| `FIT_PART { shipId, slot, index, partId }` | Fits a spare part, or empties the slot with `null` |
| `BOARD_SHIP { shipId, bringParts }` | Replaces `EQUIP_HULL` |
| `SAVE_BUILD { name, chassis, … }`, `DELETE_BUILD { chassis, name }` | Saved layouts. `FIT_LAYOUT` fits one. |

`EQUIP_MODULE` and `EQUIP_HULL` keep working until the new screen is out, so older phone apps are not locked out. `UNPACK_GEAR` and `BUY_MODULE` stop refusing parts you already own.

**Other pilots' ships.** What is sent when a ship joins a system gains its fitted mounts and bays, and goes out again only after a refit.

**Shots.** Guns of one kind that fire at the same moment travel as one shot with their joint damage, and the client draws it from every barrel. Otherwise four autocannons would mean four times as many shots for the server and the network.

## Moving players over

Every ship becomes the same ship, built from parts, with **no stat lower than before**.

1. The ship being flown gets the six fitted modules: drive, shield and scanner in the core, weapon and laser on mounts 1 and 2, the tank in bay 1. A basic tank becomes an empty bay.
2. Every other hull gets starter parts. Boarding brings your parts along by default, so swapping works as it does today.
3. Modules that were not fitted become spare parts, one of each.
4. Bonuses that hulls have today stay on the chassis until they are balanced.

It happens once, when a save is loaded, on the server and in solo.

## Solo and server

The rules, recipes and shop prices are the same in both. Solo only misses what other pilots would see.

## Effect on the economy and casual players

- **More to buy.** An Aegis with tier III in every slot takes about 77,000 cr of ore in parts, against about 38,000 today, and there is a reason to own two or three fitted ships. The [balance report](README.md#the-automatic-allowance) asks for exactly that: more to spend on.
- **Bigger holds do not make more credits.** The exchange pays at most 24,000 cr at a time, however much you carry. They save trips, and help builders and traders.
- **Casual players can ignore it.** A moved ship is as good as yesterday, the Vesper comes fitted, and one tap fills an empty slot with the suggested part.

## Steps

Each step can be released alone.

| Step | What is built, in order | Depends on | Tested by |
|---|---|---|---|
| **1. Slots** (built) | a. Slots and parts in the shared data, stats from parts, also in the client's preview. b. Loading old saves. c. Counted parts, so two can be owned. d. The old Fitting tab on top. | Nothing | Every hull and module before and after. Old server and solo saves load. Losing a ship removes exactly what was fitted. The shared scenario fits, boards and loses ships. |
| **2. The shipyard screen** (built) | a. Picture with slots. b. Part list with changes. c. Try it, and suggestions. | 1 | Every slot can be tapped on a phone 360 pixels wide |
| **3. Visible parts** (built) | a. Mount and bay positions. b. Pictures by fitting. c. Other pilots' fittings. | 1 | Picture memory stays in today's limits with 20 different ships in view. Size of join messages. |
| **4. New parts and the Freighter** | a. Several guns at once, with joint shots (built). b. Bay parts and recipes (built, without wards). c. The Freighter (built). d. Balancing (built). | 2, 3, and production step 4 for wards | The checks below |
| **5. Saved builds** (built) | Save, name, apply, and say what is missing. | 2 | Applying a build never creates or loses a part |

| Check for step 4 | Target |
|---|---|
| Tier III Aegis with 4 guns against today's with 1, in the [measured fights](combat.md#built-enemies-in-groups) | 25–40% faster, not more |
| Best build for fighting, mining, hauling and exploring | Four different chassis |
| A nest with 3 pilots | At least 3 minutes. If not, nests get tougher in the same release. |
| A full update with 40 pilots with 4 guns each and 20 drones | Under 6 of the 50 ms (about 4 today, with one gun) |

## Step 1 in detail

**Built, 30 December 2026.** [The wiki](../wiki/ships.md#slots) says how it plays.

**Decided by Jack:** the first version takes extra fuel tanks and mining lasers in spare slots. A second gun waits for step 4, which brings joint shots and new balancing.

**Chosen while building it**, all by Claude:

| Point | Choice | Why |
|---|---|---|
| Starter parts | Built into every ship, free and not counted. An empty core slot works as the starter part. So does a ship without any weapon, laser or tank. | Nobody can strand a ship by taking something off, and fighting and mining code can rely on both |
| Several lasers | The best counts in full, then 35%, 20% and 10%. Range is that of the best. | As in [Rules](#rules) |
| Damage | Each ship keeps its own. Before, one share of damage followed the pilot from hull to hull. | Changing ships is still no free repair, because the damaged ship stays damaged |
| Bringing parts | Everything fitted moves, and the two ships swap tuning. What was on the other ship becomes spare, and so does what finds no slot. | Same result as before for pilots who ignore slots |
| Fuel | Belongs to the pilot, and is cut to what the layout holds | Keeps one fuel number |
| Losing a ship | That one ship goes, with what is fitted. The pilot boards the free Vesper, which keeps its own parts. | A second fitted ship is worth having |
| Ships | Up to 12 for each pilot, and one free Vesper | Keeps saves and messages small |

**Saves and older apps.** `hullId`, `ownedHulls`, `equipped` and `ownedModules` stay in the save and in what the server sends, filled in from `ships` and `parts`. A save without `ships` is converted when it is loaded, by the rules under [Moving players over](#moving-players-over). An older app can play on a new server, though it sees one part of each kind. A new app on an older server shows the old six places, but can't change parts there.

**Where it is:** `server/internal/catalog/ship.go` and `server/internal/sim/fitting.go`, mirrored for previews in `src/sim-core/ships.ts`. The screens are in `src/client-view/fitting-ui.ts`. The shares and the limit of 12 are under `fitting` in `rules.json`.

**What the economy simulator says.** 4 runs before and 4 after, each with 20 players for 30 days. Scripted pilots now buy a second tier II laser, and a third where a mount is left beside their weapon. Middle values:

| | Before | After |
|---|---|---|
| Credits in the game | 1.40m | 1.59m |
| Growth in credits, last week | 80% | 87% |
| From a Meridian to a tier III drive | 16 h | 14 h |
| To a Meridian | 12 h | 12 h |

Runs differ a lot, so the change in growth is too small to be sure of. The hours to each big ship stay the same: 223 h to the flagship with the mining frigate, against 227 h (3 runs each). If faster mining proves too much, lower `repeatShares`.

## Step 2 in detail

**Built, 31 December 2026**, in the station's Fitting tab. [The wiki](../wiki/ships.md#slots) says how it plays. **Chosen while building it**, all by Claude:

| Point | Choice | Why |
|---|---|---|
| Zooming in where slots would touch | Not needed. At 150 pixels to a unit, the buttons are 46 pixels wide and none touch, on any of the four ships | A test checks this for a phone 360 pixels wide. Bigger ships will need zooming. |
| Slot positions | In `PART_SPOTS` in `art/ship-hulls.ts`, not in `ships.json` | They must match the shapes drawn there, and the server has no use for them |
| Order of slots | From bow to stern, port side first | Step 3 can draw each part in its real place |
| Trying | Kept in the open game only. Fitted by one command, `FIT_LAYOUT`, which does all or nothing | Fitting one by one could stop halfway, or spill fuel while tanks change places. Step 5 can use the same command for saved builds. |
| Parts no shop sells | Each has its own button to the Workshop | A job makes one kind of thing. Planning all of them in one job is left for later. |
| Suggestion | The best spare, else the best one sold. A ship that mines better than it fights gets a laser first, others a weapon. | Few parts exist yet. Step 4 needs a better rule for bays. |

**What is not there yet:** only the ship being flown can be changed here.

**Effect on the economy:** none in the simulator, by its design. No price, income or stat changed, and its scripted pilots do not use the screen, so it was not run again. Real pilots may buy parts sooner, which takes credits out, but lasers bought sooner also bring more in. The growth target is missed as before, see [step 1](#step-1-in-detail).

**Where it is:** `src/client-view/fitting-ui.ts`, `fitLayoutLocked` in `server/internal/sim/fitting.go`, tests in `tests/fitting.test.ts`.

## Step 3 in detail

**Built, 31 December 2026.** [The wiki](../wiki/ships.md#what-others-see) says what players see. **Chosen while building it**, all by Claude:

| Point | Choice | Why |
|---|---|---|
| How parts are drawn | One shader for each hull, which is told what is in each slot | A shader for each layout would have to be compiled whenever a new ship comes into view, which stalls phones |
| What differs | The four kinds of weapon, mining lasers and tanks. Shapes for cargo holds, armour, boosters and thrusters are ready for step 4. Tiers look alike. | Fewer pictures, and tier is hard to see at 40 pixels |
| Without a weapon, laser or tank | The slots show empty, though the free ones work | You see at once that something is still to be bought |
| Automated ships and icons | A usual layout for each hull | They carry nothing of their own |
| Other pilots | Their `mounts` and `bays` travel with the rest of what is sent when they arrive, about 100 bytes, and again after a refit | Nothing more is sent each tick |

20 different ships that turn all the way round fit in the picture memory at every quality, which a test works out.

**Where it is:** `lookOf` and the shapes in `src/client-view/art/ship-hulls.ts`, `peerLocked` in `server/internal/sim/commands.go`.

## Later: much bigger ships

**Decided by Jack:** ships go on well past the Meridian, through a long research tree, to massive ships in the very late game. They have [a plan of their own](capital-ships.md).

## What production should leave ready

- Give every module and hull its own recipe, so they can become parts and chassis without new recipes. Only new parts, such as cargo holds and armour, need recipes added.
- Keep the new ward place simple. It becomes a bay here, so a ward will compete with cargo and fuel. A ship that already has a ward gets it moved to a bay. If no bay is free, the ward becomes a spare part and the pilot is told.
- Allow owning two of the same module, since a ship may fit two.

## Risks

| Risk | Answer |
|---|---|
| One best build for everything | Slot counts, parts that give less when stacked, and checks with the combat simulator |
| Much longer range breaks the map's hazard steps | Range comes from the drive alone. Tanks add fuel, not range. |
| Many different ships on screen slow old phones | Pictures are shared by build, and distant ships use the bare chassis |
| Too much to learn for new players | The Vesper comes fitted, and the screen marks a suggested part for empty slots |

## Step 4 in detail

### Several guns

**Built, 31 December 2026.** [The wiki](../wiki/combat.md#several-weapons) says how it plays. **Chosen while building it**, all by Claude:

| Point | Choice | Why |
|---|---|---|
| What extra guns add | 25%, 15% and 10%, not the 35%, 20% and 10% of other parts | With the first shares four guns saved 42% of the time of a fight. With these it is 35%, inside the target of 25 to 40%. |
| Guns of one type | Join into one, with the range, rate and magazine of the best | One shot to send and draw, however many guns |
| Equal guns of different types | The one nearest the bow counts in full | Pilots can choose |
| Heat | The average of all guns, weighed by their damage | With a plain average, three weak missile racks would nearly stop an autocannon from overheating |
| Hive nests | The carrier's hull is 16,000 and 22,000, up from 11,000 and 15,000 | Keeps a nest at about 3 minutes for 3 pilots with four guns each. Real pilots take about half as long again as the ones measured below. |
| Missile racks | Rank below other weapons when it is decided which one counts most: by 40% of their damage | They run empty. When they ranked first, adding one made long fights longer. |
| Suggestions | One weapon and one laser first. Then more weapons of the same type for a ship that fights better than it mines, and lasers for others. | Few pilots want to compare every part |

**Measured** by `TestMeasuredFights` and `TestMeasuredNests` in `fights_test.go`, on an Aegis with tier III guns. The pilot never dies and never tires, so compare the columns and not with real pilots:

| Fight | 1 gun | 4 guns |
|---|---|---|
| Sentinel, Warden, Mender, 2 patrol drones: autocannon, railgun, lance, missiles | 33, 28, 17, 71 s | 23, 18, 12, 46 s |
| Sentinel, Mender, swarm of 6: the same | 21, 21, 10, 41 s | 14, 15, 8, 25 s |
| Frontier nest, 3 pilots | 154 s | 119 s |
| Frontier nest with the old carrier | 125 s | 103 s |
| Deep nest, 3 pilots | 210 s | 153 s |

A server update with 40 pilots and 20 drones in one system takes the same time with four types of gun on each ship as with one (`BenchmarkLoad/crowd`).

**Effect on the economy:** the simulator's pilots fight for a fixed time and keep one gun, so it shows none, and was not run again. For real pilots guns are one more thing to spend on: three more tier III guns take about 30,000 cr of ore.

### Bay parts

**Built, 31 December 2026**, except wards, which need [step 4 of production](production.md#wards). [The wiki](../wiki/ships.md) says how they play. **Chosen while building them**, all by Claude:

| Point | Choice | Why |
|---|---|---|
| Recipes of cargo hold I and armour I | A little alloy instead of plates, so 399 and 431 cr of ore, not 352 and 416 | With the plan's recipes insurance paid out more than the ore had cost, so losing a ship on purpose paid |
| Costs of further parts | They slow the ship, or burn fuel, as much as the first, though they give less | Otherwise filling every bay with armour would always be right |
| Most that parts can slow a ship | 25% | A Freighter full of holds and armour must still get away from a rock |
| Hull when armour comes on or off | Keeps its share of damage | Armour can't be used as a free repair |
| Repairs | Cost what the bare ship would cost, whatever armour it has | Otherwise it paid to take armour off before every repair |
| Taking a cargo hold off | Refused while the cargo needs it | Nothing is lost by accident |
| A crate with a bay part | Goes to the spares when unpacked | Bays are few, so the pilot picks what makes room |
| Shop prices | 620 to 2,300 cr for tiers I and II | About 1.7 times the ore, like other modules |

**Effect on the economy:** none that stands out from chance. With 20 scripted pilots for 30 days, who now buy cargo holds for their free bays, credits in the game came to 1.32 to 1.50 million before and 1.37 to 1.49 million after (3 runs each). Hours to the Meridian and to a tier III drive stay the same. Bigger holds only save trips, because the exchange limits what it buys, and the scripted pilots fill most bays with tier II parts that cost little.

### The Freighter

**Built, 31 December 2026**, with the numbers of the plan. **Chosen while building it**, all by Claude:

| Point | Choice | Why |
|---|---|---|
| Looks | The AI haulers' ship, with eight bays on its four containers | It was already in the game, and AI haulers now visibly fly a Freighter |
| Crate | 130 m³ | A Kestrel can carry one |
| Research | Needs Heavy Hull Yards | It is made of heavy frames |

`TestEveryJobHasItsOwnBestChassis` tries every mix of tier II bay parts. The Aegis fights best, the Kestrel mines fastest, the Freighter carries most (440 m³) and the Meridian jumps and scans furthest. A Freighter full of fuel tanks flies further on one filling than a Meridian, but its short jumps can't cross the gaps.

**Effect on the economy:** something more to build, for 14,852 cr of ore and 14,000 cr of research. The exchange limits what it buys, whatever the hold, so the Freighter earns nothing extra by itself. The simulator's pilots do not use one.

## Step 5 in detail

**Built, 31 December 2026**, in the Fitting tab. [The wiki](../wiki/ships.md#saved-builds) says how it plays. **Chosen while building it**, all by Claude:

| Point | Choice | Why |
|---|---|---|
| Applying a build | Uses `FIT_LAYOUT`, like the layouts that are tried | One path to test, which does all or nothing. So a build can't make or lose a part. |
| What can be saved | What the tab shows, also parts the pilot does not have | A build is a shopping list too |
| Parts on other ships | One tap never takes them. **Try It** says which ship loses what first. | A mining ship should not lose its laser unnoticed |
| Names | Up to 20 characters. Saving under the same name replaces the build. | No separate way to rename or change one |
| Tuning | Not part of a build | It belongs to a ship and costs ore each time |
| After an update that changes a chassis | Builds that no longer fit it are dropped when the save is loaded | They could not be fitted |
