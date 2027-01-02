# Expansion plans

**Picking up the work?** The [handover page](../HANDOVER.md) says what is open. **[What is left, and in which order](what-is-left.md)** plans everything that is not built yet, and goes before the older pages where they differ. **[People, hunters and events](people-and-events.md)** adds the ideas Jack picked on 2 January 2027, and has the order for everything from piece 4 on.

Plans that are really one system, and one for publishing the game. Indented pages belong to the plan above them.

- [Economy](economy.md): players make and trade almost everything, and the total money supply stays under control.
  - [The ledger](ledger.md): what pilots earn, every cost, and how to reach the growth target. It holds the shared prices.
  - [Markets](markets.md): haul contracts (built), prices that show their age, the guest gift limit (built) and simulated traders.
- [Production](production.md): refining, components and player-built gear. Steps 1 and 2 are built.
  - [Maintenance parts, wards and very rare ores](wear-and-wards.md): upkeep for AI ships, and protection for the outer galaxy.
- [Resources](resources.md): 8 new ores, spread unevenly, with a few found in 5% of systems or fewer.
- [Research](research.md): what is built, 32 projects so far. The [late game plan](late-game.md#the-research-tree-from-tier-3-up) takes the tree to about 62, with [changes](what-is-left.md#what-it-does-to-the-research-tree).
- **[The next ten builds](next-ten.md)**: what Jack wants next, in order, with the answers to the design questions.
- [Ship building](shipyard.md): buy a chassis and fill its slots with the parts you want. Slots, the shipyard screen, parts that show, several guns, bay parts, wards, the Freighter and saved builds are built.
  - [Bigger ships](capital-ships.md): frigates, cruisers, capital ships and a flagship 340 units long. All of them are built.
- [Colonisation](colonisation.md): survey, land on, explore and build on planets that differ from each other. Most of phase 6 is built. What is left is on [one page](what-is-left.md#3-empires-that-run-themselves):
  - [Living colonies](living-colonies.md): buildings on the ground, supplies, and growing from camp to city.
  - [Spaceports](spaceports.md): landing in a city, its visitors and passengers. Built.
  - [Planets](planets.md): sizes, regions, creatures and landmarks.
  - [Expeditions](expeditions.md): crew, equipment, camps and going underground.
  - [Expanding without a limit](expansion.md): many colonies, provinces, and land kept for new players.
  - [Governors](governors.md): from demanding with high margins to hands-off with thin ones.
  - [Maintenance, revolt and ruin](maintenance.md): what colonies need, and what happens to neglected ones.
  - [NPC colonies and relays](npcs.md): customers and first roads run by the game, which also take over what deleted players leave behind.
- [One set of rules](one-engine.md): solo runs the server's rules, so each is written once. Built.
- [Combat](combat.md): fights with decisions in them, varied enemies and reasons to fight.
- [Late game](late-game.md): drone raids and Hive strongholds, which are built, and how long everything takes. [Doctrines](what-is-left.md#5-doctrines) have newer rules.
- [Open galaxy](galaxy.md): a disc of about 19,000 systems whose edge you never see.
- [Graphics](graphics.md): a much better-looking game, drawn on the player's device at almost no cost to the server.
- [Getting ready for strangers](launch.md): backups, load tests, moderation, privacy and older phones. Not built.
  - [Phone notifications](notifications.md): what the phone can tell by itself, and what needs a push service. Both are built, and the push service waits for its key on the live server.
  - [App stores](app-stores.md): what Google Play and Apple's App Store need. Account deletion and moderation are built.

Phases 0 to 4, 4A and 4C are built, and so are most of 4B and the first two steps of 5. Prices, times and rates are starting points to be tuned with the economy simulator.

**Where shared numbers live.** If two pages differ, these are right:

| Numbers | Page |
|---|---|
| Income, prices, fees, upkeep and what expansion costs | [The ledger](ledger.md) |
| The research tree, and hours of play to each milestone | [Late game](late-game.md#the-progression-timeline) |
| What must be finished before strangers join | [Getting ready for strangers](launch.md#which-phases-come-first) |

## How they fit together

```mermaid
flowchart LR
    P["Planets: different deposits and traits"] -->|raw goods| M["Refining and manufacturing"]
    M -->|ships, modules, parts| T["Player markets"]
    T -->|colony goods, building parts| P
    P -->|survey data, lab time| R["Research"]
    R -->|unlocks recipes| M
    R -->|unlocks habitats, landing gear| P
```

No planet has everything and no player can research everything, so players need each other.

## What the audit found

What was found before phase 0. Rows marked ✅ are fixed.

Measured by running the server code on the default map (seed 42077), or read from the code where marked.

| Finding | Why it matters |
|---|---|
| ✅ **A buy order with a huge price overflows and gives away credits.** One order took a pilot from 1,000 cr to 6,446,744,073,709,552,616 cr. | Any player could break the live economy. |
| ✅ Cancelling a sell order from another system puts the goods straight in your hold. | Free, instant, safe cargo transport. |
| ✅ Filling a buy order puts goods in the buyer's ship wherever it is, and neither side's hold size is checked (from the code). | Same problem, and it overfills ships. |
| ✅ One AI miner on deuterium in the starter system earns 39,355 cr/hour. Twenty earn 723,690. There is no fleet limit. | Income has no ceiling and needs no play. A miner costs 2,600 cr plus materials. |
| ✅ AI miners never use up the asteroids they mine (from the code). | Ore is unlimited. |
| ✅ One fully upgraded colony earns 73,242 cr/hour, even with its owner offline. | It needs no supplies, so colonies buy nothing from players. |
| ✅ The exchange pays its opening price for a whole sale, however large, and recovers half its price drop in about 2 minutes. | It is an unlimited buyer, so players have no reason to sell to each other. |
| ✅ Only 151 relics exist, and looted ones never come back. The full tree costs 9. | In the simulator, 20 players take all of them within a week. After that nobody can finish research. |
| ✅ Two players can each build an outpost on the same planet. | Territory means nothing. Colonies now claim a place on the map, at least 6 hexes apart. |
| ✅ Outposts on the server produce only their main resource. Solo produces both (from the code). | Server players get less than the planet panel promises. |

## Build order

Each phase is playable by itself and can be released separately. The rows are in order. Phase 8 comes before phase 7, and keeps its number because other pages use it.

| Phase | Contents | Size |
|---|---|---|
| **0. Close the holes** (done) | Fix the order overflow, remote cancel, remote delivery, hold checks and missing secondary resource. | Small |
| **1. Foundations** (done) | One shared data file for items, recipes and research, used by both the browser and server. Economy report and simulator. | Medium |
| **2. Real markets** (done) | Station warehouses, automatic order matching, limited NPC buying, AI fleet upkeep. | Large |
| **3. Planets worth visiting** (done) | Traits, surveying, hex surface maps, expeditions, vaults, founding settlements, and colony morale and events. | Large |
| **4. Research engine** (done) | Timed queue, data, and tiers 1–2 of the new tree. | Medium |
| **4A. Combat** (done) | Manual flying, aiming, four weapon types, eight kinds of drone, ambushes, distress calls, daily bounties and Hive nests. | Large |
| **4C. Graphical overhaul** (built) | A picture engine with quality settings, combat effects, and detailed ships, drones, stations, planets and space are in, with a glowing map, jump tunnels, menu icons, visible ship damage and modelled station tiles. Left over: a shape for each weapon. | Large |
| **4B. Open galaxy** (built) | A disc 2,000 LY in radius with arms and regions, relay roads, route planning, ore spread unevenly, and landmarks to find: black holes, nebulae, dead relays and lone traders. You can also [travel a chain of relays in one go](galaxy.md#relay-roads-in-one-go-built). | Large |
| **5. Production** (steps 1, 2 and 4 of 5 built, [plan](production.md#build-steps)) | Built: 5 new ores, refining, components, player-made modules and hulls, insurance in credits, and [wards](wear-and-wards.md#what-was-built) with the 3 very rare ores, Deep Wards and Anomaly Mapping. Maintenance parts for AI ships are left, and Claude [proposes to drop them](what-is-left.md#2-a-quicker-tier-iii). Beside them: the first four [ledger](ledger.md#build-steps) steps, the [guest gift limit and haul contracts](markets.md#build-steps). | Large |
| **5A. Ship building** ([plan](shipyard.md#steps)) | Steps 1 to 3, slots, the shipyard screen and parts that show on the ship, are built, and several guns, bay parts and the Freighter from step 4, and saved builds from step 5. Wards are built too. Step 6, the first two frigates, is built. Steps 7 and 8: [ships with a place, and cruisers](capital-ships.md#steps), and step 9, [capital ships](capital-ships.md#step-9-in-detail), are built. | Large |
| **6. Living colonies** ([plan](colonisation.md#build-order)) | Bigger planets, building on the ground, supplies, maintenance, governors, expeditions with a crew, and [NPC colonies and relays](npcs.md). **Starts a new world**, solo too. | Large |
| **8. Launch and app stores** ([plan](launch.md), [stores](app-stores.md#build-order)) | A server to rely on, load tests, moderation, privacy, older phones, then Google Play and Apple's App Store. Launch steps 1, 3 and 4 wait for no other phase and **can start now**. | Large |
| *Strangers join* | | |
| **7. Late game** ([plan](late-game.md#build-order)) | Updates to the live world: raids, Hive strongholds, the rest of the research tree, doctrines, salvage choices, relay passes, and [capital ships and the flagship](capital-ships.md#steps) (steps 9 and 10). | Large |
| **9. A friendlier interface** ([list](#a-friendlier-interface)) | One pass over every screen of the game, to make it easier to use. Built on 1 January 2027. | Done |

Simulated traders and prices that show their age are [dropped](what-is-left.md#dropped), because the exchange does their job. Public works can come after launch.

Phase 1 put the data in JSON files that both the client and the server load. The rules themselves are [written once](one-engine.md), in Go.

### Still to settle

Both gaps that stood here have a proposed answer. The [Orbital Berth](../wiki/colonies.md#the-orbital-berth) is built, and helps the yards that build large ships. The Prototype Bureau [changes one slot of a ship](what-is-left.md#5-doctrines).

## Where the rules live

`server/internal/catalog/data/*.json` holds every item, price, rate and research project. The browser and the server both read it, and the server refuses to start if an id, prerequisite or rule is missing or misspelled. They sit under `server/` because the Docker image is built from that folder alone.

The rules are in `server/internal/sim/`, for the server and for solo. `TestRecordedResults` plays `testdata/parity_scenario.json` there and must reach the recorded results, so no rule changes unnoticed. After changing one on purpose, record them again in `server/` with `go test ./internal/sim -run TestRecordedResults -update`.

The client keeps a copy of the formulas that the map and menus preview, in `src/sim-core/`. `tests/parity.test.ts` holds those to the same recorded results.

## The economy, simulated

`voidwright-server simulate-economy` plays scripted players against the real rules. After 30 days, before phase 2 and after phase 4:

| Measure | 3 players | 20 players | 50 players | Target |
|---|---|---|---|---|
| Credits in the game | 2.0bn → 0.8m | 12.4bn → 5.0m | 25.5bn → 5.8m | |
| Credits destroyed vs created | <1% → 64% | <1% → 69% | <1% → 79% | 70–100% |
| Playing time to a tier 2 drive | 18 → 46 min | 27 → 70 min | 30 → 91 min | 45–90 min |
| Held by richest 10% | n/a | 13% → 19% | 16% → 31% | under 50% |
| Growth in credits, last week | 35% → 77% | 36% → 76% | 42% → 103% | under 5% |
| Trade between players | n/a | <1% → <1% | <1% → <1% | over 60% |
| Relics left outside vaults (81 at the start, and some return) | 79 | 104 | 79 | |
| Projects finished per player | 9 of 21 | 14 of 21 | 14 of 21 | |

Two targets are still missed, and cannot be met until there is more to make and spend on:

- **Growth** is high because the total is now small. Income per player is capped, but once a player owns everything there is nothing left to buy. One scripted miner playing 2 hours a day finishes 19 of the 21 projects in 12 days.
- **Trade** is near zero because nobody needs another player's ore. Phase 5 (production) and phase 6 (colony supplies) create that demand.

### The automatic allowance

The same 30 days on today's map, before and after the exchange's allowance began to [follow the money supply](economy.md#1-cap-the-money-supply):

| Measure | 3 players | 20 players | 50 players | Target |
|---|---|---|---|---|
| Credits in the game | 0.81m → 0.26m | 5.1m → 1.1m | 5.4m → 2.0m | |
| Credits added in the last week | 0.37m → 0.16m | 2.3m → 0.63m | 2.5m → 1.0m | |
| Growth in credits, last week | 82% → 158% | 79% → 138% | 90% → 105% | under 5% |
| Credits destroyed vs created | 65% → 84% | 69% → 90% | 81% → 91% | 70–100% |
| Playing time to a tier 2 drive | 46 → 46 min | 67 → 67 min | 113 → 113 min | 45–90 min |
| Projects finished per player | 9.3 → 9.3 of 26 | 13.8 → 13.8 | 13.8 → 13.8 | |

**The growth target was still missed here.** [Newer runs](#growth-with-projects-monuments-and-wards) meet it while pilots keep building. Far fewer credits pile up, but the percentage is higher because it is measured against a much smaller total. The allowance falls to its lowest, half of normal, by day 12 and cannot go further, while players who own everything stop spending.

A lower limit was tried with 20 players. At 10% of normal, growth in the last week fell to 24%, still a miss. The allowance swung between 10% and 40%, and a pilot could then sell as little as 2,400 cr of ore at a time. So the limit stays at half, and the rest has to come from more to spend on. [The ledger](ledger.md#the-growth-target) plans that: in its test runs growth stayed under 5% a week while pilots kept expanding, and missed when they stopped.

### Growth with everything in the game

Measured on 31 December 2026, with frigates, cities and supplies in the game. The scripted pilots had three faults that made growth look worse:

- Some ran out of credits and kept fetching ore to build with instead of selling any.
- None ever wanted a frigate, and idle owners wanted nothing at all after four purchases and their AI ships.
- None could found a third colony. The third has to stand past 60 LY, and they never charted that far. So the [rising costs of expansion](expansion.md#what-each-further-colony-costs), the main use for wealth, were never tested.

Now they sell when they are short, build both frigates, and go on to found colonies until administration would take half of what they can sell in a day.

Growth a week over the last 28 days, 10 players for 90 days, 4 runs of each:

| Pilots | Growth a week | Credits for each pilot at the end |
|---|---|---|
| Before the repair | 2.5 to 10.5% | 100,000 to 270,000 |
| Repaired, all keep building | **-11.3 to 0.4%**, on target | 15,000 to 57,000 |
| Repaired, but idle owners (2 of 10) stop spending | **3.2 to 8.8%**, mostly missed | 91,000 to 124,000 |

One run each with 20 players gave -3.4% and 6.3%.

- **The whole rise comes from pilots who stop spending.** Two of ten held about nine tenths of all credits at the end. They also keep the selling limit of everyone else at its lowest.
- **AI ship upkeep takes out the most credits**, more than twice as much as research. The [ledger](ledger.md#running-costs) wants to lower it from 150 to 60 cr an hour. Measure again before doing that.
- **The last week alone says little.** With so few credits about, it went from -12 to +83% in runs that differ only by chance. Judge by the 28 days, as the [ledger](ledger.md#the-growth-target) proposes. The first month always grows, because everyone starts with nothing.

**With wards**, measured the same evening, growth was higher: 1.3 to 13.2% if all keep building, against -5.6 to 3.4% without wards. Part of that could not be explained. The next section does.

### Growth with projects, monuments and wards

Measured again later on 31 December 2026, with wards, expeditions, haul jobs, grand projects, monuments and drone raids all in the game. The scripted pilots now use them: they send out a crew each day, haulers carry for NPC colonies, spare credits above 60,000 go to grand projects and those above 160,000 to monuments, and colonies get turrets.

Growth a week over the last 28 days, 10 players for 90 days, 4 runs of each. Runs that differ only by chance are up to 14 points apart, so compare the middle of a row, not single runs:

| Pilots | Without wards | With wards | Credits for each pilot at the end, with wards |
|---|---|---|---|
| All keep building | **-2.9 to -0.4%**, on target | 2.2, 4.9, 6.9 and 16.7% | 46,000 to 63,000 |
| Idle owners (2 of 10) buy nothing more | 6.4 to 10.4%, missed | 8.6 to 13.2%, missed | 91,000 to 136,000 |
| Idle owners buy only monuments | -2.7 to 3.3%, on target | 1.5 to 8.3% | 73,000 to 86,000 |

The same for 150 days, 2 runs of each:

| Pilots | Growth a week | Credits for each pilot at the end |
|---|---|---|
| All keep building, with wards | **0.2 and -21.9%** | 35,000 and 11,000 |
| All keep building, without wards | -3.2 and -1.6% | 26,000 and 27,000 |
| Idle owners buy nothing more, with wards | 4.0 and 4.7% | 163,000 and 200,000 |
| Idle owners buy only monuments, with wards | -0.3 and 5.1% | 72,000 and 100,000 |

**Where the unexplained part came from:**

1. **Wards delay spending. They add no income.** Pilots who want the second ward spend most of their play on finding Neutronium for weeks, so AI ships and colonies come about a month later. AI ship upkeep is the largest expense in the game, and its rise falls right into the 28 days that are measured:

   | For each pilot and day | Days 7 to 34 | Days 35 to 62 | Days 63 to 90 |
   |---|---|---|---|
   | AI ship upkeep without wards | 2,700 cr | 8,700 cr | 8,400 cr |
   | AI ship upkeep with wards | 500 cr | 1,400 cr | 6,000 cr |
   | Ore sold without wards | 15,700 cr | 19,000 cr | 15,500 cr |
   | Ore sold with wards | 13,100 cr | 9,200 cr | 16,500 cr |

   By day 150 upkeep is about the same in both, and growth is on target in both.
2. **The second ward is more than half of it.** With the first ward only, growth was -3.4 to 4.8% in 4 runs, 2% on average. That compares with about 8% with both wards and -1% with none. Letting pilots spend at most a fifth of their play on the search did not help (0.8 to 8.9%), as it then lasts longer.
3. **Faults in the simulator** made up some of the rest. They hit pilots with wards more often, because their warehouses were fuller:
   - Pilots saving for a Meridian or a frigate could not found colonies or buy AI ships, however much they held.
   - Pilots who came home to a full warehouse flew to a belt and mined nothing, some for 30 days.
   - A surplus larger than the hold was never sold.
   - Goods that needed research were queued without it, which stopped idle owners for good.

**What else it showed:**

- **Pilots who stop spending are still the real problem.** Two of ten hold about nine tenths of all credits, and gain 5,000 to 6,000 cr a day each, wards or not. After 150 days each holds about 870,000 cr. Their percentage falls only because the total grows.
- **Monuments work.** They halve what is held after 150 days. They don't stop it completely, probably because scripted pilots raise only one in each Core system and then run out of places.
- **Expeditions cost** each pilot about 700 to 1,400 cr a day in supplies, and grand projects took a few hundred on average. Haul jobs bring in 10 to 100 cr a day, and raids hardly matter.
- **The second ward takes about 75 hours of play** after the first, for the 4 to 6 pilots in ten who get it. The target is 15 to 25. Pilots who make straight for it need [34 to 50](wear-and-wards.md#what-was-built).

**Options.** Jack chose A on 1 January 2027, so nothing was changed.

- **A. Leave it as it is (chosen).** Pilots who keep building end up on target, with or without wards, and those who stop now have projects and monuments to buy. Measure again once there are real players.
- **B. Make the second ward quicker**, with fewer units of Neutronium in its recipe. That is worth doing if the search feels too long on a phone, and should also bring growth nearer to what it is without wards. The effect was not measured, only that of leaving the second ward out.
- **C. Give pilots who stop more to buy**: [hull paint, engine trails and titles](ledger.md#showing-off). Not measured.

One plan needs care whichever is chosen: the [ledger](ledger.md#running-costs) wants AI ship upkeep to fall from 150 to 60 cr an hour. That is the largest expense there is, so growth would very likely miss its target again. Measure before doing it.

To repeat it, run `simulate-economy 10 90`. Add `stop` for idle owners who stop, or `monuments` for idle owners who buy only monuments, and `no-wards` to leave out the wards. From 56 days on, the report ends with what was earned, spent and held in each 28 days.

Expeditions are not acted out: a scripted pilot pays the supplies and gets the average finds of a scripted crew. Scripted players never lose a fight, so repairs and losses are understated. Results vary between runs, even with the same settings.

## Decisions made

| # | Question | Decision |
|---|---|---|
| 1 | Reset player wallets when the new economy launches? | **No.** There are no active players yet. |
| 2 | How much should an empire earn while its owner is offline? | **Up to 8 hours**, then it pauses. |
| 3 | Can one player learn everything? | **Almost.** Everything is open to all, ships up to the flagship included, except the 6 doctrines. Each player holds only 2 of those, to encourage different builds. |
| 4 | Can players attack each other's colonies? | **No.** Only drones raid, and other pilots can help you defend. See [raids](late-game.md#raids). |
| 5 | How does planet exploration work? | **A hex map**, in the style of Civilization, with settlements founded on hexes. |
| 6 | Does solo follow the same rules? | **Yes**, with simulated traders standing in for other players. |
| 7 | Do AI ships have a hard limit as well as running costs? | **Yes, both.** |
| 8 | Do relics come back? | **Yes, very slowly.** |
| 9 | How hard is it to reach the best gear? | **A grind.** A tier 2 drive takes 45–90 minutes of play. Tiers above 3 come later. |
| 10 | How big is the map? | **About 19,000 systems, all open.** Hazards past 350 LY keep you out until better gear arrives. See [open galaxy](galaxy.md). |
| 11 | How do vaults work? | **A turn-based puzzle with guards**, emptied once for everyone. |
| 12 | What if a rover is wrecked or runs out of power? | **You lose its haul and pay 150 cr.** The map stays explored. |
| 13 | Outposts or colonies? | **Both.** Outposts need no care but produce half. Colonies produce more and need decisions. |
| 14 | Do players share a planet? | **Yes, several to a planet.** |
| 15 | What is research data? | **Cargo.** It takes hold space, can be stored and sold, and is lost with the ship. |
| 16 | Does research run while its owner is offline? | **Yes, for as long as it takes.** Only 3 projects fit in the queue, and all are paid for first. |
| 17 | What do the first 6 projects cost now? | **The same as others of their tier.** Players who own them keep them. |
| 18 | Does morale depend on the planet? | **Yes.** It falls by about 0.6 an hour on a garden world and up to 1.6 on the harshest. |
| 19 | Can AI miners and outposts dig very rare ores? | **No, only by hand.** This covers Voidglass, Chronite and Neutronium. |
| 20 | Does Cradle keep selling the best gear? | **No.** Once players can build tier III modules, the Aegis and the Meridian, it stops. |
| 21 | How do ships survive hazards 4 and 5? | **With a ward**, a new slot that only adds protection. |
| 22 | Does gear wear out? | **No.** Gentle wear was chosen first, and dropped on 31 December 2026 because it would frustrate players. AI ships, colonies and raid repairs still use maintenance parts. |
| 23 | What does insurance give back? | **Credits**, 60% of the ship's value. |
| 24 | How do players build ships? | **By filling slots on a chassis** with parts, after production. Each chassis keeps one strength of its own. |
| 25 | What matters most in living colonies? | **How grand a colony can become**, on a richer hex map, with the biggest planets several times today's size. See [all the answers](colonisation.md#more-impressive-planets). |
| 26 | What happens to a deleted player's holdings? | **An NPC takes over** stations, relays and colonies with over 100 people, under new names. See [NPCs](npcs.md). |
| 27 | How common are NPC colonies and relays? | **Common near the Core, rare far out**, and always protected to suit where they are. |
| 28 | When do strangers join? | **After production, ship building and living colonies.** The late game follows as updates. |
| 29 | How is the game published? | **Under Jack's own name, free, with nothing to buy.** See [app stores](app-stores.md#decisions). |
| 30 | Will there be another new world? | **Yes, once**, when phase 6 brings bigger planets and NPCs, solo too. |
| 31 | Where should spare wealth go? | **Into further expansion.** The plan has no fixed limit on colonies, and each one [costs more than the last](ledger.md#expansion). |
| 32 | What do outposts cost to keep? | **60 cr an hour each** after a pilot's first two. |
| 33 | What happens to neglected colonies? | They need **maintenance**, partly automated. Without it they fall into disarray, then [revolt or fall into ruin](maintenance.md). |
| 34 | How do governors differ? | **The most active owners get the highest margins**, the least active the smallest. See [governors](governors.md). |
| 35 | How long does a camp take to become a city? | **About two weeks** for a regular player. |
| 36 | What happens to expedition crew when things go badly? | **They are injured and recover, with a small chance of dying.** |
| 37 | What can raids do while you are away? | **At most 3 for each absence.** Each takes up to 25% of the ore stored, and the holding works slower until repaired. |
| 38 | Can one player build the biggest ships alone? | **Yes, but friends make it faster.** |
| 39 | What happens to a beaten ship of cruiser size or larger? | **It is crippled, and you recover it** for about 15% of its parts. |
| 40 | Who flies a big ship? | **One captain, and friends ride along.** |
| 41 | What are the biggest ships for? | **Destroying [Hive strongholds](late-game.md#hive-strongholds)**, which send the raids. |
| 42 | How do colonies supply crew for big ships? | **Straight from the population**, at once and for free. The colony shrinks by as many people. |

## A friendlier interface

Built on 1 January 2027. Jack: "I want the game to have depth but not be too daunting to approach." Jack picked the big screens from pictures:

| Screen | Picked |
|---|---|
| Guidance | A card with one next step. Behind **Why this?** are chapters with goals. |
| Station | Four tabs under the thumb: Trade, Ship, Make and Jobs. |
| Empire | Opens with what needs you, each with one button. |
| Colonies and governors | The governor, or the people, say what they need, with one button to answer. |
| Flying | The layout stayed. It became easier to read, and shows one main button for what is selected. |

Rules for new screens:

- **One line for each thing**, which opens when tapped. One main button for each screen, in sight without scrolling.
- **Say how it stands, not what it is called**: "Food runs out in 9 hours" instead of a number without a meaning.
- **What is not open yet** is one grey line that says how to open it. Rare facts are folded at the bottom.
- **Text is 12 pixels or larger**, in sentence case, and things to tap are at least 44 pixels high.
- **Shared pieces** are in `src/client-view/ui-kit.ts`, `open-row.ts` and `src/ui-kit.css`. Each area has its own stylesheet, and `src/game.css` loads them in order.

## Design notes for later phases

- **Players share planets peacefully**, in the late game too. What threatens a colony is drones and neglect, not other players.
- **AI miners spread out.** Miners working the same resource in the same system each take their own asteroid. They double up only when there are more miners than asteroids of that resource. This is visual only: all miners keep drawing on one shared deposit per resource, by decision.

## Map size

These measurements are from the first square map, before the [open galaxy](galaxy.md), and still show what each explored system costs. Measured on the server code with one player online and no database writes. The server has 50 ms for each step. "Explored" means every system has been visited, since a visited system stays loaded.

| Systems | Average step, all explored | Longest step | Map sent at login, compressed |
|---|---|---|---|
| 53 (before) | 0.003 ms | 0.5 ms | 7 KB |
| 133 | 0.006 ms | 1.0 ms | 14 KB |
| 408 (open now) | 0.019 ms | 3.0 ms | 38 KB |
| 1,120 (full map) | 0.056 ms | 10 ms | 101 KB |
| 2,202 | 0.13 ms | 20 ms | 198 KB |

The longest step came from refilling every asteroid belt at once every 30 seconds. Phase 2 spreads this out, so these figures are now a worst case. New systems are added around the edge, so existing ones keep their place. Outer rings suit the higher tiers of gear.

How far a ship can get on today's map without relays, refuelling on the way and ignoring hazards:

| Jump range | Ship | Systems in reach |
|---|---|---|
| 23 LY | Tier 2 drive | 26 |
| 30 LY | Meridian, tier 2 drive | 83 |
| 40 LY | Tier 3 drive | 209 |
| 53 LY | Meridian, tier 3 drive | 17,381 |
