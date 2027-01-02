# Handover

Start here if you are picking up Voidwright without having seen the earlier conversations. It says what is open, what Jack decided and what comes next. **As of 2 January 2027.** Pull requests move faster than this page, so check their state on GitHub first.

Whoever finishes or starts a piece of work updates this page in the same pull request.

## Where to look

| For | Read |
|---|---|
| Rules for working in this repository, and the checks to run | [CLAUDE.md](../CLAUDE.md) |
| All plans, the build order and Jack's 42 numbered decisions | [Plans](plans/README.md) |
| What is in the game now | [Player wiki](wiki/README.md) |
| Running the server, the Android app, and operator commands | [Deployment](DEPLOYMENT.md) |
| How client and server talk | [Protocol](PROTOCOL.md) |

## Where the game stands

Built: phases 0 to 4, 4A to 4C, 5A and 9, nearly all of phase 5, most of phase 6, and the largest parts of 7 and 8. Everything that is not built is planned on one page: **[what is left, and in which order](plans/what-is-left.md)**.

The website is public at https://voidwright.jackwhelan.dev. Nobody recorded which version the live server runs. **The next update of the live server needs a [new world](DEPLOYMENT.md#starting-a-new-world)**, because planets have other sizes since 31 December 2026: every account, ship and colony on it starts again. Until someone does that, the new server refuses to start and leaves the old data alone. [Back up first](DEPLOYMENT.md#starting-a-new-world). The last version that can still be put on the old world is the commit just before pull request 73 on main, `47c0324`. The new app still plays on an old server. Only building towns waits for the server's update. Solo games start again when the app updates. The server, website and app must be updated together, as [the deployment guide](DEPLOYMENT.md#updating) explains. Since 2 January 2027 the server refuses every app from before, as Jack chose, so install the newest app first.

## What Jack wants next

**[The next ten builds](plans/next-ten.md)** are all built. On 2 January 2027 Jack asked for the rest to be planned in depth. [The plan](plans/what-is-left.md) has eight pieces in order, and starts with the gaps to close before strangers join. **Jack chose piece 1 first**, the gaps to close before strangers join, then the quicker tier III, then empires that run themselves. Jack also chose one governor for several colonies, and an ending as one of the last pieces. Then Jack asked for a bug hunt, and for piece 4, [defence and salvage](plans/what-is-left.md#4-defence-and-salvage). Pieces 1 to 4 are built, and **[people, hunters and events](plans/people-and-events.md#the-order)** has the order from here on. Active mining and story characters are built too, so the calendar with its comet is next. [Spaceports](plans/spaceports.md#what-was-built) are built.

## Open work

| Work | State | What is left |
|---|---|---|
| **Solo on the server's rules** | Done. Rules are written once, in Go. The pull request that brought this text removes the old copy. | Trying it on an iPhone and an older phone. [Picking this up](plans/one-engine.md#picking-this-up) says what was tested. |
| **[Ship slots](plans/shipyard.md#steps)**, step 1 of ship building | Built: ships have mounts and bays, spare slots take tanks and mining lasers, and pilots can keep several fitted ships. [What was chosen and measured](plans/shipyard.md#step-1-in-detail). | Nothing. |
| **[The shipyard screen](plans/shipyard.md#step-2-in-detail)**, step 2 of ship building | Built: a picture of the ship with its slots, trying parts before buying, and suggestions. | [Step 3](plans/shipyard.md#step-3-in-detail), parts that show on the ship, is built too, and so are [several guns](plans/shipyard.md#several-guns) and [bay parts](plans/shipyard.md#bay-parts) and [the Freighter](plans/shipyard.md#the-freighter) from step 4. [Wards](plans/wear-and-wards.md#what-was-built) are built. [Saved builds](plans/shipyard.md#step-5-in-detail), step 5, are built. The first frigates, the Halberd and the Auger, [are built too](plans/capital-ships.md#step-6-in-detail). Next would be step 7, [ships with a place](plans/capital-ships.md#steps). Jack flew both frigates on 31 December 2026: they "fly fine". Each ship now has [its own insurance](plans/production.md#insurance), which Jack chose. |
| **[Wards and very rare ores](plans/wear-and-wards.md#what-was-built)**, half of item 7 | Built: Voidglass, Chronite and Neutronium, found by following clues from the ping, and two wards that open hazards 4 and 5. Jack reviewed the choices on 2 January 2027, and [five things changed](plans/wear-and-wards.md#after-jacks-review). Nothing has to start again, but the server and the app must be updated together. | Jack trying the search on a phone. [Colonies can use wards](plans/what-is-left.md#4-defence-and-salvage) too. |
| **[Capital ships](plans/capital-ships.md#step-9-in-detail)**, step 9 of ship building | Built: the Monolith and the Haven, Great Slips, armour belts, hangars for several ships, and waking aboard. The server and the app must be updated together. | Trying them on a phone: **Test tools → Fly the Monolith** or **Fly the Haven**. Jack has the list of choices to review. |
| **[The flagship](plans/capital-ships.md#step-10-in-detail)**, step 10 of ship building | Built: the Leviathan, AI escorts that fly with you, and Hive carriers that hunt capital ships. This is the last step of the plan. The server and the app must be updated together. | Trying it on a phone: **Test tools → Fly the Leviathan**, then **Bring the Hive**. Jack has answered the list of choices. Built since: deep nests hurt the Monolith and the Leviathan more, drones can destroy escorts that fly with you, and 2, 4 or 6 of them fly along by the size of the ship and the research. The Snare, a drone that stops jumps and docking near it and hides behind the strongest one, comes with the carrier and with about half of all ambushes. **Test tools → Ambush me with a Snare** brings one. |
| **[Living colonies](plans/colonisation.md#build-order)**, phase 6 | Being built in the plan's order. Steps 1 to 4 are built: groundwork, the NPC owner, the ground drawn, NPC relays, [rising costs](plans/expansion.md#what-each-further-colony-costs) instead of a colony limit, and the new world with bigger planets and towns built hex by hex. [What was chosen and measured](plans/colonisation.md#build-order). | The rest of [step 5](plans/colonisation.md#build-order) and steps 6 to 10. The first supplies are in, with automatic deliveries. People leave a colony that goes without, as Jack chose. Towns can become Cities. Also in: colony lights show from orbit (part of step 7), and about 130 [NPC colonies](plans/npcs.md#npc-colonies) stand on the ground, trade supplies, and [grow up to City](plans/npcs.md#growth-as-built) when pilots supply them (step 6, with [weekly deliveries and map signs](plans/npcs.md#weekly-deliveries-and-map-signs-as-built)). Medicine and luxuries are [extras](plans/living-colonies.md#supplies) for Towns and Cities. [Governors](plans/governors.md#what-was-built) run single colonies (part of step 10), which Jack picked next on 31 December. [Maintenance](plans/maintenance.md#what-was-built) is in too. Nobody has tried the drawn ground or the build screen on a real phone. |
| **[Drone raids](plans/late-game.md#raids-as-built)**, item 10 | Built, with battles to join: outposts, colonies and stations outside the Core. | Trying it on a phone: **Test tools → Send drones to raid me**. Jack has the list of choices to review. Doctrines should add defence points once they are built. |
| **[Hive strongholds](plans/late-game.md#hive-strongholds)** | Built: three fortresses, near, middle and far, found through clues from raids, and 7 days without raids for those who destroy one. | Trying it on a phone: **Test tools → Fly the Rampart**, **Instant jumps** and **Find a Hive stronghold**. A fight of several people, and a load test with 15 large ships. |
| **Music** | The player is built, with a place for each situation: exploring, jumping, small fights, ambushes, big fights, the menu, stations and planets. There are no tracks yet, so players hear and see nothing of it. | Jack brings the tracks. Add them as [the music page](../src/music/README.md) says, describe the volume setting in the wiki's controls page in the same commit, and note each licence. |
| **The look of the Hive** | Redrawn on 1 January 2027: nine ships, mines, the nest and the three strongholds. Jack chose from pictures: ships with wings and claws, and wilder bases with mouths, tentacles and eyes. The shapes are in `src/client-view/art/hive-hulls.ts`. On 2 January the bases began to move on Medium and High graphics, as Jack wished: `hive-motion.ts` beside it bends the still pictures for each frame. Also on 2 January Jack asked for them bigger: ships and the nest are 1.4 times as big, strongholds 1.25 times. Bigger ships are easier to hit, so all but the carrier got about 10% more hull and shield, and fights [measure about as long as before](plans/combat.md#bigger-hive-ships). | Trying it on a phone, above all how smooth a fight with many drones is: **Test tools → Bring the Hive**, and **Find a Hive stronghold** for the moving bases. Jack has the list of choices to review. |
| **[Expeditions with crew](plans/expeditions.md#what-was-built)**, item 2 of the next ten | Built in one go, as Jack chose. | Nobody has tried it on a real phone. Biosamples go into [medicine and luxuries](plans/living-colonies.md#supplies) for colonies. [What was left out](plans/expeditions.md#left-out) has the rest. |
| **[One exchange for the galaxy](plans/markets.md#one-exchange-for-the-galaxy)**, a player-run economy | Built: offers of pilots and NPC colonies from everywhere on one page, with delivery, also in solo. The game itself pays half of before. The server and the app must be updated together. | Jack trying it on a phone. Trade between real players is not measured. |
| **[Haul contracts](plans/markets.md#haul-contracts-between-warehouses)**, half of item 7 | Built: NPC colonies and other pilots pay for moving goods, without a deposit but with a delivery record. Tried in phone-sized browsers, offline and with two pilots on a server. | Trying it on a phone. The pay was [measured](plans/markets.md#does-hauling-pay) against mining, and distance now pays 12 cr a light year instead of 6. |
| **[The code review of 31 December](https://github.com/jackwhelan/voidwright/issues?q=is%3Aissue+Codex+review)** | 24 issues were opened. The ones about losing data are fixed: [what the server saves](DEPLOYMENT.md#when-the-database-fails) is all or nothing, and outlasts a database that is down. The bugs in the client are fixed too. | [What is left, and when it fits](plans/code-review.md). |
| **[Spaceports](plans/spaceports.md#what-was-built)**, the rest of step 7 of phase 6 | Built on 2 January 2027, as Jack chose: a port of seven hexes in Towns and Cities, landing in the city beside other pilots, visitors, passengers, and ports in the game's own Towns and Cities. No new world is needed, but the server and the app must be updated together. | Trying it on a phone: **Test tools → Found or grow a colony** three times, **Build a Spaceport**, then tap the planet and **Land**. Jack has the list of choices to review. |
| **Bug hunt** over everything merged on 31 December 2026 and 1 January 2027 | Finished: played in phone-sized browsers, offline and with up to three pilots on a server, and with random commands. About 75 bugs were fixed in three pull requests, and a fourth fixed what was left: the Hive no longer loses the trail when a small ship is launched, the game asks before a rover drives off with finds it would lose, captains can send off guests who are offline, and large text fits narrow phones. The server and the app must be updated together. | Jack keeps the choices B1 to B18 and B20. B21 on are new to review. Routes stay the quickest and warn of a dangerous stop, as Jack chose. Not tried: a real phone, and a stronghold won by hand at full strength. |
| **[The bug bash of 2 January 2027](https://github.com/jackwhelan/voidwright/issues?q=is%3Aissue+label%3Aastra)** | Other AI reviewers open issues, and Claude checks and fixes them. | Nothing from the first round: 154 to 168 are fixed. When the database refuses part of a trade, the server [stops saving and tells Jack](DEPLOYMENT.md#when-the-database-fails), as Jack chose on 2 January 2027. |
| **[Phone notifications](plans/notifications.md)** | Built without a push service: the phone app warns of colonies in trouble, raids and finished work while the game is closed, online and in solo. | Trying it on a real phone: **Test tools → Found or grow a colony**, then **Show my notifications**, and leave the app. The push service for online games is built too, and off until the live server has [the project's key](DEPLOYMENT.md#phone-notifications). Jack created the Firebase project, and its file is in the app. It has never run against Google. |
| **[Alerts](DEPLOYMENT.md#alerts)**, from launch step 1 | Built: the server writes to a private Discord channel when it cannot save, freezes, slows down, fills its disk or restarts. | Jack makes the channel and puts its address in the server's `.env`, and sets up an outside check of `/healthz`. |
| **Second bug hunt**, over the features of the night to 2 January 2027 | Finished: spaceports, one governor for several colonies, building plans, friends, big ships and the Hive, offline and with two pilots on a server, and about 4,000 random commands. Seven bugs were fixed. The worst: online, a switch or notice that went away on the server stayed on the screen until the pilot reconnected, and passengers could be squeezed into a ship without room for them. The server and the app must be updated together. | Jack has the list of choices to review (report V). Not tried: a real phone, phone notifications on a phone, and a stronghold won by hand. |
| **[Moderation](DEPLOYMENT.md#reports-bans-and-names)**, launch step 3 | Built: a filter for bad words, links and contact details, a warning about personal details above the chat box, reports for names as well as chat, renaming, bans, closing chat, and messages on Discord about waiting reports. Since 2 January 2027 reports are promised an answer within 72 hours, and the worst messages hide by themselves until then. Guests can read chat, and write or name nothing until they set a password. | Nothing, once the Discord channel exists. |
| **[Rules and privacy policy](plans/launch.md#step-4-privacy-rules-and-the-law)**, half of launch step 4 | Drafts are on the website, and players accept the rules before they write or name anything. | Jack reads both, and makes a public email address for the game, which goes in `legal.json`. The policy, `DELETION_FACTS` and the wiki must say the same about deleted accounts. |
| **[The friendlier interface](plans/README.md#a-friendlier-interface)**, phase 9 | Built: every screen was gone over once. Jack picked the looks of the big ones from pictures on 1 January 2027. | Trying it on a real phone, Android's back button above all. Jack has the list of smaller choices to review. |
| **[Recovery codes, sign-ins that expire, and data export](plans/launch.md#accounts)**, from launch step 4 | Built: a code replaces a lost password, a new password signs out other devices, devices sign out after 90 days without playing, and players can download their data. `export-player` does it for the operator. | Trying **Download my data** in the phone app, where the browser should open. |
| **[Laws for a game run from Ireland](plans/launch.md#laws-to-check)**, from launch step 4 | Irish, EU and UK rules are checked. Drafts of the UK assessments are with Jack, outside this public repository. | People in the UK can play from the start, so Jack checks and signs the assessments, and gets advice on a UK representative for data protection. Jack also signs the data protection impact assessment, drafted in the same document. |
| **[Safety gaps](plans/what-is-left.md#safety-gaps)**, the first half of piece 1 | Built: new guests can give nothing away for a day, a limit on players, a word to apps that are too old, land kept for first colonies, a private port, no published database password, an update script that goes back, and a speed line in the settings. No new world is needed. | **Before the next update of the live server, Jack checks [the database password](DEPLOYMENT.md#changing-the-database-password)**: the server does not start with the published one. Jack compares the `voidwright-update` on that machine, which nobody else has seen, with `scripts/voidwright-update.sh`. |
| **[One friends list](plans/what-is-left.md#one-friends-list)**, the second half of piece 1 | Built: friends can show where they are, pay no toll, and can dock where strangers may not. It is in the privacy policy, the data download and account deletion. No new world is needed. | Trying it with two phones. The drafts of the UK assessments include it. Jack still has to sign them. |
| **[Empires that run themselves](plans/what-is-left.md#what-was-built-in-piece-3)**, piece 3 | Built: one governor for up to 5 or 10 colonies, specialities, building plans with a daily budget, effects of regions, Caretaker Systems and a reserve fund. No new world is needed, but the server and the app must be updated together. | Trying it on a phone: **Test tools → Give me everything**, **Found 4 Towns at once**, then **Empire → Colonies and outposts**. Jack has answered the list of choices. One changed: deliveries are set for each colony by itself. |
| **[Defence research, colony wards and salvage](plans/what-is-left.md#4-defence-and-salvage)**, piece 4 | Built: Fortified Outposts, Siege Shielding, Shielded Holds, wards in a colony's Storm Shield, and a ring that rewards staying beside a drone's wreck. No new world is needed, but the server and the app must be updated together. | Trying it on a phone: **Test tools → Leave a drone wreck here**, **Make my colony here ready for a ward** and **Destroy my ship**. Jack has the list of choices to review. |
| **[Story characters](plans/people-and-events.md#story-characters)** | Built on 2 January 2027: five people write to a pilot, five messages each, online and in solo. The texts and what starts each are in `people.json`, and the rules in `sim/people.go`. No new world is needed, but the server and the app must be updated together. | **The five pictures.** Jack makes them, in a painted or an anime style, and until then the game shows a letter. Put them in `src/people/` as [its page](../src/people/README.md) says. Jack did not like faces drawn in code. Trying it on a phone: **Test tools → Bring the next message**. Jack has answered the list of choices: dry humour and a big gift at the end of each story were added. |
| **[Comets and supernovas](plans/people-and-events.md#comets-and-supernovas)** | Built on 2 January 2027: about one a month, online and in solo, announced by Rook and Dr. Sethi, with what they leave on the map. Nebulae and black holes from them become stars again after about three months, which endangers places around them like the burst. A supernova destroys places within 15 light years unless their owner pays to shield them in the week before, as Jack chose. No new world is needed, but the server and the app must be updated together. | Trying it on a phone: **Test tools → Bring a comet**, and **Found or grow a colony** outside the Core, then **Make a star swell**. Jack has answered the list of choices. Next in the plan: named Hive hunters. |
| **[Test tools](wiki/solo-and-app.md#test-tools)** | Built, because Jack wanted to try frigates and colonies on a phone without playing for hours. Only in solo. | [Decide before launch](plans/launch.md#step-6-letting-people-in) whether players keep them. |

## What comes next

[What is left, and in which order](plans/what-is-left.md). In short:

1. Before strangers join: built.
2. A quicker tier III: built.
3. Empires that run themselves: built.
4. Defence research, wards for colonies, and salvage: built.
5. [Active mining](plans/people-and-events.md#active-mining), in two ways. Jack tried both on 2 January 2027 and wanted to keep both: built.
6. Everything after that is in [the newer order](plans/people-and-events.md#the-order): characters (built), a comet and a supernova (built), other events, named Hive hunters, crew and captains, wings, doctrines, landmarks and creatures, an ending at the rim, companies. Jack picked the ideas on 2 January 2027, and chose characters first, five short stories for them, and a shared store and treasury for companies. The rest of the order and the details are proposals.

These wait for nothing and can be done at any time:

- Backups, from [launch step 1](plans/launch.md). They are out of scope for now, so the public server has none that run by themselves.
- [Load tests](plans/load-tests.md): the tool is built, and 100 players fit with room to spare on a development machine. The final run needs a rented server, which Jack arranges.

## What only Jack can do

- **Keep safe copies of the server's `AUTH_SECRET`.** Without it, a restored database has different ground under every colony, and guests cannot sign in. See [backups](plans/launch.md#backups).
- **Keep two safe copies of the Android signing key and its password.** Without them, players must uninstall the app to get a new version. See [the signing key](DEPLOYMENT.md#signing-key).
- **Create the Discord channel for [alerts](DEPLOYMENT.md#alerts)**, and a public email address for the game. Never use a private address of Jack's for it.
- Read the drafts of the [rules](../rules.html) and the [privacy policy](../privacy.html).
- Open the store accounts and find testers, when the [app store plan](plans/app-stores.md#who-does-what-and-what-it-costs) gets there.

Never put the value of a secret in the repository, a pull request or a chat.

## Questions waiting for Jack

- The launch proposals that [the next ten builds](plans/next-ten.md) don't settle: iPhone before iPad, and phone notifications without email.

## Decided by Jack, or only proposed

**The [decision list](plans/README.md#decisions-made) and anything marked "decided by Jack" is settled.** Everything else in the plans is Claude's proposal, and so is nearly every number. Change a proposal when a test shows a better value, and say so. Ask Jack before changing a decision.

Said by Jack, and not on the plan pages as such:

- Keep the present technology: Go, PostgreSQL, TypeScript and Capacitor. Solo runs the server's rules, and old solo saves were not converted.
- **No wear on ships that players fly** (31 December 2026): "I feel like it'd be frustrating as a player". AI ships, colonies and raid repairs still use [maintenance parts](plans/wear-and-wards.md#maintenance-parts).
- **The exchange does not buy less from pilots who hold a lot** (31 December 2026). It was built and brought growth with pilots who stop spending down to 1.6 to 2.8% a week, but Jack chose to leave income alone. The code is in pull request 85, closed.
- Players need no warning before changes, because the game is still in development.
- Making the Meridian quicker to reach was agreed. The tier III drive followed on 2 January 2027: [what changed](plans/what-is-left.md#2-a-quicker-tier-iii).

Easily mistaken for decisions, but chosen by Claude:

- Everything listed under [how step 4 was built](plans/colonisation.md#build-order): what outposts and mines dig, wages, morale, and who gets land between two colonies.
- Colony upkeep, the rising price of further colonies, and governor margins. Jack decided only that these things exist and what they should achieve.
- The names, classes and numbers of big ships, and the budget for ship research.
- Leaving the ship line out of the limit of 2 doctrines, and treating station taxes as finished.
- (Built) Raids 4 days apart while a player is away. Jack set the limits: 3 raids, 25% of the ore, and slower work until repaired.
- Solo keeps the normal selling limit, and the daily adjustment measures what active players hold.
- Almost every number for [expeditions with crew](plans/expeditions.md#what-was-built). Jack chose the 12 hours of rest, what a failed trip costs, that crew can die, and that everything came at once.
- Where the 50 or so NPC relays are, and their tolls of 40, 90 and 200 cr. Jack decided that they are common near the Core and rare far out.
- Relays that the Free Settlers take over charge a toll of 40 to 200 cr, by hazard. They close after 60 days without a visitor.

## Working with Jack

- Jack prefers one question at a time, each with clear options, over a long list to approve.
- Jack watches the usage of the Claude plan. Say so before starting several pieces of work at once.
- Work arrives as pull requests. Merge one only when Jack has said yes to that one.
- Deleting data, changing the live server and publishing to a store always need Jack's yes.

## Known problems

- **Growth in credits** meets its target of under 5% a week when pilots keep building, and misses it when some stop spending. Wards delay spending, so growth is above the target in about half of the 90-day runs, and back on it by day 150. [What was measured](plans/README.md#growth-with-projects-monuments-and-wards). Jack chose on 1 January 2027 to leave prices and income as they are, and to measure again once there are real players. For pilots who stop, the answer is [more to spend on](plans/ledger.md#optional-extras), not less income (see below).
- **The ledger's simulations came from a test copy of the simulator** that is not in the repository. [Its page](plans/simulator.md) describes the one that replaced it, and nothing from the old copy is needed.
- **Server load:** in the benchmark with 100 simulated pilots, on a 4-core machine, a typical step took 8 to 12 ms of its 50 ms. The slowest 1% took about 27 to 35 ms, and a few went just over 50. Network and database were left out.
- **No phone about 5 years old has been tried**, although the graphics are meant for one.
- **The gift limit is not a wall.** A patient cheat waits a day, or leaves goods in a wreck. `economy-report` lists pilots who give most of what they earn away.
