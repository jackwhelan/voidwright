# Plan: getting ready for strangers

[Back to overview](README.md). Phase **8**, part one. [App stores](app-stores.md) is part two. **Not built**, except where marked.

The website is public, so a stranger can already join. This page is what must be true before Jack invites them. It covers running the server, load tests, moderation, privacy and phones.

Store and legal facts were checked on **30 December 2026** and are linked. They change, so check them again when each step starts. Nothing here is legal advice.

**Labels:** *Decided* means Jack chose it. *Proposed* is a default that Jack can change. *Open* needs an answer.

## Goals

1. No player loses more than 6 hours of progress if the server machine is lost.
2. Jack hears about an outage or a report without having to look.
3. A hundred players can play normally at once, not only fly around.
4. Nobody has to put up with abuse, in chat or in a name.
5. Players can read what is kept about them, and for how long.

## Which phases come first

*Decided by Jack on 30 December 2026:* everything **up to living colonies** is finished first, and the late game follows as updates. The split of production below is proposed.

*Also decided by Jack:* the world **starts fresh** when bigger planets and NPCs arrive in phase 6. That happens before strangers join.

| Phase | Before strangers arrive? | Why |
|---|---|---|
| **5. Production**, steps 3 and 4 | Yes | Wards, and maintenance parts for AI ships, give players a reason to keep spending. Growth in credits still misses its target. |
| **Markets**: the [guest gift limit and haul contracts](markets.md#build-steps) | Yes | The limit stops people collecting credits from many guest accounts. Haul contracts give pilots a reason to work for each other, and are built. |
| **5A. Ship building** | Yes | It changes how every ship is stored, and it is what the store pictures will show. |
| **6. Living colonies** | Yes | It starts a fresh world, for bigger planets and NPC colonies. Strangers must not lose their progress to that. |
| **7. Late game** | No | New players take weeks to reach it. It arrives as an update, without a new world, and gives them something new. |
| Solo's simulated traders (production step 5) | No | Useful, but nothing depends on it. |

**The rule that decides it:** anything that forces a [new world](../DEPLOYMENT.md#starting-a-new-world) comes before strangers arrive. After that, updates carry old worlds over.

Steps 1 to 3 below depend on no game phase. Do them early, because the server is public today.

## What is there today

| Area | Today | Missing |
|---|---|---|
| Backups | One command, run by hand before a new world | Automatic copies, kept elsewhere, and a practised restore |
| Health check | `/healthz` notices a frozen game and failed saves, and [alerts](#alerts) go to Discord (built) | An outside service that watches it |
| Updates | `voidwright-update` rebuilds the server and website, and goes back if the new version fails | A trial copy |
| Crowds | 100 players flying in one system get 19.7 of 20 updates a second | Everything in [issue 12](https://github.com/jackwhelan/voidwright/issues/12) |
| Chat | Report, block, mute and remove (built) | A filter, and an alert when a report arrives |
| Names | Length limits only | Reporting, a filter and a way to change one |
| Bad players | Mute | A ban |
| Accounts | Password or guest, no email, with [recovery codes](#accounts) (built) | Nothing |
| Privacy | [Account deletion](../wiki/multiplayer.md#deleting-your-account) (built) | A policy, and rules that players accept |

## Step 1: a server you can rely on

**Before it starts:** nothing. **Who:** Claude builds it. Jack sets up the storage and alert accounts, and runs the restore once with Claude's instructions. **Cost:** a small amount of storage. Check the price of the provider Jack picks.

### Backups

- A `backup` service in `docker-compose.yml` runs `pg_dump` every 6 hours, encrypts the file and sends it to storage at **another company** than the server's.
- Kept: every copy for 2 days, then one a day for 30 days. Older ones delete themselves. The server's own disk keeps the latest.
- **`AUTH_SECRET` is backed up separately**, in Jack's password manager. A database without it is not enough: the secret decides what lies on every planet and signs every guest in. The key that opens the backups goes there too.
- `voidwright-server check-backup <file>` loads a copy into an empty database and counts players, colonies and ledger entries. It runs once a week, and a failure raises an alert.
- **Deleted accounts must stay deleted.** Each deletion adds the pilot's internal ID and the date to a list stored beside the backups, for 30 days. A restore deletes those accounts again before anyone can join.

### Alerts

**Built on 31 December 2026**, except for the backup alert, as backups are out of scope for now. [How to set them up](../DEPLOYMENT.md#alerts).

- One setting, `ALERT_URL`, holds the address of a private Discord channel. *Decided by Jack.*
- The server sends a message for: failed saves, changes that the database refused, a disk over 80% full, a game that has stood still for 10 seconds, and updates below three quarters of normal for 2 minutes. *Still to come:* no successful backup in 12 hours.
- It also says when it starts, and whether it was stopped or went down by itself. The Compose file now starts it again after a crash.
- An **outside** service checks the website and `/healthz` every few minutes, because a dead server can't report itself. Jack sets that up.
- `/healthz` answers "not healthy" when the game loop has stalled for 10 seconds or saves have failed for a minute.
- Each problem sends one message when it starts and one when it ends.

### Updates

- A **trial server** runs the new version against a copy of the latest backup. It has its own address and its own secret-protected sign-in. It can run on Jack's computer, so it need not cost anything.
- (Built, without the backup) `voidwright-update` first makes a backup, then builds, starts, and checks `/healthz`. If that fails within 2 minutes, it goes back to the previous version.
- Database changes only add things, so the previous version can still read the data. Removing something waits for the next release.
- Players get a warning in the game 5 minutes before a restart, and reconnect by themselves.
- **Old apps.** Store reviews mean that phones update later than the server. The server must accept the previous app version, and tell older ones to update (built). See [versions](app-stores.md#versions).

### Closing doors

- (Built) The Compose file opened port 8080 to every network. Bind it to the machine itself, so that players must come through Caddy, and `/metrics` and the admin addresses stay private.
- (Built) Refuse to start on the published default database password.
- (Built) A `MAX_PLAYERS` setting, so that a crowd meets "the server is full, try again soon" instead of a slow game. Step 2 supplies the number.
- Security updates for the server's system install by themselves.

### Small steps

1. (Built) Private port, database password and `MAX_PLAYERS`.
2. Backups and their check.
3. A practised restore on another machine, timed and written into the deployment guide.
4. (Built) Alerts and the better health check.
5. The trial server and updates that can go back.

**Tests:** restore the latest copy on a clean machine and sign in as a guest and a registered pilot. Delete an account, restore an older copy and check that the pilot is gone. Stop the database and check that one alert arrives. Release a version that cannot start and check that the old one returns.

**Done when** Jack has restored the game from a backup once, within an hour.

## Step 2: load tests

**Before it starts:** step 1's backups. The final run waits for phases 5, 5A and 6, because they change the load. **Who:** Claude writes the tests and reads the results. Jack rents a second server of the same size for the final run. **Cost:** a few hours of that server. Check its hourly price.

The tests never touch the live world: fake pilots would trade, settle and fill its database.

**The tool is built, and runs 1 to 4 and 6 to 9 were done on a development machine.** [How to run it, and the results](load-tests.md).

### The tool

The tester is in `server/cmd/loadtest`, with roles that can be mixed:

| Role | Does | Share in the mix |
|---|---|---|
| Miner | Mines, returns, sells | 30% |
| Trader | Orders, contracts, warehouses | 20% |
| Fighter | Fights drones, answers distress calls, joins nests | 20% |
| Settler | Scans, rovers, colonies, vaults | 15% |
| Traveller | Jumps between systems without pause | 10% |
| Idler | Sits docked and chats | 5% |

These shares are a guess. Correct them after the first closed test.

Sign-ins are limited by address: 20 at once, then 10 a minute. The tool must therefore prepare its pilots beforehand.

### What to run

1. **Each role alone**, at 25, 50 and 100 players.
2. **The mix**, in one system and spread over 100 systems.
3. **Everyone jumps at once**, and **everyone reconnects** after a restart.
4. **An old world**: 2,000 saved pilots, 1,500 explored systems, about 130 NPC colonies and 50 NPC relays, and AI fleets at work. `oldWorld` in `load_test.go` is a start.
5. **Six hours of the mix**, watching memory and database size.
6. **The biggest planets**, sent in parts to 25 players at once: the traffic to each phone, and what each part costs the server.
7. **Mixed ships**: 50 pilots with different ships and parts in one system, against 50 with the same ship.
8. **20,000 running colonies**, 100 of them owned by one pilot, with the mix from run 2 on top. Look at the longest single step, at saving and restarting, and at what that pilot's phone receives.
9. **To breaking point**, to find the value of `MAX_PLAYERS`.

**Why run 8 matters.** The colonies plan is dropping its limit of six for each pilot. It measured 4.6 ms of work a second for 5,000 colonies under today's rules, on a development machine, and guesses that the new rules cost about five times as much. For 20,000 that is about 92 ms a second, or 9% of one processor. That is affordable if spread out, but colonies update once a second: done in one go, it would overrun the 50 ms that a step has. The live server may also be slower. So the work probably has to be spread over the second's 20 steps, and this run shows whether it is.

**After launch, before the late game is released**, on a rented server with a copy of the real world:

10. **Capital ships** among smaller ones in one system, at 10, 25 and 50 pilots.
11. **A Hive stronghold fight** at the largest group size the late game plan allows, then the same fight while 50 others play elsewhere.
12. **A wave of raids** at once, with its phone notifications.

This split follows the proposal that capital ships arrive with the late game. If the first ones come earlier, their test moves up too. Runs 10 to 12 must pass the same table.

### What counts as a pass

*Proposed*, with 100 players online on a server the size of today's (2 shared processors, 4 GB):

| Measure | Target |
|---|---|
| Updates a second | 19 or more, for every player |
| Longest step with 20,000 colonies | Under 50 ms, colonies and everything else together |
| Gap between updates | 95% under 100 ms, 99% under 200 ms |
| Game clock | Within 1% of real time |
| Traffic for each player | Under 50 KB/s on average |
| Everyone back after a restart | Within 60 seconds |
| Memory after the first hour | No steady growth |
| Lost connections | None caused by the server |

`MAX_PLAYERS` is then set to 70% of the breaking point. If that is under 100, choose between a bigger server and faster code once the results show the cause.

**The ledger** keeps every entry for good. The long run measures how fast it grows. If it would fill a quarter of the disk in a year, entries older than 90 days are added up by day, since the economy report looks back 90 days at most.

### Small steps

1. The tool, with miners, travellers and idlers.
2. The other roles, then a first run on today's game. This finds problems early.
3. Fixes, each measured before and after.
4. The final run before launch, after phase 6 and before the closed test.
5. Runs 10 to 12, before the late game is released.

**Done when** the table is met and the results are in issue 12.

## Step 3: moderation

> **Built on 31 December 2026**, all five small steps. How it works now: [reports, bans and names](../DEPLOYMENT.md#reports-bans-and-names), and the [wiki](../wiki/multiplayer.md#reporting-and-blocking). What differs from the plan: guests can still build stations and post contracts, which get plain names. A renamed pilot chooses another callsign in settings, and can sign in with the old one until then. The word list is in the public code, scrambled so that nobody reads it by accident, and the server's settings add to it. Mild swearing is allowed in chat, but not in names.

**Before it starts:** `ALERT_URL` from step 1. **Who:** Claude builds it. Jack answers the reports. **Cost:** none, apart from Jack's time.

Both stores require it. [Apple](https://developer.apple.com/app-store/review/guidelines/) asks for a filter, reporting with timely answers, blocking, and a published way to contact you. [Google](https://support.google.com/googleplay/android-developer/answer/9876937?hl=en) asks for rules that players accept before they write anything, plus reporting, blocking and ongoing moderation.

### Text that players write today

| Text | Limit | Who sees it | Report |
|---|---|---|---|
| Chat | 280 characters | Everyone, or the system | Built |
| Callsign | 24, no spaces | Everyone | New |
| Station name | 48 | Everyone who visits | New |
| Contract title | 64 | Everyone | New |
| Blueprint copy | 48 | Its owner only | Not needed |

Any plan that adds text adds a row here. Names of colonies, ships, fleets and corporations are likely ones.

### Reporting names

- **Report** appears on a station's panel, in the contract list and on a pilot. The reasons are the same as for chat.
- `REPORT_CHAT` stays as it is, for old apps. A new `REPORT { kind, id, reason }` covers `station`, `contract` and `pilot`.
- The report keeps a copy of the text, so changing the name does not hide it. A player can report the same text once, and the present limit of 5 in a row is shared by all kinds.
- Blocking also hides the titles of contracts from that pilot, and shows "Station" in place of their station names.

### What Jack can do

| Command | Result |
|---|---|
| `reports` | All open reports, for chat and names, newest first |
| `close-report <id>` | Marks it as handled |
| `rename-station <id> [name]` | A plain name if none is given |
| `rename-contract <id>` | The title becomes "Haul Contract" or similar |
| `rename-pilot <callsign>` | They become `Pilot-` and a number, and choose a new name at the next sign-in |
| `ban <callsign> <hours\|off>` | They can't sign in, and are told why and for how long |
| `chat <on\|off>` | Turns off chat for everyone, for a night when nobody can answer |
| `mute`, `remove-chat` | Built |

A banned guest can start again under another name. *Proposed:* **guests can read chat but not write in it**, or name stations and contracts, until they choose a password. This also keeps the game clear of the stores' rules on anonymous chat. It changes what guests can do today.

### The filter

- A word list on the server checks chat, callsigns, station names and contract titles. It ignores case, spacing and common swaps such as `0` for `o`.
- It **refuses** the text and says why, instead of showing stars.
- Links in chat are refused, which stops most spam and scams.
- Phone numbers, email addresses and invitations to other apps are refused too, as the children's data check asks. A line above the chat box warns against sharing personal details.
- It must not catch innocent words that contain a bad one. The tests include a list of those.
- English first. The list lives in a file outside the public code, with an example in the repository.

### Alerts and answers

- A new report sends one message to `ALERT_URL`: how many are open, and of which kind. It leaves out the text and names, so that no player data goes to Discord. At most one message every 5 minutes.
- Jack answers within **72 hours**, and looks at danger and harm to children first. A reminder comes after 48 hours, and for danger every 12. It was 24 hours until Jack said on 2 January 2027 that this can't always be kept.
- To cover the gap, one report of danger or three other reports [hide a chat message](../DEPLOYMENT.md#reports-bans-and-names) until Jack looks.
- No EU, Irish or UK rule that was read gives a number of hours for reports from players. **Apple may ask for 24 hours:** its guidelines only say "timely", but a [rejection posted by a developer](https://developer.apple.com/forums/thread/807358) asks to remove content and the user within 24 hours. Settle this before the iPhone version.
- A simple ladder: remove the text, then mute for a day, then for a week, then ban. Threats, hate and anything sexual about children go straight to a ban.
- Anything that may involve harm to a child is kept, not deleted, and reported to the authorities. Look up the right body for Jack's country before launch and write it down.

### Small steps

1. Alerts for chat reports, which are already collected.
2. Reporting names, with the commands to fix them.
3. Ban, and chat for registered pilots only.
4. The filter.
5. The rules screen, from step 4.

**Tests:** both databases, as today. Report each kind, twice and too often. Rename, then check that the report keeps the old text. Ban a player who is online. Try to get round the filter, and try the innocent words. Delete a reported account and check what stays.

**Done when** a report made on a phone reaches Jack's phone within 5 minutes, and Jack can act on it with one command.

## Step 4: privacy, rules and the law

> **Small steps 1 and 2 are built, as drafts**, on 31 December 2026: `rules.html`, `privacy.html`, and accepting the rules at sign-up or before the first message or name. **Still open:** Jack reads both texts, and creates the contact address, which goes in `legal.json`. Then set `draft` to `false` there. Jack also checks what the hosting company and Caddy log. **Small step 3 and `export-player` are built** since 1 January 2027: see [accounts](#accounts). The [UK assessments](#the-uk-assessments) are drafted. The table below, `privacy.html`, `DELETION_FACTS` in `src/client-view/mp-ui.ts` and the wiki must always agree.

**Before it starts:** a contact address. The policy names Jack, who [publishes under their own name](app-stores.md#decisions). **Who:** Claude drafts it. Jack reads it, takes responsibility for it, and publishes it. **Cost:** none, unless Jack wants a lawyer to read it.

### What the game keeps

Read from the code on 30 December 2026. The policy must match it.

| Data | Why | Kept |
|---|---|---|
| Callsign, and a scrambled password and recovery code | To sign in | Until the account is deleted |
| Pilot, ships, credits, colonies, contracts | To play | Until the account is deleted |
| Chat messages | To show them | About 30 days |
| Reports, with a copy of the text | Moderation | About 30 days |
| Money movements | To find cheating and balance the game | Kept. After deletion they no longer name the player. |
| Internet address | To limit sign-ins | In memory only. **Check what Caddy and the hosting company log.** |
| An address for phone notifications, which ones, and the time zone | [Colony and raid warnings](notifications.md), if the player agrees. Google delivers them. | Until turned off, signed out or deleted |
| Solo save, settings and sign-in | On the player's device | Until cleared. Android may include them in the phone's own backup. |
| Backups | To recover | 30 days after step 1 |

There are no ads, no trackers, no email addresses and no location. Today's app asks GitHub whether a newer version exists, which shows GitHub the phone's internet address. The store version [drops that](app-stores.md#google-play).

### What gets written

- **Privacy policy** at `/privacy.html`: who runs the game, how to reach them, the table above, how to delete an account, what lives on afterwards, and that copies in backups disappear within 30 days. Both stores want it linked in the store and in the game. [Google](https://support.google.com/googleplay/android-developer/answer/10144311?hl=en) refuses a PDF.
- **Rules** at `/rules.html`: one short page. No abuse, hate, threats, sexual content, cheating or real-money trading, and what happens if you break them. Include how to appeal.
- **Contact:** an address made for the game, not Jack's own. It appears in the stores, the policy and the game's settings.
- **The rules screen:** before the first message or name, a pilot confirms that they are 13 or older and accept the rules. The server records the version and date. Existing pilots see it once. Solo play never asks.

**The deletion text must change with phase 6.** Stations and relays already pass to the [Free Settlers](npcs.md), and the texts say so. Colonies with over 100 people now do too, and the deletion page, the game's own confirmation, the policy and the wiki say so. Nothing left behind may carry the player's callsign, or a name they wrote.

**Names on a lost colony.** A colony that [revolts](colonisation.md) after long neglect belongs to an NPC, but "Founded by" keeps the pilot's callsign as part of its history. The policy must say so. The callsign goes when the account is deleted, and changes if the operator renames the pilot. A name the player typed, on a colony or its ruins, goes at deletion too, and can be reported like any other.

**Notifications in the policy:** which two kinds exist, that both are off until the player agrees, how to turn them off, that the phone's address is kept only for this, and that Google or Apple delivers the message.

### Age

*Proposed:* the game is for **13 and over**, and is not aimed at children. That keeps it out of Google's stricter programme for families. Apple rates [frequent cartoon violence 13+](https://developer.apple.com/help/app-store-connect/reference/app-information/age-ratings-values-and-definitions/), and drone fights are constant, so expect that rating.

### Laws to check

Jack runs the game from Ireland, under their own name, so Irish and EU rules apply whoever plays. UK rules apply too, because Jack chose on 1 January 2027 to let people in the UK play from the start. Checked on 1 January 2027. This is not legal advice.

| Law | What it asks | Status |
|---|---|---|
| **Data protection, Ireland and the EU** | The GDPR, overseen by the [Data Protection Commission](https://www.dataprotection.ie/en/individuals/exercising-your-rights/raising-concern-commission). A lawful reason for each kind of data, and an answer within a month to people who ask for theirs. Children's interests come first, and a [written check of the risks to them](https://www.dataprotection.ie/sites/default/files/uploads/2021-12/Fundamentals%20for%20a%20Child-Oriented%20Approach%20to%20Data%20Processing_FINAL_EN.pdf) is expected. | Covered by the policy, deletion, **Download my data** and `export-player`. The written check (a data protection impact assessment) is drafted, and with Jack. **Still open:** naming in the policy where the server stands if that is outside the EU |
| **Age of consent for data, Ireland** | [16](https://www.dataprotection.ie/sites/default/files/uploads/2023-04/DPC_ChildrensData_ParentalConsent.pdf), but only where a service relies on consent. | The game does not ask for consent, so 13 and older can stay. Phone notifications would change that: ask a parent's consent below 16, or find another lawful reason |
| **EU Digital Services Act** | [Coimisiún na Meán](https://cnam.ie/?p=334) oversees it in Ireland. Chat makes the game a hosting service. Small ones must give a contact address, have clear rules, let anyone report illegal content, give reasons for removing things, and tell the police of threats to life. [Most duties of bigger platforms](https://www.springlex.eu/en/packages/dsa/dsa-regulation/article-19/), such as formal appeals, don't apply below 50 people and €10 million. | The rules page covers most. Players read in Comms why something of theirs was removed and what came of their reports (built). **Still open:** the contact address |
| **Irish Online Safety Code** | Applies only to [video platforms that are named](https://www.cnam.ie/industry-and-professionals/online-safety-framework/online-safety-code/designations-and-online-safety-code-application/) | Not this game |
| **Crimes against children, Ireland** | Anyone with [information that could help](https://revisedacts.lawreform.ie/eli/2012/act/24/section/2/revised/en/html) must tell the Gardaí | Steps are in the [deployment guide](../DEPLOYMENT.md) |
| **EU KIDS Act, a proposal** | [Proposed on 17 September 2026](https://www.dwt.com/blogs/privacy--security-law-blog/2026/09/eu-kids-act-online-child-safety-proposal), and expected to take years. It covers online games, small makers included. As drafted, strangers could not contact a child without a parent's approval, and rewards that punish a missed day are banned. | Nothing now. Check at each launch stage |
| **UK Online Safety Act** | Reaches a game run from Ireland only [through its links with the UK](https://www.ofcom.org.uk/siteassets/resources/documents/online-safety/information-for-industry/illegal-harms/overview-of-regulated-services.pdf): many UK players, aiming at them, or a real risk of serious harm to them. Then it wants three [written assessments](#the-uk-assessments) and more. Blocking UK players [does not rule it out](https://www.ofcom.org.uk/online-safety/illegal-and-harmful-content/investigation-into-an-online-suicide-discussion-forum-and-its-compliance-with-duties-to-protect-its-users-from-illegal-content) in Ofcom's view, but counts when it decides whether to act. | Drafts are with Jack, to check and sign |
| **UK data protection** | If the game is offered to people in the UK, a maker outside it needs a [representative there](https://westernlegal.co.uk/uk-gdpr-representative), from about [€290 a year](https://gdprrepresentative.com/compare/uk-gdpr-article-27-representative-cost-2026-prices-compared/). The yearly fee to the UK regulator [may be due too](https://ico.org.uk/media2/migrated/4032288/ic-348899-x2d6-disclosure.pdf). | Jack gets advice and appoints someone before strangers join |
| **UK limits on chat for under-16s** | The government [plans](https://www.gov.uk/government/consultations/growing-up-in-the-online-world-a-national-consultation/outcome/growing-up-in-the-online-world-government-response-july-2026) to stop strangers communicating with under-16s, in games too, with age checks. Which games are covered, and from when, [was open](https://hansard.parliament.uk/commons/2026-12-08/debates/CECB2ED9-D5F5-44A8-9FA4-078964BD6018/OnlineGamingPlatformsChildren%E2%80%99SSafety) on 8 December 2026. | Jack keeps 13 and over for now (1 January 2027). **Read the final rules first** |
| **EU trader status** | You declare whether you act as a business. If so, your contact details are public. | Jack declares it. See [app stores](app-stores.md#what-the-public-sees). |
| **US state age laws** | Some states make stores share a player's age group with apps. [Apple](https://developer.apple.com/support/age-assurance/) lists Texas and California. [Google](https://support.google.com/googleplay/android-developer/answer/16569691?hl=en-GB) leaves it to developers to work out whether a law covers them. | Moving fast. Check again just before release. If it is still unclear, leave those states until later. |
| **Australia, under 16s** | Certain [social media platforms](https://developer.apple.com/news/?id=y1bckxf8) must keep them out | Probably not a game like this. Confirm before release there. |

### Accounts

**Built on 1 January 2027.**

- **Recovery code.** Without email there is no way back after a lost password. A code shown at sign-up solves it without collecting anything. It works once, and settings can make a new one with the password. It is kept as a hash, so the plan to show the same one again was dropped.
- **Sign-ins expire** after 90 days without playing, and a new password signs out every other device. Guests are the exception: their sign-in is all they have.
- New passwords need 8 characters instead of 6. Old ones keep working.
- **Download my data** in settings gives players what the server keeps about them. `export-player` does the same for the operator, and adds the reports about them, without who made those. A test fails if a new table is missing from it. Three things are left out of both: where an unexplored cave leads, when the next raid comes, and the scrambled password and code.

### The UK assessments

Three drafts, written on 1 January 2027, before the [friends list](what-is-left.md#one-friends-list), which has to go in: illegal content, whether children can access the game, and risks to children. They are with Jack and not in this repository, because it is public and they describe weak points. Ofcom can ask to see them, but they need not be published. They are due [within 3 months](https://www.ofcom.org.uk/online-safety/illegal-and-harmful-content/quick-guide-to-online-safety-risk-assessments/) of the service opening to people in the UK, are reviewed each year, and come before any big change such as private messages or pictures.

### Small steps

1. The policy, rules and contact, on the website and linked in settings.
2. The rules screen and its record on the server.
3. (Built) Recovery codes, expiry and a password change.
4. (Built) `export-player`. The UK assessments are drafted, and wait for Jack.

**Tests:** compare the policy with the database tables, line by line, and add that check to the release list. A new, an old and a guest pilot each try to chat before accepting. Lose a password and get back in.

## Step 5: phones

**Before it starts:** the largest ships and planets are in the game, or at least their pictures. Run the first test sooner, on today's game. **Who:** Jack or a friend plays on the phone. Claude fixes what it shows. **Cost:** nothing if somebody owns one. Otherwise a used phone.

The [graphics plan](graphics.md) aims for 60 frames a second at medium on a phone about 5 years old, and 30 at low on an older one. Only a Galaxy S25 Ultra has been tried.

1. Add a **performance readout** to settings: frames a second, quality in use, and the phone's model, with a button to copy it.
2. Play a fixed route of 20 minutes: a busy station, mining, a nest fight, the full map, and the biggest planet.
3. Note the frame rate, heat and battery at the start and end.
4. Fix what misses, then repeat the same route.

| Phone | Pass |
|---|---|
| About 5 years old, mid-price | 60 at medium, never under 40 for long, and no overheating in 20 minutes |
| Older, Android 8 to 10, with 3 or 4 GB of memory | 30 at low, and no crash in 20 minutes |
| Folding phone and tablet (emulator is enough) | Nothing cut off, and the game survives folding, turning and split screen |

The folding row matters because [Google will require it of games](https://developer.android.com/blog/posts/elevating-game-quality-foldables-large-screens-google-play) from August 2027. A test on an emulator joins the Android check, so it stays true.

## Step 6: letting people in

Each stage begins only when the one before has passed.

| Stage | Who | Lasts | Move on when |
|---|---|---|---|
| **A. Friends** | 5 to 10 people Jack knows | 1 week | Steps 1, 3 and 4 are done, and no lost progress |
| **B. Closed test** | 20 or more, from Google Play | At least [14 days](app-stores.md#google-play) | The final load test passed, no serious bug is open, and reports are answered in time |
| **C. Open** | Anyone on Android, and the website is announced | Ongoing | Two calm weeks |
| **D. Apple** | iPhone players | Ongoing | |

- **No wipe.** If stage A starts before phase 6 is finished, those friends lose their progress to the fresh world and are told so first. From stage B on, progress stays, and testers are told so.
- **What to watch each week:** new pilots, how many return after 1 and 7 days, credits created and destroyed, open reports, and crashes. The server counts these without tracking anyone.
- **Economy targets still missed** when stage B starts are acceptable if credits can be corrected by the automatic allowance. An exploit that creates goods or credits is not.
- **Solo's [test tools](../wiki/solo-and-app.md#test-tools)** are open to everyone who plays offline. Decide before stage C whether to keep, hide or remove them.
- **Before stage B:** finish what is open in [laws to check](#laws-to-check). Also sign the [UK assessments](#the-uk-assessments) and read the UK's final rules on chat in games.
- **Stop button.** `chat off`, `MAX_PLAYERS` and a closed sign-up, each one command, for a day that goes wrong.

## What this needs from other plans

| Plan | Needed |
|---|---|
| **All** | No forced new world once phase 6 has started its fresh one. Every new text field and stored field listed, for reporting and the privacy policy. New commands must keep the previous app version working. |
| **Production and economy** | Wards before stage B, and a check that a hundred new pilots at once don't break the markets near Cradle |
| **Ship building** | How many ships of which size can meet in one system, and what one costs to draw and send. Whether any capital ship comes before launch. |
| **Living colonies** | New planet sizes, NPC colonies and the fresh world before stage B, their load for the "old world" test, and whether colonies get names. Colony updates spread over the second, and a pilot with 100 colonies sent only what changed. |
| **Late game** | Everything arrives as an update without a new world. The largest group in a stronghold fight, for the load test. Raids must not punish someone for being asleep, or for having notifications off. |

## Risks

| Risk | Answer |
|---|---|
| Jack is the only person who answers reports | Alerts, reminders, chat for registered pilots only, and `chat off` |
| A lost `AUTH_SECRET` ruins every colony's ground and locks out guests | Kept separately from the start, and used in the practised restore |
| The server fails under real play although the tests passed | `MAX_PLAYERS`, and stages that grow slowly |
| A law or store rule changes during the work | Dates and links here, and a fresh check at each step |
| An empty galaxy puts early players off | NPC colonies first, and invite testers in one group, not one at a time |
