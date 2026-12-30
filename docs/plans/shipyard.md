# Plan: ship building

[Back to overview](README.md). Phase **5A**, after [production](production.md). **Not built.** All numbers are starting points.

## Goals

1. You buy a **chassis** for its look and its slots, then decide what the ship is for.
2. No ship can do everything. Room for cargo is room not used for fuel or armour.
3. You can tell a ship's job by looking at it.
4. Easy on a phone: tap a slot, pick a part.

## Decisions made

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
| **Bay** | Cargo hold, fuel tank, armour, shield booster, thrusters, wards | 2 to 8 |

A chassis brings a basic hull, hold and fuel tank, so a ship with empty bays still flies.

| Chassis | Mounts | Bays | What it is good at |
|---|---|---|---|
| Vesper | 2 | 2 | Quick and free |
| Kestrel | 3 | 5 | Mining |
| Aegis | 4 | 3 | Fighting |
| Meridian | 3 | 5 | Distance and hazards |
| **Freighter** (new) | 2 | 8 | Hauling: slow and weakly armed |

More chassis can follow, since each is one row of data and one model.

## Rules

- **Extra parts of a kind give less.** Every cargo hold and tank counts in full, because they already cost a bay. A second weapon or mining laser adds about 35% and a third 20%. Otherwise four tier III guns would end every fight.
- **Weapons fire together** at the point you aim at, each with its own range and rate. Mixing types covers shields and hull.
- **Parts are real items.** Two tier II tanks means owning two. Parts move freely between ships you own.
- **Changing parts** needs a market or a shipyard tile, as now. A ship whose hold is too full for the new layout is refused.
- **Saved builds:** up to 3 for each chassis, fitted with one tap if you own the parts.
- **Losing a ship** follows the same rules as now, and insurance counts every fitted part.

## The shipyard screen

- A large picture of the ship, with its slots marked where the parts sit. Tap one to see the parts that fit.
- Each part shows what would change before you fit it: range, hold, fuel, speed, damage, shield and hull.
- Heavy parts slow the ship and its turning, so a stuffed hold is felt in flight.
- **Try it:** fit parts you do not own to see the numbers and the price of what is missing.

## Look

The ships in the game are drawn as chassis (the "Ironclads"), with places for mounts and bays that can be drawn empty or filled. Weapons, cargo holds, tanks and armour show on the hull, for other pilots' ships too. Pictures are drawn once and reused, so a new fitting costs one drawing and nothing after that. The server sends each ship's fitted parts once, not every tick.

## Moving players over

Every ship becomes the same ship, built from parts, with **no stat lower than before**. The six fitted modules go into their slots, spare ones stay in your list, and bonuses that hulls have today stay on the chassis until they are balanced. A test compares every hull and module before and after.

## Steps

1. Data and rules for slots, on the server and in solo, with ships moved over and the old screen still working.
2. The shipyard screen.
3. The new chassis models, with visible parts.
4. New parts and the Freighter, balanced with the combat and economy simulators.
5. Saved builds.

## Later: much bigger ships

An idea from Jack for the late game (phase 7), not designed yet. Ships should go on well past the Meridian: a long research tree with higher and higher tiers of ships, ending in massive ones on the scale of the Star Destroyers in Star Wars. To work out then: the tiers and what each is for, what they cost to build, and how something that big flies, docks and fights on a phone screen.

## What production should leave ready

- Give every module and hull its own recipe, so they can become parts and chassis without new recipes. Only new parts, such as cargo holds and armour, need recipes added.
- Keep the new ward place simple. It becomes a bay here, so a ward will compete with cargo and fuel.
- Allow owning two of the same module, since a ship may fit two.

## Risks

| Risk | Answer |
|---|---|
| One best build for everything | Slot counts, parts that give less when stacked, and checks with the combat simulator |
| Much longer range breaks the map's hazard steps | Range comes from the drive alone. Tanks add fuel, not range. |
| Many different ships on screen slow old phones | Pictures are shared by build, and distant ships use the bare chassis |
| Too much to learn for new players | The Vesper comes fitted, and the screen marks a suggested part for empty slots |
