# Plan: combat you take part in

A new phase, **4A**, built before production. It stands alone, and three later phases lean on it: enemy regions in the [open galaxy](galaxy.md), losses that keep [production](economy.md) in demand, and the raids in phase 7.

## Built: you fly the fight

Combat mode, with full manual control on computers and phones, is in the game. [The wiki](../wiki/combat.md) describes it. In short: steer, aim and hold fire yourself; the weapon heats up; shields recharge slowly under fire; Sentinels warn before a heavy beam; and a ship left alone only fires back.

Measured with scripted pilots, who dodge without tiring and so do better than most people:

| Fight | Engage and do nothing | Fly it |
|---|---|---|
| Vesper, shield II, tier 1 weapon, one patrol drone | Never wins, dead in 39 s | Always wins, in 24–44 s |
| The same, two patrol drones | Never wins, dead in 17 s | Wins 88–100%, in 44–97 s |
| The same, three patrol drones | Never wins, dead in 11 s | Autocannon 88%, lance 0%, railgun and missiles rarely finish within 2 minutes |
| Tier 2 Aegis, one Sentinel | Never wins, dead in 17 s | Always wins, in 17–33 s |
| Tier 3 Aegis, one Sentinel | Never wins, dead in 25 s | Always wins, in 7–19 s |

The last three rows predate armour and the groups below.

## Built: enemies in groups

Seven drones, [described in the wiki](../wiki/combat.md#drones). Their numbers and groups are in `drones.json`. Each derelict is guarded by one group, picked by the system's hazard level. The same scripted pilots, flying, who also know which drone to shoot first:

| Fight | Autocannon | Railgun | Lance | Missiles |
|---|---|---|---|---|
| Tier 1 Vesper, shield II, swarm of 6 | 100%, 26 s | 100%, 38 s | 100%, 16 s | 100%, 20 s |
| The same, patrol drone and Marksman | 100%, 76 s | 58%, slow | 100%, 54 s | 100%, 66 s |
| The same, patrol drone and Minelayer | 100%, 85 s | 75%, slow | 100%, 73 s | 100%, 76 s |
| The same, 2 patrol drones and a Mender | 58% | 17% | 17% | 50% |
| Tier 2 Aegis, shield III, Sentinel and Warden | 100%, 54 s | 100%, 51 s | 100%, 30 s | 100%, 90 s |
| Tier 3 Aegis, Sentinel, Warden, Mender, 2 patrol drones | 100%, 45 s | 100%, 72 s | 100%, 31 s | 0% in 2 minutes |
| Tier 3 Aegis, Sentinel, Mender, swarm of 6 | 100%, 31 s | 100%, 39 s | 100%, 21 s | 100%, 61 s |

Doing nothing still never wins. Tier 3 fights now last 20–70 seconds instead of 7–19, and cost up to half of the ship's shield and hull. A script that never tires still always wins them, so watch how real players fare before making them harder.

## Goals for the rest

- **Enemies ask different questions**, so you change tactics or fittings.
- **Skill beats numbers by about one tier.** A good pilot in tier 2 gear should match a careless one in tier 3.
- **It works with thumbs and a 200 ms delay.** Every heavy attack warns for at least 1.5 seconds.

## Built: weapons with a character

Four types in three tiers each, described in [the wiki](../wiki/combat.md#choosing-a-weapon). The numbers are in `ships.json` and `rules.json`.

| Type | Strong | Weak |
|---|---|---|
| Autocannon | Fast shots, slow to heat | Poor against armour |
| Railgun | Long range, very fast shot, breaks armour | Slow to fire, misses fast targets up close |
| Lance | Damage grows the longer you hold it on target | Short range, heats quickly |
| Missiles | Follow the target, hit groups | Limited ammunition, can be shot down |

The earlier weapons became the tier 1 autocannon, tier 2 railgun and tier 3 lance. Wardens and Sentinels shoot missiles down.

## Reasons to fight

[Ambushes, distress calls, daily bounties](../wiki/combat.md#ambushes) and [Hive nests](../wiki/combat.md#hive-nests) are built. What was decided:

| Question | Decision |
|---|---|
| When does an ambush come? | Risk builds up while you work in one system, and working elsewhere resets it. |
| Can AI miners and haulers be ambushed? | Not yet. It may come with raids in phase 7. |
| Who hears a distress call? | Every pilot within a set distance, and each helper gets their own reward. |
| What do bounties pay? | Mostly goods and data, few credits. |
| How many pilots does a nest need? | Built for 3, and stronger with more. |
| How many nests, and how often? | 3, each back 3 days after it falls, in a new system. |
| How is one found? | By ping. Waking it calls everyone online. |
| What is the prize? | Hive cores, which can be traded and make tier IV modules. |

Still to come:

- **Salvage choices**: strip a wreck quickly, or take longer for a chance at a rare part.

### How hard nests are

Measured with scripted pilots of mixed weapons, 4 fights each. They aim well, so real pilots will find it harder.

| Pilots | Frontier, tier II | Frontier, tier III | Deep, Meridian, tier III |
|---|---|---|---|
| 1 | Never won | 2 of 4, 8 minutes | Never won |
| 2 | 2 of 4, 7 minutes | All, 5 minutes | 3 of 4, 7 minutes |
| 3 | All, 5 minutes | All, 3 minutes | All, 4 minutes |
| 10 | All, 4 minutes | All, 2 minutes | All, 3 minutes |

Pilots who only circled and shot, without dodging beams or falling back, never won with 3 tier II ships, and won 2 of 4 with tier III. In the deep nests, tier II shields never won: the hazard there strips them.

That was with one weapon a ship. Since ships can carry [several](shipyard.md#several-guns), the carrier is 45% tougher, so a pilot who still has one needs about a fifth longer.

## Decisions

| # | Question | Decision |
|---|---|---|
| 1 | How hands-on should it be? | **Full manual aiming**, in a combat mode the player enters. Stances, power and module abilities may be added on top later. |
| 2 | Should autopilot still fight? | **It only fires back.** Every drone demands your attention, even while mining. |
| 3 | Should players fight each other? | **Not in this phase.** It needs rules on safe zones, bounties and griefing. |
| 4 | Do we change today's weapons? | **Yes, four types.** Current weapons keep their tier and value but will feel different. |
| 5 | How harsh should failure be? | **Keep today's rules.** Harder fights already mean more losses. |

## Technical approach

- **Data.** Enemies, attacks and weapon types go in the shared data files, checked at start like the rest.
- **Solo.** The same rules, with each addition in the shared scenario.
- **Load.** Groups mean more drones and shots. [Deltas](../PROTOCOL.md#deltas) made room for that: in a test with 40 pilots shooting at 20 drones, a full update took about 4 of the 50 ms available.
- **Testing balance.** Keep measuring with scripted pilots, one idle and one active.

## Build steps

Each step can be released on its own.

1. **Pilot in control**: built.
2. **Weapon types and enemies**: built.
3. **Encounters**: built.
4. **Nests and the Hive carrier**: built.

The existing defence research keeps its effects. Missiles, nest scanners and stronger abilities become tier 3 projects.

## Bigger Hive ships

On 2 January 2027 Jack asked for bigger Hive ships and bases, with fights about as hard as before. A drone's `radius` sets both its picture and how easy it is to hit, so both grew.

| | Before | Now |
|---|---|---|
| Ships and the nest | 1 | 1.4 times as big |
| Strongholds and their parts | 1 | 1.25 times as big |
| Hull and shield of all ships but the carrier | 1 | about 1.1 times |
| Drones that heavy guns hit for only 35% | under 20 in radius | under 28, the same kinds |
| A stronghold's distance outside the last planet's path | 480 | 550 |

- **Size alone** made fights 0 to 11% shorter for a pilot who aims well, and 14 to 30% shorter for one whose aim wanders by up to 7 degrees.
- **With 10% more hull and shield** a good shot needs about as long as before, from 1% less to 14% more, and a wandering one 7 to 22% less. With 20% more, good shots needed 9 to 21% longer, which Jack did not ask for.
- **The carrier and the strongholds** kept their hull: they were already too big to miss. Nests take from 3% less to 8% more time, and sieges 6% less to 6% more.
- **Strongholds grew less** than the ships, because at 1.4 times they no longer fit on a phone at the widest zoom.
- **One test fight says little.** Starting a few steps to the side can double its time. The tests of big ships against a drone group and in a deep nest therefore average several starts. In a deep nest the Monolith kept 51% of its hull before and 50% now, the Leviathan 53% and 47%, each over 12 starts.
