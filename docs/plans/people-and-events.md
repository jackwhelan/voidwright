# Plan: people, hunters and events

[Back to overview](README.md). Written on 2 January 2027. **[Active mining](#active-mining), [story characters](#story-characters), [comets and supernovas](#comets-and-supernovas), and [crew with lives](#crew-with-lives) with [captains](#captains-for-ai-ships) are built. The order below says what is not.**

Jack chose these from a list of 15 ideas on 2 January 2027: active mining, named Hive hunters, comets and supernovas that mean something, story characters, crew with lives of their own, captains for AI ships, wings, companies, and galaxy events. Jack chose the ideas, and on cards the same day: characters come first after active mining, they get five short stories with one choice each, and companies get a shared store and treasury. How the rest works, every number and the rest of the order are proposals. It adds to [what is left](what-is-left.md), and the order below puts both together.

## The idea behind them

The galaxy is large and works well, but it has no faces and no history. Nobody in it speaks, remembers you or changes anything. These pieces add that, under five rules:

1. **Nothing interrupts.** People write a message with a face. It waits under **Jobs** until you open it, and never comes up in a fight or a jump.
2. **Nothing is a daily duty.** Missing an event, a wish or a message costs nothing.
3. **Everything works alone**, except wings and companies.
4. **What happens leaves a mark**: a black hole on the map, a scar on a hunter, a line in somebody's story.
5. **One new thing at a time.** Each piece shows itself when it first matters, never before.

## Two parts that everything shares

| Part | What it is | Used by |
|---|---|---|
| **Messages with a face** | A card with a portrait, two or three sentences and at most two answers. Kept in a list, so they can be read later. The texts are rows of data, like those of expeditions. | Characters, crew, captains, hunters, events |
| **The galaxy's calendar** | One thing at a time happens to the whole galaxy. Saved as world state, like strongholds. Each event has a warning, a main part, an end with more than one outcome, and a line in the **Chronicle**, a page with the galaxy's history. | Comets, supernovas and all other events |

The first is built with the characters, the second with the comet.

## The order

Pieces 1 to 3 of [what is left](what-is-left.md) are built, and so is piece 4. This takes the place of its order from there on. Piece numbers in brackets are from that page.

| # | Piece | Needs | Size |
|---|---|---|---|
| 4 | Defence and salvage (4) | – | Small, built |
| 5 | [Active mining](#active-mining) | – | Medium, built |
| 6 | [Story characters](#story-characters) | – | Medium, built |
| 7 | [The calendar, and a comet](#comets-and-supernovas) | 6, so that somebody tells you of it | Medium, built |
| 8 | [Supernova](#a-supernova), then [other events](#other-events) | 7 | Medium, supernova built |
| 9 | [Named hunters](#named-hive-hunters) | 6 | Medium, built |
| 10 | [Crew with lives](#crew-with-lives) and [captains](#captains-for-ai-ships) | 6 | Medium, built |
| 11 | [Wings](#wings) | The friends list, built | Medium, built |
| 12 | Doctrines (5), then worlds worth the trip (6) | 11 helps Pathfinder | Large |
| 13 | The Long Signal (7) | 6, whose scholar tells it | Large |
| 14 | [Companies](#companies) | Players: about 20 a week | Large |

- **Nothing needs a new world.** What an event changes in the sky is saved on top of the galaxy that comes from the seed.
- **Why characters first:** they are the voice of everything after them, they help new pilots in their first hours, and they need nothing else.
- **Doctrines move back.** They serve pilots with 100 hours. Everything before them serves pilots from the first evening.
- **Wings move ahead of launch**, as they are useful from the first two friends on.
- **Public works (8) become an event**, [Cradle builds](#other-events), instead of a system of their own. That removes one piece.

## Active mining

Built, in two ways. Jack tried both on 2 January 2027 and wanted to keep both, so that players have a choice. [The wiki](../wiki/mining.md#aim-the-laser-yourself) says how they play. The rules are in `digging.go`, and the numbers under `digging` in `rules.json`.

- **Pressing Mine works as before**, at the same speed. AI miners and planets did not change either.
- **Everything is measured in seconds of plain mining.** A core holds what the ship's laser would cut in 9.2 seconds, so better lasers, hulls and research count the same in all three ways.
- The server decides the speed. The client sends where the laser points and how big the ring was, never what it earned.
- Ambush risk rises with time as before, so a skilled miner gets more for the same risk.
- Very rare ore gains most: its core holds twice as much.

Seconds to fill the starter ship, 60 m³, played by a script that hardly makes mistakes:

| Plain Mine | Aim and crack | The same, without touching it | Break and chase, the ship aims | Break and chase, the pilot aims |
|---|---|---|---|---|
| 92 | 40 | 88 | 40 | 37 |

Jack decided on 2 January 2027 that both ways are equally fast while the ship aims, and that aiming yourself is marginally faster. `TestBothWaysAreAsFast` holds the numbers to that, as an average of ten asteroids.

**Credits.** `simulate-economy 10 90` ran four times as before and four times with pilots who mine 1.6 times as fast. Credits grew by 9.8% and 8.2% a week, with single runs between -0.4% and 13%. So no extra growth shows, as what pilots sell above their [allowance](economy.md) earns less.

## Story characters

Five people with a face and a way of speaking. Each belongs to one part of the game and tells a story in five short chapters. **A chapter begins when you do something you would do anyway**, so the story follows you instead of sending you on errands.

| Who | Is | Belongs to | Their story |
|---|---|---|---|
| **Maren Oyelowo** | Dockmaster at Cradle Exchange. Dry, busy, kinder than they sound. | First hours, trade, hauling | Holds a berth free for a ship that left nine years ago |
| **Rook** | Old prospector, talks to rocks | Mining, clues, very rare ore | Found something once, and told nobody where |
| **Ilse Vantongeren** | Leads convoys, counts who comes home | Fights, raids, named hunters | One hunter took a convoy of theirs. Its scar is where Ilse hit it. |
| **Dr. Sethi** | Scholar of the Precursors, writes too much | Ruins, relics, crew, [the Long Signal](what-is-left.md#7-the-long-signal) | Is sure the signal is an answer, and not to us |
| **Tully of the Far Lanterns** | Settles where nobody should | Colonies, governors, far systems | Lost one colony, and asks you why yours stands |

**How a chapter works**

1. You do the thing: sell your first hold of Helion-3, find your first clue, beat off your first raid.
2. A dot on **Jobs**, and a card with a face: three to six sentences. Close it, or answer with one of two lines.
3. Some chapters end with a small gift, such as 20 fuel or a clue, never more than an hour's work is worth. The fifth one ends with a big gift, as Jack chose on 2 January 2027.

**Choices.** Each story has one choice that counts, in chapter 4. Rook asks whether to mark the find for everyone or keep it between you. What you chose comes back in chapter 5, and all five meet again at the Lighthouse in the Long Signal. No choice costs power or closes a part of the game.

- **About 25 cards and 2,500 words in all**, written by hand as data, not made by a language model while you play.
- **In multiplayer** everyone has their own progress. Nobody sees another's choices.
- **They don't replace the Next step card.** That one says what to do, they say why anybody cares. Never both at once.
- **Old pilots** get the first chapter of each story at once and the rest at most one a day, so 25 cards never arrive together.
- **Settings:** "Messages from people", on or off.
- Portraits are pictures that Jack makes, in a painted or an anime style. Jack did not like faces drawn in code.

**As built** on 2 January 2027 ([for players](../wiki/people.md)), this differs from the plan: new messages show as a face on the flight screen as well as a dot on **Jobs**, at most three wait unread at a time, and a next chapter that a pilot has already earned comes 20 hours after the answer. Until the pictures are in `src/people/`, each person is a letter on a coloured tile. The tone is warm and a little sad, with dry humour like that of Old School RuneScape (Jack). The texts are in `people.json`, the rules in `sim/people.go`.

**Tests:** every chapter can be reached by a scripted pilot who only plays. None waits for something that can no longer happen. Both answers lead to an ending. Texts fit a 360 px phone without scrolling.

## Comets and supernovas

Jack likes them if they mean something. So each **leaves something lasting, asks for a choice, and lets everyone help**. About one a month, between the other events.

### A comet

**Seven days.** It has a name and a path through five systems, which the map shows from the start. Every 30 hours it moves on. One of the five is within 60 LY of Cradle, so new pilots can take part, and the last lies deep.

1. **Ice and dust.** Around it drift pieces of ice with Deuterium, Helion-3 and some Aetherite. It is the best place for [active mining](#active-mining).
2. **The shell.** Mining and shooting at the comet itself wear down its shell. Everyone's work counts for one shared bar. How much is needed follows how many pilots took part, as with nests, so one pilot alone can do it in about 45 minutes.
3. **The Hive wants it too.** From the third system on, waves come as at a distress call.
4. **The end depends on you.** If the shell breaks, its heart lies open for the last day: everyone who did their part, about 30 minutes of work, takes one piece of very rare ore and some Precursor Data. If it doesn't, the comet leaves, and comes back once, about a month after it first came. Jack found a year far too long.

**What stays:** a broken comet becomes a **field of ice** in the system where it broke, for good, with half as much Deuterium and Helion-3 again. It carries the comet's name, and the Chronicle lists who opened it.

### A supernova

**Ten days, of which seven are a warning.** A star in the Deep Void or beyond begins to swell. Nobody has built at the star itself, and no station or relay, stronghold, nest or deep site is there. From then on nobody can build there.

**It can destroy what players have within 15 LY.** Jack chose this on 2 January 2027: "yes after a weeks warning and there must be a way to prevent it by logging in and taking some action". The owner presses Shield and pays for each place, as Jack chose the same day over a free button: a tenth of what it cost, from 200 to 3,000 cr. Without it, outposts are destroyed, colonies are lost as by neglect, and stations are damaged. Ships, warehouses, monuments and the Core are safe.

| Before it bursts, you can | How |
|---|---|
| **Save people** | A camp of settlers is stuck there. Bring them out as passengers, or bring them supplies. |
| **Measure the star** | Place probes at three distances. The closest costs hull, so wards and repairs matter. |

Everyone can do both, and what the galaxy did more of decides **what it leaves**:

| More of | Leaves, for good |
|---|---|
| Saving people | A bright **nebula**, where pilots can hide, and a new colony of Free Settlers nearby that remembers who came |
| Measuring | A **black hole** that flings ships up to 150 LY, in a place the galaxy had none |

- **The burst** can be watched from any system within 200 LY: a second light in the sky for three days. Whoever is still in the system gets a minute's warning and is carried out by the wave. The ship arrives damaged, but is never lost.
- **The sky goes round.** There is no limit on what stars leave, as Jack wants the universe to feel alive and to cycle. Each nebula or black hole from a supernova lasts about three months (75 to 105 days), as Jack chose, and then is a star again, with a week's notice and a line in the Chronicle. That endangers places within 15 LY like the burst, and their owners can buy shields, as Jack chose. The week always runs in full, also if a solo game was closed. One or two exist at a time. The settlers' colony stays. What the seed put there never changes. The rules are in `sim/remnants.go`.
- **Voidglass and Chronite** are more common near nebulae and black holes, so their clues lead there from the next week on.

**As built** on 2 January 2027 ([for players](../wiki/sky-events.md)), this differs from the plan:

- A comet stays 33.6 hours at each stop, so five fill the week. Chance decides whether it starts in safe space and flies out, or far out and comes in, as Jack chose. So a first ship can always go to one end, and the page says how safe each stop is.
- Half of the supernovas pick a star near somebody's place, if there is one that fits. Otherwise the danger would hardly ever come up. Everything closer than 65 LY to Cradle is out of reach.
- 15 minutes of work earn half the reward, and 30 all of it, which includes 3,000 cr. A supernova pays at once. Ties favour saving people.
- In solo an event runs on in real time while the pilot is away, as Jack chose, and the phone warns of a place in danger there too.
- The numbers are in `sky.json`, the rules in `sim/sky.go`, `comet.go`, `nova.go` and `blast.go`. The economy simulator runs without events.

### In the code

- **The sky on top of the seed:** a saved list of changes, `{ systemId, kind, name, at }`, which the server applies to its galaxy on loading and sends with `welcome`. The client applies the same list in `src/sim-core/landmarks.ts`. The parity test gets a galaxy with one of each.
- **When solo plays:** an event starts the first time you play after it is due, and then runs in real time. Nobody comes back to "you missed it".

## Other events

On the same calendar. **One at a time, two to seven days long, with at least a week of quiet between them.** About two a month, one of them in the sky. They are announced by one of the characters, and by a line on the title card, never by a phone notification unless you ask for it.

| Event | What happens | What the galaxy decides | What stays |
|---|---|---|---|
| **The Hive moves** | One stronghold sends its swarm to another region. More ambushes along its way, each with a bounty. | Stopped halfway, or arrived | The stronghold is weaker for a month, or stands nearer to Cradle |
| **Cradle builds** (was public works) | Cradle asks for goods and credits | What to build, by vote: cheaper fuel, faster research or longer pings | The bonus for a week, and the thing itself in the sky over Cradle |
| **Cold year** | NPC colonies in one region run short, and pay double for food and supplies | How many are well supplied at the end | They grow one step, or keep a memory of hunger |
| **A planet without a star** | A dark world drifts through for two weeks, with its own ruins | – | A page in the Chronicle, and what your crew brought back |
| **The ruins answer** | All Precursor sites hum for three days, and give a clue each | Which of three sites opens | A new hall, for good |

- **Everyone's part is small:** about 30 to 45 minutes over the whole event for the full reward, in any of two or three ways, and nothing more for playing more. That keeps it from becoming a second job.
- **Rewards:** research data, a clue or a relic, and a mark in the Chronicle. Almost no credits, so growth stays as it is.
- **Goals follow the number of pilots** who were active in the last 7 days, and count only what counts for real: goods delivered, drones destroyed, places visited.
- **A guest's vote** counts only after 24 hours of having an account, like gifts.
- **For Jack:** commands to start an event, skip the next and pause the calendar.
- Comet, then supernova, then *The Hive moves* and *Cradle builds*. The other three when those work.

**Tests for the calendar:** a restart in the middle of each part changes nothing. Two events never overlap. An event with no players ends quietly. Solo finishes each alone within its time. An economy run with two events a month stays within one point of growth.

## Named Hive hunters

The Hive has a few hunters with a name of their own. There are **five in the galaxy at a time, the same for everyone**, each with a region they roam, from hazard 1 up to 5.

| Each has | For example |
|---|---|
| A name and a look: one of the nine ships, larger, with one part unlike any other | **Glass Widow**, a pale Marksman with a broken horn |
| Two habits in a fight | Turns invisible after a hit. Calls six Swarm drones at half hull. |
| One weakness, hidden until you learn it | Its shield is down for 2 seconds after each shot |

**How a hunt goes**

1. **You hear of it.** Ilse, an NPC colony or a wreck tells you who roams there. **Jobs → Hunters** shows five silhouettes.
2. **Learn.** Three traces each reveal something: where it is, a habit, its weakness. Traces come from wrecks in its region, from a scan and from ambushes.
3. **First fight.** At a third of its hull it breaks off and flees. It **keeps the scar**, and remembers the ship you flew.
4. **Second fight**, in its lair: no more running. It says something new about you, in the way the Hive does: by what it sends ahead.
5. **The end.** Everyone who did 20% of the damage in either fight gets 1 Hive core, 2 at hazard 4 and 5, Combat Data, and its **trophy** in their hangar, such as the broken horn, with the date and the ship.

- **Its wreck:** hunters are the top [class](../wiki/combat.md#wrecks) of Hive ships, above Capital. Add `hunter` to `classes` in `drones.json`, with a percentage for each tier of part that adds up to 100, and parts of its own. Jack wants the highest tier, IV, only as a tiny chance from the highest class. `validateDrones` allows it only in the last class, so decide whether the carrier keeps its 1%.
- **For one pilot** in a ship that suits the hazard, in 3 to 5 minutes. A second pilot makes it half as strong again.
- **They don't hunt beginners:** a hunter comes to you only after you fought it or took its second trace, never in the Core, and you can always flee.
- **They gain nothing from beating you.** There are no ranks among them, none is born from your defeat, and none grows stronger because it won.
- **A new one** takes the place of a dead one after 5 days, put together from 12 looks, 14 habits and 10 weaknesses, so few are ever alike. Names come from a list that was read through first.
- **In the code:** a drone with changed numbers and up to two habits. Habits are small rules in the step of a drone, each with its own test. Saved like nests, but with the scar and the known traces for each pilot.
- **Tests:** scripted pilots in the recommended ship win 6 to 8 fights in 10 when they use the weakness, and 3 to 5 when they don't. No pair of habits makes a fight that can't be won or escaped.

### As built

Built on 2 January 2027. [The wiki page](../wiki/hunters.md) has the rules and the numbers, `hunters.json` the data, `sim/named_hunters.go` the hunt and `sim/hunter_fights.go` the fights. What differs from the plan above:

- **The page is under Menu → Hive hunters**, and a row on the Jobs tab leads to it.
- **Traces come from wrecks.** A scan gives only the first one. An ambush gives none, but the hunter itself may come in its place.
- **Its place and its weakness come with the third trace.** The first fight shows the habits and the lair, but not the weakness, which a pilot can also find by trying.
- **It remembers who gave it the scar, not the ship they flew.** It says nothing new about you.
- **Hunters have a class of their own, and tier IV parts moved there** from the Hive carrier, whose 1% went to tier III.
- **No credits**, so hunters add nothing to how fast money grows.
- **Fights are somewhat shorter than planned.** In `TestMeasuredNamedHunters`, 180 fights with scripted pilots in the suggested ships, the second fight takes 80 to 160 seconds. Pilots lose 6 to 28% of them when they use the weakness, and 22 to 61% when they don't. No pair of habits can't be beaten.

## Crew with lives

Crew have a name, a habit and a skill today, and a memorial when they die. What they lack is a past that you share.

- **Their story.** Each has a page with lines that write themselves: "Found the flooded hall on Ostrava II", "Broke an arm. Came back." At most 12, the oldest small ones go first.
- **A wish.** After their third trip, each tells you one wish: stand on an ocean world, see a black hole, visit the colony they grew up in, reach the bottom of a hall. Most come true while you play. It gives them a **second habit**, and one good card. No time limit, and no penalty.
- **Friends.** Two people who came home from three trips together are friends: 5% better odds for both when they go together. If one dies, the other rests two days and asks for a place on the memorial, and from then on carries their habit as well.
- **Settling down.** After 20 trips somebody may ask to stay in one of your colonies. Say yes and they live there by name: morale 2 higher, at most three people in a colony, and they write now and then. Say no and they stay, without hard feelings. This makes room for somebody new without dismissing anyone.

**Not added:** moods, pay, food for crew between trips, or quarrels. Each would be one more bar to fill.

## Captains for AI ships

Every AI ship gets a captain, at no cost: a name, a face, one strength and one way of talking. Fleets of today get theirs with the update.

| Worked | The captain is | Gives |
|---|---|---|
| From the start | New | Their strength at a third |
| 50 hours | Steady | Two thirds |
| 200 hours | A veteran | All of it |

- **Strengths**, one each: trips 6% shorter, 6% more room, 10% less upkeep, or (escorts) 15% more hull. Small on purpose, because AI ships feed the economy.
- **A word from the captain:** at most one a day from the whole fleet, and only when you are there. A find on the way, a shortcut with a risk, a friend who needs a lift. Two answers. Ignoring it is fine, and the captain then does the safe thing. At worst a load is late. No ship is ever lost by an answer.
- **Your own crew as captains:** somebody of skill 3 can take a ship. They start as a veteran and keep their story. It is the second way to make room in the crew.
- **If an escort is destroyed**, its captain gets out, and waits for the next ship you buy.
- **Scrapping or changing ships** keeps the captain. There are never more captains than ships.
- **Tests:** four economy runs of 90 days with veterans on every ship, within one point of growth of today. 12 captains never send more than one message a day.

**As built** on 2 January 2027 ([crew](../wiki/crew.md#their-lives), [captains](../wiki/fleet.md#captains), [their messages](../wiki/people.md#messages-from-your-crew-and-captains)). Jack chose captains for every ship for free, crew who can take a ship, and no moods, pay or quarrels. What the plan left open, or what differs:

- What a captain is good at depends on the kind of ship. A captain who changes to another kind learns something else there, the same each time, and keeps their experience. Miners dig faster where haulers fly faster. Experience counts only while the ship works.
- There can be more captains than ships, up to 12, as those without one wait for the next.
- A captain who gets no answer within a day does the safe thing. The safe answer is always the second. Goods from a word are worth a few hundred credits at most.
- The 5% of friends count once for a trip, and only while both are on their feet. A second habit from a wish is never one with a bad side.
- One of the friends of somebody who died asks what the memorial should say, out of two lines.
- Crew and captains have the faces that the crew already had, drawn in code.
- **Growth** of credits did not rise measurably. With a veteran on every ship, 12 simulated runs of 90 days grew by 8.1% a week on average, against 8.0% today, while single runs differ by up to 15 points. Pilots paid 7% less upkeep.

The texts and numbers are in `lives.json`, the rules in `sim/captains.go`, `sim/crew_lives.go` and `sim/letters.go`.

## Wings

Up to **6 pilots who fly together for an evening**. Players only.

| | |
|---|---|
| **Start** | **Chat and friends → Fly together**, then tap friends who are online, or a pilot in your system. They get a card with yes and no. |
| **See each other** | Wing members show on the map and in a system, with hull and shield, and have a colour of their own. |
| **Travel** | Whoever leads sets a course, and the others press **Follow** once. Each then jumps when the leader does, if their own ship can make it. If not, it says why before the first jump. |
| **Fight** | Drones and bounties count for everyone in the wing who is in the fight and did any damage, instead of 20% each. Rewards are never split. |
| **Talk** | Their own channel, and six quick calls that need no typing: "Help me", "This one", "Wait", "Dock", "Go", "Thanks". |
| **End** | Leave at any time. It ends by itself when one is left, or 15 minutes after all are offline. |

- **Joining shows the others where you are**, and the card says so. It ends when you leave.
- **Blocked pilots** can't ask you, and aren't told why.
- **Guests** can fly along and use the quick calls. Writing needs a password, as everywhere.
- **Nobody is moved against their will:** Follow stops when you steer, when your fuel runs short, or when you are attacked.
- **Wings stay small** because a stronghold is built for 4 to 8 pilots, and two wings can meet there.
- Wing chat goes through the same filter, reports and time limits as the other channels. The privacy policy and the assessments with Jack need a line about where members are.
- **Solo:** escorts that fly with you already do this job.
- **Tests:** a leader who disconnects in a jump, six ships with six ranges, and a follower in a fight. Three phones in one wing on a server.

**As built** on 2 January 2027 ([for players](../wiki/wings.md)), this differs from the plan:

- **Follow waits instead of ending** in a fight, at a station, or with a crew on the ground. It then catches up along the leader's way. Ending it each time would mean pressing the button after every fight.
- **A fifth of the usual amount** is still needed for calls, nests and raids, so that a second account that only watches earns nothing. Any damage is enough for bounties.
- **Strongholds** keep their own way of sharing.
- **Follow never pays over 500 cr in tolls**, and never goes through a black hole.
- **Each pilot who is offline for 15 minutes leaves**, and the lead passes on after one minute.
- **What was said in a wing can be reported for 30 minutes after leaving it**, or a pilot could write something harmful and leave at once.
- Wings are never saved, so a restart of the server ends them. Wing chat is stored like other chat, for reports, but never shown again after a restart.

In the code a wing of pilots is a `party` (`sim/party.go`), because `wing.go` is about AI escorts. Numbers are under `wing` in `rules.json`.

## Companies

Groups that last, with a name, for **2 to 30 pilots**. The last piece, because an empty one is sad: it waits for about 20 pilots a week. Until then friends and wings do the job.

| | |
|---|---|
| **Found one** | 25,000 cr and a password. A name of 3 to 24 letters, and an emblem put together from 24 shapes and 12 colours. No pictures can be uploaded. |
| **Three ranks** | Founder, officer, member. Officers invite, and remove members. |
| **Access** | "My company" is a fourth choice beside private, friends and everyone, for stations, docks and relays. No tolls among members. |
| **Talk** | A channel, and one pinned note |
| **Build together** | One shared project at a time, from the [monuments](late-game.md) and big ships that exist. Whoever gives is listed. |
| **Shared store and treasury** | One warehouse at a station, and credits. Every member puts in. **Each takes out at most 5,000 cr of value a day**, officers 25,000, and the founder sets less. A log shows who took what, for 90 days. |

**What goes wrong in every game with guilds, and the answer**

| Problem | Answer |
|---|---|
| Somebody empties the treasury | The daily limits hold for the founder too. Dissolving pays everyone back by what they gave. |
| The founder disappears | After 30 days the officer who has been there longest takes over |
| Free accounts feed one pilot | [The limits on gifts](markets.md#the-guest-gift-limit) count for treasuries: nothing in from a new guest, nothing out to one |
| Bad names | Filter, report and rename, as for stations, and one more row in the [moderation table](launch.md#step-3-moderation) |
| A deleted account | Leaves the company. What it gave stays. The log says "a former pilot". |
| One company owns everything | No ranking by wealth, no owned space, and nothing a pilot alone can't have |

**Tests:** money in and out always balances in the ledger. Two members take the last goods at once. A founder deletes their account. Export and deletion include the company.

## What it does to the rest

| | |
|---|---|
| **Research** | No new projects. All of this opens through play, so the [62 of the end](what-is-left.md#what-it-does-to-the-research-tree) stay. |
| **Credits** | Events pay almost none. Captains and active mining are the two that could add some, and both are measured before they merge. |
| **Words** | About 2,500 for characters, 2,000 for crew and captains, 1,500 for events. All as data in one place, so they can be translated later. |
| **Server and app** | Updated together at pieces 6, 7, 9, 10, 11 and 14, because messages change |

## Risks

| Risk | Answer |
|---|---|
| Too many messages | At most three unread cards at a time over all sources. The rest wait, the oldest story first. |
| The stories are dull | Write one of the five in full, let Jack read it on a phone, then write the rest |
| Events feel like work | The full reward after 30 to 45 minutes, and nothing for more |
| An event goes wrong on the live server | Jack can skip or pause it, and each can be switched off in the data |
| It delays the launch | Nothing here has to come before it. Each piece can be released by itself. |
