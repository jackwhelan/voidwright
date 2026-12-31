# Plan: planets

[Back to colonisation](colonisation.md). Steps 3, 4, 7 and 9 of phase 6. **Steps 3 and 4 are built** ([what differs](colonisation.md#build-order)), and the rest is not. Numbers are proposals, except where marked as decided.

## Sizes

Decided: size varies with the planet, today's maps are the small end, and the biggest are several times as wide and tall. A planet's radius already runs from 14 to 28 and sets its map:

| Name | Radius | Map | Hexes | Regions | Share of planets |
|---|---|---|---|---|---|
| Tiny | 14 to 16 | 16 × 10 | 160 | 1 | 14% |
| Small | 16 to 18.5 | 20 × 13 | 260 | 1 | 18% |
| Medium | 18.5 to 22 | 26 × 16 | 416 | 2 | 25% |
| Large | 22 to 26 | 52 × 32 | 1,664 | 8 | 29% |
| Giant | 26 to 28 | 78 × 48 | 3,744 | 18 | 14% |

The average planet has about 1,180 hexes, four times as many as now. The size shows in the system view and in the planet panel before you scan. Planets already look bigger with a larger radius, so nothing there needs redrawing.

## Regions

From Medium up, a planet is divided into blocks of about 13 × 16 hexes. Each has a character, so crossing one is a change of scene:

| Region | More of | Less of | What it is for |
|---|---|---|---|
| **Highlands** | Mountains, deposits of size 3 | Room to build | Mining |
| **Lowlands** | Plains, fertile ground | Deposits | Farms and large cities |
| **Sea or lava field** | Liquid | Everything else | A barrier, with rich coasts |
| **Badlands** | Sites, caves | Fertile ground | Expeditions |
| **Rift** | Heat vents, underground ways | Calm: more events | Power and depth |
| **Wilds** | Creatures, forest | Flat ground | Biosamples |

- The planet's type decides which regions are likely. A Gas Dwarf has calm belts, storm belts and deep wells instead.
- Edges are uneven, so regions never look like boxes: each hex belongs to the nearest region centre, after a little noise.
- Each region has a name, such as "Marrow Highlands", shown when you enter it.
- Close passes cover one region. The number of passes per refill is 3 on Tiny to Medium, 5 on Large and 8 on Giant. Today one pass covers a third of any planet.

## What there is to find

| | Tiny to Medium | Large and Giant |
|---|---|---|
| Sites | 1 to every 11 hexes, as now | 1 to every 16 hexes: about 104 and 234 |
| Deposits | 9% of hexes, as now | The same, but by region from 3% to 16% |
| Vaults | One with Ancient ruins, as now | One, plus Precursor halls [underground](expeditions.md#underground) |

What a player can carry home limits income, not the size of the map. Relics are limited to **one from each planet every 3 days**, outside vaults, whatever its size. All planets still refill their sites every 3 days.

## How the ground looks

Decided: a richer hex map, drawn by the engine the game has. No image files and no new library.

- **Terrain** is drawn as land, not coloured tiles. Neighbouring hexes blend, mountains cast shadows, water moves slowly. The hex grid shows only while you are choosing a hex.
- **How:** the graphics chip draws each terrain in 6 variants for a planet's colours, once. The map copies them, as ships are copied today. Only hexes in view are drawn, about 150 on a phone.
- **Far zoom** swaps to one picture for each region, so a whole giant is 18 pictures. (Built more simply: plain colours, hex by hex.)
- **Day and night** cross the map once every 20 real minutes, worked out from the clock, so every player sees the same. Tidal Arid worlds keep a fixed line. It is for looks only.
- **Weather** follows the planet: dust, snow, rain, ash. Storm events show a real storm over the colony.
- **Buildings** are models with 3 levels each, lit at night. Towns gain streets, and cities gain towers between the buildings.
- **Quality levels:** low has flat terrain and no weather. Medium has both. High adds moving shadows.
- Without a graphics chip, the map looks as it does today.

## City lights from orbit

Decided: everyone sees colonies from space.

- The server sends each visible planet a short list: hex, stage and speciality of each colony. The device draws the lights on the night side.
- A camp is a spark, a town a cluster, a city a web of lights with roads to its neighbours. Grand projects have their own shape.
- NPC colonies show too, so you can see from orbit that a far planet is inhabited.

## Creatures

Decided: creatures on some worlds, and no native peoples. They live on Garden and Ocean worlds, on any planet with **Native organisms**, and in Wilds regions. That is roughly 1 planet in 5.

| Creature | Lives in | What it does | What you can do |
|---|---|---|---|
| **Grazers** | Plains | Move in herds, harmless | Study. Follow one to water. |
| **Glasswings** | Dunes, forest | Swarm to light | Study at night, or lose 1 power |
| **Burrowers** | Barrens, hills | Dig up small deposits, damage rovers when cornered | Wait, distract, or take the ore quickly |
| **Lantern eels** | Water | Light the way to sites on the coast | Follow |
| **Spore towers** | Forest | Stand still, and release spores when touched | Sample with a medic, or avoid |
| **Rock mimics** | Mountains, caves | Look like a deposit | A geologist can tell |
| **Stalkers** | Wilds | Follow a rover and take cargo | Flares, a guard, or drop a decoy |
| **Leviathan** | Ocean worlds, gas wells | One to a planet, huge, seen from far away | Study from three sides for a rich reward |

- Creatures on a map move one hex for each step you take. Nothing moves while you wait, so they cost the server nothing between steps.
- Studying one gives 1 to 4 **biosamples** and data. A planet has a stock of samples for each player that refills every 3 days, so nobody can farm one herd.
- Nothing is hunted for profit. Hurting creatures lowers morale in your colonies on that planet.
- A colony with creatures nearby gets their [events](living-colonies.md#events), and a Lab or Clinic there makes 1 biosample every 4 hours.

## Landmarks

Decided: only rare worlds have one, about 1 planet in 12. Three designs for each of the four rare types:

| World | Landmarks | Bonus to a colony within 6 hexes |
|---|---|---|
| **Garden** | The Mother Tree, the Singing Falls, the Mile-Wide Bloom | +30% food, +5 morale |
| **Volcanic** | The Glass Caldera, the Iron Fountain, the Burning Stair | +30% from mines |
| **Ocean** | The Standing Wave, the Drowned City, the Coral Crown | +50% biosamples |
| **Precursor** | The Sleeping Gate, the Black Spire, the Hollow Star | +50% data from Labs |

- A landmark covers 7 hexes and is drawn by hand-written code, one model each. It can be seen from orbit.
- Each is a three-part visit: reach it, solve one thing there, and make one choice that lasts for you. For example, wake the Sleeping Gate or leave it be.
- The first pilot to reach one is named on the planet. The bonus goes to every colony in range, so good land there is worth racing for.
- To avoid too many repeats, the same design is not used twice within 150 LY.

## Under the hood

- **Generation** uses whole numbers only. New order: regions, heights, terrain in each region, then deposits. The parity test samples planets of every size.
- **Two loops get slow on big maps.** Finding hexes within a distance checks the whole map today, and the list of sites is rebuilt for every command. Both must look only at nearby hexes, or remember their result.
- **Sending:** opening a planet sends its regions and what you know of those in view. Each rover step sends only the hexes that changed.
- **Memory:** the server drops the ground of a planet that nobody has viewed for 10 minutes. It can always be made again from the seed.
- **Secrecy** stays: ground a player has not seen is never sent, including creatures and underground entrances.

## Small steps

**Step 3 (built):** terrain pictures, blending, day and night, weather, quality levels, on today's maps.

**Step 4 (built):**

1. The two slow loops, and sending changes only.
2. Sizes and regions, with a picture of 50 planets to check by eye.
3. Passes and sites for each region.
4. Far zoom, region names, moving quickly between regions.

**Step 7:** city lights. **Step 9:** creatures two at a time, then landmarks one type at a time.

## Tests

- Every planet of every size has at least one place to land, 12 hexes to build on and a size 2 deposit.
- On 1,000 giants, no two neighbouring regions have the same character more than a third of the time.
- Making a giant takes under 10 ms on the server and 50 ms on an old phone.
- The server's messages never contain a hex the player hasn't seen.
