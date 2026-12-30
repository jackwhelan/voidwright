# Plan: the ledger, where credits come from and go

[Back to the economy](economy.md). The shared yardstick that the other plans price against. **Nothing here is built** unless marked. Numbers marked *simulated* come from a test copy of the economy simulator. The rest are estimates.

## Decided, proposed, open

| Status | What |
|---|---|
| **Decided by Jack** | Insurance pays 60%. Players need no warning of changes while the game is in development. AI fleets have a limit and running costs. |
| **Open, waiting for Jack** | Two questions: whether to build [public works](#public-works), and whether [outposts cost upkeep](#running-costs) after the first two. This plan assumes yes to both. Without public works the growth target is out of reach until big ships and cities exist. |
| **Proposed** | Everything else on this page |

## What a pilot can earn

**The exchange sets income, not mining.** It buys up to 24,000 cr from each pilot and refills by 6,000 an hour, also while they are away. A Kestrel can dig far more than that. So income depends on days played more than on hours:

| Play a day | Normal limit (100%) | Lowest limit (50%, on servers only) |
|---|---|---|
| 20 minutes | 26,000 cr | 13,000 cr |
| 1 hour | 30,000 cr | 15,000 cr |
| 2 hours | 36,000 cr | 18,000 cr |

Over 180 hours at 2 hours a day, that is 1.6 to 3.2 million cr. Solo always has the normal limit.

For a pilot who plays 2 hours a day, *simulated* with one pilot and the costs on this page:

| Stage | Takes | Earned an hour | Spent an hour |
|---|---|---|---|
| Start to a tier II drive | 0.8 h | 13,300 cr | 11,100 cr |
| Rest of the shop gear | 0.5 h | 16,600 | 20,100 |
| To a Meridian | 10.7 h | 13,700 | 12,000 |
| To a tier III drive | 2 h | 7,700 | 8,000 |
| The rest of tier III | 10 h | 16,200 | 16,000 |
| Big ships | 156 h | 14,300 | 12,800 |

**Ore an hour**

| Source | Common | Uncommon | Rare | Very rare |
|---|---|---|---|---|
| By hand, Kestrel with laser II or III, while veins last | 7,300 or 13,000 | the same, but a vein holds 30–48 | a vein holds 20–35 | a vein holds 8–15 |
| AI miner | 160 | 120 | 80, soon limited by the deposit | Never |
| Outpost, main ore, level 1 | 153 | 60 (153 today) | 15 (153 today) | Never |

Outposts dig every ore equally fast today, so one on Thorium is worth 26 times one on Ferrite. The new rates follow rarity, like the mines of [colonies](colonisation.md).

## Money coming in

| Source | At the normal limit | Follows the automatic allowance |
|---|---|---|
| Exchange (built) | 26,000 to 36,000 cr a day | Yes |
| Colony wages | **4 cr** an hour for each 100 people, 7 today | Yes |
| NPC colonies and [simulated traders](markets.md#simulated-traders), one shared pot | **2,500 cr** a day for each pilot | Yes |
| Raids | One paid raid a day, 300 to 1,800 cr. About 400 a day on average. | No |
| Bounties and distress calls (built) | At most 700 cr a day, and 300 to 1,000 a call | No |

The rule: colony wages after upkeep and the NPC pot together stay **under a quarter** of what the exchange pays.

## Running costs

| Cost | Proposed | Today |
|---|---|---|
| **AI ship** | 60 cr an hour, and 1 [maintenance part](wear-and-wards.md#ai-ships) for every 4 hours of work | 150 cr an hour |
| **Outpost** | The first two free, then 60 cr an hour each. Unpaid ones pause, without debt. | Free, without any limit |
| **Colony** | 1 cr an hour for each building level, 40 for a governor, as in the colony plan. Your first colony always pays 100%, the second 115%, the third 130%, up to 175% for the sixth. It never takes more than that colony's wages, and follows the allowance like them. | None |
| **Station** | No credits. Outside the Core each shield pylon and turret uses 1 coolant every 4 hours. Without it they work at half strength. | None |
| **Big ships** | Fuel and wages as in the ship plan | – |

All of them run while you play and for 8 hours after, like the things they pay for.

- **Why AI ships get cheaper.** 12 of them cost 18,000 cr a day, which is all the exchange pays a 2-hour pilot at the lowest limit. With 60 cr and all parts bought at Cradle, they cost about 13,500. With parts you make, about 7,500.
- **Why outposts get dearer.** Scripted builders own 15 to 20 of them and end up richest.
- **Nothing is charged twice.** A colony pays only its own upkeep. It never pays the outpost fee, and does not use up one of the two free outposts.

### Is a city worth building?

**Yes, for what it makes, not for its wages.** A full city earns 200 to 310 cr an hour against 148 of upkeep.

| Finished cities | Left each 10-hour day at the normal limit, before market fees |
|---|---|
| 1 | 520 to 1,620 cr |
| 6 | 900 to 6,400 cr, where the other plans first had 11,000 to 23,000 |

On wages alone, one city needs 160 days to 2 years to return the 235,000 cr spent on it. Its goods are another matter. Worked out from the mine rates of the colony plan, for a city with eight level 3 mines on deposits of size 2:

| Mines | A 10-hour day | Ore value |
|---|---|---|
| 2 on rare ore | 350 units | 68,000 cr |
| 3 on uncommon ore | 1,980 | 113,000 |
| 3 on common ore | 5,280 | 69,000 |
| **Together** | | **about 250,000 cr** |

- The exchange will not turn that into credits, because of its limit. It feeds ships, cities and other pilots: such a city digs the ore value of a frigate in a morning, and of a flagship in about 8 days.
- Its Factory is your own workshop, so jobs there pay the half fee.
- So the wage can stay low. The danger is the other way: **the colony plan should check that a city's rare ore does not make mining and trading pointless.** Storage and hauling limit it, and this has not been simulated.
- If players still feel a city does not pay, raise wages from 4 to 5 cr. One city then leaves 1,020 to 2,400 cr a day, and six leave up to 11,000. That is over the limit of a quarter of the exchange, so extra colonies would then have to cost 25% more each instead of 15%.

## Prices for making things

- **The job fee stays 5% of the value at each step**, and is **2.5% at a station you own**. That is one rule for everyone and a reason to build a factory. It replaces the special 3% for big ships.
- **The final hull of a class 3 ship or larger has no fee.** Its components do.

Worked out from the recipes, with one ship of each class from 3 to 6 (Halberd, Rampart, Monolith, Leviathan):

| | Ore value | Fees at 5% | Fees at your own station |
|---|---|---|---|
| Components of the four hulls | 2,875,000 cr | 427,000 cr | 214,000 cr |
| Their parts, heavy ones moved from ship to ship | 629,000 | 122,000 | 61,000 |
| **Total** | **3,504,000** | **549,000** | **275,000** |

The two other plans had 590,000 and 785,000. The gap is mostly a fee on the final hull (about 145,000 cr) and how many parts are bought. These totals use the ship plan's newer recipes, with Neutronium in the hulls instead of the armour belts.

## Can a lone pilot afford the flagship?

| | Credits |
|---|---|
| To a full set of tier III: research, gear, fuel, AI ships | about 295,000 |
| Great Yards research | 894,000 |
| Deep Wards, Siege Shielding, Slipstream | 135,000 |
| Fees, at your own station | 275,000 |
| Dry Dock, Great Slip, crew | about 120,000 |
| Big ship fuel and wages, by the ship plan | 104,000 |
| Six AI ships and wear, for 90 days | about 520,000 |
| **Total** | **about 2,340,000** |

That is more than the 1.6 million cr at the lowest limit, and well under the 3.2 million at the normal one. It works because the limit follows the money: a pilot who spends pushes it up again. Someone stuck at the lowest limit has to skip a ship or run fewer AI ships.

*Simulated*, one pilot, 90 days at 2 hours a day, with these costs taken from their wallet:

| Paid for | Frigate | Cruiser | Capital ship | Flagship |
|---|---|---|---|---|
| After | 28 h | 48 h | 94 h | **146 h** |
| Target | 40 h | 65 h | 110 h | 180 h |

Only credits were counted. Ore, data, relics and building time take the rest of the time up to the target, which is as it should be.

## Public works

*Open: Jack is asked whether to build this.*

**What it is.** Each Monday the server starts one project at Cradle, such as "Relight the Vela beacon" or "Refit the rescue fleet". Everyone can give credits and goods to it, from any market. It gives pilots who own everything a reason to go on, and new pilots a way to matter: 20 plate counts.

| Rule | Proposal |
|---|---|
| Size | 15% of the credits active pilots hold, half in credits and half in goods that many can make, such as plate, frames and circuitry |
| Choice | On Friday, pilots vote for one of three |
| Finished | A bonus for everyone for a week: 20% cheaper station fuel, 5% faster research, or longer pings. Never more income. |
| Half finished | Half the bonus. There is no penalty. |
| Credit | Every name is listed in the order they joined, without amounts, so nobody can buy first place. The thing itself shows at Cradle for good. |
| Limits | At least 50 cr or one item. Nothing can be taken back. |
| Solo | The same, sized to 15% of your own credits, a new one when the last is done |

**On a phone:** one card at the top of the Empire summary, with the picture, two bars, the days left and **Give**. Give offers what you hold spare, never relics, data or fitted parts.

## The growth target

**Under 5% a week is still the target, measured better.** Two problems showed up:

1. **It punishes a young server.** Pilots who hold 30,000 cr each trip the 5% limit simply by saving for their next project. The selling limit then falls to half by day 12.
2. **Weeks swing.** A captain saves 200,000 cr and spends it in a day.

Changes:

- **A floor:** while active pilots hold under **60,000 cr** on average, the selling limit does not tighten. It climbs back to normal by 10 points a day.
- **Measure over four weeks:** the report shows growth a week, averaged over the last 28 days. The daily rule keeps using 7 days.

*Simulated*, credits held by each pilot, averaged by week:

| | Pilots, days | First full weeks | Last weeks | Growth, last week |
|---|---|---|---|---|
| Today's rules | 10, 60 | 33,000 | 205,000 | 19% |
| Upkeep, wear and the floor, no ships yet | 5, 60 | 63,000 | 258,000 | 13% |
| The same, and everyone gives to public works | 5, 60 | 57,000 | 114,000 | **3%** |
| Everything, with big ships and NPC buying | 10, 60 | 62,000 | 86,000 to 130,000, up and down | 92%, just before a big purchase |

- **The target is met only in the third row**, and there every pilot gives about a third of their spare credits a week. Real pilots will give less, so this is the best case.
- With ships the total swings between 86,000 and 130,000 in the last four weeks. Whether it settles needs a longer run once ships exist.
- 20 pilots for 60 days have not been tried.
- In these runs the new costs were simply taken from wallets. Step 1 below builds them into the simulator properly.

**If growth still misses**, change one thing at a time, in this order: the size of public works, colony wages, the NPC pot, and last the lowest selling limit. Never touch the shop prices of tier II.

## Casual players

Someone who plays 20 minutes a day can still sell 13,000 to 26,000 cr a day. They pay nothing for two outposts, about 100 cr an hour for an AI ship, and one maintenance part an hour of flying. Nothing here can put them in debt or take anything away.

## Relics and Grav-Forging

- **Grav-Forging costs 120 Industrial Data, 20 Precursor Data and 1 relic**, instead of 340, 60 and 1. Its credits stay at 45,000.
- **Two relics a week return for each active pilot**, instead of one.

*Simulated*, from a Meridian to a tier III drive:

| Pilots | Before | After | Target |
|---|---|---|---|
| 1 | 16 h | 4 h | 4–6 h |
| 3 before, 5 after | 12 h | 2 h | 4–6 h |
| 20 | 26 h | **6 h** | 4–6 h |

Both columns are single runs, and runs differ by a few hours. The 20-pilot result of 6 hours has both changes. The late game plan got 14 hours with the cheaper research alone, so the faster relics are what groups needed.

Over 90 days a pilot's share is 26 relics, against about 13 for the ships, wards and doctrines they need.

## Build steps

| Step | What | Depends on | Tested by |
|---|---|---|---|
| **1** | Simulator: scripted captains and mayors who pay real costs, a 28-day measure, credits by kind of pilot, 90 days | – | The ledger still explains every credit |
| **2** | The floor, Grav-Forging, relics, AI ship cost with [wear](wear-and-wards.md) | 1 | Shared scenario on both engines. A 20-pilot, 60-day run. |
| **3** | Outpost upkeep, outpost rates by rarity, half fee at your own station | 1 | An unpaid outpost pauses, keeps its ore and starts again. No debt. |
| **4** | Public works | 2 | Credits and goods given match the ledger. Restart in mid-project. Two pilots giving the last item. |
| **5** | Colony wages and upkeep, the NPC pot | Living colonies | Six cities stay under a quarter of the exchange |

**Data.** Rules get `fleet.upkeepPerShipHour`, `outpost.freeCount`, `outpost.upkeepPerHour`, `production.ownStationFeeShare` and `market.balance.floorCredits`. Public works is one saved world state: `{ id, week, kind, wantCredits, want, given, helpers, votes, bonusUntil }`. New commands: `GIVE_TO_WORKS { credits?, goods? }` and `VOTE_WORKS { choice }`. Everything has a safe default, so no save needs converting. When an account is deleted, its name in the list becomes "Former pilot".

## Risks

| Risk | Answer |
|---|---|
| Few pilots give to public works | It is sized from what they hold, and half done still pays. If it stays under half for a month, make it smaller and move the rest to wages. |
| The floor lets a new server fill with credits | It ends at 60,000 cr each, about two days of selling |
| Outpost upkeep feels like a tax on success | Two are free, it is shown before you build, and stopping is free |
| The selling limit swings between 50% and 100% | Seen in every run with ships. If players notice, halve the daily step to 5 points. |
| Numbers from scripted pilots | They never lose a fight and don't trade crates. Compare with the real economy report every week after launch. |
