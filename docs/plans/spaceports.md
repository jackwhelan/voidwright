# Plan: spaceports

[Back to colonisation](colonisation.md). The rest of step 7 of phase 6. **Built on 2 January 2027.** Jack decided the five big questions, and the numbers are Claude's choices. [What was built](#what-was-built) lists what differs from the rules below.

## What it adds

A station with a Market costs 3,400 cr and can stand anywhere, so a Spaceport that only trades would add little. What no station has is a city around it. So the aim is a **place**: you land among other ships, the city lives from its visitors, and there are people who want to go somewhere.

## Decided by Jack, 2 January 2027

| | Options | Jack's choice |
|---|---|---|
| **1. What does it do?** | Only a port; a port with visiting ships; both and passengers, built in one go | All of it |
| **2. What does it look like?** | Landing field; harbour in the ground; sky docks; by planet | By planet: sky docks on the four gentle worlds, the harbour on the six harsh ones |
| **3. How large is it?** | One hex; seven, like a grand project | Seven, so that real ships fit on the pads |
| **4. What happens when you arrive?** | You dock in orbit; you land in the city and see your ship there | Landing |
| **5. Who has one?** | Only players' colonies; those of the game too | Both |

The first pictures are in the project's shared folder, under `spaceports/`, with the models and scripts that made them in `source/`.

## What was built

All of the rules below, in one go. The rules are in `server/internal/sim/ports.go` and `planet/port.go`, the numbers in `ports.json`, the landing view in `src/client-view/city-view.ts` and the models in `art/port-models.ts`. What differs or was left open in the plan:

- **No station is stored.** The port's station is worked out from its colony each time. Its ID is `port:<planet>:<hub hex>`, so it lasts as long as the colony does.
- **Landing shows the city first.** A tap on it, or **Open Spaceport**, opens the tabs of a station. Pilots' names always stand over their ships, so a tap on a ship opens the port too.
- **Only ships on pads are drawn,** not those that wait above. There are 2 / 4 / 6 pads at the sky docks and 2 / 4 / 5 in the harbour. Any number of pilots can land.
- **Passengers** board at once and get off by themselves. There are three groups a day at each port, going up to 100 LY. Jobs that were not finished count as missed, as for goods.
- **Settlements run by the game** grow as fast as before. Visitors change nothing there.
- **Landing explores the ground** around the city, or a pilot who never scanned the planet would land in the dark.
- **Levels of a port count as building levels** for upkeep and maintenance.
- **Anything in the city's storage** can be moved to the warehouse and back.
- **Test tools → Build a Spaceport** builds one, and raises its level.

**Left to do:** trying it on a real phone, above all how smooth a full City with a port is. Online it has been looked at with two pilots in one port, and not with a full one.

## Rules

As planned before it was built.

### Building it

- **From Town on,** one to a colony. It takes none of the building places, so that a full City can still add one. It does need power (3 / 4 / 5) and people (40 / 90 / 160 jobs).
- **Ground:** the rule of [grand projects](living-colonies.md#grand-projects-as-built). Its middle needs ground to build on, has to touch the town, and may lie **two hexes past the border** instead of one. A City can have both. [There is room](#is-there-room).
- **Price:** 12,000 cr, 40 Ferrite Plate, 20 Hull Frames and 10 Circuitry. Levels 2 and 3 cost 1.6 and 2.6 times the credits and 2 and 3 times the goods, as for other buildings.
- **Levels** add pads that are in use, lights and visitors. Any number of pilots can land at every level. Those without a pad are shown waiting above it.

### Is there room?

Measured on every planet of 150 systems picked at random, without neighbours. In each colony every building place was taken, and it had no roads. The share that had room for seven hexes:

| Colony | Middle up to 1 hex past the border | Up to 2 |
|---|---|---|
| Town laid out by the game (535) | 100% | 100% |
| Town on a random spot, built closely (1,436) | 94% | 100% |
| Town on a random spot, buildings scattered (1,436) | 91% | 100% |
| City on a random spot, scattered (1,275) | 94% | 100% |
| City that has a grand project too, scattered (1,200) | 86% | 100% |

Random spots where a full Town or City could not fit at all were left out. **Not measured:** colonies with a neighbour close by, whose land is theirs, and towns with many roads. Those may have to move a building first.

### The port

- **Everything a station with a Market has:** Trade, fuel, repairs, fitting, a warehouse and jobs. It counts as the system's market, so AI haulers can call it home and a [Space Elevator](living-colonies.md#grand-projects-as-built) works with it.
- **City and warehouse next to each other:** while you are landed, goods move between your city and your warehouse there in either direction, without going through your hold. The Space Elevator keeps its worth: it does this by itself, from anywhere.
- **No workshop and no shipyard.** Stations and the Caravan have those.
- **Who may land, and tax,** work as for stations: everyone or only you, and up to 10%.
- **Landed is docked:** hazards, drones and a Snare can't reach you. A Snare that blocks docking also blocks landing. Drone raids never close the port.
- **Cruisers and capital ships** stay in orbit, and their pilot goes down in a shuttle. They count as docked.

### Visiting ships

- Freighters and liners of the game land and leave all day, more of them at a higher level. They are only drawn, and the server keeps nothing about them.
- **What they bring:** the city grows 25 / 50 / 75% faster, and its people earn 10 / 18 / 25% more in wages. The second is what the planned Market Hall would have given, which is not being built. A full City earns about 200 cr an hour before bonuses, so this is at most about 50 cr more.
- **Visitors avoid trouble.** They stop while a supply is missing or condition is under 50, and come back when it is put right. So the port shows how the city is doing, as its lights do.

### Passengers

- A Spaceport's **Jobs** also lists people who want to go to another Spaceport: settlers, a doctor, a band on tour.
- They take room in the hold, 5 m³ each, and have a time limit. They need no new part or ship.
- **Pay** follows the rates of [haul jobs](markets.md#haul-contracts-between-warehouses) and comes out of the same daily limit that colonies pay each pilot, 5,000 cr since 2 January 2027. So no more credits can come into the game than today.
- Settlers who reach a colony of yours join its people, if it has homes for them.
- **If the ship is lost,** they get away in pods: no pay, and a mark on your delivery record. Nobody dies.

### Colonies run by the game

- Every one that is a Town or a City has a Spaceport, open to all and without tax. So the Towns near the Core have them from the start. Further out they come when pilots keep a Settlement supplied until it grows up, which gives helping one a lasting use: a safe place to land, refuel and trade.
- It takes free land only. A colony without room for seven hexes has none.
- After a [revolt](maintenance.md#after-a-revolt) the port stays, and is open to everyone. When a colony falls into ruin it closes: pilots who are landed take off, and warehouses follow the rule for a market that closes.

## On a phone

1. Select the planet. The card's button says **Land**, if it has a Spaceport you may use.
2. Your ship goes down, and the view changes to the city with the port in the middle. This takes about 2 seconds, and none with calm graphics.
3. Your ship stands on a pad, with other pilots' real ships beside it. Tap one to see whose it is.
4. The tabs are those of a station, so there is nothing new to learn. **Undock** becomes **Take off**.

## Under the hood

- **The port can be a station that the game adds,** tied to its colony, with a Market and no other tiles. Docking, trading, orders, contracts and haulers all go by station ID today. Lists of a pilot's own stations, taking apart and station raids must leave it out.
- **Planets move,** so its place is the planet's place at that moment. Stations stand still today.
- **Data:** the colony gets `port: { hex, level }`. Additions only, so **no new world is needed**. An older app would not know how to land, so server and app are updated together.
- **Everyone who looks at the planet** needs the hulls of landed ships. Send hull and callsign for at most 12 ships.
- **Drawing:** the three models fit the shader of grand projects, `project-models.ts`. Level 3 is drawn, levels 1 and 2 are not. A model costs about as much as a grand project. It has not been tried on a real phone.

## The economy

Measured with 10 scripted pilots for 90 days, four runs each. With ports they built one in a Town as soon as they could, 3 to 6 in a run.

| On average | With ports | Without |
|---|---|---|
| Growth in credits a week, over 28 days | 6.8% (0.2 to 14.4) | 11.4% (5.8 to 19.0) |
| Credits in the game at the end | 187,000 | 166,000 |
| Earned from wages | 159,000 | 206,000 |
| Cities | 1.5 | 3.8 |

Runs of the same rules differ so much that the first two rows show only that ports do not flood the game with credits. The last two are clearer: a pilot who builds a port first reaches City later, so wages are lower for a while. The scripted pilots don't carry passengers or land. The first share their daily limit with haul jobs, so they can't add more than those.

To repeat it, run `simulate-economy 10 90` with and without `no-ports`.

## Risks

| Risk | Answer |
|---|---|
| Nobody builds stations with markets any more | A station is cheaper, needs no Town, and alone has relays, workshops and shipyards |
| More safe docks make the Deep Void tame | Only colonies that pilots keep supplied get there, and the way to them is as dangerous as before |
| Passengers replace hauling | Both share one daily limit |
| Landing each time takes too long | 2 seconds, and a tap skips it |
