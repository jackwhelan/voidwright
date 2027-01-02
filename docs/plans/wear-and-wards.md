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
| **Voidglass** | 2%, about 12 systems | 4% | 6% | 8–15 | 30 hours | 900 cr |
| **Chronite** | 1% | 3%, about 130 | 4% | 8–15 | 36 hours | 1,400 cr |
| **Neutronium** | – | 0.5%, about 22 (built: 1%) | 1.2%, about 170 | 3–6 | 2 days. It moves each month | 4,000 cr |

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
2. **Anomaly Mapping** (tier 3, 14,000 cr, 60 Survey Data, 2 hours, needs Survey Probes) makes the circles on the map half as wide. It names neither the system nor the ore.
3. **Clues in the sky:** Chronite is twice as likely near dying stars, and Voidglass inside nebulae.
4. **It is worth money.** A pilot who finds one and doesn't want it can sell the place with a Chart contract.

**Secrecy.** Pilots know the map's seed, so the server mixes in its own secret, as it does for planet surfaces. Solo has no secret, and a curious player can cheat only themselves. The list is never sent. An ore appears in the messages only once you are in its system.

**Chance decides** whether there is enough in reach. The first version always put at least 4 Voidglass, 3 Chronite and 2 Neutronium systems where a ship that needs them could go. Jack chose to leave it to chance. [How often that leaves somebody stuck](#after-jacks-review).

# Wards

## What players do, and why

Past 350 LY your ship burns. A ward is the key to the rest of the galaxy: 97 of 100 systems. You make the first from the Deep Void, live in the outer arms with it, and find there what the second one needs.

| Ward | Made from | Ore value | Fee, at your own station | Time | Hazard rating |
|---|---|---|---|---|---|
| **Voidglass** | 12 Voidglass, 4 grav coils, 6 heavy frames | 19,228 cr | about 2,900 cr, 1,500 | 4 h | +1 |
| **Neutronium** | 6 Neutronium, 10 Chronite, 8 Voidglass, 8 grav coils, 6 reactor cells | 60,778 cr | about 7,900 cr, 4,000 | 8 h | +3, and 5 at most in all |

- Made in an Assembly Plant, or at Cradle at half speed.
- **One project for each**, both tier 4 in Exploration. **Voidglass Wards** needs Grav-Forging: 20,000 cr, 60 Industrial and 80 Survey Data, 4 hours, 1 relic. **Neutronium Wards** needs Voidglass Wards: 25,000 cr, 60 Industrial and 120 Survey Data, 4 hours.
- Only the best ward on a ship counts. Hazard protection adds up as shield + hull + ward:

| | No ward | Voidglass | Neutronium |
|---|---|---|---|
| Meridian, shield III | 3 | 4 | 5 |
| Other small ships, frigates and cruisers, shield III | 2 | 3 | 5 |

- A ward is a crate, so it can be sold. It is what a lone explorer sells to a busy captain.
- **It takes a bay** once the ship builder exists. Before that it has a seventh place of its own, which moves to a bay later.
- **Colonies** use the same two wards in a Storm Shield, as their plan says.
- Insurance counts a ward at its ore value.

## On a phone

- The map draws hazards your ship can't stand in red, as now. Fitting a ward changes the colour at once, and that moment should feel big: the red ring opens.
- Before a jump into too much hazard, the warning names what is missing: "Needs hazard rating 4. A Voidglass ward would do."
- An unusual reading is a soft pulsing sign on the map with a wide circle, not a point.

## Effect on the economy and casual players

- The 4 grav coils and 6 heavy frames keep tier III builders in work. The two research projects take out 45,000 cr and a relic for each explorer.
- Nothing a casual player does today needs a ward. The first is about 10 hours of play after a tier III drive, by estimate.

# What was built

Step 4, on 31 December 2026. The rules are in `server/internal/sim/deep_veins.go`, the numbers in `deepVeins` in `rules.json`. **The map itself did not change**, so no world has to start again.

**Different from the plan**

| | Plan | Built | Why |
|---|---|---|---|
| Mining speed | Half | A tenth | At half speed a vein took about 10 seconds with a tier III laser. That is no getaway. |
| Ambush risk | 3 times as fast | 5 times | So that drones come before a full vein is mined, after about a minute |
| Clues from a ping | A rough direction | A direction, and a circle on the map that shrinks as you ping from nearer by | A direction alone is gone once the message scrolls away |
| Refilling | Full again at once | One unit at a time, over 30 hours to 2 days | Taking a vein's last unit does not reset the wait for everyone |
| Chart contracts | You can sell a place | Not built | They only name systems, so a buyer would have to trust the seller |
| Colonies | Use wards in a Storm Shield | [Built later](what-is-left.md#4-defence-and-salvage) | It belonged with [raids](late-game.md) |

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

**Credits grow faster for a while** in the simulator with wards than without, because pilots who search buy AI ships and colonies later. After 150 days the difference is gone. [The figures](README.md#growth-with-projects-monuments-and-wards).

**Not tried:** a real phone, and many pilots after the same veins.

## After Jack's review

On 2 January 2027 Jack answered the list of choices. Five things changed:

| | Before | Now |
|---|---|---|
| Anomaly Mapping | Pings reached twice as far and named the system | Circles are half as wide, and nothing names the system |
| Empty veins | Voidglass and Chronite back after a week, Neutronium never | 30 hours, 36 hours and 2 days. Jack: "the rarest should take up to a day or two". Ordinary ore already went from minutes to a day, and did not change. |
| Hazard 5 | Only for a Meridian and capital ships | For every ship, with shield III and a Neutronium Ward |
| Research | Deep Wards opened both wards | One project for each ward. Together they cost the same. |
| Ore in reach | At least 4, 3 and 2 systems | Left to chance |

- **No new world is needed.** Veins are where they were. Only those that the old guarantee had added are gone, and it was used in 2 of 300 secrets tried with the map of the live server, for Voidglass. In solo it never was.
- **Who finished Deep Wards keeps both wards**, and who was researching it gets both when it ends.
- **The Meridian keeps a reason.** It jumps 32% further, and with the first ward it reaches hazard 4, where other small ships reach 3. The ore for the second ward lies in hazard 4, so you need one to fetch it yourself. Capital ships can too.
- **A circle from before Anomaly Mapping and one from after it, from the same place,** are drawn apart from each other. Otherwise the two would point straight at the system.

**How often somebody gets stuck**, for a Meridian with a tier III drive:

| Galaxy | Tried | No Voidglass in reach | No Chronite | No Neutronium |
|---|---|---|---|---|
| The live server's map, which solo uses too | 300 secrets, and 24 months of solo | Never, 2 systems at least and 12 on average | Never | Never |
| 12 other maps | 40 secrets each | Never | Never | 12 of 480, all on one map with few systems in reach |

Neutronium moves each month, so the next month may help.

**Hours of play** and **growth in credits**, 10 scripted pilots for 90 days, 4 runs of each:

| | Target | Before | Now |
|---|---|---|---|
| Tier III drive to Voidglass Ward | 8–15 | 24 to 26 | **22 to 24** |
| Voidglass Ward to Neutronium Ward | 15–25 | 56 to 72 | **34 to 62** |
| Pilots of 10 with a Neutronium Ward | | 5 or 6 | 2 to 5 |
| Growth a week over 28 days | under 5% | 0.7 to 9.0%, 4.8% on average | 1.7 to 6.8%, 5.0% on average |

- **Growth does not clearly rise.** Runs that differ only by chance are further apart than these. If idle owners stop buying, it is 1.0 and 10.5% now, and was 8.3 and 11.6% before (2 runs each).
- **Those who get the second ward need fewer hours, but fewer get it within 90 days.** Searching takes longer with circles, and veins that grow back make up for part of it. The hours are only those of pilots who got there.
- The first ward took 12 to 14 hours when it was built. The game has changed a lot since, and the rows here compare the same game with only these five changes.
- Scripted pilots used to look for Neutronium near home, where there is none, which made the second ward look about 15 hours slower. Now they fly out past 350 LY first, in both columns.

# Build steps

| Step | What, in order | Depends on | Tested by |
|---|---|---|---|
| **3. AI ships** | Maintenance parts, service hours, buying, the new upkeep | – | Eight hours away give the same as eight hours in steps |
| **4a. Ores** (built) | Placement with the secret, refill times, Neutronium moving | – | `TestVeryRareOreIsInReach` on 40 secrets. No message holds an ore the pilot hasn't found. |
| **4b. Hints** (built) | Unusual readings, **Anomaly Mapping** | 4a | A reading always has a cause and never a name |
| **4c. Wards** (built) | **Voidglass Wards** and **Neutronium Wards**, recipes, the place on the ship, map colours | 4a | A Meridian lives in hazard 5 with the second ward and dies without it |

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
| The search is bad luck | Veins grow back within two days, Neutronium is elsewhere each month, and pilots can trade |
| A few pilots empty every vein | Mining is by hand, and veins grow back within two days. Watch Voidglass prices in the monthly report. |
| Wards end the danger of the outer arms | They stop the hazard, not the drones |
