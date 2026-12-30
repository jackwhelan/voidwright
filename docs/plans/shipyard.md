# Plan: ship building

[Back to overview](README.md). Phase **5A**, after [production](production.md), except step 1, slots, which is proposed before wear. **Not built.** This page covers today's ships: slots, parts and the shipyard screen (steps 1 to 5). [Bigger ships](capital-ships.md), from frigates to a flagship, follow in steps 6 to 10.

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

## How it works today

Every hull has the same six places: drive, tank, scanner, shield, mining laser and weapon. Hulls differ only in fixed bonuses, so two Meridians with tier III gear are the same ship, apart from their tuning.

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
| **Freighter** (new) | 2 | 8 | Hauling: slow and weakly armed |

The Freighter: hull 260, speed 130, turning 2.2, hold 160 m³, 20% less fuel use, 30% less weapon damage. It is made in a Shipyard from 18 heavy frames, 8 hull frames, 4 power units and 4 circuitry (14,900 cr of ore, 4 hours).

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

Proposed recipes, with the value of their ore today:

| Part | Tier I | Tier II | Tier III |
|---|---|---|---|
| Cargo hold | 1 hull frame, 4 plate (352) | 3 hull frames, 2 alloy (1,022) | 5 heavy frames, 6 alloy (3,920) |
| Armour | 1 hull frame, 6 plate (416) | 1 hull frame, 6 alloy (1,274) | 3 heavy frames, 14 alloy (4,172) |
| Shield booster | 1 circuitry, 3 coolant (347) | 1 power unit, 3 circuitry (1,016) | 3 reactor cells, 1 grav coil, 4 circuitry (4,719) |
| Thrusters | 1 circuitry, 5 plate (327) | 1 power unit, 3 alloy (1,040) | 2 reactor cells, 2 grav coils (4,362) |

They need no research of their own: Component Assembly unlocks tier I, Fusion Assembly tier II and Grav-Forging tier III. The Freighter needs a new project, [Freight Hull Yards](capital-ships.md#ship-research).

## Rules

- **Extra parts of a kind give less.** The best one counts in full, the second 35%, the third 20% and any more 10%. This covers weapons, mining lasers, armour, shield boosters and thrusters. Cargo holds and tanks always count in full.
- **All weapons count as one kind**, so four equal guns do 1.65 times the damage of one. On an Aegis at tier III that is about 150 a second, against 92 for its single gun today: a little less than one tier better, for four times the price.
- **Heat is shared.** The gauge fills at the average rate of the fitted guns, so a pilot still watches one ring.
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
- `builds`: saved layouts.
- `ships.json` gains `mounts` and `bays` for each hull, with their positions, and a list of bay parts.

| Command | Does |
|---|---|
| `FIT_PART { shipId, slot, index, partId }` | Fits a spare part, or empties the slot with `null` |
| `BOARD_SHIP { shipId, bringParts }` | Replaces `EQUIP_HULL` |
| `SAVE_BUILD { shipId, name }`, `APPLY_BUILD { buildId }` | Saved layouts |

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
| **1. Slots** | a. Slots and parts in the shared data, stats from parts, also in the client's preview. b. Loading old saves. c. Counted parts, so two can be owned. d. The old Fitting tab on top. | Nothing | Every hull and module before and after. Old server and solo saves load. Losing a ship removes exactly what was fitted. The shared scenario fits, boards and loses ships. |
| **2. The shipyard screen** | a. Picture with slots. b. Part list with changes. c. Try it, and suggestions. | 1 | Every slot can be tapped on a phone 360 pixels wide |
| **3. Visible parts** | a. Mount and bay positions. b. Pictures by fitting. c. Other pilots' fittings. | 1 | Picture memory stays in today's limits with 20 different ships in view. Size of join messages. |
| **4. New parts and the Freighter** | a. Several guns at once, with joint shots. b. Bay parts and recipes. c. The Freighter. d. Balancing. | 2, 3, and production step 4 for wards | The checks below |
| **5. Saved builds** | Save, name, apply, and say what is missing. | 2 | Applying a build never creates or loses a part |

| Check for step 4 | Target |
|---|---|
| Tier III Aegis with 4 guns against today's with 1, in the [measured fights](combat.md#built-enemies-in-groups) | 25–40% faster, not more |
| Best build for fighting, mining, hauling and exploring | Four different chassis |
| A nest with 3 pilots | At least 3 minutes. If not, nests get tougher in the same release. |
| A full update with 40 pilots with 4 guns each and 20 drones | Under 6 of the 50 ms (about 4 today, with one gun) |

## Step 1 in detail

Written 30 December 2026, before any code, from reading the server's rules. **Proposed**, and it starts once the [old copy of the rules](one-engine.md#steps) is gone, so slots are built only in Go. The browser needs just the same formula for previews.

**What the first version lets players do** (asked, waiting for Jack; this is the recommendation):

- Own several of the same part, and several fitted ships.
- Fill spare bays with more fuel tanks, and spare mounts with more mining lasers.
- One gun for each ship. A second one is refused until step 4, which brings joint shots and new balancing.

**Choices made while reading the code**

| Point | Choice | Why |
|---|---|---|
| Starter parts | Free and without a count. An empty core slot works as the starter part. They never lie among the spares and are never lost. | Nobody can strand a ship by taking something off |
| Last gun or laser | Every ship keeps one of each. Taking off the last one puts the starter back. | Fighting and mining code can rely on both |
| Several lasers | The best counts in full, then 35%, 20% and 10%. Range is that of the best. | As in [Rules](#rules) |
| Several tanks | The basic tank's 110 fuel counts only while no tank is fitted | As in [Parts](#parts) |
| Damage | Each ship keeps its own. Today one share of damage follows the pilot from hull to hull. | Changing ships is still no free repair, because the damaged ship stays damaged |
| Board and bring my parts | Everything fitted moves, with its tuning. What was on the other ship becomes spare, and so does what finds no slot, with a message. The ship left behind has starter parts. | Same result as today for pilots who ignore slots |
| Fuel | Belongs to the pilot, as now, and is cut to what the new layout holds. The screen warns first. | Keeps one fuel number |
| Losing a ship | That one ship goes, with what is fitted. The pilot boards the free Vesper, which keeps its own parts. | A second fitted ship is worth having |
| Losing the Vesper | The ship stays, its bought parts go | As today |

**Saves and older apps.** `hullId`, `ownedHulls`, `equipped` and `ownedModules` stay in the save and in what the server sends, filled in from `ships` and `parts`. A save without `ships` is converted when it is loaded, by the rules under [Moving players over](#moving-players-over). Older phone apps, and an older server after a rollback, therefore still find what they expect, though they see only one part of each kind.

**Where the code changes**, under `server/internal/`:

| File | What |
|---|---|
| `catalog/data/ships.json`, `catalog/types.go`, `catalog/data.go` | Mounts and bays for each hull, the new types, and checks at start |
| `sim/world.go` | `computeStats`, `newDefaultSession`, and loading a save |
| `sim/commands.go` | `FIT_PART`, `BOARD_SHIP`, and the four old commands on top of them |
| `sim/production.go`, `sim/admin.go` | Unpacking and granting a second part or ship |
| `sim/combat.go` | `loseShip` |
| `sim/simulate.go` | What scripted players own |

**Before release:** run the [economy simulator](simulator.md), because a second and third laser mine up to 55% faster.

## Later: much bigger ships

**Decided by Jack:** ships go on well past the Meridian, through a long research tree, to massive ships in the very late game. They have [a plan of their own](capital-ships.md).

## What production should leave ready

- Give every module and hull its own recipe, so they can become parts and chassis without new recipes. Only new parts, such as cargo holds and armour, need recipes added.
- Keep the new ward place simple. It becomes a bay here, so a ward will compete with cargo and fuel. A ship that already has a ward gets it moved to a bay. If no bay is free, the ward becomes a spare part and the pilot is told.
- Allow owning two of the same module, since a ship may fit two.

## What this needs from production

Wear belongs to each part and spare parts keep their condition, so two of a kind can differ. Keep them in groups by condition, rounded to 10%, or lists of spares will grow without end.

## Risks

| Risk | Answer |
|---|---|
| One best build for everything | Slot counts, parts that give less when stacked, and checks with the combat simulator |
| Much longer range breaks the map's hazard steps | Range comes from the drive alone. Tanks add fuel, not range. |
| Many different ships on screen slow old phones | Pictures are shared by build, and distant ships use the bare chassis |
| Too much to learn for new players | The Vesper comes fitted, and the screen marks a suggested part for empty slots |
