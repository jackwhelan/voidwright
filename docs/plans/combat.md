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

Tier 3 pilots win too easily. New enemies should be built to threaten them.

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

The earlier weapons became the tier 1 autocannon, tier 2 railgun and tier 3 lance. Two parts of the table wait for the new enemies: armour (for now a railgun simply does more to hulls), and enemies that shoot missiles down.

## Enemies

| Enemy | What it does | What it teaches |
|---|---|---|
| **Scout** | Circles and shoots | The basics |
| **Swarm** | Six weak drones that surround you | Area damage and movement |
| **Marksman** | Slow, heavy shot from far away | Closing in, or bracing |
| **Warden** | Shields its allies | Choosing the right target first |
| **Mender** | Repairs its allies | The same, under pressure |
| **Minelayer** | Leaves mines as it runs | Not chasing blindly |
| **Sentinel** | Beams, blasts and weak points | Everything together |
| **Hive carrier** | A boss that launches swarms, in three stages | Fighting as a group |

Drones will fight in mixed groups and use simple plans, such as a Marksman staying behind a Warden.

## Reasons to fight

- **Ambushes** when you mine or salvage for long outside the Core, with a warning first.
- **Distress calls**: help a convoy for credits, data and goods.
- **Drone nests**: three waves and a boss, returning every few days. Rewards scale with how many pilots helped.
- **Bounty board**: repeating targets from the game, next to player contracts.
- **Salvage choices**: strip a wreck quickly, or take longer for a chance at a rare part.

Everyone who did at least 10% of the damage gets their own share of a boss's data. Wrecks stay open to anyone, as now.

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
- **Solo.** The same rules in TypeScript, with each addition in the shared parity scenario.
- **Load.** Groups mean more drones and shots, and crowded systems are already the weak spot ([issue 11](https://github.com/jackwhelan/voidwright/issues/11)). Fix that before nests, which are meant to draw crowds.
- **Testing balance.** Keep measuring with scripted pilots, one idle and one active.

## Build steps

Each step can be released on its own.

1. **Pilot in control**: built.
2. **Weapon types and enemies**: the weapon types are built. Next, five new drones in mixed groups.
3. **Encounters**: ambushes, distress calls and bounties.
4. **Nests and the Hive carrier**: group fights, after the crowded-system work.

The existing defence research keeps its effects. Missiles, nest scanners and stronger abilities become tier 3 projects.
