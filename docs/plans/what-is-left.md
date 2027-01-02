# Plan: what is left, and in which order

[Back to overview](README.md). Written on 2 January 2027, after reading every plan against the code. **Pieces 1 to 4 are built, and nothing else on this page.** It decides between the older plans where they disagree with what the game has become, and where it differs from them, this page is right.

**From piece 4 on, [people, hunters and events](people-and-events.md#the-order) has the newer order.** Jack chose more ideas on the same day, and they go between the pieces here. Public works become one of its events.

What Jack decided is marked as such. Everything else is a proposal, and numbers are starting points. The choices Jack may want to change are in a report with the letter Q. On the same day Jack chose what to build first (piece 1, then 2, then 3, then 4 after a bug hunt), one governor for several colonies, and that there will be an ending.

## Where the phases stand

| Phase | Built | Left |
|---|---|---|
| 0 to 4, 4A, 4B, 4C, 5A, 9 | All of it | What lies at the rim from 4B |
| **5. Production** | All but one step, which Claude [proposes to drop](#2-a-quicker-tier-iii) | Nothing else |
| **6. Living colonies** | Most, with [colonies that run themselves](#3-empires-that-run-themselves) | [Landmarks, creatures and ruins](#6-worlds-worth-the-trip) |
| **7. Late game** | Raids, strongholds, all big ships | [Doctrines](#5-doctrines), relay passes |
| **8. Launch** | Moderation, alerts, accounts, notifications, a load test on a development machine | [Gaps to close](#1-before-strangers-join), then the stages in the [launch plan](launch.md#step-6-letting-people-in) |

## The order

| # | Piece | Needs | Size | Before strangers? |
|---|---|---|---|---|
| **1** | [Before strangers join](#1-before-strangers-join): the safety gaps, and a friends list | – | Medium | **Yes.** Built |
| **2** | [A quicker tier III](#2-a-quicker-tier-iii) | – | Small | Yes, it changes the first 30 hours. Built |
| **3** | [Empires that run themselves](#3-empires-that-run-themselves) | – | Large | Better before. Built |
| **4** | [Defence and salvage](#4-defence-and-salvage) | – | Small | Either. Built |
| **5** | [Doctrines](#5-doctrines), one at a time | 1 (friends) for Pathfinder, 4 for Warden | Large | No |
| **6** | [Worlds worth the trip](#6-worlds-worth-the-trip) | – | Large | No |
| **7** | [The Long Signal](#7-the-long-signal), an ending at the rim | 6 helps, 5 makes the trip shorter | Large | No |
| **8** | [Public works](#8-public-works) | Players | Medium | No |

- **Nothing here needs a new world.** Every piece adds fields with a safe default, so all of them can reach a live server as updates.
- **Why this order.** Piece 1 is what goes wrong first once people Jack doesn't know can join. Piece 2 is three numbers, measured below. Piece 3 is what somebody with many colonies meets next, and it makes the game easier, not harder. Pieces 5 to 8 give long-time players something new after launch.
- **[Spaceports](spaceports.md#what-was-built)** are built. Trade Magnate and the trade speciality build on them.

## 1. Before strangers join

Jack chose this piece first. **Built** on 2 January 2027: the safety gaps and the friends list.

### Safety gaps

**All built** on 2 January 2027. "Before" is how it was.

| Gap | Before | Now |
|---|---|---|
| **Gift limit for new guests** | A guest made a minute ago can send any amount to another pilot. Ten free accounts can feed one. | [The rule in the markets plan](markets.md#the-guest-gift-limit): no gifts in a guest's first 24 hours, lifted at once by a password. It now also covers exchange offers: nothing above 3 times or below a third of the value between a new guest and another pilot. |
| **Port 8080** | The Compose file opens it to every network, so players can get round Caddy | Only the machine itself can reach it |
| **Database password** | A published default is used if none is set | The server refuses to start with it, except in development |
| **Too many players** | No limit | `MAX_PLAYERS`, 140 until the rented server gives a [better number](load-tests.md). Whoever was online in the last 5 minutes still gets back in. |
| **Old apps** | An app that is too old for the server is not told so. It only says when a newer one exists. | The server says which version it needs, and the app shows "Update the game" with a button. It accepts only apps from 2 January 2027 on, as Jack chose |
| **Land near Cradle** | The first hundred pilots could fill it | [Half the land on Core and Frontier planets is kept](expansion.md#room-for-everyone) for pilots without a colony |
| **Going back after a bad update** | By hand | `voidwright-update` keeps the previous version and returns to it if `/healthz` fails for 2 minutes |
| **Slow phones** | Nobody can tell how fast the game runs | A line in the settings with frames a second, the quality in use and the phone's model, and a button to copy it |

**Backups stay out** until Jack brings them back (decided on 31 December 2026). They belong before the first stranger: without them, one broken disk ends everyone's game.

### One friends list

**Built** on 2 January 2027, as planned here. Chosen on the way: friends never pay your toll, with nothing to set. A refused request can't be sent again for 30 days, and the pilot who asked is not told. Saves hold only the IDs of friends, so no name is left of somebody who is renamed or deleted. Jobs for everyone still need a station that is open to everyone.

Three things already ask "who may?": a private station, the docks of a capital ship, and a relay with a toll. Passes, lanes and the Warden would add three more lists. **One list answers all of them.**

- **Ask by callsign**, and the other accepts. Up to 50. The request carries no text, and there are **no private messages**, which keeps the game clear of new rules on [strangers writing to children](launch.md#laws-to-check).
- **Friends see** who is online and in which system. Everyone is hidden until they turn it on, as Jack chose on 2 January 2027, because children can play.
- **Each of your things has the same three settings:** everyone, friends, only me. Stations and ship docks get "friends" beside what they have now, and a relay gets "friends pass free".
- **Inviting one pilot aboard** stays, for somebody who is not a friend.
- Blocking ends a friendship. Guests need a password first, as for chat.
- Who your friends are is personal data: it goes into the privacy policy, the export and deletion.
- **On a phone:** one page in Comms, one line for each friend, with **Set course** when opened. Solo doesn't show it.

**This replaces [relay passes](late-game.md#relay-passes).** Selling weekly passes needs a research project, prices, expiry and refunds, for something few pilots would buy. Free passage for friends is what people will ask for.

Saved with the pilot: `friends`, `friendRequests`, `showWhere`. `AccessMode` gains `FRIENDS`. Commands: `ASK_FRIEND`, `ANSWER_FRIEND`, `DROP_FRIEND`, `HIDE_WHERE`.

**Tests:** every way to pass on credits or goods, tried by a new guest. A friend, a stranger and a blocked pilot each try every station, dock and toll. Delete one of two friends and look for their name. An app from before still plays.

## 2. A quicker tier III

**Built** on 2 January 2027. Grav-Forging costs **30,000 cr, 60 Industrial Data and 20 Precursor Data**, and no relic, instead of 45,000 cr, 340, 60 and 1. It was first built with 120 Industrial Data and a relic, and Jack lowered both the same day. **Two relics a week** return for each active pilot, instead of one. One relic to study is enough for it now, where it took four.

Measured over 30 days with Spaceports in the game, 4 runs of each:

| From a Meridian to a tier III drive | Before | Now | Target |
|---|---|---|---|
| 1 pilot | 4 to 6 h | **2 to 4 h** | 4 to 6 h |
| 10 pilots | 12 to 14 h | **4 to 6 h** | 4 to 6 h |

- **The credits are new.** This page planned the data and the relics only. With those, 10 pilots still took 8 to 12 hours, because they then waited for 45,000 cr. At 30,000 cr it took 6 hours in each of 4 runs. Three relics a week instead of two added almost nothing.
- **What Jack lowered makes it easier, not clearly quicker:** the same 2 to 4 hours alone, and 4 to 6 with 10 pilots.
- **Growth is not clearly different.** With 120 Industrial Data and the relic, over 90 days with 10 pilots, credits grew by 1.9, 4.2, 6.0 and 7.8% a week, against 2.2, 2.7, 3.2 and 8.8% before. Runs of the same rules differ by as much as that.
- **The time to the Meridian stays as it was:** about 14 h alone, and 20 to 22 h with 10.
- **Relics no longer run short:** with 10 pilots about 80 lie in the galaxy after a month instead of 60. Watch that number, because the [Long Signal](#7-the-long-signal) and doctrines will use more.

**AI ships stay at 150 cr an hour**, without maintenance parts. The ledger wanted 60 cr and parts. Growth in credits a week over the last 28 of 90 days, 10 pilots who all keep building, 4 runs of each:

| Rules | Growth a week | Middle |
|---|---|---|
| Today | 12.8, 12.9, 13.6 and 17.5% | 13% |
| With the quicker tier III, still at 45,000 cr | 7.4, 9.0, 10.8 and 12.3% | 10% |
| With both, AI ships at 60 cr (parts not counted) | 13.0, 14.7, 17.5 and 18.4% | 16% |

- The quicker tier III does no harm to growth, and may help.
- Cheaper AI ships make it worse, and nobody asked for them. So Claude proposes to drop this last step of production. Jack's [decision 22](README.md#decisions-made) says that AI ships use parts, so it is only dropped once Jack agrees (Q11 in the report).
- All three miss the target of 5%. Jack [chose on 1 January](README.md#growth-with-projects-monuments-and-wards) to leave income alone and measure again with real players.

## 3. Empires that run themselves

**Built** on 2 January 2027. [What was built](#what-was-built-in-piece-3) says where it differs from the plan below.

**What players do.** You found a colony, say what it is for, pick who runs it, and it grows into that. You come back for the decisions that matter.

The older plan had **provinces**: a capital, a shared store, and one council for all. Since then, colonies got a governor each, deliveries that fill every colony from any warehouse, and a list of what needs you. Most of what a province was for exists. What is missing is that 20 colonies mean 20 councils.

### One governor, several colonies

- **A Steward can run up to 5 colonies, and a Caretaker up to 10**, all within 150 LY of the one where they live. **A Tycoon runs one**, and the limit of 3 Tycoons stays, so the best margins still go to the most active owners, as Jack decided.
- **One council counts for all of them.** What you choose applies to each, and costs each.
- Pay stays 40 cr an hour for each colony.
- If the council is late, all of them feel it. Each keeps its own condition and parts.
- **On a phone:** the governor's page gains "Also runs", with a plus. Empire shows one line for each governor instead of one for each colony.

| Councils a week | Today | With this |
|---|---|---|
| 5 colonies, all with Stewards | 5 | 1 |
| 20 colonies, 3 Tycoons and 17 Stewards | 28 | 15 |
| 20 colonies, all with Stewards | 20 | 4 |

Nothing new to learn, no word like "province", and a pilot with two colonies never sees it. The morale bonus for different specialities moves here: each different one under the same governor adds 2, up to 8.

### What a colony is for

From Town on, with Colony Specialisation, which today only opens governors:

| Speciality | 25% more | 10% less |
|---|---|---|
| **Mining** | Mines | Farms, Labs, wages |
| **Farming** | Farms | Mines, Labs, wages |
| **Science** | Labs | Mines, Farms, wages |
| **Trade** | Wages, and a [Spaceport](living-colonies.md#spaceports) once there is one | Mines, Farms, Labs |

- It counts towards the limit of 50% on all mine bonuses, so the best city still digs no more than 66,000 cr of ore a day.
- Changing it costs 5,000 cr and takes a day. The game suggests the one that fits the ground.
- **Industry is left out**, because colonies have no Factory. Workshops in stations and the Caravan do that job.

### Building plans

- **Three plans come with the game**, one for each of mining, farming and science, and **City**. Choose one, and the governor builds it step by step.
- They build what the daily budget you set allows. It **starts at zero**, so nothing is spent without your word. Goods come from the colony, then by delivery.
- The governor adds buildings and raises levels. Founding, the next stage, grand projects, and taking anything down stay yours.
- You can build by hand at any time. The plan works around it.
- It needs a governor of any kind, so the first two colonies are still laid out by hand, which is where the game is learned.
- Code to start from: `layOut` and `townBuilder` in `planet/npc.go` already lay out whole towns by the players' rules.
- **Saving your own layout** as a plan is left for later. Ground differs, so copies would rarely fit.

### Reasons to go further

[The plan](expansion.md#what-each-step-outwards-offers) says that regions change colonies. They don't yet. Without moving any ground:

| Region | For a colony there |
|---|---|
| Rich veins | Mines dig 15% more |
| Drone-held | Raids are one level stronger, and each level of Turret makes 1 Combat Data every 3 hours |
| Ruins | A tenth of what Labs make is Precursor Data |
| Stormy | Generators give half as much again, for the higher hazard |
| Calm | Morale 5 higher |
| Quiet | People come a quarter faster |

The founding screen names it in one line.

### Caretaker Systems

Planetary, tier 4, needs Colony Specialisation and a relic. Colonies use 25% fewer maintenance parts, Caretakers last 60 days without you instead of 45, and there is a **reserve fund**: credits you put aside, which governors may spend on parts while you are away.

**Left out:** the limit on events (councils already replace them), the order of the four groups of workers (too fiddly: food gets its workers first), building styles for the first colony in a zone, and 18 more events. Six new events go in as rows of data, for supplies and buildings.

**Steps:** 1. Governors with several colonies. 2. Specialities and regions. 3. Plans. 4. Caretaker Systems. Each can be released by itself.

**Tests:** moving a colony between governors never resets a clock that is late. A plan never spends over its budget, also across a restart. A scripted owner with 20 colonies and 5 minutes a day loses nothing in 90 days. Credits grow under 5% a week in 4 runs of 90 days, and the best city stays under 66,000 cr of ore a day.

### What was built in piece 3

Everything above, without a new world. The rules are in `planet/governor.go`, `planet/plan.go`, `sim/governors.go` and `sim/plans.go`, and every number is in `catalog/data/colonies.json`. What the plan left open or got wrong, all chosen by Claude:

- **Joining a governor is free.** A change for the whole team costs 1,000 cr for each colony. A colony can't move while a council is late, on either side. If the home of a governor is lost, they move to another of their colonies.
- **The first speciality is free and works at once.** Only a change costs 5,000 cr and a day. Two different ones under one governor give 4 morale, three 6 and four 8.
- **Goods for buildings follow the deliveries** that the owner set, so a plan only buys with "Buy the rest" on. What a budget leaves over is saved up to the price of the next building.
- **Governors stop building under 10,000 cr.** In the test with 20 colonies, plans otherwise left nothing for parts, and colonies fell apart.
- **Deliveries are set for each colony by itself.** A button for all colonies of a governor was built first, and Jack chose against it on 2 January 2027.
- **Each defence level in a drone-held region makes the Combat Data,** also one that isn't a Turret of the colony.
- **The reserve fund is real credits put aside.** It buys only parts, only while the owner is away, and only where relays reach.
- **The game suggests a speciality from what the colony makes now,** not from the ground.

| Measured | Result |
|---|---|
| 20 colonies with 4 Stewards, 90 days, a few minutes a day | None lost, condition 100. About 33,600 cr a day, 20,000 of it for building |
| 3 colonies with one Caretaker and Caretaker Systems | All still led after 58 days away |
| Growth in credits a week, 10 pilots for 90 days, 4 runs, the last 28 days | 7.5, 2.5, 8.8 and 5.9%. Before: 8.8, 6.4, 18.8 and 3.7% |

So it brings no more growth than before, and growth stays above the 5% target, which [Jack chose to leave](README.md#growth-with-projects-monuments-and-wards) until there are real players.

## 4. Defence and salvage

**Built** on 2 January 2027. It needs no new world, but the server and the app must be updated together. The rules are in `server/internal/sim/salvage.go` and `raids.go`, the numbers in `drones.json`, `encounters.json` and `research.json`. What was settled while building, or differs from the plan below:

- **Hive ships have classes**, as Jack asked for on the same day: Swarm, Light, Heavy, Elite and Capital, with a part in 3, 12, 30, 45 and 100% of their wrecks. Each class has a percentage for each tier of part, and each ship parts of its own. Tier IV, the highest, is a 1% chance and only from the highest class, and tier III is 4% there. Jack asked for that too, and `validateDrones` holds it. This replaced a flat 30% by hazard. The numbers are `classes` (to build with, then tier I to IV) and `parts` in `drones.json`. Players see them only in [the wiki](../wiki/combat.md#wrecks), as Jack chose.
- **One part at most for each wreck.** Ships destroyed close together share one. Each has its own chance, and the dearest part counts.
- **Being hit or flying off starts the ring again.** The wreck keeps what was not taken. An empty wreck that nobody searches fades after 5 minutes, and is not saved.
- **A ward goes in and out for free**, in the colony's own system. It also comes back when the shield is removed. Letting the colony go loses it, as Jack chose.
- **Siege Shielding lowers the points needed**, to 3, 4, 6, 10 and 14. The waves that pilots fight stay the same.
- **Shielded Holds** also work for a crippled cruiser or capital ship. They leave out only relics and Hive cores, as Jack chose. Goods carried for a haul job are saved too, and the pilot still owes all of them.
- **What salvage is worth**, in base value: a group of Hive ships hides parts for about 65 cr at hazard 1, 460 at 2, 510 at 3, 700 at 4 and 860 at 5, if all fall in one place. That is 5% of what it carries at hazard 1, and 13 to 17% further out. A carrier hides about 1,750 cr on average. `TestWorthOfHiddenParts` prints these numbers.
- **No more growth that can be told from chance:** the simulated pilots search wrecks since then. With 10 pilots over 90 days, credits grew 1.7, 6.8, 7.8 and 3.7% a week over the last 28 days, and 4.6, 1.0, 9.4 and 9.9% without parts. They fight only when they need data or relics, so somebody who does nothing but fight gains more. This was measured just before the percentages for each tier, when groups hid 30 to 80 cr less and a carrier 800 cr more.

The rest of this chapter is the plan.

### Safe at the far end too

Jack decided that good defences keep a place safe for good. At hazard 4 and 5 that is hardly possible today, because two of the planned sources were never built. What a colony with the highest defence level still lacks against a raid there:

| | Hazard 4, strength 13 | Hazard 5, strength 18 |
|---|---|---|
| Today, 9 points | 2 escorts | 5 escorts |
| With Fortified Outposts, 12 points | 1 escort | 3 escorts |
| And with Siege Shielding, which weakens raids by a quarter | **Nothing** | 1 escort |
| Today, with a Neutronium ward in the Storm Shield | **Nothing** | **Nothing** |
| Today, with a Voidglass ward in it | **Nothing** | 3 escorts |

- **Wards for colonies:** put a ship's ward into a level 3 Storm Shield. It adds 4 or 9 points, and cancels 1 or 2 more hazard levels, so Mines there work better too. It comes back out at any time, and is lost only with the colony.
- **Fortified Outposts** (Defence 3): each defence level counts 4 points instead of 3.
- **Siege Shielding** (Defence 4): raids are 25% weaker, and the warning lasts 40 minutes.
- **Two ways to be safe**, and nobody needs both: research, or a dear ward.
- **Convoy Doctrine is dropped.** Escorts have their own line of research by now, and its name would be confused with the six doctrines.
- Siege Shielding was meant to come before capital ships. They were built without it, and it stays that way.

### Salvage that rewards nerve

The old plan put three buttons on a wreck: grab, strip or study. That is a menu in the middle of a fight. Instead **there is one button, and time does the rest**:

| Stay beside the wreck | You get |
|---|---|
| At once | The goods, as now |
| 8 seconds | Half the Combat Data again |
| 20 seconds | A chance of a part. The plan had 30% by hazard, now [the class of the ship](../wiki/combat.md#wrecks) decides |

- A ring fills around the wreck with two marks on it. Leaving, or being hit, ends it. Nothing is lost.
- Risk of an ambush rises while you work, as it does now. That is the price.
- The chance is fixed when the drone dies, so coming back changes nothing. Wrecks of players, and of drones launched by carriers and strongholds, give only their goods.
- Pilots and colonies buy parts on the exchange now, inside the daily allowance, so this adds no income past it.

### Shielded Holds

Shipwright 3, as planned: a quarter of your cargo survives the loss of your ship and goes to your warehouse at Cradle. Never relics or Hive cores.

## 5. Doctrines

A doctrine is a choice, not a tier. **You hold 2 of 6** (decided by Jack). Each costs 120,000 cr, 1,000 data, 24 hours and 2 relics, and comes after a tier 4 project of its branch. Switching costs the full price.

Three of the six can't be built as planned:

| Doctrine | Why it changes |
|---|---|
| Master Foundry | "Modules you make are 5% better" would need a second copy of every module, and parts are counted, not tracked one by one |
| Trade Magnate | "Shows prices at every market joined by relay": the exchange shows everyone all prices now |
| Prototype Bureau | Its rules were left to the ship plan, which has none |

**What they give:**

| Doctrine | Gives | Good for others, too |
|---|---|---|
| **Master Foundry** (Industry) | You can make [tier IV modules](../wiki/ships.md#tier-iv-modules) as crates, which can be sold, and they take 2 Hive cores fewer. Today everyone makes their own, and nobody can trade one. | Pilots who never fight the Hive can buy tier IV |
| **Prototype Bureau** (Shipwright) | At your own Shipyard, **change one slot of a ship**: a mount into a bay, or a bay into a mount. You can offer it to others for a price. | A Kestrel with 4 guns, an Aegis with room for cargo |
| **Pathfinder** (Exploration) | Once a day, open a **lane of up to 300 LY** from where you are to a system you have visited. It stays for an hour, for you and your friends, or for everyone. | A day's road to anywhere |
| **Warden** (Defence) | Choose one system. Every pilot's holdings there get 6 defence points, and you are called to every raid in it. You can move it once a week. | New colonies near you are safe |
| **Worldshaper** (Planetary) | Turn the planet of one of your Cities into a garden world, over 28 working days. [The rules](living-colonies.md#changing-a-planet). | Everyone who lives there gains |
| **Trade Magnate** (Commerce) | Choose one market of yours as a **hub**: delivery to and from it costs half, for everybody docked there. You still earn your tax on what they trade. | The place to shop |

**Details that matter**

- **Slots:** one change for each ship, on ships up to the Freighter. Undoing it is free. Further guns and lasers add less and less ([the shares](shipyard.md#rules)), so a fifth gun on an Aegis is worth about 7% more damage. That is why this needs no limits of its own. The place on the hull stays, and the other kind of part is drawn there.
- **A lane** can't be opened in a fight or near a Snare, burns fuel like a relay, and doesn't protect from the hazard at the far end.
- **The Warden is not paid by other pilots.** The plan let owners pay up to 500 cr a day, which needs offers, consent and refunds. Instead a raid that the Warden's 6 points turn away counts as the Warden's one paid raid of that day. Warden and Aegis Spire still don't add up.
- **A hub** halves a fee that leaves the game. Check in the simulator that growth stays under 5%.
- **Solo:** Pathfinder gets two lanes a day and the Warden 12 points. Nobody else can buy there, so Master Foundry also saves 2 more cores.
- **On a phone:** six cards, each with one sentence and one picture, and "0 of 2 chosen". They appear after the first tier 4 project.

**Order:** Master Foundry, Warden, Pathfinder, Trade Magnate, Prototype Bureau, Worldshaper. The first four are small, because what they change exists. Worldshaper is the largest: ground comes from the seed today, so what changes must be saved on top of it.

**Remote Trading** (Commerce 4) comes with Trade Magnate: trade on the exchange from your ship, anywhere, out of any one of your warehouses. Until then you have to dock.

**Tests:** hold 2 and try a third. Switch in the middle of a lane, a hub sale and a raid. No chain of changing slots and losing ships pays out more than it cost. Tier IV crates balance cores in and out. Fights with every changed slot stay within 15% of the best ship without one.

## 6. Worlds worth the trip

What the [planets plan](planets.md#landmarks) still has. In this order, each by itself:

1. **Ruins to search.** A lost colony can be searched building by building for 90 days, for at most a quarter of its goods. Small, and the rules [are there](maintenance.md#after-a-collapse).
2. **Landmarks**, 12 of them, on 1 planet in 12: three each for garden, volcanic, ocean and Precursor worlds, with a visit of three parts and a bonus to colonies nearby. They are laid over the ground that exists, so nobody's colony moves. Where a colony already stands on the spot, the landmark takes the nearest free one.
3. **Creatures**, two at a time, starting with the Grazers and the Leviathan of the ocean worlds. That name belongs to the flagship now, so the creature becomes the **Tidemother**.
4. **Climate Works** (Planetary 4): a City removes one bad trait of its planet. Comes before Worldshaper, and shares its code.

Jack liked pictures before building for cities, ships and the Hive. Landmarks need the same: draw the twelve first.

## 7. The Long Signal

**The gap.** The galaxy plan promises "the end of the Precursor story" at the rim, and no page says what it is. After the flagship, at about 200 hours, the game stops asking anything new. In solo there are no other pilots to fill that.

**What players do.** The Precursors left a signal. You find pieces of it while doing what you do anyway, work out where it leads, and make the longest journey in the game to answer it.

1. **Six pieces of the signal.** A first and a second one come, for certain, from each of these: opening a vault or a hall, helping to repair a dead relay, studying a relic, beating a stronghold, riding a black hole, and reading a Precursor site with a crew. Any six will do, so nobody has to fight, dig or trade.
2. **Each piece makes the circle smaller** on your map, as clues do for strongholds. The sixth shows the system, at the rim, 1,900 to 2,000 LY out. It is the same for everyone in a galaxy, and the server never sends it before.
3. **The journey.** In a Meridian that is about 38 jumps, 90 minutes of flight and 6,400 fuel, at hazard 5, so it takes a Neutronium ward. Along relays it is under half an hour and a third of the fuel. A road that pilots build together, Pathfinder lanes or a Haven full of friends all shorten it. Nothing has to be done in one go.
4. **The Last Lighthouse.** A hall of three levels for a crew, then ten minutes to hold the light against the Hive while it warms up. It measures itself by who came, as nests do. One Rampart can do it, or four pilots in tier III ships.
5. **One choice:** light it, or leave it dark. Both end the story with a page of its own, and neither is wrong.

**What you get** is a mark, not power: your name on the Lighthouse, a light on your map, and **a lane home** to Cradle, once a day. The game goes on.

- It takes the place of the [Last Lighthouse](expansion.md#what-each-step-outwards-offers) as a grand project for a colony at the rim.
- **On a phone:** one card under **Jobs**, "The signal, 2 of 6", with what gives the next piece. It appears with the first piece, so a new player never sees it.
- **Reuses:** the circles and clues of strongholds, halls, waves of raids, lanes of the Pathfinder. New are the text, the Lighthouse's picture and the end.
- **Tests:** no message names the system early. Scripted pilots hold the light with one Rampart, four Aegis and one Leviathan. An account from before the update gets pieces for what it does from then on.

## 8. Public works

[As planned](ledger.md#public-works): one project a week at Cradle that everyone gives to, for a bonus that is never income. It needs people, so it waits until about 10 play each week. Solo leaves it out: grand projects and monuments already take spare credits there.

## Dropped

Proposed, and in the report as Q13. Each was planned before something else did its job:

| Idea | Why not |
|---|---|
| Simulated traders | NPC colonies trade on the exchange |
| Prices that show their age | The exchange shows every offer as it is now |
| Franchise Markets | It would take away the market tax that owners have |
| Relay passes, and Relay Networks research | The friends list |
| Provinces with a capital | One governor for several colonies |
| The Orbital Berth | The Great Slip builds the largest ships. This settles the question that was open. |
| Convoy Doctrine | Escorts have their own research |
| A Factory in colonies, and industry as a speciality | Stations and the Caravan make things |
| Maintenance parts for AI ships (if Jack agrees) | They came with cheaper upkeep, which makes credits grow faster |
| A Market Hall | The Spaceport and the trade speciality |
| A store of supplies shared by a province | Deliveries do it from any warehouse |

**Hull paint, trails and titles** wait for Jack, who said "not now".

## What it does to the research tree

| | Projects |
|---|---|
| Today | 50 |
| Pieces 3 and 4: Caretaker Systems, Fortified Outposts, Siege Shielding, Shielded Holds | +4 |
| Pieces 5 and 6: Remote Trading, Climate Works | +2 |
| Doctrines, of which you hold 2 | +6 |
| **In the end** | **62** |

The late game plan counted about 62 as well. All of them open late, and none stands before something players have today.

## Risks

| Risk | Answer |
|---|---|
| The game gets harder to approach | No piece shows anything before it can be used. Piece 3 takes work away. Every new choice is one button or one card. |
| Too much at once before launch | Only pieces 1 and 2 have to come first |
| Credits grow faster | Run `simulate-economy 10 90` four times for pieces 3, 5 and 8, and compare the middle |
| Nobody plays in the evening | Everything works alone, except friends and public works |
