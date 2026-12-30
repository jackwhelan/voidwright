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
| How common should NPC colonies and relays be? | *Not answered yet.* Recommended, and described below: a few, near the Core and along short relay roads. |

## NPC colonies

- **Where.** The map's seed places them in the Core and along NPC relay roads, at most one to a planet. They keep the usual distance of 6 hexes from other colonies. If a planet has no room left, it gets none.
- **What they do.** They follow the same stages as [player colonies](colonisation.md#4-life-in-a-colony), and buy the supplies their stage needs. Supplied colonies grow, and neglected ones shrink.
- **Money.** Buying from players creates credits, so each colony has a fixed daily budget. The simulator must count it with the exchange allowance and colony wages. NPC colonies earn no wages and hold no wallet.
- **Prices.** They pay a little more than the exchange, and less than a player in a hurry would.
- **Limits.** They don't fill the map's empty land, research, attack, or count towards anyone's colony limit.

## NPC relays

- A few short public roads lead out of the Core. The rest of the galaxy is left for players to connect.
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
- **They don't pile up.** A colony taken over this way closes if it shrinks back to 100 people, which frees the land. Its budget comes from one shared limit for all of them, so deleting accounts can't create more credits.

Account deletion is being built before phase 6 ([PR 43](https://github.com/jackwhelan/voidwright/pull/43)). Until NPCs exist, it erases all colonies and leaves stations and relays public with no owner. Phase 6 then gives those ownerless stations to an NPC as well.

## Technical notes

- An NPC owner is a fixed id, not a player record, so it can't log in, receive goods or appear in player lists. Code that pays an owner today looks for a player and needs a rule for this case.
- Colonies are kept in their owner's player record. They must move to a store of their own, or to an NPC record, before one can outlive its owner. This is the largest piece of work here.
- Solo uses the same colonies and relays. Account deletion exists only on servers.

## Build steps

1. **NPC owner**, taking over stations and relays, including ownerless ones.
2. **NPC relay roads** near the Core.
3. **NPC colonies** that buy supplies. This needs the supplies and stages of living colonies first.
4. **Taking over colonies** from deleted accounts.
