# Plan: full expeditions

[Back to colonisation](colonisation.md). Steps 8 and 9 of phase 6. **Built** on 31 December 2026. How it plays is in the [player wiki](../wiki/crew.md). The plan as it was starts at [What players do](#what-players-do), and [What was built](#what-was-built) wins where the two differ.

## Decided by Jack

- Full expeditions with a crew and equipment. Crew are injured and recover, with a small chance of dying.
- Surface trips, caves, mines and halls all at once, not in steps.
- Crew rest for **12 hours** between trips.
- **A failed trip loses only the finds that were not stored at a camp, and costs 150 cr. Equipment comes home.** This replaces the plan's rule that equipment is lost.

Everything else, and nearly every number, was chosen by Claude.

## What was built

Rules are in `server/internal/planet/crew.go` and `cave.go`, hiring, rest and waiting in `server/internal/sim/crew.go`, and all numbers and texts in `server/internal/catalog/data/expeditions.json`.

| In the plan | In the game |
|---|---|
| 60 power, 20 from a camp | 50, and 16 from a camp, as trips were too long and too rich |
| Drill digs 6 to 14 | 5 to 10 |
| Each injury kills 3 in 100, and 10 in 100 for somebody already hurt | 2 in 100, and 6 in 100. Still 1 in 100 with a Medic or a medical kit |
| Every dangerous choice gone wrong injures | 45% do, and half of that with a Medic |
| Rare ore as common as any | Ore worth more than 45 cr a unit turns up in smaller amounts, so an Iridium planet does not pay ten times an iron one |
| Hire at Cradle or a Spaceport | From anywhere |
| Supplies at twice their value only in solo | Everywhere, for whatever the hold and the warehouse in that system lack |
| Three saved packing lists | The last pack is remembered, and **Pack for me** fits the goal |
| Guard: creatures keep away one hex. Creatures walk on the surface | Creatures are sites on the surface, and walk only underground |
| Creatures underground hurt people | They cost air. Running out of air loses what was not stored, and the trip goes on |
| 8 to 16 slots by ship | 12 on every ship, 16 with Expedition Rovers |
| Goals from landmarks and scans | Four fixed goals, each paying Survey Data |
| Separate commands for camping, waiting and recalling | `USE_ITEM`, jumping away, and `END_EXPEDITION` |

Also chosen: the lander stores finds as a camp does. A way down can be used once until sites move, but a hall's core is taken once for everyone. A crew whose ship is destroyed stores what it carries and waits 7 days. Finds that do not fit in the hold go to the warehouse in that system. Nobody needs rest after a trip without a single step. Each planet with solid ground gets a way down where one fits.

### What was measured

A scripted explorer (`TestExplorersComeHome` in `server/internal/planet/crew_test.go`, with `-trips` for the report) played about 1,300 trips with six different teams and all four goals:

| A trip | Measured |
|---|---|
| Finds, at base value | about 5,500 cr |
| Supplies, all bought | about 1,400 cr, plus about 160 cr of used-up equipment |
| Choices | 16 |
| Steps | 68 |
| Injuries | about 0.5 |
| Deaths | about 1 in 70 trips |
| Ended by a rescue | 2% |

It scans everything first, never gives up early and knows all the odds, so a person will bring home less. No team did much better than the others. The plan aimed at 2,500 to 3,500 cr of goods, and a comparison with mining for the same time has not been made: watch this when Jack has played it. `oreWorth`, `power` and `hexesPerSite` in the data file are the easiest to turn down.

### Left out

- A cave under your colony as a Deep Mine, heat vents in lava tubes for a colony, landmarks and naming places.
- Seeing other players' camps, and sharing an expedition.
- The memorial is a list of names, without a morale bonus.
- Any use for biosamples but selling them. Medicine comes later.
- Creatures that roam the surface.

It has not been tried on a real phone.

## What players do

You choose three people and what goes in the lander, set down in a region nobody has crossed, and decide how far to push. The fun is in packing well, in crew who open choices a machine can't, and in turning back in time.

| | Rover trip (built) | Expedition |
|---|---|---|
| Cost | Free | About 1,200 cr and 6 supplies |
| Time | 3–6 minutes | 15–20 minutes, in as many sittings as you like |
| Power | 30 | 60, and more from camps |
| Hull | 3 | 5 |
| Haul | 45 m³ | 90 m³ |
| Reaches | One area | Across several regions, and underground |
| Limit | None | Crew must rest afterwards |

The rover trip stays as it is, for scouting and for founding a colony.

## Crew

Up to **3 go**, from a roster of **4**, or 6 with Expedition Rovers research.

| Role | On the map | At sites and events |
|---|---|---|
| **Geologist** | Sees deposits and underground ways one hex further | Tells real ore from traps, +25% ore from a site |
| **Engineer** | Repairs 1 hull at each camp | Opens hatches and doors for 2 less power |
| **Medic** | Halves injuries | Takes biosamples safely, +1 each time |
| **Guard** | Creatures keep away one hex | Better odds in any danger |
| **Pilot** | Difficult ground costs 1 less | Can move the lander once in a trip |

- **Hiring** costs 400 cr at Cradle or any Spaceport. Three candidates change each day. Each has a name, a face drawn by code and one habit, such as "sings in caves: +1 morale at camp, wakes things".
- **Skill** goes from 1 to 3, after 4 and 12 trips. Each level adds 10% to the odds of choices in their role.
- **Rest:** after a trip a crew member rests **12 hours**. A roster of 4 therefore allows about one full trip a day, and 6 allows two. This limits income without a daily counter.
- **Injury:** a bad outcome injures someone. They can't use their role for the rest of the trip, and then rest 3 days, or 1 day in a colony with a Clinic.
- **Death** (decided by Jack: a small chance). Each injury has a **3 in 100** chance of being fatal, 1 in 100 with a Medic or a medical kit along, and 10 in 100 for someone already injured. With about one injury every two trips, a careful player loses someone about once in 65 to 200 trips.
  - Only choices marked **dangerous** can injure anyone, and the mark shows before you choose. Running out of power, losing the connection or losing the ship never kills.
  - The dead are named on a memorial in your largest colony, which gives +1 morale. A new hire starts at skill 1.

## Equipment

A lander has **12 slots** on most ships. The ship building plan may give some hulls 8 and others 16.

| Item | Slots | Cost | Does |
|---|---|---|---|
| **Power pack** | 2 | 80 cr | +15 power |
| **Cargo sled** | 2 | 120 cr | +40 m³ |
| **Camp kit** | 3 | 150 cr | One camp. At most 2, or 3 with research. |
| **Drill** | 3 | 200 cr | Digs ore from a deposit: 6 to 14 units for 4 power |
| **Climbing gear** | 1 | 60 cr | Mountains cost 2, not 4 |
| **Medical kit** | 1 | 100 cr | Undoes one injury |
| **Flares** | 1 | 40 cr | 3 uses: scare creatures, or light one underground room |
| **Deep scanner** | 2 | 180 cr | Shows everything within 3 hexes, 3 uses |
| **Lamps and air** | 2 | 100 cr | +20 air underground |

Equipment comes back with you, except what was used up, and is lost if the lander is. Credits spent here leave the game. Three saved packing lists make the second trip two taps.

Every trip also takes 1 life support and 1 food for each person.

## A trip

1. **Plan.** From orbit, choose a landing hex and a goal. The game suggests goals from what you have scanned: a landmark, a cave, an unusual reading, or simply "cross the Rift".
2. **Land and travel.** As with the rover, tap a hex and pay its power. Creatures and weather move with each step.
3. **Sites.** The 20 built sites gain a crew choice each, and 20 more need an expedition.
4. **Camp.** Uses a kit. Gives back 20 power, stores the haul safely, and is a place to stop. A camp event may follow: a quarrel, a noise, a view.
5. **Go down**, if you find a way.
6. **Return** to the lander, or have the pilot bring it to you once.

**Stopping halfway.** Close the game at any step and carry on later. From a camp, your ship can even leave the system. The crew wait up to **7 days**. After that a rescue brings them and what the camp stored home for 500 cr.

**When it goes wrong.** Out of power, or no hull left: a rescue brings the crew home. You lose the equipment and anything not stored at a camp, and pay the 150 cr the rover costs now. If your ship is destroyed while the crew is down, they wait at their last camp or the lander.

## What it pays

| Find | Typical trip |
|---|---|
| Ore, often rare | Worth 1,500–2,500 cr |
| Research data | 15–25 |
| Biosamples | 6–12, on living worlds |
| Relic | 1 in 5 trips, within the [planet limit](planets.md#what-there-is-to-find) |
| Something lasting | A landmark choice, a named place, a site for a colony |

Goods, not credits, so it is still the allowance and other players that decide what they are worth. At about 2,500 to 3,500 cr of goods for 20 minutes, with 1,200 cr of cost, it matches mining. It should win on variety and biosamples, not on income.

## Underground

Caves, fissures, hatches and halls lead to a second map. It has rooms and passages, 1 to 3 levels deep, built from the same code as today's vaults.

| Kind | Where | Danger | Reward |
|---|---|---|---|
| **Cave** | Hills, mountains | Cave-ins, rock mimics | Rich deposits |
| **Old mine** | Near wrecks and depots | Bad air | Stores, goods, components |
| **Lava tube** | Rifts | Heat uses up air faster | Heat vents a colony can use |
| **Precursor hall** | Ruins, Precursor worlds | Guards and doors, as in vaults | Precursor data, relics |

- You go in on foot with the crew, on a map of 13 × 9 for each level. You have **40 air**, and one step uses one. You see only the room you are in.
- Each level down holds about half as much again and has one more danger.
- Maps come from the planet's seed and change every 3 days, except halls. A hall's core is emptied once for everyone, like a vault.
- A cave under your own colony can be made into a Deep Mine, which is one more building place.

## On a phone

- **Packing** is one screen: three faces at the top, 12 slots as a tray below, and a bar for power, haul and days of supplies. **Pack for me** fills it for the chosen goal.
- On the ground, the crew's faces sit along the bottom, and one glows when their role can help. Tapping it explains how.
- Choices show the odds in words and percent, and name whose skill counts.
- A bar shows the power needed to get back, as today, and turns red when it is close.
- The crew speak in short lines, at most one every few steps, and this can be turned off.

## Solo and server

Same rules. In solo, food and life support come from Cradle at twice their value, and hired crew are always on offer. On a server, two players may cross the same region, and see each other's camps, but trips do not affect each other in this phase. Sharing one expedition is a good idea for later.

## Commands

`HIRE_CREW`, `DISMISS_CREW`, `START_EXPEDITION` (with crew and equipment), `MOVE_ROVER` and `RESOLVE_SITE` (built), `MAKE_CAMP`, `USE_ITEM`, `ENTER_UNDERGROUND`, `MOVE_CREW`, `MOVE_LANDER`, `LEAVE_CAMP_WAITING`, `RECALL_CREW`.

## Small steps

**Step 8**

1. Crew: hiring, roles, skill and rest, with the crew choice added to the 20 built sites.
2. Equipment, packing and supplies.
3. Camps, stopping halfway, waiting and rescue.
4. 20 new sites and 15 camp events.
5. Goals, saved packing lists, **Pack for me**.
6. Expedition Rovers research, with its extra slots, crew and camp.

**Step 9**

1. Underground engine from the vault code, with caves only.
2. Mines, lava tubes and halls.
3. Creatures and landmarks, with the [planets plan](planets.md#creatures).

## Tests

- A scripted explorer runs 10,000 trips in each world type. The average pays between 0.8 and 1.3 times mining for the same time, and no packing list beats all others by more than 20%.
- From any state, the crew can get home or be rescued.
- Leaving at every possible step and coming back changes nothing.
- Losing the connection, the ship or the server restarting in the middle of a trip loses nothing that was stored.
- Over 10,000 trips, deaths match the odds shown, and none comes from a choice not marked dangerous.
- Every choice that needs a role also has a way through without it.

## Risks

| Risk | Answer |
|---|---|
| Too long for a phone | Stop anywhere, and most trips end naturally near 15 minutes |
| Writing runs out and repeats | 40 sites with 2 to 4 choices, 5 roles and 15 camp events. New ones are rows of data. |
| Losing someone feels unfair | Danger is marked before you choose, and medics and kits cut the odds to a third |
| Everyone takes the same three people | Goals and regions favour different roles, and rest forces a change |
