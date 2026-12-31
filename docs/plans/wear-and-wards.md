# Plan: maintenance parts, wards and the very rare ores

[Back to production](production.md). Steps 3 and 4 of phase 5. **The very rare ores and both wards are built**, on 31 December 2026: [what was built](#what-was-built). Maintenance parts exist too, but AI ships don't use them yet.

| Status | What |
|---|---|
| **Decided by Jack** | **Parts on ships never wear out** (31 December 2026). Wards open hazards 4 and 5. Voidglass, Chronite and Neutronium are mined only by hand, and shared by everyone. |
| **Decided by Jack**, 31 December 2026 | You find the ores by following clues from the ping, which research sharpens |
| **Chosen by Claude** | Everything else, with all numbers |
| **Open** | Nothing that needs Jack |

# Maintenance parts

## No wear on ships

An earlier plan let the parts of a ship lose up to 30% with use, until the pilot had them serviced. Jack dropped it on 31 December 2026: "I feel like it'd be frustrating as a player". So a fitted part, a spare and a parked ship always work in full, and there is no Service button for parts. Don't bring it back without asking.

AI ships, colonies and raid repairs still use maintenance parts. AI ships take them from your warehouse, colonies from their own reserve, and **Repair now** after a raid from your hold or a warehouse.

## The part

| | |
|---|---|
| Recipe | 1 plate, 1 glass, 2 Carbon make 1. **Built** so on 31 December 2026, as recipes make one thing at a time. The plan was 1 plate, 1 circuitry and 1 Carbon for 2, of about the same value. |
| Value | 108 cr each |
| Where and how long | Assembly Plant, 45 seconds |
| Research | Component Assembly |
| Size | 1 m³ |
| Price near Cradle | 216 cr, from NPC colonies in the Core and Frontier, always in stock. The exchange doesn't trade it. It takes credits out of the game and caps what others can ask. |

**Colonies use them**, 1 a day for every 40 building levels: 1 for a town, 2.7 for a city, half as many again under a demanding governor. See [the ledger](ledger.md#expansion). That makes parts a steady trade for anyone with a Factory. **Raid damage** is repaired with them too, as the [late game plan](late-game.md) says.

## AI ships

- **1 part for every 4 hours of work.** The first draft had 2 hours, before their costs were [added up](ledger.md#running-costs).
- They take it from your warehouse in their home system.
- If there is none, they **buy it for 210 cr**. A switch in the Fleet tab turns that off. It starts on, and even then an AI ship costs about 112 cr an hour, less than the 150 today.
- Without parts they work at 70% and never stop.
- While you are away they work for 8 hours, so each uses 2 parts. Keep 24 in the warehouse and 12 ships are covered for a day.

**Fleet** shows "Parts for 14 hours" and the switch. Solo works the same, and Cradle sells the parts there too.

**Data.** AI ships gain `serviceLeft` in hours of work. Command: `SET_FLEET_SERVICE { buy }`.

# Very rare ores

This is the plan. [What was built](#what-was-built) says where the game differs. The [wiki](../wiki/mining.md#very-rare-ore) says how it plays.

| Ore | Deep Void | Outer arms | Far reaches | Units in a vein | Full again after | Base price |
|---|---|---|---|---|---|---|
| **Voidglass** | 2%, about 12 systems | 4% | 6% | 8–15 | 1 week | 900 cr |
| **Chronite** | 1% | 3%, about 130 | 4% | 8–15 | 1 week | 1,400 cr |
| **Neutronium** | – | 0.5%, about 22 (built: 1%) | 1.2%, about 170 | 3–6 | 1 month, in another system | 4,000 cr |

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

# What was built

Step 4, on 31 December 2026. The rules are in `server/internal/sim/deep_veins.go`, the numbers in `deepVeins` in `rules.json`. **The map itself did not change**, so no world has to start again.

**Different from the plan**

| | Plan | Built | Why |
|---|---|---|---|
| Mining speed | Half | A tenth | At half speed a vein took about 10 seconds with a tier III laser. That is no getaway. |
| Ambush risk | 3 times as fast | 5 times | So that drones come before a full vein is mined, after about a minute |
| Clues from a ping | A rough direction | A direction, and a circle on the map that shrinks as you ping from nearer by | A direction alone is gone once the message scrolls away |
| Refilling | Full again at once | One unit at a time over a week | Taking a vein's last unit does not reset the wait for everyone |
| Chart contracts | You can sell a place | Not built | They only name systems, so a buyer would have to trust the seller |
| Colonies | Use wards in a Storm Shield | Not built | It belongs with [raids](late-game.md) |

**Chosen while building**

- "Dying stars" are black holes. Chronite is twice as likely within 100 LY of one.
- A ping reports only veins with ore left, and never says what the ore is. You learn that by arriving.
- A system you have been to stays on your map, with what was left when you last looked.
- All Neutronium moves on the same day, every 30 days.
- AI miners, outposts and colonies can't dig these ores, and the exchange never sells them.
- The map's rings at 350 and 1,000 LY turn green once your ship can live there.
- Solo has no secret, so the veins are in the same places in every solo game.
- The test tools find the nearest vein of each ore.

**Secrecy.** Each vein has a 256-bit key made from the server's secret. Its circles and the name it goes by in messages come from that key, so nobody can work back from them to the system. An AI miner without ore no longer circles a very rare vein, which would have shown its distant owner that one is there. Changing `AUTH_SECRET` moves all veins.

**Hours of play**, by the scripted pilots of the simulator who make straight for the wards, 10 pilots, 3 runs of 50 days:

| | Target | Measured |
|---|---|---|
| Tier III drive to Voidglass Ward | 8–15 | **12 to 14** |
| Voidglass Ward to Neutronium Ward | 15–25 | **34 to 50**, by the 9 pilots who got that far |

The second ward takes longer than planned. With Neutronium at 0.5% in the outer arms, as planned, it took 34 and 46 hours, and only 3 pilots in 2 runs got there. It is **1% now**, which helped more of them get one, but not faster. So Neutronium alone is not what holds them up. It is left so, because hazard 5 is meant to be the far end of the game. If it feels too long on a phone, lower the number of units in the recipe next.

**Credits grow faster for a while** in the simulator with wards than without, because pilots who search buy AI ships and colonies later. After 150 days the difference is gone. [The figures](README.md#growth-with-projects-monuments-and-wards).

**Not tried:** a real phone, and many pilots after the same veins.

# Build steps

| Step | What, in order | Depends on | Tested by |
|---|---|---|---|
| **3. AI ships** | Maintenance parts, service hours, buying, the new upkeep | – | Eight hours away give the same as eight hours in steps |
| **4a. Ores** (built) | Placement with the secret, refill times, Neutronium moving | – | Ladder test on 200 secrets. No message holds an ore the pilot hasn't found. |
| **4b. Hints** (built) | Unusual readings, **Anomaly Mapping** | 4a | A reading always has a cause and never a name |
| **4c. Wards** (built) | **Deep Wards**, recipes, the place on the ship, map colours | 4a | A Meridian lives in hazard 5 with the second ward and dies without it |

Each comes with its wiki pages: mining, crafting, ships, fleet, travel and research.

| Check in the simulator | Target |
|---|---|
| Running costs of a class 4 ship or above | 10–25% |
| Tier III drive to Voidglass ward | 8–15 hours |
| Voidglass ward to Neutronium ward | 15–25 hours |

# Risks

| Risk | Answer |
|---|---|
| Someone writes down where the veins are | Neutronium moves each month. A group that shares a map has earned it. |
| The search is bad luck | The guarantee above, and hints that reach further with research |
| A few pilots empty every vein | Mining is by hand and refills in a week. Watch Voidglass prices in the monthly report. |
| Wards end the danger of the outer arms | They stop the hazard, not the drones |
