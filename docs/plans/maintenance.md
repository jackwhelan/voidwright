# Plan: maintenance, revolt and ruin

[Back to colonisation](colonisation.md). Steps 5, 6, 9 and 10 of phase 6. **Parts, condition, repairs, revolt, ruin and winning back are built**, see [what was built](#what-was-built).

**Decided by Jack, 2026-12-30:** colonies need some sort of maintenance, some of which can be automated. If an owner isn't managing them, they fall into disarray, and then either revolt and become NPC colonies or fall into ruin. The rules and numbers below are proposals. Prices were checked with the production plan's [ledger](ledger.md#expansion).

**Decided by Jack, 2026-12-31:**

- **About 50 days** of neglect before a colony in good order is lost, and about 110 with everything automated, as in [the table](#condition).
- **Warnings in the game now, phone notifications later.** Colonies can be lost before notifications exist. They must work before strangers join.
- **Offline games are the same as online.** Real days count, so a colony can be lost while the game is closed.
- **A colony that revolted can be won back for a while**, "by earning their trust back by running supplies and doing jobs until it rejoins you. but after a longer period its gone for good and npcs own it". Claude suggested 90 days for that. The rules are under [what was built](#what-was-built).

## What was built

On 31 December 2026. Where this differs from the rest of the page, this is right:

- **Condition, its stages, parts and Repair now**, with the numbers below.
- **Only parts and leadership count as neglect.** Going without supplies already makes people leave, and unpaid administration already stops the newest colonies. Counting them twice would hurt more than Jack was asked about.
- **The Hub counts as a level**, so that a bare Camp needs a part now and then.
- **Parts lie in the colony's own store**, and Collect leaves them there. The owner's warehouse in the system is used after that. There is no limit to a stock, as a colony without a governor needs its owner every 14 days anyway. So the Warehouse layer was left out.
- **Deliveries keep 14 days of parts there**, by the same switches as supplies. While the owner is away they go on only if a governor runs the colony.
- **Each colony has its own days**, as there are no provinces yet.
- **Every colony starts with 30 days of parts**, also those from before this was built.
- **Revolt and ruin**, by the table below. A lost colony gets a new id. All of them are saved together as one value of the world, `lost_colonies` (`server/internal/sim/lost.go`).
- **Coming back after a day or more** lifts every colony that is still there to at least 10. Otherwise someone could open the game to a colony at 0.1 and watch it go. Claude's choice.
- **"I'm going away"** puts a free Caretaker in every colony and brings back the former governor, with their trust, on return. It needs Colony Specialisation, like the Caretaker.
- **Winning back** follows Jack's words above, not the settlement in credits first planned. 100 points of trust are needed. The job of the day gives 15 and supplies up to 8 a day, so it takes 5 days at best and about 13 with supplies alone. Every third job is to destroy 5 drones, the others ask for goods worth 1,000 cr and 0.4 cr more for each person. Drones count anywhere outside the Core, as some systems have none. Nothing is paid. All numbers are Claude's, under `care.trust` in `buildings.json`.
- **The limit on colonies near Cradle doesn't stop one from coming back**, as its land is taken already. Another colony of the same pilot on the planet does.
- **Trust never falls**, and a missed job costs nothing. It keeps the strongest protection it had, its own or that of the NPCs.
- **Letting go** also hands over what is stored. There is no way back from it, so no claim on the ruins.
- **Nobody may found within the least distance** of ruins that are kept for their former owner. Otherwise a neighbour could make the claim worthless.
- **There is no separate last event** in disarray. Repair now and Let go are always there and do the same.
- **Ruins can't be searched yet.** That comes with expeditions. The old layout isn't offered as a building plan either.
- **To watch:** falling costs nothing down to 75 and repairs are cheap, so someone who only repairs now and then uses about a quarter of the parts of someone who keeps a stock. That rewards care, but if parts turn out too cheap a use of credits, let Repair cost more.
- **Raid damage, Caretaker Systems and the reserve fund** wait for their own steps.

## What players do, and why it is fun

A big empire has to be held together. You decide what to automate, how long it can run without you, and which far colony is no longer worth it. Building that machine is the game for rich pilots. For someone with one small colony it is a box of parts every few weeks.

Decline is slow and visible, and it can make good stories: a city that threw you out, or the ruins of somebody's first town.

## The promises

1. **Two weeks away never lose a colony**, whatever state things were in when you left, even after 3 raids.
2. **A colony in good order lasts at least 50 days**, with nothing automated at all. The one exception is a [Tycoon](governors.md), who earns more and can lose a colony after 23 days. The game says so before you choose one.
3. **You see it coming.** Empire always shows how many days your colonies can run without you.
4. **No debt, and nobody dies.** People move away or choose their own government.
5. **Raids play no part.** They never touch condition, morale, supplies or the reserve of parts, and cannot push a colony towards revolt or ruin. Neglect in turn doesn't lower defence points, which [wane by themselves](late-game.md#raids-as-built). The two slowdowns don't multiply: [the worse one applies](living-colonies.md#defence-and-damage), never below half.

## What keeps going while you are away

| | While you play, and for 8 hours after | After that |
|---|---|---|
| Mines, farms, factories, growth, wages, upkeep in credits | Running | **Paused, as today** |
| Supplies | Used | Not used. People live quietly on what they grow themselves. |
| Events, raid repairs, coolant for station defences | Running | Paused |
| **Maintenance parts** | Used | **Still used**, day and night |
| **The leadership clock** | Reset whenever you play | **Running** |

So holdings still pause after 8 hours. Only maintenance runs on real time. Outposts and stations have no people, so nothing on this page applies to them.

## What a colony needs

| Need | Rule |
|---|---|
| **Parts** | 1 [maintenance part](production.md#maintenance-parts) a day for every 40 building levels |
| **Basics** | Life support, and food from Settlement on, while it is running. Being without for 3 days counts as neglect. Consumer goods, medicine and luxuries never do. |
| **Leadership** | The owner plays at least once in a while. Without a governor, logging in and flying is enough. A [governor](governors.md) wants a short council for the whole province now and then: every 2, 7 or 30 days, by type. |
| **Administration** | From the third colony on, [a cost in credits](expansion.md#what-each-further-colony-costs). If it isn't paid, there is no debt, but the newest colony counts as neglected until it is. |

| | Levels | Parts a day | A 14-day stock |
|---|---|---|---|
| Camp | 4 | 1 every 10 days | 2 |
| Settlement | 10 | 1 every 4 days | 4 |
| Town | 40 | 1 | 14 |
| City | 108 | 2.7 | 38 |
| Six cities | 648 | 16 | 227 |

Parts are kept in the colony's own reserve, apart from other goods. Raid repairs never use it. A new first colony comes with 30 days of parts.

## What can be automated

**Three layers.** Each takes more of the work away:

| Layer | What it does | Runs without you for |
|---|---|---|
| **Nothing** | You bring parts yourself. The reserve holds 14 days. | 14 days |
| **Stocks** | A Warehouse adds 7, 16 or 31 days of reserve, by level. A repeat order buys parts. A Factory makes them for its own colony, and for its province. | 14 days of leadership |
| **A Steward** | The first [governor](governors.md): fills every reserve in the province, buys within your spending limit, answers events | 30 days |
| **A Caretaker** (Colony Specialisation, Planetary 3) | The same, needing less of you and earning 25% less | 45 days |
| **Caretaker Systems** (new, Planetary 4, needs Colony Specialisation and a relic) | 25% fewer parts, Caretakers who last longer, and governors who can use a **reserve fund** of credits while you are gone | 60 days |

- The colony starts to decline when either its parts or its leadership runs out, whichever comes first.
- The reserve fund is credits that you put aside. Governors may spend only that while you are away. What is left is always yours.
- With all layers in place, the daily work for twenty colonies is to look at one number.

## Condition

Every colony has a **condition** from 0 to 100, shown as one bar.

- **All needs met:** it rises 10 a day.
- **Any need missing:** it falls **2 a day**, or 5 under a Tycoon. Missing two or three things is no worse than missing one.
- The capital of a province falls at half that speed, so it goes last.
- **Repair now** spends parts to raise it at once: one day's parts for each 10 points. Even from 0 it is never more than 10 days of parts.

| Stage | Condition | What changes | What everyone sees |
|---|---|---|---|
| **In order** | 75–100 | Nothing | Clean streets, all lights on |
| **Worn** | 50–74 | Output and wages 10% lower | Some lights flicker, dust on the roads |
| **Neglected** | 25–49 | 25% lower, no growth, no stage change | Dark districts seen from orbit, rubbish, broken roofs |
| **Disarray** | 1–24 | Half output, no wages. Crowds in the streets. A last event offers a way out. | Fires, barricades, a warning on the map |
| **Lost** | 0 | Revolt or collapse | A new flag, or ruins |

**How long it takes** for a colony left in good order with a full reserve:

| Set-up | Starts to decline | Disarray | Lost |
|---|---|---|---|
| Reserve empty, nobody in charge | Day 0 | Day 38 | Day 50 |
| Nothing automated, reserve full | Day 14 | Day 52 | Day 64 |
| **Tycoon** | **Day 3** | **Day 18** | **Day 23** |
| Steward | Day 30 | Day 68 | Day 80 |
| Caretaker | Day 45 | Day 83 | Day 95 |
| Caretaker, with Caretaker Systems | Day 60 | Day 98 | Day 110 |

The governor rows assume that parts last as long, from the reserve or bought by the governor.

**The two-week promise** is a rule of its own: condition cannot reach 0 in the first 14 days of an absence. A colony that was already in disarray waits at 1.

**Large empires fall apart slowly.** At most one colony is lost every 3 days, the smallest first. Someone with twenty colonies who comes back late still finds most of them.

**It also happens to people who play.** A pilot who founds more than they can supply sees the furthest ones decline. That is the natural limit on expansion, along with the price.

## Revolt or collapse

| People | What happens |
|---|---|
| 100 or fewer | It **collapses** |
| 101 to 500 | It **revolts** if a relay joins it to Cradle, because it can trade for what it needs, or if a Tycoon ran it. Otherwise it **collapses**. |
| Over 500 | It **revolts** |

There is no dice roll. The colony sheet says which one it would be from the moment it is founded.

**The last event**, in disarray, gives a pilot who is there a way out: pay for repairs, promise a new governor and win 10 days, or **let it go**. Letting go is always possible, for any colony, at any time. It becomes an NPC colony at once and hands back half of the goods its buildings cost. That is the clean way to shrink an empire.

## After a revolt

The colony becomes an **independent colony**, run by Free Settlers under a new made-up name.

| | |
|---|---|
| **It keeps** | Land, buildings, people, stage, speciality, ore, supplies and its grand project |
| **The owner keeps** | Everything elsewhere: ship, credits, warehouse goods, reserve fund, crew and research |
| **The owner loses** | The colony and what was stored in it |

- It then follows every rule for [NPC colonies](npcs.md#npc-colonies): it buys supplies, can be docked at, and gets protection to suit its hazard. It is no longer raided.
- Its starting size, below which it never shrinks, is half of what it had.
- "Founded by" and the pilot's name stay on it, as part of its history, until that account is deleted.
- It no longer counts towards the owner's number of colonies, so the next one costs less.

**Winning it back.** Only the former owner can, within **90 days**, by earning its trust with supplies and a job each day. See [what was built](#what-was-built). It then returns, at condition 50, with whatever it has become.

There is no fighting, as only drones attack colonies. After that it stays independent. Nobody else can take it over in this phase.

## After a collapse

People leave for the nearest NPC colony, and **ruins** stay on the ground:

| When | What the ruins are |
|---|---|
| **First 30 days** | Only the former owner can found there again, at half the usual price, with the old layout ready as a building plan. The other land around it is free at once. |
| **Up to 90 days** | Anyone can found there. The ruins are also a **place to explore**: a rover or an expedition can search each building once. |
| **After 90 days** | The buildings are gone. An overgrown outline stays on the map for good, with its name and dates. Some have an [old mine](expeditions.md#underground) underneath. |

- All searches together find at most a quarter of the goods the buildings cost, and never credits, relics or data. So nobody gains by building something to ruin it.
- Ruins are not raided and need nothing.
- Names typed by a player follow the same rules here as on living colonies, and go when the account is deleted.

## Coming back

The first screen after a long absence tells it plainly: "You were away 41 days. 9 colonies are fine, 3 are worn, 1 is neglected." One button, **Repair all**, shows the parts it takes, what you have and what is missing. If there are not enough, it starts with the largest colonies.

Someone who comes back after losing everything still has their ship, goods, credits and research, a right to win back what revolted, and the price of a first colony.

## Warnings

| When | Where |
|---|---|
| Always | "Your colonies can run 34 days without you", at the top of Empire and on the way out |
| 7 days of parts left | "Needs you" list |
| Each new stage | Event log and map mark |
| 7 days before disarray, and 7 days before a loss | [A notification](notifications.md) in the phone app, if the player agreed (built). The game keeps no email addresses. |

## On a phone

- One bar for each colony, one number of days for each province.
- Tapping the number shows what runs out first and one button that fixes it: "Add 12 parts", "Hire a governor".
- Nothing here ever asks for more than one tap for a province.

## Solo

The same as online, as Jack decided. The time since the last save counts, up to a year, in case a device has a wrong clock.

## Goods and credits

| Use | Amount |
|---|---|
| Upkeep of a colony | 1 maintenance part a real day for each 40 building levels, on top of credit upkeep and supplies |
| A full city, a day | 2.7 parts. At Cradle's 210 cr that is about 570 cr, or 280 cr of ore when made yourself. Half as many again under a Tycoon. |
| Repair from 0 | 10 days of parts, 27 for a city |
| Winning back | About 4 days of supplies and parts, and 3 or 4 loads of goods. For a full city about 40,000 cr of goods, for a small town 5,000 |
| Founding again on your own ruins | Half the founding price |
| Letting go | Half of the building goods come back, no credits |
| Reserve fund | Credits set aside, spent only on parts |

The production plan checked these. One city can still pay for its own parts in a good case, and [several cities](living-colonies.md#what-a-city-does-to-the-money-supply) take credits out. Parts are also the steady demand that Factories work for.

## Under the hood

- Condition is worked out from times, not counted every second: when parts run out, when the owner last played, what it was then. A colony nobody looks at costs nothing until its next change, which waits in a list sorted by time.
- New fields for each colony: condition and when it was worked out, parts, and what it would become. New tables: `ruins`, and for revolted colonies the former owner in `npc_state`.
- Revolt uses the same function as [taking over from a deleted player](npcs.md#when-a-player-deletes-their-account), except that the founder stays on record until the account is deleted.
- If the server itself was down, the time does not count. An operator can also stop the clocks for everyone.
- Commands still to come: `SET_RESERVE_FUND`, `SEARCH_RUIN`.

## Small steps

1. **Step 5:** parts, condition, the first three stages, days shown in Empire. (Done)
2. **Step 6:** disarray, revolt, ruins as an outline, winning back, letting go. (Done) Jack decided that this goes live with warnings in the game only. Phone notifications follow before strangers join.
3. **Step 9:** ruins as places to explore. Until then a collapsed colony leaves only its outline.
4. **Step 10:** Caretaker Systems and the reserve fund.

## Tests

- For every mix of stock, governor and research, the day of each stage matches the table, worked out in one go or day by day.
- An absence of 14 days never loses a colony, from any starting state, with 3 raids.
- No raid changes condition, morale, supplies or the reserve of parts, and no stage of neglect changes defence points.
- A colony that is both damaged and neglected never works below half.
- Building, letting go, collapsing and searching ruins never returns more goods than were spent, with one account or several.
- A pilot with 20 automated colonies, playing 10 minutes every third day, stays in order for 90 days.
- After a player is deleted, no revolted colony or ruin holds their name or id.

## Risks

| Risk | Answer |
|---|---|
| It feels like a punishment for having a life | Two weeks never lose a colony, "I'm going away" gives 45 days or more, and one tap repairs everything |
| A daily chore | Parts are bought and made by themselves. The one number to watch counts days, not hours. |
| Losing a city makes someone quit | Warnings a week ahead, 50 days at least, and a year to win it back |
| Too many independent colonies | They count in the economy report. Those that shrink to 100 people close, as in the NPC plan. |
