# Plan: a balanced, player-run economy

[Back to overview](README.md)

## Goals

1. Players set prices. NPCs are a safety net, not the best customer.
2. Credits enter the game at a known, capped rate.
3. Things get used up, so there is always demand.
4. Location matters. Moving goods is a job, with profit and risk.
5. It works with 3 players online as well as 50.

## 1. Cap the money supply

This is the most important change. Today every sale to the exchange creates new credits without limit.

**The exchange gets a buying budget.** Each hour it receives 30,000 cr per player active in the last 24 hours, plus half of what players paid it in the previous hour. When the budget is spent, it stops buying until the next hour. More AI miners then produce more ore, not more money.

- The budget is split by system, and each player can take at most 30% of a system's budget per hour, so one player can't drain it.
- Large sales are priced unit by unit as the price falls, instead of all at the opening price.
- New players get a separate 5,000 cr allowance per day for tier 1 ore, so a busy server can't lock them out.

**Where credits come from and go**

| In | Limit |
|---|---|
| Exchange buying ore | Hourly budget |
| Drone bounties | Drones return on a timer. Automated defences and patrols earn no bounty. |
| Colony wages | About 6,000 cr/hour for a full, fully supplied colony (73,000 today). Nothing without supplies. |

| Out | Amount |
|---|---|
| Market fees | 1% to list, 3% on sale |
| Fleet upkeep | 150 cr/hour per AI ship, plus parts |
| Station and colony upkeep | By size |
| Insurance, research, construction | Mostly as today |

**Keeping it steady.** Every credit movement is already recorded in the ledger, so the server can total what came in and went out each day. If credits per active player grow more than 5% in a week, the budget drops 10%. If they shrink more than 5%, it rises 10%. It stays between half and double the normal amount, and you can override it by command.

## 2. NPC prices as a floor and ceiling

| Goods | NPC buys at | NPC sells at |
|---|---|---|
| Ferrite, silicate, deuterium | 60% of base, within budget | 200% of base |
| Helion-3, aetherite | 50% of base, within budget | Never |
| Tier 1 modules | Never | Today's price |
| Tier 2 modules, Kestrel | Never | Today's price, limited daily stock |
| Tier 3 modules, Aegis, Meridian | Never | Never, once players can make them |

Between floor and ceiling, players decide. The NPC keeps selling tier 2 modules because a new player needs a tier 2 drive to reach helion-3 in the first place.

## 3. Real markets

**Warehouses.** Each player gets storage at every station with a market. Goods bought or listed stay there until someone collects them. This closes the free-transport hole and creates hauling work.

**Automatic matching.** Today a player must find and fill each order by hand. Instead:

- A new order matches at once against the best price, oldest first.
- A buyer never pays more than their limit, and any difference is refunded.
- Orders expire after 7 days, with a limit of 20 per player to start. Research raises it.

**Information.** Show price history for each station. Prices in systems you haven't visited recently appear with their age, so market knowledge is worth something.

**Player stations.** Owners set a market tax from 0–10%. Cheap, well-placed stations attract trade.

**Hauling.** Contracts already support collateral. Add "ship from my warehouse to that one", with a suggested reward based on distance and danger.

## 4. Things to make

Three steps: raw ore → refined goods → components → finished items. Values are the ore cost at base price.

| Refined | Made from | Ore value |
|---|---|---|
| Ferrite plate | 4 ferrite | 32 |
| Optical glass | 4 silicate | 56 |
| Coolant | 3 deuterium | 60 |
| Fusion core | 4 helion-3, 1 coolant | 348 |
| Aether lattice | 2 aetherite, 1 glass | 386 |

| Component | Made from | Ore value |
|---|---|---|
| Hull frame | 4 plate, 1 glass | 184 |
| Circuitry | 2 glass, 1 coolant | 172 |
| Life support | 2 coolant, 1 glass, 1 plate | 208 |
| Maintenance parts (makes 2) | 1 plate, 1 circuitry | 102 each |
| Power unit | 1 fusion core, 1 circuitry | 520 |
| Grav coil | 1 aether lattice, 1 power unit | 906 |

| Finished item | Made from | Ore value | Price today |
|---|---|---|---|
| Phase-Slip Drive II | 2 power units, 2 circuitry | 1,384 | 2,400 |
| Void-Fold Capacitor III | 5 grav coils, 4 power units | 6,610 | 12,500 |
| Kestrel | 10 frames, 3 circuitry | 2,356 | 4,500 |
| Aegis | 20 frames, 6 power units | 6,800 | 14,000 |

Ore comes to roughly half of today's price. The rest is room for the refiner, builder, hauler and seller to each earn something.

Manufacturing runs as timed jobs at a refinery or factory. A player can start with a small rented slot at Cradle and later own the building.

## 5. Things get used up

- **Ships lost without insurance** are already gone for good. Insurance should pay part of the value in credits, not hand back a free ship, so every loss creates a sale.
- **Wear.** Modules lose condition with use, down to 70% performance at worst. Maintenance parts restore them. Modules never break outright.
- **AI ships** each need 1 maintenance part every 2 hours of work.
- **Colonies** consume life support and other goods. See [colonisation](colonisation.md).
- **Stations** use coolant to keep shields and turrets running.

## 6. AI fleets

- A hard limit as well as upkeep: start with 3 ships, and research raises the limit to 12.
- Miners use up real deposits, which refill slowly. Crowded systems yield less, so players spread out.
- Ore goes to a warehouse, not straight into credits.
- Later, haulers become real targets that need escorts.

## 7. Relics

- Derelicts reappear in random deep void systems. They return very slowly. Starting target: about 1 relic per active player per week across the server.
- The server sets the total number of relics. A bigger map spreads them out instead of adding more: at today's rate, a map of 408 systems would hold about 1,500.
- Relics also come from precursor planet sites.
- Relics can be traded. Only research tiers 4–5 use them.

## 8. Preventing abuse

- Safe limits on price, quantity and total for every order.
- Trading with yourself is blocked.
- Guest accounts can trade, but can't send credits as gifts in their first 24 hours.
- Transfers far from market value are recorded and appear in the economy report.
- Tests check that credits and goods balance across thousands of random trades.

## 9. Solo play

Solo uses the same recipes, warehouses and budget. Simulated traders place orders based on local supply and demand: miners sell where ore is plentiful, colonies buy where goods are short. The same traders can run on a quiet server and fade out as real players join.

## Data changes

- New tables: `warehouses`, `production_jobs`, `market_trades`, `economy_daily`.
- New commands: `WITHDRAW_GOODS`, `DEPOSIT_GOODS`, `START_JOB`, `COLLECT_JOB`, `SET_MARKET_TAX`.
- Open orders are cancelled and refunded to warehouses during the upgrade.

## How we know it works

A simulator plays 30 days with 3, 20 and 50 scripted players (miners, builders, haulers, idle owners). It should show:

| Measure | Target |
|---|---|
| Growth in credits per active player | Under 5% a week after the first week |
| Credits leaving as a share of credits entering | 70–100% |
| Trade value that is player to player | Over 60% with 20 players |
| Richest 10% of players' share of credits | Under 50% |
| New player reaching a tier 2 drive | 45–90 minutes |
