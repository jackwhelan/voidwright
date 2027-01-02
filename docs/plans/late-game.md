# Plan: the late game

[Back to overview](README.md). Phase **7**. Raids, strongholds and the big ships are built. **For the rest, [what is left](what-is-left.md) goes before this page:** it changes the doctrines and salvage, and drops relay passes and Convoy Doctrine. Numbers are starting points for the simulators, unless marked as measured.

This page also owns two things the other plans share: [the shape of the research tree](#the-research-tree-from-tier-3-up) and [the progression timeline](#the-progression-timeline).

## Goals

1. Your holdings are worth defending, and turrets, shields and escorts finally have a job.
2. The biggest ships have something worth pointing them at.
3. There is always a next step, for about 225 hours of play and beyond.
4. Nobody is punished for sleeping, or for playing half an hour a day.
5. Everything arrives as updates to a live world, with no restart.

## Decisions

### Decided by Jack

| Decision | Where it came from |
|---|---|
| A long research tree with higher tiers of ships, ending in massive ones like Star Destroyers | 2026-12-30 |
| Strangers join after production, ships and living colonies. The late game follows as updates. | 2026-12-30 |
| Almost everything can be researched by one player, who then holds 2 of 6 doctrines | [Overview](README.md#decisions-made), 3 |
| **Only drones raid.** Other pilots can help you defend. Players cannot attack each other's holdings. | 2026-12-30 |
| **A colony whose owner stops managing it falls into disarray**, then revolts and becomes an NPC colony, or falls into ruin. Some of its upkeep can be automated. | 2026-12-30. The rules are in [maintenance, revolt and ruin](maintenance.md). |
| **At most 3 raids while you are away.** Each can take up to 25% of the ore stored, and the holding works slower until repaired. | 2026-12-30 |
| **The biggest ships are for destroying Hive strongholds**, which send the raids | 2026-12-30 |
| An empire works for up to 8 hours without its owner | Overview, 2 |
| A colony takes about two weeks to become a city | 2026-12-30, in the colonies plan |

### Proposed defaults

- The ship line is outside the limit of 2 doctrines, so everyone can reach the biggest ship.
- Raids never touch NPC colonies, NPC stations, or anything in the Core.
- AI miners and haulers are still never attacked.
- Station taxes are finished. Only relay passes and discounts are left to add.

## What is really left of "station taxes"

| Idea in older plans | State |
|---|---|
| Market tax of 0 to 10% | **Built**, and free for every owner |
| Relay tolls | **Built** |
| Factory fee for public stations | **Built**: it follows the market tax |
| Franchise Markets research, to allow a market tax | **Drop it.** It would take away something players already have. |
| Relay passes, discounts and tolls by destination | **Left.** See [relay passes](#relay-passes). Tolls by destination are dropped as too fiddly. |
| Upkeep for stations, and coolant for their shields | Settled in the production plan: coolant only, no credits |

## The progression timeline

Hours of play, for one pilot who heads for the next ship. Days assume 2 hours a day.

| Milestone | Hours | Day | Source |
|---|---|---|---|
| Tier II drive | 1 | 1 | Measured: 46 minutes alone, 67 with 20 players |
| First outpost | 2–4 | 1–2 | Estimate |
| Meridian | 10–12 | 5–6 | Measured |
| Tier III drive | **16** | 8 | Measured alone at 14, with the new price below. Today 22–28. |
| First colony | 15–20 | 8–10 | Estimate |
| First raid | About 6 after the first holding outside the Core | 4–10 | From the raid rules |
| All tier III gear | 25 | 13 | Estimate |
| Voidglass ward, hazard 4 | 30 | 15 | Estimate |
| Frigate | 45 | 23 | [Simulated](simulator.md#hours-to-each-big-ship) |
| First doctrine | 45 | 23 | Budget below |
| First city: 5,000 people, 235,000 cr | 50–65 | 25–33 | Colonies plan: two weeks from founding |
| Cruiser, Neutronium ward, hazard 5 | 80 | 40 | [Simulated](simulator.md#hours-to-each-big-ship) |
| First near stronghold beaten | 80–95 | 40–48 | With the first cruiser. Estimate |
| Capital ship | 135 | 68 | [Simulated](simulator.md#hours-to-each-big-ship) |
| First far stronghold beaten | 135–155 | 68–78 | Estimate |
| **Flagship** | **225** | **113** | Decided by Jack, 2026-12-30, after the [simulator](simulator.md#hours-to-each-big-ship) measured 224 hours with the mining frigate as the first big ship. |
| Every open project and 2 doctrines | 245–295 | 123–148 | Budget below |

Three playing styles, by when they get there:

| Milestone | 30 minutes a day | 2 hours a day | 4 hours a day |
|---|---|---|---|
| Meridian | 3 weeks | 6 days | 3 days |
| Frigate | 13 weeks | 3 weeks | 11 days |
| Flagship | Over a year, sooner with help | Nearly 4 months | 8 weeks |

Selling limits, research and building carry on while a player is away, so short sessions earn more for each hour than long ones. Someone with 30 minutes a day should therefore be faster than this table, which only divides the hours.

### Speeding up the tier III drive

The wait is caused by the price of one project, Grav-Forging. Measured with the 30-day simulator on the code of [PR 46](https://github.com/jackwhelan/voidwright/pull/46), changing only that price:

| Price of Grav-Forging | 1 player | 3 players | 20 players |
|---|---|---|---|
| 340 Industrial, 60 Precursor, 1 relic (until 2 January 2027) | 14 h | 12 h | 16 h |
| **120 Industrial, 20 Precursor, 1 relic** | **4 h** | **2 h** | 14 h |
| 120 Industrial, 20 Precursor, no relic | 4 h | 4 h | 10 h |

These are the hours from a Meridian to the drive, against a target of 4 to 6. The simulator reports steps of 2 hours for these small groups, because it averages whole sessions of play.

- **Built** on 2 January 2027, for 30,000 cr, 60 Industrial and 20 Precursor Data, without a relic: [the results](what-is-left.md#2-a-quicker-tier-iii).
- **Settled in the production plan:** 120 Industrial, 20 Precursor Data and 1 relic, and relics return twice as fast.
- **Groups run short of relics.** Studying a relic is the scripted players' only source of Precursor Data. Real pilots can also get it from ruins on planets, which the simulator leaves out.
- **Faster relics solve it.** With relics returning twice as fast as well, the production plan measured **6 hours with 20 players**, in one run. Runs differ by a few hours.

### What a pilot can afford

The production plan owns the full ledger, on [its own page](ledger.md). What it settles for this one:

- **Income:** 36,000 cr a day at the normal selling limit for a pilot at 2 hours a day, and half that at the lowest. That is 4.1 or 2.0 million cr in 225 hours.
- **The limit does not tighten while active pilots hold less than 60,000 cr on average.** On a server it depends on everyone, so it can still fall while one pilot saves.
- **Job fees** are 5% a step, or 2.5% at the pilot's own station. The final hull of a big ship has none.

| Cost of a flagship, for a lone pilot | Credits |
|---|---|
| Everything up to a full set of tier III | about 295,000 |
| Ship research ([its plan](capital-ships.md#ship-research)) | 894,000 |
| Deep Wards, Siege Shielding, Slipstream, and Fortified Outposts on the way | 149,000 |
| Job fees for one ship of each big class, at the pilot's own station (549,000 elsewhere) | 275,000 |
| Dry Dock, Great Slip, crew | about 120,000 |
| Fuel and wages of the big ships | 131,000 |
| Six AI ships, for 112 days | about 600,000 |
| **Total** | **about 2,460,000** |

- **It fits, and money is not what takes longest.** With ore, data, relics and yard time counted, the [simulated pilot](simulator.md#hours-to-each-big-ship) needs 224 hours with the mining frigate, or 279 with the fighting one, and has credits to spare.
- **At the lowest limit it does not fit.** With the fighting frigate the flagship was not built within 300 hours.
- **A city (235,000 cr) or a doctrine (120,000 cr)** can be paid from what is left over along the way.
- **Colonies help a captain.** They dig ore for the ships: with colonies and the fighting frigate the flagship took 225 hours instead of 279.

## The research tree from tier 3 up

Tiers 1 and 2 stay as they are. This table replaces tiers 3 to 5 of the [research plan](research.md#the-tree).

| Branch | Tier 3 | Tier 4 | Doctrine |
|---|---|---|---|
| **Industry** | Cryo-Catalytic Refining ★, Fusion Assembly ★ | Grav-Forging ★ | Master Foundry |
| **Shipwright** | Heavy Hull Yards ★, Explorer Hull Yards ★, Shielded Holds | Frigate projects, then the [ship line](#the-ship-line) | Prototype Bureau |
| **Exploration** | Expedition Rovers, Anomaly Mapping | Precursor Slipstream Matrix ★, Deep Wards | Pathfinder |
| **Defence** | Fortified Outposts, Convoy Doctrine | Siege Shielding | Warden |
| **Planetary** | Extreme Habitats, Colony Specialisation | Climate Works, Caretaker Systems | Worldshaper |
| **Commerce** | Relay Networks | Remote Trading | Trade Magnate |

★ is built. The tree grows from 29 projects to about 62: 13 others, 14 in the ship line and 6 doctrines.

**Everything except the six doctrines is open to every player.** A doctrine comes after the tier 4 project of its branch and unlocks no other project. No ship, city, expedition or ward needs one. The limit of 2 therefore only decides which bonuses you hold.

### What must be built before launch

This phase comes after strangers join, but earlier phases need some of these projects. Each is built with the feature it unlocks:

| Built in | Projects |
|---|---|
| Already built | Everything marked ★, including Precursor Slipstream Matrix, which the flagship needs |
| **Phase 5, production**, before launch | Deep Wards, Anomaly Mapping |
| **Phase 5A, ships**, before launch | The ship line at tiers 3 to 5: Freighter, frigates and cruisers |
| **Phase 6, living colonies**, before launch | Expedition Rovers, Extreme Habitats, Colony Specialisation, Caretaker Systems |
| **Phase 7, late game**, after launch | Shielded Holds, Fortified Outposts, Convoy Doctrine, Relay Networks, Siege Shielding, Climate Works, Remote Trading, the ship line at tiers 6 and 7, and all six doctrines |

Siege Shielding is needed only for capital ships, which arrive in the same phase. Nothing before launch waits for a project from after it. The first phase that needs tiers above 4 also raises the limit on tiers in the data file.

### New projects

| Project | Tier | Gives | Needs first | Designed in |
|---|---|---|---|---|
| **Shielded Holds** | 3 | 25% of your cargo survives the loss of your ship and goes to your Cradle warehouse. Never relics or crates. | Heavy Hull Yards | Here |
| **Expedition Rovers** | 3 | More crew and equipment | Survey Probes | Colonies |
| **Anomaly Mapping** | 3 | Smaller circles around unusual readings | Survey Probes | Production |
| **Fortified Outposts** | 3 | Each defence level counts 4 defence points instead of 3 | Patrol Escorts | Here |
| **Convoy Doctrine** | 3 | Each escort counts 3 defence points instead of 2 | Patrol Escorts | Here |
| **Extreme Habitats** | 3 | Colonies grow past Settlement on worlds of 1.8 g or more and on volcanic worlds | Colony Domes, Hostile Environment Suits | Colonies |
| **Colony Specialisation** | 3 | Choose industry, science, farming or trade | Colony Domes | Colonies |
| **Relay Networks** | 3 | [Relay passes](#relay-passes) and discounts | Jump Relays | Here |
| **Deep Wards** | 4 | Both wards for ships. Built as two projects, [Voidglass Wards and Neutronium Wards](wear-and-wards.md#after-jacks-review) | Grav-Forging | Production |
| **Siege Shielding** | 4 | Raids are 25% weaker, and the warning lasts 40 minutes instead of 20 | Fortified Outposts | Here |
| **Climate Works** | 4 | Slowly improves one bad trait of a planet | Extreme Habitats | Colonies |
| **Caretaker Systems** | 4 | Colonies use 25% fewer maintenance parts, and governors can spend a reserve fund while you are away | Colony Specialisation | Colonies |
| **Remote Trading** | 4 | Place orders at any station where you have goods stored | Relay Networks | Here |

### The ship line

A long lane of its own at the end of Shipwright. The ship plan owns its ships and projects. This page sets where it joins the tree and what it may cost.

| Tier | Class | Ready by | Needs from other branches | Research for the whole tier |
|---|---|---|---|---|
| 3 | Freighter | – | – | 14,000 cr |
| 4 | Frigates | 45 h | Grav-Forging | 170,000 cr |
| 5 | Cruisers | 80 h | **Deep Wards** | 250,000 cr, 1 relic |
| 6 | Capital ships | 135 h | **Siege Shielding** | 280,000 cr, 2 relics, 4 Hive cores |
| 7 | Flagship | 225 h | **Precursor Slipstream Matrix** | 180,000 cr, 2 relics, 12 Hive cores |
| | **Total** | | | **894,000 cr, 5 relics, 16 Hive cores** |

- That is one less than the agreed 6, because Grav-Forging needs no relic since 2 January 2027.
- **Each class from cruisers up needs one project from another branch.** The way to the flagship then passes through mining, exploring and defending, instead of being one long bar to fill.
- **Data** comes to about 8,300, of which 5,500 Industrial. That is 73 hours of mining, spread over the 160 hours after the tier III drive.
- **Time:** at most 24 hours for one project, except 72 for the last.
- **Frigates and cruisers** come before strangers join, so tiers 4 and 5 of this line, Deep Wards and Grav-Forging must be ready by then. Capital ships and the flagship come with this phase.

### Doctrines

> The effects below are out of date. [The newer ones](what-is-left.md#5-doctrines) fit the game as it was built.

A doctrine is a choice, not a tier. Each needs one tier 4 project of its branch, and costs **120,000 cr, 1,000 data, 24 hours and 2 relics**. The research plan said 3 relics, but two doctrines would then cost as many relics as the whole ship line.

| Doctrine | Gives |
|---|---|
| **Master Foundry** | Modules you make carry your name and do 5% better at their main job. The old 8% would be close to half a tier. |
| **Prototype Bureau** | Design your own variant of a chassis and sell copies. The rules are in the ship plan. |
| **Pathfinder** | Open a jump lane of up to 300 LY for one hour, once a day, for anyone you allow. You can charge a toll. |
| **Warden** | Choose one system. Every player's holdings there get 6 defence points. Owners can agree to pay you up to 500 cr a day. You can move it once a week. |
| **Worldshaper** | Turn one planet into a garden world, over weeks. The rules are in the colonies plan. |
| **Trade Magnate** | One of your markets charges no listing fee, and shows prices at every market joined to it by relay. The 3% sale fee stays, because it takes credits out of the game. |

- You hold 2 of 6. Switching costs the full price of the new one, and the old one stops working at once.
- Two of them help other players on purpose, so late players are useful to new ones.
- In solo, Warden and Pathfinder only serve yourself, so they get twice the points and two lanes a day.

### Relics

With the production plan's faster rate, about two relics a week return for each active player. That is 26 in the 90 days to a flagship.

| Use | Relics |
|---|---|
| Ship line | 5 |
| Deep Wards, Siege Shielding, Slipstream | 3 |
| **Needed for a flagship** | **8** |
| Climate Works, Caretaker Systems, Remote Trading | 3 |
| Two doctrines | 4 |
| **Everything** | **15**, plus some to study for Precursor Data |

That leaves about 11 to study or trade. [Strongholds](#hive-strongholds) give more, for pilots who fight instead of search.

## Raids

### Raids as built

Built on 31 December 2026, in one piece with the battles, as Jack chose. The rules are in `server/internal/sim/raids.go`, the numbers under `raid` in `encounters.json`, and the [wiki page](../wiki/raids.md) has them for players. The rest of this chapter is the plan. What differs from it:

- **No coolant. Defences wane instead**, and the better they are, the longer they hold. Jack decided on 2 January 2027 that nothing should be safe for good: "i dont want settlements to be able to be left totally alone indefinitely". They hold for 3.5 days and half a day more for each point of the place, then lose 10% a day. Jack chose half of the first proposal. Maintenance parts restore them from anywhere, or a governor does it from the colony's own store, which makes it part of the same chore as [maintenance](maintenance.md).
- **More bases draw more raids**, as Jack chose: the clock runs once as fast for every 3 places, without a highest number. While a player is away it stays at 4 days, and at most 3 raids.
- **Turrets and shields can be shot down in the fight**, and stand again after it. Jack's rule is that whoever wins on paper also wins the fight, so at least half stay up at a place with enough points, and the points still decide.
- **The Warden doesn't count yet**, because doctrines aren't built. Whoever builds it adds it in `defencePointsLocked`. The Aegis Spire counts for 6. [Wards in colonies, Fortified Outposts and Siege Shielding](what-is-left.md#4-defence-and-salvage) are built since 2 January 2027.
- **Neighbours are called at the warning**, not when the drones arrive, and only if the defences are not enough.
- **Helpers are paid only if every wave is destroyed**, not when defences drive off the rest. Jack added on 2 January 2027 that an owner whose defences need no help earns 25% of the reward, and that no raid reward has a limit of once a day: "if the user is playing enough they should get rewarded".
- **Repair now** has a price for each size of place, from 250 cr for an outpost to 10,000 cr for a badly damaged city, and buys the parts that are missing. Jack asked for prices that grow with the place on 2 January 2027; before, no repair cost more than 3,000 cr.
- **Damage slows a colony's mines and Labs only.** Food, people and wages are untouched. At a station it slows the owner's own workshop jobs.

Still open: phone notifications of warnings (with the [others](app-stores.md#phone-notifications)), and raids on stations' markets or services, which stay out on purpose.

### What players do, and why it is fun

A warning arrives: Hive drones will reach your mining colony in 20 minutes. You can fly there and fight beside your own turrets, call friends, empty the stores, or trust your defences and carry on. Between raids you decide what is worth protecting, and see exactly whether it is enough.

### What a raid can and cannot cost

| | You can lose | You can never lose |
|---|---|---|
| **Stored goods** | Up to 25% of the ore in the stores of one holding | Goods in warehouses, on ships or in transit. Food and other supplies, relics, data, crates and components. |
| **Work** | One holding works 25% or 50% slower until repaired | Research, building jobs, and the income of other holdings |
| **Buildings** | Nothing | Upgrade levels, tiles, buildings, people, the colony itself |
| **Services** | Nothing | Docking, markets and relays keep working for everyone |
| **You** | The usual risks, if you choose to fly there | Credits, your ship while you are away |

### While you are offline

Jack's rule is at most 3 raids for each absence. Everything else here is a proposal.

**How far apart.** The raid clock runs at a quarter of its speed while you are away, so raids are **4 days apart**. The first comes when the clock was already due, somewhere in the first 4 days. After the third, nothing more happens until you log in.

| Away for | Raids |
|---|---|
| A night, or a day | Usually none, never more than 1 |
| A weekend | 0 or 1 |
| A week | 1 or 2 |
| 12 days or more | 3, and then no more |

**What they take.** Each takes a share of what is left. The worst case is all three on the same holding:

| Your defence points against each raid | One raid | Three raids, same holding |
|---|---|---|
| Less than half | 25% | **58%** |
| At least half | 10% | 27% |
| Enough | Nothing | **Nothing** |

- **A basic outpost** will fill its stores in 6 to 9 hours, at the production plan's new and slower rates, with ore worth about 2,500 cr. One raid takes at most about 650 cr of that, or 2 hours of digging. Three take about 1,500 cr, or 3 to 5 hours.
- **A city** digs ore worth about 29,000 cr in a 10-hour day. With one day's ore in store, one raid takes at most about 7,000 cr of it and three about 17,000. The exchange buys 36,000 cr a day from a 2-hour pilot, so even this is under half a day's sales.
- Goods moved to a warehouse are safe, so AI haulers are also a defence.
- With several holdings the raids spread out, because the same one is not hit twice in a row. While away, a large empire is not raided more often than a small one.
- **Defences are never weakened by damage**, so a first lost raid does not make the next one worse. They do [wane with time](#raids-as-built), and Empire shows for how many days they hold.

**No raid causes a shortage.** Farms that feed their own colony are not slowed by damage, and raids take ore, never food or other supplies.

**Slower work does not add up.** After several raids the holding has the worst slowdown of them, 50% at most. A new raid starts the 24 working hours of repair again, and one **Repair now** fixes everything at the price of one repair. A holding pauses after 8 hours without you, so damage from later raids costs no output until you are back.

**What warning you get.**

- **Before you leave:** the Empire screen always shows when the next raid would come if you stay away, such as "next raid in about 3 days, defence 5 of 8". You can empty the stores or add a turret first.
- **While away:** nothing in the game can reach you. If the app gets notifications and you allow them, one arrives 20 minutes before each raid. You can then log in and fight it.
- **When you return:** one report lists every raid, what it took and what to repair. No new warning starts in the first 10 minutes.

If you log off during a warning, that raid still comes, and counts as the first of the three.

### Raids and neglected colonies

Neglected colonies can revolt or fall into ruin, by the [maintenance rules](maintenance.md). Raids and neglect are kept apart:

- **A raid never pushes a colony towards revolt or ruin.** It takes ore and slows work, but does not touch condition, morale or supplies.
- **Two weeks away is always safe**, even with 3 lost raids.
- **What a colony makes for its own upkeep is not slowed by raid damage**: food, life support and maintenance parts. Otherwise a raid could cause neglect after all.
- **Repairing raid damage never uses the colony's own reserve of parts.** They come from your hold or a warehouse.
- **The two slowdowns do not multiply.** A colony that is both damaged and run down works at the worse of the two rates, never below half.
- **Neglect does not weaken defences.** Points stay the same at any condition.
- **Holdings still pause after 8 hours**, with their coolant and raid repairs. Only the maintenance clocks keep running.
- **Independent colonies and ruins are not raided.** If a colony is lost during a warning, that raid is called off.

The colonies plan covers exploring ruins and winning back a revolted colony, so this phase adds nothing there.

### When they come

| Rule | Number |
|---|---|
| Each pilot has a raid clock | A raid every 24 hours on the clock |
| While you play | The clock runs at full speed |
| While you are away | A quarter of the speed, until 3 raids have come |
| Result | About every 3 days at 2 hours a day, and every 4 at 20 minutes a day |
| Clock starts | With your first holding outside the Core |
| After a login | No warning in the first 10 minutes |
| At one time | One raid for each pilot, and one in each system |
| First raid | Always the weakest kind, and it cannot cost anything |

The target is one holding outside the Core. Those with more levels and more stored ore are chosen more often, never the same one twice in a row unless it is the only one.

### Defence points

All your holdings in the system count together, and the total is compared with the strength of the raid. The numbers are chosen so that the defences in the [NPC plan](npcs.md#protection) are exactly enough or better.

| Source | Points |
|---|---|
| Turret tile | 2 |
| Shield pylon tile | 1. This is the first use of station shields. |
| Turret or pylon without coolant | Half. Outside the Core each uses 1 coolant every 4 hours, by the production plan, and none while your holdings are paused. |
| Defence level of an outpost or colony | 3 |
| AI escort in the system | 2 |
| Voidglass ward on a colony | 4 |
| Neutronium ward on a colony | 9 |
| Aegis Spire, a grand project of the colonies plan | 6, for every holding in its system |

A Spire and a [Warden](#doctrines) do not add up: a system gets 6 points from them, not 12. Otherwise the two would drive off every raid up to hazard 3 from holdings with no defences of their own.

| Hazard of the system | Raid strength | Enough for a station | Enough for a colony |
|---|---|---|---|
| 1 | 3 | 1 pylon, 1 turret | Defence 1 |
| 2 | 5 | 1 pylon, 2 turrets | Defence 2 |
| 3 | 8 | 2 pylons, 3 turrets | Defence 3 |
| 4 | 13 | 3 pylons, 4 turrets, 1 escort | Defence 3 and a Voidglass ward |
| 5 | 18 | 4 pylons, 5 turrets, 2 escorts | Defence 3 and a Neutronium ward |

| Your points against the raid | Result |
|---|---|
| As many or more | Driven off. Nothing lost. |
| At least half | 10% of stored ore lost, and work is 25% slower |
| Less than half | 25% of stored ore lost, and work is 50% slower |

### Fighting one yourself

1. The warning names the holding, the time, the strength and your points. The system appears on your map.
2. At the end of the warning, drones arrive in 2 waves (hazard 1 and 2) or 3 waves, in the same groups as [distress calls](../wiki/combat.md#distress-calls). Hazards 4 and 5 need new groups, led by two and three Sentinels.
3. Every pilot within 100 LY (60 until Jack asked for more on 2 January 2027) is called when the drones arrive, and can help.
4. Your turrets really shoot. Each wave destroyed takes its share off the raid's strength.
5. After 10 minutes, or when no pilot has been there for 1 minute, what is left of the strength is compared with your points.

So one good pilot can save a badly defended holding. If you die, the raid carries on without you.

| Hazard | Each helper gets |
|---|---|
| 1 | 300 cr, 15 Combat Data |
| 2 | 600 cr, 30 Combat Data |
| 3 | 1,000 cr, 50 Combat Data |
| 4 | 1,400 cr, 70 Combat Data |
| 5 | 1,800 cr, 90 Combat Data |

A helper has done 100 damage. Each pilot is paid for **every raid** they help to destroy, and turrets alone earn their owner a quarter ([as built](#raids-as-built)).

### Repairs

- A damaged holding repairs itself in 24 working hours, which is 2 to 3 days for most players.
- **Repair now** costs more the bigger the place is ([prices](../wiki/raids.md#repairs)), plus 2 maintenance parts (4 after heavy damage). The plan had been 10% of what the holding cost.
- It works from anywhere, and takes parts from your hold or any of your warehouses.

### NPC colonies and other people

- Raids **never** hit NPC colonies or stations. They are always defended well enough for where they stand.
- An NPC colony can ask for help as an ordinary distress call. If nobody comes, nothing happens to it.
- Goods other players keep in the warehouse of your station are never touched.
- Holdings taken over by an NPC stop being raided.

## Hive strongholds

**Built on 1 January 2027**, in one piece. The [wiki](../wiki/strongholds.md) has the rules as players meet them, and `encounters.json` and `drones.json` the numbers. This section says why they are so.

**Decided by Jack, 2027-01-01**

| Question | Jack's choice |
|---|---|
| Near first, or near and far? | Both in the first version |
| Does damage last between visits? | **No, it must fall in one go.** The plan had proposed 3 days. |
| Who gets the peace? | **Only those who fought**, not every owner nearby, as the plan had proposed |
| Which of three looks? | All three, so there is a third stronghold between near and far |

**Changed by Jack, 2027-01-02, after the decision report**

| Question | Jack's choice |
|---|---|
| Who can beat the far one? | **Only with a capital ship there** |
| The reward? | **Twice the goods, the same credits**, with **a fixed part for everyone and the rest by damage**, instead of the same for everyone. Jack first chose twice as much of everything, and took back the credits when they [were measured](#effect-on-the-economy) |
| When is it whole again? | After **5 minutes** without a pilot, not 2 |
| When does the next one appear? | After **3 days**, not 7, still somewhere else |

How that works, chosen by Claude:

- **Each pylon of the far one has a shield that only capital ships break** (`seal` in `encounters.json`). So the big ship has a job that nobody else can do, and its friends are needed afterwards. It is **as strong as before**, as Jack chose, although the capital ship counts as four pilots and makes it harder by being there.
- **More pilots, more rewards, but only for real work.** Each adds one reward to what is shared with 20,000 damage, about half of what each does in the group it is built for, and less with less. Before, a second account earned a whole reward with 3,000 to 5,000 damage.
- **Hive cores and relics** are split by largest remainder. The 7 days without raids are for everyone who did the least needed, whatever their part.
- **The fixed part is 30%** (`fixedShare`). With seven Aegis, a Haven gets 14% and so as much as they do.
- **On a shared server, more drones come for one pilot alone at the far one.** Jack wants a fully equipped Monolith, well flown, to win alone in solo, but ideally not online, to encourage playing together. So up to 8 drones are around it instead of 5, and groups are 55% of their full size instead of 35% (`aloneShare`). A heart that heals was built first, and Jack chose drones instead. Any damage makes another pilot company, as Jack chose. Two pilots never meet this, so a group's fight stays as it was. Escorts are no company. A Leviathan counts as six pilots and is exempt (`aloneBelow`), also Jack's choice.
- **Damage done, damage taken and repairs all count as taking part**, as Jack chose, and only damage done counts for the other 70%. Damage taken adds nothing to what is shared. A ship left without orders keeps earning, also Jack's choice: a parked big ship did 5,300 to 11,600 damage in 15 minutes with its small guns, enough for the fixed part.

**Chosen by Claude**

- **One of each level at a time**, and beating one shows its helpers the next. The far one is meant for [capital ships](capital-ships.md#step-9-in-detail): a Monolith can take it alone in solo, and should have company on a shared server.
- **Smaller than planned.** With "in one go", a fight must fit in one sitting, so the parts have 156,000 to 343,000 hull and shield in all instead of 238,000 to 570,000. The heart grows by 25% for each pilot beyond the intended number.
- **Covered parts do not shoot.** All parts shooting at once did several times what a cruiser can take.
- **Fewer pilots, fewer drones**, down to 35%, and the worst drones of each group stay away first.
- Solo has the same hull as a server. The plan had 60%, but fewer drones already make it possible alone.
- A raid's clue is for the stronghold closest to the raided place. Raids themselves don't depend on strongholds: whoever has none nearby is still raided.

**Measured** with scripted pilots who never die or flee (`TestSieges`). People take about half as long again:

| | Near | Middle | Far |
|---|---|---|---|
| The intended pilots in tier III Aegis | 4: 7 min | 6: 6 min | 7 with a Monolith: 9 min, with a Haven: 14 min |
| A capital ship alone | Monolith: 5 min | Monolith: 8 min | Monolith: 12 min in solo. Leviathan: 10 min |
| A Monolith and one Aegis | | | 10 min |
| Ramparts | 1: 16 min | 2: 11 min | 2 with a Haven: 18 min |

With ships that can be destroyed, from 12 starting places around the far one, with all research, tier III parts and three Siege Batteries:

| One pilot alone | Wins | Lowest hull in a win |
|---|---|---|
| Monolith in solo, braces and steers out of the beams | 12 of 12, in 11 min | 8% to 34% |
| Monolith in solo, sits still and never braces | 9 of 12, in 10 min | 1% to 48% |
| Monolith online, careful or not | 0 of 24 | |
| Monolith online, careful, with 6 escorts | 1 of 12 | 12% |
| Leviathan online, careful or not | 24 of 24, in 8 min | 100% |

Without research the careful Monolith lost in solo too. `TestCapitalShipsAloneAtTheFarStronghold` repeats four starts of the first, third and last.

A Rampart alone takes about 2,800 damage a minute at the near one, and its shield brings back up to 2,700. One Aegis alone would need 28 minutes for the near one.

**Where things are:** the rules in `server/internal/sim/strongholds.go`. The pictures are files, because drawing them takes a phone too long: `scripts/strongholds/draw.mjs` makes them, in about two minutes, from the same flesh, bone and eyes as the Hive's ships (`src/client-view/art/hive-hulls.ts`). `pylonAt` and `hangarAt` must match the pictures.

**Not done:** a load test with 15 large ships, and trying it on a phone or with several people.

## Salvage choices

> Replaced by [one button and a ring](what-is-left.md#salvage-that-rewards-nerve), which is built.

Left over from [combat](combat.md#reasons-to-fight). Today a wreck has one button. It gets three, and the choice is made once for each wreck:

| Choice | Time | You get |
|---|---|---|
| **Grab** | As now | The goods, as now |
| **Strip** | 15 seconds | The goods, and a 30% chance of one part |
| **Study** | 10 seconds | Half the goods, and the Combat Data again |

| Hazard | Part from stripping | Value |
|---|---|---|
| 1 | Hull frame or circuitry | about 200 cr |
| 2 and 3 | Power unit | 515 cr |
| 4 and 5 | Grav coil | 1,246 cr |

- You must stay close. Being hit starts the time again, and working on a wreck raises ambush risk, as salvage does now.
- The chance is fixed when the drone dies, so leaving and returning changes nothing.
- Wrecks of players offer only Grab. Drones launched by carriers and strongholds still leave none.
- Parts cannot be sold to the exchange, so this adds goods and no credits.

## Relay passes

> Dropped. The [friends list](what-is-left.md#one-friends-list) takes their place.

Needs Relay Networks. For the owner of a relay with a toll:

- **Pass:** 7 days of free jumps through all your relays, at a price you set, up to 50,000 cr. 3% leaves the game, like a sale.
- **Friends:** up to 20 pilots who pay nothing.
- A later change of toll does not affect a pass. If a station is made private, its pass holders can use it until their pass ends.
- If the owner deletes their account, the relay becomes free or an NPC's, and passes end.

## On a phone

| Screen | What is on it |
|---|---|
| **Warning** | A banner with the holding, the time left and one line: "Defence 5 of 8. You would lose about 24 ore." Buttons: **Show on map**, **Collect** (if you are there), **✕**. |
| **Empire → Summary** | A shield mark on each holding: green if safe, amber or red if not. Tap it to see the points and what to add. |
| **Report** | After a raid, or at the next login: who fought, what was lost, and **Repair now** |
| **Tech** | One branch at a time as a list. Tiers 5 to 7 appear only in Shipwright. A project from another branch that is needed shows its name and jumps there. Doctrines are a screen of six cards with "0 of 2 chosen". |
| **Stronghold** | One bar for the part you are fighting, and dots for the parts left |
| **Wreck** | Three buttons, with the time and the chance on each |

A phone notification for a raid warning would help, but only if the player turns it on. The launch plan decides whether the app gets notifications. No rule here depends on them.

## Effect on the economy

| | Effect for each active player in a week |
|---|---|
| Raid rewards | No limit, as Jack decided. Worked out for 2 hours of play a day: 2 to 4 raids a week on up to 12 places, 660 to 7,100 cr, and about 7 on 30 places. Pilots who also fight each other's raids earn more. |
| Strongholds | On average at most 52,500 cr, if a pilot helps to beat all three as often as they return. It was 22,500 cr until 2 January 2027 |
| Defences for one system | A sink of 3,000 to 15,000 cr, once |
| Repairs | A sink of 250 to 10,000 cr a raid, and a steady use for maintenance parts |
| Research from tier 4 up | A sink of 1.2 to 1.5M cr over the whole late game |

A 2-hour player sells for up to 252,000 cr a week at the normal limit. Since 2 January 2027 all three strongholds together can add up to 21% to that, for pilots who already have the largest costs. They added at most 9% before.

**Measured on 2 January 2027** with `simulate-economy`, 10 players for 90 days. For this test only, every scripted pilot with an Aegis won an average reward from the near and the middle stronghold each time they returned, for an hour and a half of play and no fuel. Only the credits were counted: selling the goods of both would add about 6,000 cr to each 12,500, but they are worth more for research and modules. So this is close to the most the credits can do:

| Strongholds | Runs | Growth a week over 28 days | Credits for each pilot at the end |
|---|---|---|---|
| None | 6 | 1.5 to 20.4%, 7.7% on average | 15,500 |
| 12,500 cr every 7 days, as before | 3 | 2.3 to 8.2%, 5.2% on average | 14,500 |
| 12,500 cr every 3 days, **as now** | 6 | -0.2 to 14.5%, **9.1% on average** | **18,200** |
| 25,000 cr every 3 days, not built | 6 | 9.1 to 21.0%, 15.0% on average | 29,200 |

They now bring in 7% of all new credits instead of 4%. The target is under 5%. Chance alone moves single runs by up to 14 points, so the difference from no strongholds at all is too small to be sure of. If real players show too much growth, a longer wait for the next one is the next thing to try.

**Casual players** meet about one raid in 4 days. The first is free, a basic outpost loses at most about 650 cr of ore to one, and one defence level (1,250 cr) stops raids in the Frontier completely. Someone who stays in the Core is never raided.

## Solo and server

| | Server | Solo |
|---|---|---|
| Raids | As above | The same. Raids that came while the game was closed are worked out when you open it. |
| Help | Pilots within 100 LY | Nobody, so defence points count 25% more |
| Strongholds | Shared by everyone | Your own, by the same rules |
| Relay passes | Yes | Not shown, as nobody else uses your relays |
| Doctrines | As above | Warden and Pathfinder are stronger |

The rules live in `server/internal/sim/`, with numbers in `server/internal/catalog/data/`.

## Technical notes

**Data files**

- `encounters.json` gets `raid` and `stronghold`. `drones.json` gets the three parts of a stronghold as drones that do not move, so shooting, armour and marked beams work without new code.
- `research.json` allows tiers up to 7 (tier 5 already with cruisers) and gets a `doctrine` flag. The check at start must refuse unknown needs and effects, as now.
- Encounters treat hazards above 3 as 3 today. Groups for hazards 4 and 5 lift that.

**Saved**

| What | Where |
|---|---|
| Raid clock, raids since the last login, raid under way, last target | With the player |
| Damage and working hours left | On the outpost, colony or station |
| Doctrines | With the player, as finished projects with a flag |
| Passes and friends | With the owner's player record |
| Strongholds: place and when they return | In the world state, as nests are. Clues and peace are with the player. |

**Messages.** All new fields are optional, so older apps carry on without them.

- The owner's snapshot gets `raid` and a defence total for each holding.
- Calls to other pilots reuse distress calls, with a new kind.
- New commands: `REPAIR_HOLDING`, `CHOOSE_DOCTRINE`, `SALVAGE_WRECK` with a choice, `SET_RELAY_PASS`, `BUY_RELAY_PASS` and `SET_RELAY_FRIENDS`.

**Bringing it to a live world**

- No system moves and no goods change, so there is **no new map and no restart**. Missing fields mean no damage, no doctrine and a raid clock at zero.
- Raids start 7 days after the update, and for each pilot only once they have logged in after it, with the defence marks shown from the first day. By then there are real players with undefended holdings, unlike now.
- Finished projects stay finished, even if a new need is missing.
- Every step has a switch in `rules.json`, so an operator can turn raids or strongholds off without a rollback.

**Load.** Raids run as fights only where a pilot is. The rest are one comparison. A stronghold is the heaviest fight in the game: up to 15 large ships, 14 drones and 7 parts.

## What this needs from other plans

| Plan | Needed |
|---|---|
| **Production and economy** | Settled: Grav-Forging, relics, job fees, AI ship upkeep and the selling limit. Still needed: maintenance parts for repairs, and Deep Wards. |
| **Ship building** | Ship research kept within the budget above. The three needs from other branches added to its projects: Deep Wards, Siege Shielding and Slipstream. |
| **Living colonies** | Wards for colonies, and defences placed as buildings that still add up to levels 0 to 3. Damage shown on the surface. The rules of Climate Works and Worldshaper. Colonies must keep working at 50% or more. |
| **App stores and launch** | A load test of a stronghold with 15 large ships. A decision on notifications. |

## Build order

Each step can be released by itself. Steps 1 and 2 can come before the rest of the phase.

| Step | Contents | Needs | Size |
|---|---|---|---|
| 1 | **Salvage choices** | – | Small |
| 2 | **Relay Networks**: passes and friends | – | Small |
| 3 | **Defence points**: the total and marks in Empire, with no raids yet | – | Small |
| 4 | **Raids that resolve themselves**: clock, warning, loss, repair, report | 3, maintenance parts | Medium |
| 5 | **Raids you can fight**, with help and rewards | 4 | Medium |
| 6 | **Tier 3 and 4 defence projects**, raids at hazards 4 and 5 | 5, wards | Small |
| 7 | (Built) **Near stronghold**, clues and peace | 5, cruisers | Large |
| 8 | (Built, before capital ships) **Middle and far strongholds** | 7, capital ships | Medium |
| 9 | **Doctrines**, one at a time: Warden, Master Foundry, Trade Magnate, Pathfinder, then the two owned by other plans | 6 | Large |
| 10 | **Remote Trading and Shielded Holds** | 2 | Small |

The ship line follows the ship plan's own steps.

## How it will be tested

| What | How |
|---|---|
| Results stay as recorded | The shared scenario gets a raid that is driven off, one that is lost, a repair, a doctrine and each salvage choice |
| Nothing is lost that should not be | A test raids every kind of holding thousands of times and checks the table of what can never be lost |
| Raids and neglect | A test leaves a colony alone for two weeks with 3 lost raids, and it must still belong to its owner |
| Offline promise | A test logs a pilot out for a month at every point of the clock and of a raid. It allows 3 raids at most, 4 days apart, and no holding may lose more than 58% of its ore. |
| Defences match the NPC plan | A test checks each row of NPC defences against the raid of that hazard |
| Tree | Every project except the doctrines can be reached with no doctrine at all, there are no circles, and the ship line stays within its budget |
| Fights | Scripted pilots, as with nests: 1, 2, 4 and 8 pilots, tier III and each ship class |
| Timeline | The simulator learns to buy defences, get raided, and build ships up to the flagship. It runs for 90 days with 1, 3 and 20 players and reports the hours to every milestone on this page. |
| Economy | The same runs, against the [usual targets](economy.md#how-we-know-it-works) |
| Phone | The warning, the tree and a stronghold at 360 px wide |

## Risks

| Risk | Answer |
|---|---|
| Raids feel like a chore | Good defences end them for 5 to 14 days at that hazard, and governors keep them up. Watch how many warnings are ignored, and slow the clock if it is most. |
| Raids are too weak to matter | Raise strength before raising losses. The limits while offline stay. |
| Players bait raids for rewards | The owner's clock cannot be hurried, and there is one raid at a time |
| Strongholds become a job for the strongest few | Rewards are once a week, and 4 pilots in tier III ships can beat the near one |
| Nobody online to help | The near stronghold can be beaten alone in a cruiser |
| The flagship takes much longer than 225 hours | Ore is the slowest part, then research data. Cut those first. The simulator measures each change. |
| Doctrines unbalance markets | Bonuses are small, and the sale fee never goes away |
| 62 projects overwhelm new players | Tiers 5 to 7 stay folded until a pilot owns a Meridian |
