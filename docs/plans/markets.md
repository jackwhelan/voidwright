# Plan: finishing the markets

[Back to the economy](economy.md). What was left over from phase 2, and simulated traders. [Haul contracts](#haul-contracts-between-warehouses) are built. The rest is not, and is a proposal, except that solo gets simulated traders, which was decided earlier.

The point of all four: **where** something is should be worth money, and a quiet galaxy should still feel alive.

# One exchange for the galaxy

**Built on 1 January 2027.** Jack wants "a system like the grand exchange in runescape to power a player run economy": trading with the game pays poorly, and supplying other players pays best. What players see is in the [wiki](../wiki/trading.md), the data in the [protocol](../PROTOCOL.md#market-orders), the rules in `orders.go` and `colony_offers.go`.

**Decided by Jack:**

- One exchange everywhere, with a delivery fee by distance for whoever accepts an offer. Who flies there pays none.
- The game itself pays **half** of before, for everyone, new pilots too, and the same in solo and multiplayer.
- NPC colonies trade on it, so that it works without other players. On a live server they must add to the trade between players, not undermine it. Solo makes up for missing players with busier colonies.
- Lone traders pay better, up to a limit.

**Chosen by Claude:** all other numbers. They are in `market` of `rules.json`, `offers` of `npcs.json` and `trader` of `landmarks.json`.

**How NPCs leave room for pilots:** colonies pay 40 to 50% for ore and ask 140 to 170%, so two pilots who meet anywhere between both gain. Pilots go first at the same price. What colonies trade falls from six times the normal amount with one active pilot to the normal amount with eight. What they pay counts towards the same allowance as sales to stations, so they add no new income on top.

**Measured** with `simulate-economy`, 30 days, 2 runs each:

| | Tier II drive | Meridian | Earned from colonies' offers |
|---|---|---|---|
| 10 pilots, before | 56–58 min | 12 h | – |
| 10 pilots, half pay, no colonies | 152–156 min | 20–22 h | – |
| 10 pilots, as built | 147–162 min | 20–22 h | 350 cr a day each, against 11,900 from stations |
| 1 pilot, before | 46 min | 12 h | – |
| 1 pilot, as built | 116 min | 14 h | 6,300–6,600 cr a day |

The simulated pilots hardly trade with each other, so what real players add is not measured. Ten times as many offers for one pilot, instead of six, made nothing faster.

**Insurance still pays 60%.** Jack chose on 1 January 2027 to keep it, knowing that at half prices, building ships to lose them pays up to about twice what stations pay for the ore, once a day for each kind of ship. `tests/ladder.test.ts` keeps it below twice. Above 39% it is always worth more than the ore.

# Haul contracts between warehouses

**Built** on 31 December 2026, with two changes that Jack decided: haulers leave **no collateral**, and others see their delivery record instead; and **NPC colonies offer jobs too**, so there are some from the first day and offline. The rules are in `server/internal/sim/hauls.go`, the numbers under `haul` in `rules.json`, and the [wiki](../wiki/hauling.md) describes them for players.

### Does hauling pay?

Measured on 2 January 2027 with the server's rules: the jobs that Cradle's board offers on 60 days, in three worlds, after fuel and tolls, ending back at Cradle. Landing at each stop is included. Mining is what the simulator's pilots dig near Cradle and sell. In credits an hour, with each job done alone, and with a day's three jobs taken together:

| Ship | Mining | At 12 cr a light year, alone | Together | At 15, alone | Together |
| --- | --- | --- | --- | --- | --- |
| New Vesper | 3,000 to 4,900 | 2,200 to 4,400 | 2,900 to 5,300 | 2,800 to 4,900 | 3,600 to 6,000 |
| Kestrel, tier III | 14,100 to 14,800 | 4,800 to 6,000 | 9,200 to 11,700 | 7,100 to 8,800 | 12,000 to 15,400 |
| Freighter, tier III | 4,700 to 5,700 | 5,300 to 5,900 | 7,700 to 9,900 | 7,500 to 8,200 | 10,300 to 13,000 |
| Auger, tier III | 13,800 to 16,800 | 200 to 2,100 | 5,300 to 7,500 | 2,600 to 4,900 | 8,300 to 11,300 |

- **The pay is 15 cr a light year, as Jack chose.** The first pay, 6, did not cover fuel, which costs 7 to 11 and is also burned on the way to the pick-up and back. Since stations pay half for ore, mining earns half of what it did.
- **An Auger** loses money on 17 to 32% of jobs at 12, and on 6 to 20% at 15. The others lose on none.
- **Landing costs time.** Without it, a Freighter earned 8,000 to 9,200 an hour at 12.
- **The daily limit is 5,000 cr**, up from 2,500, as Jack chose, so that new jobs every four hours are worth taking. Measured at 12 cr, an upgraded ship reaches it after about 20 to 25 minutes of hauling, and a new one after 50.
- **What that does to the growth of credits** was simulated as a worst case, with 10 pilots who all haul up to the limit on every day they play, over 56 days with 3 runs each. Credits grew by 6 to 13% a week in the last 28 days without hauling, 10 to 15% with a limit of 2,500, and 13 to 19% with 5,000. The target is under 5%, which is missed without hauling too. The runs differ so much that the step from 2,500 to 5,000 is uncertain. Jack chose to measure with real players.
- **Jobs from other pilots can pay more than mining, if somebody posts them**, above all for ships with a big hold. Those credits come from the other pilot, so none are added to the game.

## What players do, and why

"I have 600 Cobalt at Vela and need it at Cradle." The older kind of contract asks for goods the hauler must find. The new kind says: **pick this up here, bring it there.** Haulers get paid work with no money needed for goods, and builders can work anywhere.

## Rules

1. The issuer picks a warehouse with goods, a target system with a market, what and how much, and a reward.
2. Those goods are **locked** when the contract is posted, and can't be sold twice.
3. The hauler accepts, docks at the start and presses **Load**, as many trips as it takes.
4. Each delivery goes straight to the issuer's warehouse. The reward is paid with the last one.

| Rule | Number |
|---|---|
| Suggested reward | For each full load of 135 m³: 150 cr + 15 cr a light year, times 1 + a quarter for each hazard level, plus 2% of the goods' value |
| Collateral | None. A hauler can load more only when what they took is delivered or in their hold, so at most one hold full can go missing. |
| Record | Jobs delivered and missed. An issuer can ask for a number delivered, a share of all they took, or both. There was a label for proven haulers, which Jack dropped: people read the numbers. |
| Goods | Everything except relics and Hive cores, also crates and research data |
| Biggest contract | What a warehouse holds, 2,000 m³ |
| Time | Open for 7 days, then 24 hours from accepting, or 48 past 350 LY |
| Listing fee | 1% of the reward, as for orders |
| How many | 10 posted, all kinds together. 3 accepted at once |

**Example.** 200 m³ of Cobalt over 30 LY at hazard 1: two loads at 750 cr each and 2% of 7,300 cr, about 1,650 cr.

**If it goes wrong**

| What happens | Result |
|---|---|
| Time runs out, or the hauler gives up | Goods delivered are paid for by share. Goods not loaded go back to the issuer. Goods loaded and missing are lost to the issuer. That, or being late, counts as missed on the record. |
| The hauler's ship is lost | The same. They may also buy the goods elsewhere and deliver those. |
| The issuer cancels | Only while nothing is loaded |
| Either market closes | Delivery goes to the issuer's warehouse there all the same |
| Either account is deleted | The issuer's: a hauler who has loaded gets the full reward. The hauler's: as if they gave up. |

- **Theft can pay**, which Jack accepted to make it easier for new players. What limits it is one hold full, the record, and what issuers ask of it. A pilot can still build up a record with tiny jobs from a second account.
- **Titles** are made by the game, such as "200 Cobalt to Vela", so nobody has to check them and guests can post jobs.
- The old kind stays under a clearer name, **Supply**: "bring me 600 Cobalt, from wherever".
- AI haulers can't take contracts.
- Solo has the jobs of NPC colonies.

## Jobs from NPC colonies

- **Three jobs at each station, and new ones every 4 hours**, the same for everyone who knows the same systems, between NPC colonies within 100 LY of each other. The seed and the time decide them, so nothing is saved until someone takes one.
- **What they ask for:** the first two bring the supply that a colony is shortest of, up to what it uses in 7 days. The last goes further and brings goods to build with. No more than 120 m³ or 2,000 cr of goods, so that a small ship can do it and running off gains little.
- **Pay** follows the same formula. It comes out of the 5,000 cr a day that NPC colonies pay each pilot and out of the exchange's allowance. It is set aside when the job is taken, and given back if the pilot gives up the same day.
- **Growth:** delivered supplies count in full towards [growth](npcs.md#growth-as-built) and the founders' names. Building goods don't.
- **A missed job:** no colony gives the pilot another for 3 days.
- **The ship must dock or land to load and unload**, as Jack chose: at the colony's Spaceport, or at any station in the system. A colony without a Spaceport sends a shuttle to a ship beside its planet, which Jack asked to see flying. So no colony and no ship is shut out. The shuttle is only a picture (`src/client-view/shuttle.ts`): the goods move when the pilot presses the button. Other pilots don't see it.


## On a phone

The Contracts tab has a card for your own jobs, those of colonies, those of pilots, and **Pay a pilot to move goods**. Jobs are one line each and open on a tap, with the route, trips for your ship and one button. Pilots' jobs are sorted by credits a trip. The bar at the top of the screen shows the next step: the place on the map, **Load** or **Deliver**.

# Prices that show their age

**Dropped.** The exchange shows every offer as it is now, everywhere.

## What players do, and why

You see prices of places you have been, **as you last saw them**. Going there, or asking someone who has, is worth something. Traders get a reason to travel.

| Rule | Proposal |
|---|---|
| What is remembered | For each system with a market you docked at: the exchange's price and the best buy and sell order for every good |
| Age | "2 hours ago". Amber after a day, grey after a week, gone after 30 days. |
| How many | The latest 40 systems |
| Refreshed by | Docking there, having an open order there, or owning the market |
| Sharing | **Send prices** gives another pilot in your system your list, with its true age |

**On a phone:** tapping a good in the Market tab opens "Elsewhere": up to 5 places, best first, with price, age and distance, and **Set course**.

Solo has the same. The server only keeps a pilot's own list, about 5 KB, and never sends prices they have not seen.

# The guest gift limit

**Built** on 2 January 2027, and stricter than planned in three places:

- New guests cannot post jobs at all. Rewards under 1,000 cr would have added up, as a second pilot can finish one job after another.
- Deposits, tolls above 200 cr, cheap sales, and goods for another's ship or project count as gifts too.
- No new field was needed for the age: the ID of each pilot says when it was made.

A guest account is free to make, and each has its own selling limit. Someone could make ten, sell ore and send all the credits to one pilot.

**In the first 24 hours after it was made, a guest cannot:**

- use **Send Credits**, or give away goods
- post a contract with a reward over 1,000 cr
- buy from another pilot's order at more than 3 times the base value

They can receive gifts, sell, buy and take contracts as anyone. Choosing a password lifts the limit at once: that is a small step for a person and a tiresome one for a cheat. The button says why: "Guests can send credits after their first day. Or **keep your pilot** with a password."

- Accounts **with** a password have no limit, also on their first day, as Jack chose on 2 January 2027. So a guest gets past all of this by setting a password, and the economy report is what shows somebody who does that often.
- **It is not a wall.** A patient cheat waits a day. So the economy report also lists pilots who gave away more than half of what they earned in a week, for the operator to look at.

# Simulated traders

**Replaced** by the offers of NPC colonies, under [one exchange for the galaxy](#one-exchange-for-the-galaxy). Kept for what it says about crates and modules, which colonies don't trade.

## What players do, and why

A dozen named traders fly between Cradle and the NPC markets, buying and selling a little. In solo they stand in for other pilots. On a quiet server they mean your order may well be filled overnight.

## Rules

- **Where they are active:** always in solo. On a server, fully with 0 or 1 pilots active in the last week, fading to nothing at 8.
- **12 traders**, each with a name, a home and a taste: miners sell ore, builders buy ore and sell components, colonists buy supplies.
- They place ordinary orders, marked with a small sign. Pilots can always tell them from people.

| | They buy from you | They sell to you |
|---|---|---|
| Ore | 70–90% of base value | 130–160%, up to 200 units a day of each |
| Refined goods and components | 90–110% | 150–180%, up to 20 a day of each |
| Tier II crates | 90% | One at a time, 160% |
| Tier III crates, ships | 80%, one a day at most | One tier III module a week, 250%. **Never a ship or a ward.** |
| Very rare ore, relics, data, medicine, luxuries | Never | Never |

- **They cannot flood the game with credits.** What they pay comes out of [one pot shared with NPC colonies](ledger.md#money-coming-in): 5,000 cr a day for each pilot. What they are paid leaves the game.
- **They cannot be milked:** they never sell below 130% or buy above 110%.
- They react to prices. If nobody sells them Cobalt, they offer a little more each day, up to their limit.
- The first tier III parts and every ship must still be built. A trader's module at 250% saves time for a lone player, at a price.

**On a phone:** nothing new. Their orders show in the Orders tab.

**Load:** each trader decides once every 10 minutes. They don't fly as ships that others can meet. That can come later.

# Data and commands

| Part | Data | Commands |
|---|---|---|
| Haul contracts (built) | A contract gained `loaded`, `delivered`, `dueAtMs`, `leastDone` and `leastKept`, and pilots a record. Goods not loaded yet sit in the ledger's contract account. | [In the protocol](../PROTOCOL.md#haul-jobs) |
| Prices | `seenPrices` in the pilot's save | `SEND_PRICES { targetCallsign }` |
| Traders | A small world state: stock, mood and pot | – |

Everything is an addition with a safe default. Existing contracts keep working.

# Effect on the economy and casual players

- Haul contracts and prices move credits between pilots and take out 1% here and there. They create none.
- The first real reason for trade between players is that goods are in the wrong place. The [target](economy.md#how-we-know-it-works) of over 60% cannot be measured until scripted pilots haul and sell crates, which step 1 of the [ledger](ledger.md#build-steps) adds.
- Jobs of NPC colonies are new credits, inside a limit that was there already.
- A casual player can take one haul in a 10-minute session, and sees orders filled overnight.

# Build steps

| Step | What | Depends on | Before launch? | Tested by |
|---|---|---|---|---|
| **1** (built) | Guest gift limit | – | **Yes** | Every way to pass on credits, tried by a new guest |
| **2** (built) | Haul contracts | – | **Yes** | 6,000 random steps with losses, cancels and crashes: goods and credits always balance. Deletions have their own test. |
| **3** | Prices with their age | – | If there is time | No message holds a price the pilot has not seen |
| **4** | Simulated traders, solo first, then quiet servers | NPC markets, the shared pot | Not needed | 30 days in solo: no way to earn by buying and selling to traders alone. The pot is never passed. |

Each comes with its wiki page: trading, multiplayer, and solo.

# Risks

| Risk | Answer |
|---|---|
| Nobody takes haul contracts | The pay for distance was [measured](#does-hauling-pay) and doubled, so that jobs cover their fuel. NPC jobs teach pilots how it works. |
| Haulers run off with goods | See the record and limits above. If it happens a lot, bring back a collateral for dear goods. |
| Several pilots pool their old prices outside the game | That is trade in information, and welcome |
| Traders make other pilots needless | They are dearer and slower, and fade as people arrive |
| The gift limit annoys two friends starting together | A password lifts it at once |
