# The economy simulator: where this work stands

[Back to the ledger](ledger.md). This is step 1 of the ledger's [build steps](ledger.md#build-steps). **It changes nothing in the game.** Last updated 2026-12-30.

## What is built

`simulate-plans` plays scripted pilots against the real server rules, with the prices from the plans on top. It replaces the test copy that the ledger's *simulated* numbers came from. Nothing from that older patch is needed any more.

- **Captains** research the whole ship line, dig every unit of ore for the big ships and their heavy parts, pay fees, crew, docks, fuel and wages, and wait for the yard.
- **Mayors** found colonies, build them into towns and cities, and pay upkeep, administration, maintenance parts and supply fees. Governors hold councils, and late ones cost margin and condition. Pilots can stay away for days.
- **The first two colonies** have no governor and get the 10% for the owner's own hand.
- **Extras**: public works, monuments and showing off.
- **Growth** is measured over 28 days, as the ledger asks, and credits are shown by kind of pilot.

| File in `server/internal/sim/` | Holds |
|---|---|
| `simulate_plan.go` | Planned prices, recipes, research and ships. Building sites, parts, extras and the 60,000 cr floor. |
| `simulate_colonies.go` | Colonies, governors, administration |
| `simulate_scenarios.go` | The list of cases, and the report |
| `simulate.go`, `simulate_build.go` | The scripted pilots, shared with `simulate-economy` |

## How to run it

```bash
cd server
go run ./cmd/voidwright-server simulate-plans            # lists the cases
go run ./cmd/voidwright-server simulate-plans captain 4  # one case, 4 runs
go run ./cmd/voidwright-server simulate-plans governors  # compares governors, at once
```

One case with 5 pilots takes a few minutes. Runs differ a little even with the same settings, so use several. The command changes the rules inside its own process only, and never touches a running server.

## Results so far

**First runs, 2 for each row, not final.** One pilot playing 2 hours a day, automatic selling limit:

| Playing time to | With the fighting frigate | With the mining frigate | Target |
|---|---|---|---|
| Frigate | 46 h | 46 h | 40 h |
| Cruiser | 88 h | 78 h | 65 h |
| Capital ship | 151 h | 138 h | 110 h |
| **Flagship** | **279 h** | **224 h** | 180 h |

The ledger's 148 hours counted credits only. With ore, data and yard time added, common ore is what holds the flagship up.

## What is left

1. Run all cases with 4 runs each, and put the results here.
2. Report which planned prices should change, with the evidence. The plans themselves are not edited until Jack agrees.
3. Later ledger steps move numbers from `simulate_plan.go` to `rules.json` as each is built.

## Known limits

- Finding very rare ore (1.5 hours a vein) and Hive cores (20 minutes each) are guesses, because the scripted pilots cannot do either.
- Precursor Data comes only from relics. Real pilots also find it in ruins.
- Supplies cost only their market fee. Buying them from NPC colonies would take out more credits.
- Stations, relays, raids on holdings, grand projects and doctrines are left out.
- Pilots never lose a fight and do not trade crates.
