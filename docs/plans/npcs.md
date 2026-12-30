# Plan: NPC colonies and relays

[Back to overview](README.md). Part of phase **6**. **Nothing here is built.** All numbers are starting points for the economy simulator.

## Goals

1. A new or quiet galaxy has customers, traffic and a first road.
2. Players can always do better than an NPC.
3. When a player leaves for good, others keep the routes and customers they rely on.

## Decisions

| Question | Decision |
|---|---|
| What does an NPC take over when a player deletes their account? | **Stations, relays, and colonies with over 100 people.** Decided by Jack on 2026-12-30. |
| How common should NPC colonies and relays be? | **Common near the Core, and rarer the further out you go.** A few turn up even in the far reaches. Decided by Jack on 2026-12-30. |
| Are they protected? | **Yes, to suit the place they are in.** Decided by Jack on 2026-12-30. |

## How common they are

The map's seed places them, so everyone finds the same ones. Chances are for each system:

| Zone | Systems | With an NPC colony | With an NPC relay |
|---|---|---|---|
| Core | 6 | 2 in 3, about 4 | 1 in 2, about 3 |
| Frontier | 10 | 1 in 2, about 5 | 1 in 3, about 3 |
| Deep Void, near | 28 | 1 in 3, about 9 | 1 in 4, about 7 |
| Deep Void, far | about 580 | 1 in 15, about 39 | 1 in 40, about 15 |
| Outer arms | about 4,400 | 1 in 100, about 44 | 1 in 300, about 15 |
| Far reaches | about 14,000 | 1 in 500, about 28 | 1 in 1,500, about 9 |

That is about 130 colonies and 50 relays. Far out, finding one should feel like a discovery: somewhere to dock, trade and repair.

## Protection

Every NPC colony and station can survive where it stands, and shows it:

| Hazard | Zone | Colony | Station |
|---|---|---|---|
| 0 | Core | None needed | None needed |
| 1 | Frontier | Defence 1 | 1 shield pylon, 1 turret |
| 2 | Deep Void, near | Defence 2 | 1 shield pylon, 2 turrets |
| 3 | Deep Void, far | Defence 3 | 2 shield pylons, 3 turrets |
| 4 | Outer arms | Defence 3 and a Voidglass ward | 3 shield pylons, 4 turrets, 1 escort |
| 5 | Far reaches | Defence 3 and a Neutronium ward | 4 shield pylons, 5 turrets, 2 escorts |

- It follows the system's real hazard, so a stormy region gets more and a calm one less.
- Each defence level already cancels one hazard level. Colony wards are new, and do the same for hazards 4 and 5. They match the [wards for ships](production.md#wards), and players should be able to build them for their colonies too.
- Turrets fire at drones near the station, and ships are already safe from hazards while docked, so an NPC station is a real shelter.
- A holding taken over from a deleted player is brought up to the same standard.
- Drones killed by NPC defences pay no bounty.

## NPC colonies

- **Where.** At most one to a planet, or one to a region on the [biggest planets](colonisation.md#planet-sizes). They keep the usual distance of 6 hexes from other colonies. If a planet has no room left, it gets none.
- **What they do.** They follow the same stages as [player colonies](colonisation.md#4-life-in-a-colony), and buy the supplies their stage needs. Supplied colonies grow, and neglected ones shrink.
- **Money.** Buying from players creates credits, so each colony has a daily budget, and all of them share one limit that grows with the number of active players. The simulator must count it with the exchange allowance and colony wages. NPC colonies earn no wages and hold no wallet.
- **Prices.** They pay a little more than the exchange, and less than a player in a hurry would.
- **Limits.** They don't fill the map's empty land, research, attack, or count towards anyone's colony limit.

## NPC relays

- Near the Core they form public roads. From the far Deep Void outwards most stand alone, so joining them up is left to players.
- Each is a station with a market, so pilots can dock, refuel and repair there.
- The toll is fixed, and leaves the game instead of going to anyone.
- Ships already use the cheapest public relay in a system, so a player can undercut an NPC by building beside it.
- They count as public relays, so they can link a system to Cradle for founding colonies.

## When a player deletes their account

| Holding | What happens |
|---|---|
| Stations and relays | An NPC takes them over. They are public, with the standard NPC toll and no market tax. |
| Colonies with over 100 people | An NPC takes them over, with their place, buildings and people. |
| Smaller colonies and outposts | Erased |
| Goods, credits, orders and AI ships | Erased, including goods stored in the stations and colonies |

- **Nothing may point back to the player.** Each holding gets a new id, a new generated name and an NPC owner. Names the player typed are dropped.
- **Players must be told.** The deletion screen, the web page and the privacy policy must say that these holdings stay in the galaxy without their name.
- **They don't pile up.** A colony taken over this way closes if it shrinks back to 100 people, which frees the land. It shares the same budget limit as the other NPC colonies, so deleting accounts can't create more credits.

Account deletion is being built before phase 6 ([PR 43](https://github.com/jackwhelan/voidwright/pull/43)). Until NPCs exist, it erases all colonies and leaves stations and relays public with no owner. Phase 6 then gives those ownerless stations to an NPC as well.

## Technical notes

- An NPC owner is a fixed id, not a player record, so it can't log in, receive goods or appear in player lists. Code that pays an owner today looks for a player and needs a rule for this case.
- Colonies are kept in their owner's player record. They must move to a store of their own, or to an NPC record, before one can outlive its owner. This is the largest piece of work here.
- Solo uses the same colonies and relays. Account deletion exists only on servers.

## Build steps

1. **NPC owner**, taking over stations and relays, including ownerless ones.
2. **NPC relays**, with their protection.
3. **NPC colonies** that buy supplies. This needs the supplies and stages of living colonies first.
4. **Taking over colonies** from deleted accounts.
