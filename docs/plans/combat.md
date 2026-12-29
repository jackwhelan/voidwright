# Plan: combat you take part in

A new phase, **4A**, built before production. It stands alone, and three later phases lean on it: enemy regions in the [open galaxy](galaxy.md), losses that keep [production](economy.md) in demand, and the raids in phase 7.

## What is wrong today

You press **Engage** and watch. Checked against the code and data:

| Finding | Effect |
|---|---|
| The ship picks its own distance and fires by itself | After Engage there is nothing left to decide |
| **Steering by hand stops your weapon** | Playing actively makes you weaker |
| A starter ship destroys a patrol drone in about 9 seconds. An Aegis with tier 3 gear takes under 2. | Fights end before a decision could matter |
| A tier 3 Aegis recharges 27.5 shield a second. A Sentinel deals 24. | The toughest enemy cannot hurt the best ship, even if you walk away |
| There are two enemies, and both circle and shoot | Every fight is the same |
| The three weapons differ only in damage, range and fire rate | The dearest is always right |

## Goals

- **A decision every few seconds**, not fast reflexes. It must work with a thumb and a 200 ms delay.
- **Skill beats numbers by about one tier.** A good pilot in tier 2 gear should match a careless one in tier 3.
- **Enemies ask different questions**, so you change tactics or fittings.
- **Doing nothing loses.** Engage fires at the target, but moving, dodging and abilities are up to you.

## How a fight will work

### 1. Stance and steering

Three stances replace the fixed distance: **Close in**, **Hold range** and **Break away**. Steering by hand keeps your weapon firing. On a phone, tap a point in space to dash there while still shooting.

### 2. Power

Your reactor has 6 points to share between **weapons**, **shields** and **engines**, and you can move them at any time.

| System | At 0 points | At 2 (normal) | At 4 (most) |
|---|---|---|---|
| Weapons | 50% damage | 100% | 140% |
| Shields | No recharge | 100% recharge | 180% recharge |
| Engines | 60% speed | 100% | 135% |

Changes take a second to settle, so you must plan slightly ahead. On a phone this is three buttons: tap one to pull a point into it.

### 3. Abilities from your fittings

Each module gives one ability, so a fitting becomes a set of moves. They share an **energy** bar that refills slowly, which stops you using everything at once.

| Module | Ability | Good for |
|---|---|---|
| Weapon | **Charged shot**: hold fire for 2 seconds, then hit for three times the damage | Finishing, or breaking a charging enemy |
| Shield | **Brace**: take 70% less damage for 1.5 seconds | A big attack you saw coming |
| Drive | **Burn**: a short dash that shakes off locks | Leaving a danger area |
| Scanner | **Jam**: the target loses its aim for 4 seconds | Taking one enemy out of a group fight |
| Mining laser | **Cut**: strip armour at close range | Miners who get caught |

### 4. Enemies that warn you

Every heavy attack shows itself first: a line for a beam, a circle for a blast, a ring that closes for a lock. Warnings last at least 1.5 seconds, so a slow connection does not decide the fight. Answer by moving, bracing, jamming or breaking the charge.

### 5. Weak points

Tap a part of a big enemy to aim there. You do less total damage but change the fight:

- **Weapons**: it deals half damage.
- **Engines**: it cannot chase you or run.
- **Shield generator**: its shield stops recharging.

### 6. Weapons with a character

Each type comes in all tiers, so you choose a style and then improve it.

| Type | Strong | Weak |
|---|---|---|
| Autocannon | Hits fast targets, no energy cost | Poor against armour |
| Railgun | Long range, breaks armour | Misses fast targets up close |
| Lance | Damage grows the longer it stays on target | Short range, uses energy |
| Missiles | Follow the target, hit groups | Limited ammunition, can be shot down |

Today's weapons become the tier 1 autocannon, tier 2 railgun and tier 3 lance, so nobody loses anything.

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

## Balance

| | Now | Target |
|---|---|---|
| Even fight | 9–12 s | 25–40 s |
| Group or nest | n/a | 2–4 min |
| Best shield recharge compared with a Sentinel's damage | 115% | 40% |
| Win rate when you only press Engage, same tier | About 100% against one | Under 20% |
| Skilled play, same tier | n/a | About 90% |

Shield recharge will slow while you are being hit. Repairs and lost ships then become a real cost, which the economy needs.

## Decisions for you

| # | Question | Recommendation | What it means |
|---|---|---|---|
| 1 | How hands-on should it be? | **Tactical**: stances, power and abilities | Works on phones and slow connections. Full manual aiming would suit computers better, and phone players would lose out. |
| 2 | Should autopilot still fight? | **Decided: it only fires back** | The ship shoots but never moves or uses abilities by itself. Every drone demands your attention, even while mining. |
| 3 | Should players fight each other? | **Decided: not in this phase** | The system is designed so it can come later. Adding it now needs rules on safe zones, bounties and griefing, and would double the work. |
| 4 | Do we change today's weapons? | **Decided: yes, four types** | Current weapons keep their tier and value but will feel different. |
| 5 | How harsh should failure be? | **Keep today's rules** | Harder fights already mean more losses. Insurance and wrecks stay as they are. |

## Technical approach

- **Server.** It already runs 20 steps a second and decides every hit. New commands are stance, power, ability and aim point, all small.
- **Fairness.** Warnings are sent with a start time, so each client shows them for the full length.
- **Data.** Enemies, attacks, abilities and weapon types go in a new `combat.json`, checked at start like the other data files.
- **Solo.** The same rules in TypeScript, with a fight added to the shared parity scenario.
- **Load.** Groups mean more drones and shots, and crowded systems are already the weak spot ([issue 11](https://github.com/jackwhelan/voidwright/issues/11)). Fix that before nests, which are meant to draw crowds.
- **Testing balance.** Extend the simulator with two scripted pilots, one careless and one skilled, and check the win rates above.

## Build steps

Each step can be released on its own.

1. **Pilot in control**: steering while firing, stances, power, slower shield recharge, longer fights.
2. **Abilities and warnings**: energy, five abilities, Sentinel attacks and weak points.
3. **Weapon types and enemies**: four weapon types and five new drones in mixed groups.
4. **Encounters**: ambushes, distress calls and bounties.
5. **Nests and the Hive carrier**: group fights, after the crowded-system work.

The existing defence research keeps its effects. Missiles, nest scanners and stronger abilities become tier 3 projects.
