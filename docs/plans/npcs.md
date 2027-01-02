# Plan: NPC colonies and relays

[Back to colonisation](colonisation.md). Steps 2, 4 and 6 of phase 6. **Step 2, taking over stations, the [relays](#npc-relays) of step 4 and the [colonies](#npc-colonies), with their growth, are built.** Numbers are proposals, except where marked as decided.

## Goals

1. A new or quiet galaxy has customers, traffic and a first road.
2. Players can always do better than an NPC.
3. When a player leaves for good, others keep the routes and customers they rely on.

## Decisions

Decided by Jack on 2026-12-30:

| Question | Decision |
|---|---|
| What does an NPC take over when a player deletes their account? | **Stations, relays, and colonies with over 100 people.** |
| How common should NPC colonies and relays be? | **Common near the Core, and rarer the further out you go.** A few turn up even in the far reaches. |
| Are they protected? | **Yes, to suit the place they are in.** |

## What players do

- **New pilots** find neighbours: a colony that pays for food, a relay that saves four jumps, and a dock with fuel.
- **Traders** run supplies to colonies nobody else serves. The board at each one shows what it is short of.
- **Explorers** far out see lights on the night side of a planet, and have found one of about 30 colonies in 14,000 systems. It goes on their map, with their name as its finder.
- **Builders** beat an NPC relay on price, or link up one that stands alone.

## Who they are

Four names, so that NPCs feel like someone. They are labels and colours, not factions with rules:

| Name | Runs | Where |
|---|---|---|
| **Cradle Authority** | Colonies and relays | Core and Frontier |
| **Deepway Company** | Relays and their markets | Deep Void |
| **Free Settlers** | Colonies, and everything taken over from players | Everywhere |
| **The Far Lanterns** | Colonies and relays | Outer arms and far reaches |

## How common they are

The map's seed places them, so everyone finds the same ones. Chances are for each system:

| Zone | Systems | With an NPC colony | With an NPC relay |
|---|---|---|---|
| Core | 6 | 2 in 3, about 4 | 1 in 2, about 3 |
| Frontier | 10 | 1 in 2, about 5 | 1 in 3, about 3 |
| Deep Void, near | 28 | 1 in 3, about 9 | 1 in 4, about 7 |
| Deep Void, far | about 580 | 1 in 15, about 39 | 1 in 40, about 15 |
| Outer arms | about 4,400 | 1 in 100, about 44 | 1 in 300, about 15 |
| Far reaches | about 14,000 | 1 in 500, about 28 | 1 in 1,500, about 9 |

That is about 130 colonies and 50 relays. In the three nearest zones the numbers are fixed, not rolled, so no world starts without neighbours.

**Placing them**

- At most one colony to a planet, or one to a region on Large and Giant ones.
- On a comfortable planet if the system has one, on the best free hex by the same rules players see.
- They are placed when the world is made, before any player, so they never appear on top of someone.
- They keep the usual 6 hexes from others and claim borders like players do. In the Core, at least half the planets stay free of them.

## Protection

Decided: every NPC holding can survive where it stands. It follows the system's real hazard, so a stormy region gets more and a calm one less.

| Hazard | Zone | Colony | Station |
|---|---|---|---|
| 0 | Core | None needed | None needed |
| 1 | Frontier | Storm Shield 1, Turret 1 | 1 shield pylon, 1 turret |
| 2 | Deep Void, near | Storm Shield 2, Turret 2 | 1 shield pylon, 2 turrets |
| 3 | Deep Void, far | Storm Shield 3, Turret 3 | 2 shield pylons, 3 turrets |
| 4 | Outer arms | Storm Shield 3 with a Voidglass ward, Turret 3 | 3 shield pylons, 4 turrets, 1 escort |
| 5 | Far reaches | Storm Shield 3 with a Neutronium ward, Turret 3 | 4 shield pylons, 5 turrets, 2 escorts |

- Players can build the same [Storm Shield and wards](living-colonies.md#buildings) for their own colonies.
- Turrets fire at drones near the station, and ships are already safe from hazards while docked, so an NPC station is a real shelter.
- Every design keeps to the rules players build by. The largest, with the reactors it needs, uses 18 of 25 tiles.
- Drones killed by NPC defences pay no bounty and leave no wreck.
- **Raids never hit NPC colonies or stations**, and nothing can destroy them. An NPC colony may ask for help as an ordinary distress call. If nobody comes, nothing happens to it.
- The same defences would be enough for a player's holding in that place, so an NPC shows new pilots what to build.

## NPC colonies

They use the same stages, buildings and supplies as [player colonies](living-colonies.md), with simpler running:

| | Rule |
|---|---|
| **Start** | Core: Town, 800 to 1,400 people. Frontier and near Deep Void: Settlement or Town. Further out: Settlement, 150 to 450. |
| **Need** | They make half of each supply themselves. Pilots can sell them the other half, and up to 7 days of stock. |
| **Supplied** | They grow, up to their stage's limit, and move up a stage after 14 well-supplied days. |
| **Neglected** | They shrink 1% a day, but never below their starting size. |
| **Pay** | 120% of a supply's value, falling to 90% as their store fills. |
| **Sell** | 60 units a day of their main ore at 160% of its value. In the Core and Frontier also life support, food and consumer goods at 200%. |
| **Building goods** | Each asks for one delivery a week, such as 30 plate and 10 circuitry, at 130%. |

- **The limit:** NPC colonies and [simulated traders](markets.md#simulated-traders) together pay each player at most **5,000 cr a day** (2,500 until 2 January 2027, when Jack [doubled it](markets.md#does-hauling-pay)), moving with the [automatic allowance](economy.md#1-cap-the-money-supply). That is new money, so the figure comes from the production plan's shared ledger, and is one number to change. It is a limit for each player, not a shared pot, for the reason the exchange has one: nobody can empty it before others log in.
- What NPCs sell takes credits out of the game. Selling at 200% keeps players the better source.
- Medicine and luxuries are never sold by NPCs, so those must come from players. Towns and Cities buy them on the exchange at 90 to 110% of their value.
- They earn no wages, do no research, and don't count towards anyone's number of colonies. No market order can be placed in their name, so they cannot be used to pass goods between accounts.

**As built so far:** the colonies stand on the ground, with buildings, borders, lights, names and protection. They [trade supplies](#npc-colonies), and those that pilots supply [grow](#growth-as-built). The rest never change, so nothing about them is saved. The seed ranks the systems of each zone and takes the first of them, one colony to a system, on its most comfortable planet with room. The town is laid out by the rules players build by, when the first pilot comes near, in up to 16 ms. Claude's choices:

- **Core has 3, not 4**, as Cradle Prime itself is left free for players.
- **The Free Settlers run those in the Deep Void**, as the Deepway Company is about relays.
- **Wards are left out**, as only ships can use them so far. A Storm Shield of level 3 is the most.
- **They came ahead of trade**, so that a new world has them from its first day and none can land on top of a player.
- **They never stop buying.** They buy whatever a pilot brings, up to the daily limit, and what they pay falls with what that pilot sold that day, not with how full they are. So nobody can fill a colony before others come. Only up to 7 days of it counts as stored.
- **The daily limit also counts towards the exchange's allowance.** The plan wanted it to move with the allowance. This way trade with colonies can never let in more new credits than the exchange already could.
- **They don't sell ore** from the ground. They do [on the exchange](markets.md).
- **Their turrets shoot drones**, and leave a wreck only if a pilot helped.
- In a world that was already played, one keeps 6 hexes from every colony there, or takes the next best place.

In the [simulator](simulator.md), as an upper bound, 10 pilots were given the full 2,500 cr of that time on each day they played, for nothing. Over 4 runs of 30 days, credits grew by between -5 and 1% in the last week, where 4 runs without it gave between 0 and 26%, because the automatic allowance shrank to make up for it. It was 15 to 16% of all new credits, within the 20% this page allows. Real pilots will get less, as they must make and carry the goods.

### Growth, as built

Built on 31 December 2026, in `server/internal/sim/towns.go`, with its numbers under `growth` in `npcs.json`. Jack decided that they grow up to City, only onto free land, that helpers are named as founders and get no credits, and that a deleted player's colony stays with the NPCs. Claude chose the rest:

- **Growth is 4% a day, not 1%.** At 1%, a Town takes four months to fill, and no pilot would see what their deliveries did. A full City uses about 3,800 cr of supplies a day beyond what it makes, which one pilot can sell since the limit is 5,000 cr. A Settlement of 200 becomes a Town in about two weeks, if it never runs out.
- **A stage needs 14 supplied days and 60% of its people.** Waiting for a full colony would stop those that have little free land.
- **Supplied means some of everything.** Half a day without one supply is half a day of shrinking, not a new start: the 14 days are added up.
- **Founders** are up to 5 pilots who brought at least a tenth of the total by worth since the last stage. What a pilot bought from the same colony doesn't count until the server restarts.
- **[Haul jobs](markets.md#jobs-from-npc-colonies)** bring supplies too. They count like supplies that were sold, and the colony they come from loses nothing.
- **A stage is never lost** by shrinking.
- **They step by the clock**, an hour or more at a time and at most two colonies a second, so 130 of them cost next to nothing. Those that changed are saved together, once a minute at most.
- **A revolted colony** follows the same rules, so it loses 1% of its people a day unless someone supplies it, down to half. Won back, it returns as it is by then.
- **A deleted player's colony** closes at 100 people. One of 1,000 takes about 230 days without supplies.

In a test, 38 of 39 colonies that were always supplied became Cities within 240 days, all by the rules players build by.

### Weekly deliveries and map signs, as built

Built on 1 January 2027, in `server/internal/sim/town_works.go`, with its numbers under `works` in `npcs.json`. Claude chose all of it:

- **Two goods a week for something with a name**, such as a school. The seed decides what, and each colony starts its week at its own time. Only what pilots brought is saved.
- **120% of the value, not 130%.** Nothing a colony or station sells may be cheaper than what another pays. It comes out of the daily 5,000 cr, so no new credits come into the game.
- **A full list counts as 3 supplied days.** It can't replace supplies: a stage also needs 60% of its people, and they only come while there is some of everything.
- **Everyone's map shows the colonies** they have visited, in `snapshot.settled`, with what each wants. The filter for colonies short of supplies is not built.
- **Selling ore** came with [the exchange](markets.md): colonies post offers for ore there.

## NPC relays

Each is a station with a relay and a market, so pilots can dock, refuel and repair. From the Deep Void outwards they also have a **mooring** for ships too large to dock, if the ship building plan needs one.

| Zone | Toll at each end |
|---|---|
| Core | Free |
| Frontier | 40 cr |
| Deep Void | 90 cr |
| Outer arms and far reaches | 200 cr |

- Tolls leave the game. Ships already use the cheapest public relay in a system, so a player can undercut an NPC by building beside it.
- Near the Core, their relays join up, since all are within 150 LY. That makes colonies outside the Core possible before you build a relay of your own. Your own relay is still worth having: it is free for you, and it earns.
- From the far Deep Void outwards most stand alone. Joining them up is left to players.
- They follow the same reach of 150 LY, and can be used by anyone.

**As built:** In the economy simulator, 10 pilots hold about 10% more credits after 30 days with these relays than without, which is within the spread between runs. Core relays are free (Claude's choice): a linked jump always uses the relay, and new pilots with 120 cr would pay for jumps their own drive can make. Tolls elsewhere follow the hazard level. Relays came ahead of the new world, because nothing has to move for them. The seed ranks the systems of each zone and takes the first of them, so the numbers never depend on luck. The near Deep Void is the 28 closest systems. A system with a landmark, such as a dead relay, never gets one. Escorts for hazard 4 and 5 and the mooring are left out. All relays show on the map from the start, like those of players.

## When a colony revolts

A neglected colony can throw out its owner and become independent. It then follows the rules on this page. When that happens, what it keeps and how it is won back are in [maintenance, revolt and ruin](maintenance.md#after-a-revolt).

## When a player deletes their account

| Holding | What happens |
|---|---|
| Stations and relays | Free Settlers take them over. They are public, with the NPC toll of their zone and no market tax. |
| Colonies with over 100 people | Free Settlers take them over, with their place, buildings and people. |
| Smaller colonies and outposts | Erased |
| Goods, credits, orders, jobs, crew and AI ships | Erased, including goods stored in stations and colonies |
| A grand project | Stays with its city. Names of others who helped stay, the player's becomes "Former pilot". |
| Part-finished projects | Stay as they are, and anyone may finish them |

- **Nothing may point back to the player.** Each holding gets a new made-up name and an NPC owner. A station keeps its ID, which is only a counter. Names the player typed are dropped, for governors and colonies too.
- **Players must be told.** The deletion screen, the web page and the privacy policy must say that these stay in the galaxy without their name.
- Each is brought up to the protection its hazard needs, for free.
- **They don't pile up.** A colony taken over closes if it shrinks to 100 people, which frees the land. Unlike placed NPC colonies, it has no starting size to protect it. A revolted one is protected at half its size. A station that nobody has docked at, traded at or passed through for 60 days closes too.
- **It can't be used to cheat.** Goods and credits are gone, and an NPC pays each player the same limit however many NPCs there are.

**As built:** as in the table. Stations left ownerless by earlier deletions are handed over when the server starts. Both happen in one function, `releaseHoldingsLocked` in `server/internal/sim/moderation.go`.

## On a phone

- **Map:** a small house for a colony and the usual relay sign, both in a neutral colour. A filter shows "NPC colonies short of supplies" among those you have visited.
- **Dock or orbit:** a card with the name, who runs it, people, and three bars for what it lacks. **Sell all it wants** is one button, and shows the price and what is left of today's limit.
- Prices for places you have visited are shown as you last saw them, with their age.

## Under the hood

- An NPC owner is a fixed id such as `npc:settlers`, not a player record. It can't log in, is not in player lists, and never appears in search.
- **Owner lookups:** about 30 places in the server compare a station's owner with a player or look the owner up. Where money goes to an owner, one function decides: a player is paid, an NPC's share leaves the game. A test walks every payment with an NPC owner.
- Placed NPCs are made from the seed at start-up. Only what changed is saved: people, stores, and who found them.
- All NPC colonies are stepped once a minute, a few each second, so they never add a spike. 130 of them cost less than 130 player colonies, as they have no events or workers.
- The shared station list grows by about 50. Relay links compare every pair, so 250 relays mean about 31,000 pairs each time. That should be remembered until a relay changes.
- Solo makes the same NPCs from the same seed. Account deletion exists only on servers.

## Small steps

**Step 2, NPC owner**

1. The owner id, one payment function, and its tests.
2. Deleted and ownerless stations pass to Free Settlers with names and protection.

**Step 4, with the new world**

3. Placing relays and their stations, tolls, map signs.
4. Escorts at hazards 4 and 5.

**Step 6, NPC colonies**

5. Placing colonies, with their buildings and protection.
6. Buying, selling and the daily limit.
7. Growth, neglect, weekly deliveries.
8. Colonies of deleted players.

## Tests

- 20 different seeds give the numbers in the table within 25%, and the three nearest zones exactly.
- Every NPC holding cancels its system's full hazard.
- After deleting a player, a search of the whole database and every message finds neither their id, their callsign nor any name they typed.
- Creating and deleting 100 accounts adds no credits and leaves no colony under 100 people.
- With no NPC trade for 60 days, every placed colony still stands at its starting size.
- The economy simulator with 3 players shows NPC sales are under 20% of credits created.

## Risks

| Risk | Answer |
|---|---|
| NPCs do the job players should | They pay less than a pilot in need, sell at twice the value, and never sell the top two supplies |
| Relays near the Core come too easily | Tolls make long use dearer than your own relay. Fewer relays is one number to change. |
| Someone knows which colony was a friend's | The place itself can be remembered by those who saw it. The name and every record are gone, and the privacy text says so. |
| Taken-over cities crowd the Core | They close when neglected, and Core land is checked in the monthly economy report |
