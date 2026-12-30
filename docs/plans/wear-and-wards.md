# Plan: wear, wards and the very rare ores

[Back to production](production.md). Steps 3 and 4 of phase 5. **Not built.** Both should come before strangers join.

| Status | What |
|---|---|
| **Decided by Jack** | Gear wears gently, never below 70%, and never breaks. Wards open hazards 4 and 5. Voidglass, Chronite and Neutronium are mined only by hand, and shared by everyone. |
| **Proposed** | Everything else, with all numbers |
| **Open** | Nothing that needs Jack |

# Wear

## What players do, and why

Now and then you press **Service** at a station and your ship is as good as new. It gives builders something everyone always needs, and it makes a well-kept ship feel like your own. It must never strand, kill or nag anyone.

## Rules

- **Tier II parts and above lose 1% for each hour of flying**, down to 70%. Starter parts and hulls never wear.
- **Flying** means undocked with the game open. A jump counts. Being docked, on a planet, offline or idle for over a minute does not.
- **Stored parts keep their condition.** Parts in a ship you are not flying do too.
- **One maintenance part gives back 5%** of one part. Heavy parts of class 4 ships and above need 4.

| Part | What drops, by at most 30% | What never drops |
|---|---|---|
| Drive | Charging and jump time get longer, up to 1.43 times | **Range and fuel use** |
| Scanner | Ping range, but never below your jump range | – |
| Shield | Strength and recharge | **Hazard rating** |
| Mining laser | Speed of mining | Range |
| Weapon, battery | Damage | Range, heat |
| Shield booster, thrusters | Their bonus | – |
| Tank, cargo hold, armour, ward | Nothing: they never wear | – |

So a worn ship is slower and weaker, but it always gets home. You see a warning at 80%, after about 20 hours of flying.

## What it costs

| Pilot | Parts an hour | At Cradle's price | Share of income |
|---|---|---|---|
| Small ship, 5 worn parts | 1 | 210 cr | 1–2% |
| Aegis with 4 guns and 3 bay parts | up to 9 | 1,890 cr | about 13% |
| Rampart with 2 batteries | about 5, or 20 for heavy parts | 4,200 cr | about 30%, too much |

The last row breaks the ship plan's limit of 10 to 25% for running costs, wages included. So **heavy parts lose 0.5% an hour**, half as much, which brings it to about 2,100 cr, or 1,000 with parts you make yourself. The first scripted captain must check it.

## Maintenance parts

| | |
|---|---|
| Recipe | 1 plate, 1 circuitry, 1 Carbon make **2** |
| Value | 105 cr each |
| Where and how long | Assembly Plant, 60 seconds |
| Research | Component Assembly |
| Size | 1 m³ |
| Price at Cradle | 210 cr, always in stock. It takes credits out of the game and caps what others can ask. |

The same parts repair raid damage, as the late game plan needs.

**Service** works at any station with a market. It uses parts from your hold, then your warehouse there, then buys the rest from the exchange, and shows the total first. With **Field Repairs** it also works in space, only with parts from your hold and never in a fight.

**Colonies use them too**, 1 a day for every 40 building levels: 1 for a town, 2.7 for a city, half as many again under a demanding governor. See [the ledger](ledger.md#expansion). That makes parts the steady trade for anyone with a Factory.

## AI ships

- **1 part for every 4 hours of work.** The first draft had 2 hours, before their costs were [added up](ledger.md#running-costs).
- They take it from your warehouse in their home system.
- If there is none, they **buy it for 210 cr**. A switch in the Fleet tab turns that off. It starts on, and even then an AI ship costs about 112 cr an hour, less than the 150 today.
- Without parts they work at 70% and never stop.
- While you are away they work for 8 hours, so each uses 2 parts. Keep 24 in the warehouse and 12 ships are covered for a day.

## On a phone

- **Fitting:** a thin bar under each part, green, amber from 80% and grey at 70%. Tapping a part says what the wear costs you, such as "Shield 312 of 360".
- **Service** is one button with its price: "Service all: 6 parts, 210 cr". It hides when nothing is worn.
- One message when a part passes 80%, once until it is serviced. No sound, no badge.
- **Fleet** shows "Parts for 14 hours" and the switch.

## Solo and server

The same. In solo Cradle sells the parts too.

## Data

- A fitted part gains `wear`, from 0 to 30. Missing means new, so old saves load unchanged.
- **Spares** are kept by kind and by wear in steps of 5. A part taken off is rounded to **more** wear, never less. Otherwise swapping parts would repair them for free.
- AI ships gain `serviceLeft` in hours of work.
- Wear is added once a second, not in every step.
- Command: `SERVICE_SHIP { partId?, buy }`, and `SET_FLEET_SERVICE { buy }`.
- Insurance ignores wear: a full service costs far less than any payout, so it is not worth abusing.

If the ship builder's slots come first, wear goes on each part in a slot. If wear comes first, it goes on today's six places and moves along with them. **Proposed: wear after the slots**, to do this once.

# Very rare ores

| Ore | Deep Void | Outer arms | Far reaches | Units in a vein | Full again after | Base price |
|---|---|---|---|---|---|---|
| **Voidglass** | 2%, about 12 systems | 4% | 6% | 8–15 | 1 week | 900 cr |
| **Chronite** | 1% | 3%, about 130 | 4% | 8–15 | 1 week | 1,400 cr |
| **Neutronium** | – | 0.5%, about 22 | 1.2%, about 170 | 3–6 | 1 month, in another system | 4,000 cr |

- Each takes 3 m³ a unit, and the exchange buys them at 50% like other rare ore. The daily limit applies, so other pilots pay more.
- Mined by hand only, at **half speed**. A vein takes under a minute, but it raises the ambush risk three times as fast. The fun is in the search and the getaway.
- **A find stays shared**, and the first to arrive wins.

**How many are needed**

| For | Voidglass | Chronite | Neutronium | Veins to find |
|---|---|---|---|---|
| Voidglass ward | 12 | – | – | 1 or 2 |
| Neutronium ward | 8 | 10 | 6 | 1, 1 and 1 or 2 |
| Monolith | – | – | 4 | 1 |
| Leviathan | – | – | 12 | 3 |

## Finding them

1. **A ping reports "unusual readings"** when one is within half your ping range, with a rough direction and no name.
2. **Anomaly Mapping** (tier 3, 14,000 cr, 60 Survey Data, 2 hours, needs Survey Probes) uses the whole ping range and names the system, but still not the ore.
3. **Clues in the sky:** Chronite is twice as likely near dying stars, and Voidglass inside nebulae.
4. **It is worth money.** A pilot who finds one and doesn't want it can sell the place with a Chart contract.

**Secrecy.** Pilots know the map's seed, so the server mixes in its own secret, as it does for planet surfaces. Solo has no secret, and a curious player can cheat only themselves. The list is never sent. An ore appears in the messages only once you are in its system.

**Nobody gets stuck.** After placing them, the generator checks and adds what is missing at the furthest systems in reach:

- 4 Voidglass systems for a Meridian with a tier III drive, at hazard 3 or less
- 3 Chronite and 2 Neutronium systems for the same ship with a Voidglass ward, at hazard 4 or less, within 700 LY of Cradle

# Wards

## What players do, and why

Past 350 LY your ship burns. A ward is the key to the rest of the galaxy: 97 of 100 systems. You make the first from the Deep Void, live in the outer arms with it, and find there what the second one needs.

| Ward | Made from | Ore value | Fee, at your own station | Time | Hazard rating |
|---|---|---|---|---|---|
| **Voidglass** | 12 Voidglass, 4 grav coils, 6 heavy frames | 19,228 cr | about 2,900 cr, 1,500 | 4 h | +1 |
| **Neutronium** | 6 Neutronium, 10 Chronite, 8 Voidglass, 8 grav coils, 6 reactor cells | 60,778 cr | about 7,900 cr, 4,000 | 8 h | +2 |

- Made in an Assembly Plant, or at Cradle at half speed.
- **Deep Wards** (tier 4, needs Grav-Forging): 45,000 cr, 120 Industrial and 200 Survey Data, 8 hours, 1 relic. It unlocks both.
- Only the best ward on a ship counts. Hazard protection adds up as shield + hull + ward:

| | No ward | Voidglass | Neutronium |
|---|---|---|---|
| Meridian, shield III | 3 | 4 | 5 |
| Other small ships, shield III | 2 | 3 | 4 |

- A ward is a crate, so it can be sold. It is what a lone explorer sells to a busy captain.
- **It takes a bay** once the ship builder exists. Before that it has a seventh place of its own, which moves to a bay later.
- **Colonies** use the same two wards in a Storm Shield, as their plan says.
- Insurance counts a ward at its ore value.

## On a phone

- The map draws hazards your ship can't stand in red, as now. Fitting a ward changes the colour at once, and that moment should feel big: the red ring opens.
- Before a jump into too much hazard, the warning names what is missing: "Needs hazard rating 4. A Voidglass ward would do."
- An unusual reading is a soft pulsing sign on the map with a wide circle, not a point.

## Effect on the economy and casual players

- The 4 grav coils and 6 heavy frames keep tier III builders in work. Deep Wards takes out 45,000 cr and a relic for each explorer.
- Nothing a casual player does today needs a ward. The first is about 10 hours of play after a tier III drive, by estimate.

# Build steps

| Step | What, in order | Depends on | Tested by |
|---|---|---|---|
| **3a. Wear** | Wear on parts, stats, spares, in both engines | Ship builder's slots, if they come first | Shared scenario: fly 40 hours, stop at 70%, service. Range, fuel use and hazard rating are the same at 70% and 100%. |
| **3b. Service** | Maintenance parts, the button, Field Repairs | 3a | Swapping a part 100 times never improves it |
| **3c. AI ships** | Service hours, buying, the new upkeep | 3b | Eight hours away give the same as eight hours in steps |
| **4a. Ores** | Placement with the secret, refill times, Neutronium moving | – | Ladder test on 200 secrets. No message holds an ore the pilot hasn't found. |
| **4b. Hints** | Unusual readings, **Anomaly Mapping** | 4a | A reading always has a cause and never a name |
| **4c. Wards** | **Deep Wards**, recipes, the place on the ship, map colours | 4a | A Meridian lives in hazard 5 with the second ward and dies without it |

Each comes with its wiki pages: mining, crafting, ships, fleet, travel and research.

| Check in the simulator | Target |
|---|---|
| Wear, as a share of income, for a small ship with one gun | Under 3% |
| Running costs of a class 4 ship or above | 10–25% |
| Tier III drive to Voidglass ward | 8–15 hours |
| Voidglass ward to Neutronium ward | 15–25 hours |

# Risks

| Risk | Answer |
|---|---|
| Wear is a chore | One button, once in 20 hours. If players find it dull, halve the rate before anything else. |
| Someone writes down where the veins are | Neutronium moves each month. A group that shares a map has earned it. |
| The search is bad luck | The guarantee above, and hints that reach further with research |
| A few pilots empty every vein | Mining is by hand and refills in a week. Watch Voidglass prices in the monthly report. |
| Wards end the danger of the outer arms | They stop the hazard, not the drones |
