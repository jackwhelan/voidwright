# Plan: a balanced, player-run economy

[Back to overview](README.md). Two pages go with this one: [the ledger](ledger.md), with what pilots earn, what things cost and how to reach the growth target, and [markets](markets.md), with what is left of phase 2. Where numbers differ, those pages are newer.

## Goals

1. Players set prices. NPCs are a safety net, not the best customer.
2. Credits enter the game at a known, capped rate.
3. Things get used up, so there is always demand.
4. Location matters. Moving goods is a job, with profit and risk.
5. It works with 3 players online as well as 50.

## 1. Cap the money supply

This is the most important change. Today every sale to the exchange creates new credits without limit.

**The exchange limits what it buys from each player.** It pays a player up to 24,000 cr, refilling by 6,000 cr an hour. When that runs out it stops buying from them until it refills. More AI miners then produce more ore, not more money.

- Large sales are priced unit by unit as the price falls, instead of all at the opening price.
- New players start with a full allowance.

*Changed while building:* the plan was one shared budget split between systems. A limit for each player has no race to drain it, can't lock out new players, and works the same in solo. The catch is that second accounts bring their own limit.

**Where credits come from and go**

| In | Limit |
|---|---|
| Exchange buying ore | 24,000 cr per player, refilling 6,000 an hour |
| Drone bounties | Drones return on a timer. Automated defences and patrols earn no bounty. |
| Daily bounties and distress calls | At most 700 cr a day from bounties. A call pays 300 to 1,000 cr to each helper, about three times an hour. |
| Colony wages | About 330 cr/hour for a full colony (73,000 before) until colonies need supplies in phase 6 |

| Out | Amount |
|---|---|
| Market fees | 1% to list, 3% on sale |
| Fleet upkeep | 150 cr/hour per AI ship. [Proposed](ledger.md#running-costs): 60 and parts |
| Outpost and colony upkeep | Not built. Outposts will cost 60 cr/hour each after the first two, as Jack decided. [Colonies](ledger.md#expansion) are proposed. |
| Expansion: founding and holding more colonies | Not built. The main use for wealth, [planned here](ledger.md#expansion) |
| Insurance, research, construction | Mostly as today |

**Keeping it steady (built).** Once a day the server compares the credits held per active player with a week earlier. If they grew more than 5%, the allowance drops by 10% of the normal amount. If they shrank more than 5%, it rises by the same. It stays between half and double the normal amount, and `exchange-allowance` overrides it.

- Players count as active if they were online in the last 7 days. Credits locked in their orders and contracts count. Credits an operator gives do not count as growth.
- It uses what players hold instead of the ledger's totals, because it is an average per player and players come and go. The weakness is that a rich player leaving looks like shrinkage.
- **Pilots who hold over 100,000 cr are bought from in proportion**: half as much at 200,000 cr, a quarter at 400,000. Without this, pilots who only save pile up credits without end. An amount fixed by an operator is not reduced. It counts credits in the wallet, so credits locked in buy orders or held by a second account escape it.
- Solo keeps the normal amount: its prices are fixed, so there is no shared supply to protect.
- On its own this does not reach the 5% target. See [the results](README.md#the-automatic-allowance), and [what is proposed](ledger.md#the-growth-target).

## 2. NPC prices as a floor and ceiling

| Goods | NPC buys at | NPC sells at |
|---|---|---|
| Ferrite, silicate, deuterium | 40% of base, within the allowance | 200% of base |
| Helion-3, aetherite | 50% of base, within the allowance | Never |
| Tier 1 modules | Never | Today's price |
| Tier 2 modules, Kestrel | Never | Today's price, limited daily stock |
| Tier 3 modules, Aegis, Meridian | Never | Never, once players can make them |

Between floor and ceiling, players decide. The NPC keeps selling tier 2 modules (no daily limit yet) because a new player needs a tier 2 drive to reach helion-3 in the first place.

## 3. Real markets

**Warehouses.** Each player gets storage at every station with a market. Goods bought or listed stay there until someone collects them. This closes the free-transport hole and creates hauling work.

**Automatic matching.** Built in phase 2:

- A new order matches at once against the best price, oldest first.
- The waiting order sets the price, so a buyer never pays more than their limit.
- Orders expire after 7 days, with a limit of 20 per player to start. Research raises it.

**Information.** The Orders tab shows 7 days of average prices. Not built yet: [prices with their age](markets.md#prices-that-show-their-age), so market knowledge is worth something.

**Player stations.** Owners set a market tax from 0–10%. Cheap, well-placed stations attract trade.

**Hauling (not built yet).** Contracts already support collateral. [Haul contracts](markets.md#haul-contracts-between-warehouses) add "ship from my warehouse to that one", with a suggested reward based on distance and danger.

## 4. Things to make

**Replaced by the [production plan](production.md).** The recipes below were a first draft, and turned out too cheap.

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
- **Modules never wear out.** That was planned once, and [dropped](wear-and-wards.md#no-wear-on-ships).
- **AI ships** each need 1 maintenance part every 4 hours of work.
- **Colonies** consume life support and other goods. See [colonisation](colonisation.md).
- **Stations** outside the Core use [coolant](ledger.md#running-costs) to keep shields and turrets running.

## 6. AI fleets

- A hard limit as well as upkeep: start with 3 ships, and research raises the limit to 12.
- Miners share one deposit per resource in each system, four times the size of the visible belt, refilling 8% an hour. Asteroids mined by hand are separate, so fleets can't strip them from new players. Crowded systems yield less, so players spread out.
- Ore goes to an outpost, vault or warehouse, not straight into credits.
- Upkeep is taken every 10 minutes. An unpaid fleet stops until it can be paid for, without debt.
- Later, haulers become real targets that need escorts.

## 7. Relics

- Derelicts reappear in random deep void systems. They return very slowly: about 1 relic per active player per week across the server. [Proposed](ledger.md#relics-and-grav-forging): 2.
- The open map of 408 systems starts with 140 relics, about as many as the old 53 held. Deep-space scans name the nearest systems that have some.
- Relics also come from precursor planet sites.
- Relics can be traded. Only research from tier 4 up uses them.

## 8. Preventing abuse

- Safe limits on price, quantity and total for every order.
- Trading with yourself is blocked.
- Not built yet: guest accounts can trade, but can't send credits as gifts in their first 24 hours. See [the guest gift limit](markets.md#the-guest-gift-limit).
- Transfers far from market value are recorded and appear in the economy report.
- Tests check that credits and goods balance across thousands of random trades.

## 9. Solo play

Solo uses the same warehouses, allowance and fleet rules. Not built yet: simulated traders place orders based on local supply and demand: miners sell where ore is plentiful, colonies buy where goods are short. The same traders can run on a quiet server and fade out as real players join. See [simulated traders](markets.md#simulated-traders).

## Data changes

- New tables: `warehouses`, `production_jobs`, `market_trades`, `economy_daily`.
- New commands: `WITHDRAW_GOODS`, `DEPOSIT_GOODS`, `START_JOB`, `COLLECT_JOB`, `SET_MARKET_TAX`.
- Open orders are cancelled and refunded to warehouses during the upgrade.

## How we know it works

A simulator plays 30 days with 3, 20 and 50 scripted players (miners, builders, haulers, idle owners). It should show:

| Measure | Target |
|---|---|
| Growth in credits per active player | Under 5% a week, [averaged over 28 days](ledger.md#the-growth-target) |
| Credits leaving as a share of credits entering | 70–100% |
| Trade value that is player to player | Over 60% with 20 players |
| Richest 10% of players' share of credits | Under 50% |
| New player reaching a tier 2 drive | 45–90 minutes |
