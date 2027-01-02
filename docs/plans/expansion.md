# Plan: expanding without a limit

[Back to colonisation](colonisation.md). Part of steps 4 to 10 of phase 6. **Built: [what each further colony costs](#what-each-further-colony-costs)**, and the limits under [room for everyone](#room-for-everyone). The rest is not.

**From Jack, 2026-12-30:** wealth should go into further expansion, and there is near endless space for it. **Proposed from that:** no fixed limit of 6 colonies. Each further colony costs more to found and keep than the last, and more with distance. [The prices](#what-each-further-colony-costs) come from the production plan's [shared ledger](ledger.md#expansion), which checked them with the simulator.

## What players do

An empire grows outwards in rings. You found a colony where a new ore, a rare world or a road junction makes it worth the price. You join it to the others by relay, and colonies near each other become a province that mostly runs itself. There is always one more place worth having, and each is a bigger project than the last.

## What each further colony costs

Two costs rise with the number of colonies you hold:

1. **Founding.** 3,800 cr for the first, and 15% more for each colony you already have.
2. **Administration.** The first two are free. The third costs 30 cr an hour, the fourth 60, and so on, up to 180 for the eighth and every one after. It runs while you play and for 8 hours after, and follows the [automatic allowance](economy.md#1-cap-the-money-supply).

| Colonies | Founding the last one | All of them | Administration, a 10-hour day |
|---|---|---|---|
| 1 | 3,800 cr | 3,800 | – |
| 2 | 4,400 | 8,200 | – |
| 3 | 5,000 | 13,200 | 300 |
| 6 | 7,600 | 33,300 | 3,000 |
| 12 | 17,700 | 110,000 | 13,500 |
| 20 | 54,100 | 389,000 | 27,900 |

- **Distance** multiplies both by 1 + light years from Cradle / 1,000: 1.35 where the outer arms begin, 3 at the rim.
- **Building them up comes on top:** 57,000 cr for a town and 235,000 for a city.
- **How far that goes:** a pilot who plays about 2 hours a day can hold roughly 12 to 20.
- **Each colony past the sixth digs half as much ore**, so an empire doesn't flood the market. What it offers instead is below.
- **Unpaid administration is no debt.** It counts as one missing need of the newest colony, under the [maintenance rules](maintenance.md#what-a-colony-needs).
- **Fewer colonies cost less at once:** one that is lost or let go no longer counts.
- Cryo-Catalytic Refining and Precursor Slipstream Matrix each take 15% off administration.
- Before you confirm, the founding screen shows the price, the new administration for all your colonies, and whether this one digs at half.

Stations and relays are counted apart, with [their own costs](ledger.md#expansion).

### Why found a seventh?

Digging alone would make a seventh colony a poorer copy of the first. Everything else works in full, so later colonies are for other jobs:

- **Food, research data, components and wages** are never halved. A farm world, a lab world or a factory world is worth as much as the twelfth colony as it was as the first.
- **A new ore.** Half a mine of something you have none of is worth more than a full one of what you already dig.
- **A stronger province.** Each different speciality adds morale to every colony in it, and a new capital opens a new region.
- **Places that exist once:** rare worlds, landmarks, being first in a zone, the Last Lighthouse. None of them depends on ore.
- **Reach.** A far colony is where you repair, refuel and set out from, and its relay carries other pilots who pay tolls.

The founding screen suggests jobs that fit the planet, so nobody builds a seventh mining city by mistake. If testers still stop at six, the first thing to try is leaving **rare ore** out of the halving. An ordinary city digs only 8,100 cr of it a day.

**How it was built** (Claude's choices): until there is [maintenance](maintenance.md), whoever cannot pay has everything beyond their first two colonies and first two outposts stopped, without debt. Outposts after the first two cost their 60 cr an hour at the same time. Colonies that pilots had before, in places that are now full, stay.

## Room for everyone

Counted on today's map:

| Zone | Planets | Comfortable ones |
|---|---|---|
| Core | 21 | 11 |
| Frontier | 32 | 15 |
| Deep Void to 60 LY | 215 or so | about 34 |
| Deep Void, far | about 4,300 | |
| Outer arms | about 15,200 | |
| Far reaches | about 43,400 | |

There are 63,000 planets, so space runs out only near Cradle, where everyone starts.

**Good planets stay open for new players:**

- A pilot may have at most **2 colonies within 60 LY** of Cradle, and only **1 of them in the Core or Frontier**. There is no limit further out.
- On every Core and Frontier planet, **half the land is kept for first colonies** (built). Once colonies have taken the other half, only a pilot without a colony can found there, and the planet screen says so. Land counts as taken where no second Hub fits.
- NPC colonies leave at least half the Core's planets free, as in [their plan](npcs.md#how-common-they-are).
- The economy report says how many colonies are in the Core and Frontier (built). When less than a quarter of the kept land is free, the operator should be able to extend it to the next clusters with one setting (not built).
- A **first colony always costs the same**, however rich or crowded the galaxy is.

## What each step outwards offers

The same colony further away would only be a dearer copy. Each zone therefore adds something that the last didn't have:

| Zone | What is new for a colony | What it asks of you |
|---|---|---|
| **Core** | Safe, cheap, close to buyers | Nothing |
| **Frontier** | Helion-3, Titanite and Cobalt mines | Storm Shield 1, a relay |
| **Deep Void, near** | The first rare ores and living worlds: biosamples | Storm Shield 2 |
| **Deep Void, far** | Regions with a character, Large and Giant planets with nobody on them, landmarks to race for | Storm Shield 3, a chain of relays |
| **Outer arms** | More rare ore, Precursor worlds in ruin regions | A Voidglass ward |
| **Far reaches** | The most rare worlds in reach of one province | A Neutronium ward |
| **The rim** | One of a kind: a colony there can build the **Last Lighthouse**, a grand project that shows on everyone's map | A real expedition |

**The character of a region changes its colonies**, so two provinces at the same distance differ:

| Region | For colonies |
|---|---|
| Rich veins | Deposits are one size larger |
| Drone-held | Raids are one level stronger, and Turrets make 1 Combat Data an hour |
| Ruins | Labs make Precursor Data, and halls lie [underground](expeditions.md#underground) more often |
| Stormy | One more hazard level, and Generators give half as much again |
| Calm | One hazard level less, morale +5 |
| Quiet | Population grows a quarter faster |

**First in a zone.** A pilot's first colony in each zone brings a permanent reward that is not credits: a building style, a colour for their city lights, and one new grand project to choose from.

## Provinces

> Replaced by [one governor for several colonies](what-is-left.md#one-governor-several-colonies), which does most of this with less to learn.

A **province** is a City or Town chosen as capital, with every colony of yours within 150 LY that is joined to it by relays. You need one from the third colony on, and the game suggests it.

- **One store of supplies.** Colonies in a province share food and supplies by themselves, carried by your AI haulers. You keep one stock level for the province, not for each colony.
- **One [governor](governors.md)** runs the province, and one short council covers all its colonies.
- **Variety pays.** Each different speciality in a province adds 2 morale everywhere in it, up to 10. That rewards colonies that differ, not copies of the best one.
- A capital can be moved once a week. A colony too far from any capital runs alone.

## Many colonies on a phone

The aim: **twenty colonies take no more time a day than three**, unless you choose Tycoons and the extra margin that comes with them. About 5 minutes covers everything that needs you.

| Tool | What it does |
|---|---|
| **Days without you** | One number for each province: how long its [maintenance](maintenance.md) lasts if you stop playing now |
| **Needs you** | One list for the whole empire, most urgent first, at most 5 lines. Everything else is handled or can wait. |
| **Event budget** | At most **3 events a day** reach you, however many colonies you have. In a province, [councils](governors.md#councils) take the place of events. You get the ones with the most at stake. |
| **While you were away** | One screen at login: what was made, used, sold and lost, by province, and what changed stage |
| **Provinces** | Empire shows provinces as cards: people, stock in days, ore waiting, defence against the worst raid. Tap one for its colonies. |
| **Building plans** | Save a colony's layout as a plan. Another colony builds it step by step as credits and goods allow, fitting it to its own ground. Three ready plans come with the game: mining, farming and city. |
| **Orders for all** | Set repair, stock levels, prices and event answers for a province or everywhere at once |
| **Spending limit** | Governors stop at a daily amount that you set. It starts at zero, so nothing is spent without your word. |

**Who does the routine**

| Colonies | Who |
|---|---|
| 1 to 2 | You. It is the game, and there is little of it. |
| 3 to 5 | A Steward for the province. This needs no research. |
| 6 and more | Colony Specialisation adds two more [types of governor](governors.md): one who earns more and wants you often, and one who earns less and hardly needs you. All of them build from plans, move workers and choose repairs. |

What stays yours at any size: founding, choosing plans and specialities, stage changes, grand projects and flying to a raid.

**Notifications** come from the launch plan. Only [warnings of neglect](maintenance.md#warnings) need them.

## When an owner stops playing

Decided by Jack: neglected colonies fall into disarray, then revolt or fall into ruin. The rules are in [maintenance, revolt and ruin](maintenance.md). In short: two weeks away never lose a colony, one in good order lasts at least 50 days unless a Tycoon runs it, and governors and stocks stretch that to 110. That also keeps good land from filling with colonies nobody runs.

## How much the server can carry

Measured with today's rules on this development machine: **1,000 colonies take 0.6 ms for each second of game time, and 5,000 take 4.6 ms.** A step has 50 ms, and there are 20 steps a second. Buildings and supplies are guessed to cost five times as much.

| | Limit | Why |
|---|---|---|
| Colonies that are running, whole server | **20,000** | About 100 ms of work a second, spread over 20 steps: 5 ms each |
| Colonies in all, paused ones included | 100,000 | About 400 MB in memory. Paused ones cost almost no time. |
| Holdings of one pilot | **100** colonies and 100 outposts | A safety limit, not a goal. Costs should stop a pilot well before it. |
| 200 active pilots with 20 colonies each | 4,000 | Well inside |

What has to change to get there:

- **Spread the work (required).** All colonies are worked out in the same step today. At 20,000 that would be about 92 ms at once, more than the whole 50 ms step. Each colony gets one of the second's 20 steps, chosen from its id, so 1,000 run in each step and take about 5 ms. NPC colonies follow the same rule.
- **Send only changes (required).** Every full update holds all of a pilot's outposts at about 580 bytes each, so 50 of them are 29 KB. The new version sends one line for each colony at login, then only the lines that changed, at most once a second. Details are sent only for the colony that is open.
- **Look up by place.** Finding who lives on a planet goes through every outpost of every player today. The new table needs an index by planet.
- **Paused colonies sleep.** After 8 hours without their owner only [maintenance](maintenance.md#under-the-hood) goes on, and that is worked out from times, not every second.

These limits are single settings. The load test in the launch plan should use 20,000 running colonies and 200 pilots.

## What changes in the rules built today

- The limit of 2, and the two projects that add 2 each (Cryo-Catalytic Refining and Precursor Slipstream Matrix). Instead of places, each takes 15% off administration.
- Founding outside the Core still needs a relay link to Cradle. Roads become the backbone of expansion, and a reason to use other pilots' relays.

## Small steps

| Step of phase 6 | Adds |
|---|---|
| 1. Groundwork | Index by planet, work spread over steps, one line for each colony |
| 4. New world | Rising costs instead of the limit, land kept for new pilots, what regions change |
| 5. Supplies | "Needs you", "While you were away", orders for all |
| 6. NPC colonies | Disarray, revolt and winning back |
| 10. Governors | Provinces, province governors, building plans. **The event budget and basic orders come with step 5**, because they are needed as soon as someone has three colonies. |

## Tests

- Founding and administration match the table for 1 to 100 colonies, at any distance, in solo and on the server.
- A pilot who can't pay administration never goes below zero, and only the newest colony loses condition.
- A scripted pilot with 20 colonies gets at most 3 events a day and 5 lines in "Needs you", and loses nothing by answering only those.
- 5 testers run 10 colonies on a phone in under 5 minutes a day.
- With 500 scripted pilots founding as fast as they can, a new pilot still finds a first site in the Core or Frontier.
- With 20,000 running colonies, colony work takes under 8 ms in the slowest step, and the whole step stays under 50 ms.
- No step has more than 10% above its share of the colonies, also after many are founded and closed.
- A pilot with 100 colonies gets under 10 KB at login for them, and under 1 KB a second after that.

## Risks

| Risk | Answer |
|---|---|
| The rich own everything | Further colonies cost more, land near Cradle is kept, and there are 63,000 planets |
| Large empires become a spreadsheet | The event budget, provinces and plans. If testers skip "Needs you", it is too long. |
| Governors play the game for you | They keep things running. They never found, choose or fight. |
| Several accounts to get around the 60 LY rule | Kept land is small and only helps a first colony. The launch plan's checks on linked accounts apply. |
| Colonies nobody runs fill good land | They [decline](maintenance.md) and free it or serve others |
