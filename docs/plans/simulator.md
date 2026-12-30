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

One case with 5 pilots takes about a minute on 4 cores. Runs differ a little even with the same settings, so use several. The command changes the rules inside its own process only, and never touches a running server.

## Results

4 runs for each case unless marked, middle value. Runs of one case differ by a few points of growth and a few hours.

### Growth in credits

The target is under 5% a week, measured from one 28-day period to the next. 90 days, all with the automatic selling limit.

| Case | Growth a week | Meets it? |
|---|---|---|
| `expand`: 5 pilots, all expanding | -1.7% | Yes |
| `expand-20`: 20 pilots, all expanding (2 runs) | 1.4% | Yes |
| `both`: 5 pilots, big ships and colonies | 1.2% | Yes |
| `parts-bought` / `parts-made`: every colony part bought, or made at home | -3.2% / -3.4% | Yes |
| `away`: pilots who play every 1, 1, 3, 3 and 7 days | -1.2% | Yes |
| `away-tycoons`: the same with demanding governors, so many councils are late | -1.9% | Yes |
| `eight`: attentive pilots with the best cities, stopping at 8 | 5.0% | Borderline |
| `eight-extras`: the same with the optional extras | 5.6% | No |
| `ships`: 5 pilots, only big ships | 8.9% | No, but they hold only about 53,000 cr each |
| `mixed`: one of 5 does neither ships nor colonies | 9.7% | **No** |
| `mixed-extras`: the same with the extras | 8.4% | **No** |
| `stop`: two of 5 do neither | 10.8% | **No** |
| `stop-extras`: the same with the extras as planned | 8.5% | **No** |
| `stop-flat`: the same, but monuments always cost 100,000 cr | **0.2%** | **Yes** |

- **Expansion works as the main use for wealth.** Pilots who expand hold about 65,000 cr and have about 11 colonies after 90 days with 5 pilots, or 8 with 20.
- **Pilots who stop are the whole problem.** They hold about 1,000,000 cr each and push everyone's selling limit down to about 61%.
- **The extras fail because monuments get 1.5 times dearer each time.** After a few, nobody buys the next. At a flat price those pilots hold 119,000 cr instead of 394,000.

### Hours to each big ship

One pilot, 2 hours a day, median of 4 runs. The plan allows 20% either way.

| Case | Frigate | Cruiser | Capital ship | Flagship |
|---|---|---|---|---|
| **Target** | 40 h | 65 h | 110 h | **180 h** |
| `captain`: fighting frigate | 46 h | 87 h | 151 h | **279 h** |
| `captain-solo`: the same at the normal limit | 46 h | 86 h | 144 h | 261 h |
| `captain-low`: the same at the lowest limit | 54 h | 108 h | 204 h | not within 300 h |
| `captain-auger`: mining frigate | 46 h | 78 h | 135 h | **224 h** |
| `captain-auger-lighter`: the same, three quarters of the goods in larger hulls | 46 h | 78 h | 128 h | 214 h |
| `captain-half`: fighting frigate, half the goods in larger hulls | 46 h | 82 h | 135 h | 223 h |
| `captain-empire`: fighting frigate and colonies | 44 h | 87 h | 129 h | 225 h |

- **The ledger's 148 hours counted credits only.** Ore, research data and time in the yard add the rest. A captain spends about a third of their time fetching ore to build with.
- **Money is not what holds the flagship up.** At the end the captain holds 230,000 to 560,000 cr.
- **Colonies speed a captain up**, from 279 to 225 hours, because they dig ore. The ledger expected an empire to slow them down.
- **Even much lighter hulls do not reach 180 hours**, so research and yard time matter too.

### Governors

One full, ordinary city, bought parts, normal limit, for each 10 hours it runs. From `simulate-plans governors`.

| Owner plays | No governor, own hand (first two only) | Tycoon | Steward | Caretaker |
|---|---|---|---|---|
| Every day, credits | +373 | +78 | -227 | -727 |
| Every day, ore | 32,200 | 37,900 | 29,300 | 22,000 |
| Every 7 days, credits | -2,985 | -5,348 | -3,585 | -4,085 |
| Every 7 days, ore | 32,200 | 32,200 | 29,300 | 22,000 |

- **The 10% for the owner's own hand is safe.** It applies to two colonies only and growth stays on target with it.
- **A late council costs too little.** A Tycoon seen once a week still digs more than a Steward, worth more than the extra parts. The [governor plan](governors.md#tests) wants the opposite.
- Parts are used day and night while a city works only near its owner's visits, so a city costs a weekly player about 3,000 to 5,000 cr a week.

## What should change in the plans

Proposals only. Nothing in the other plans has been edited.

| Plan | Change | Evidence |
|---|---|---|
| [Ledger](ledger.md#monuments) | Monuments keep one price, 100,000 cr, instead of growing 1.5 times. Bring them forward from last in step 6. | Growth 10.8% without, 8.5% as planned, 0.2% with a flat price |
| [Late game](late-game.md) and [capital ships](capital-ships.md) | Either plan for about 225 hours to the flagship, or cut research data and yard time as well as goods. Suggested: accept 225 hours and tell pilots to build the mining frigate first. | The hours table |
| [Governors](governors.md) | A Tycoon with a late council should fall to 0%, not +10%. **Not yet simulated.** | The governor table |
| [Ledger](ledger.md#can-a-lone-pilot-afford-the-flagship) | Add 14,000 cr for Fortified Outposts, which Siege Shielding needs | The research tree in the late game plan |

No change is needed to administration, founding, wages, parts, outposts or AI ship costs.

## What is left

1. Jack decides on the proposals above. Then edit those plans.
2. As each ledger step is built, move its numbers from `simulate_plan.go` to `rules.json`, and run `simulate-plans all` again. All cases with 4 runs take about 25 minutes on 4 cores.

## Known limits

- Finding very rare ore (1.5 hours a vein) and Hive cores (20 minutes each) are guesses, because the scripted pilots cannot do either.
- Precursor Data comes only from relics. Real pilots also find it in ruins.
- Supplies cost only their market fee. Buying them from NPC colonies would take out more credits.
- The mining frigate is a shortcut: each load of building ore counts twice. Colonies hand ore straight to a building site, without hauling.
- Stations, relays, raids on holdings, grand projects and doctrines are left out.
- Pilots never lose a fight and do not trade crates.
