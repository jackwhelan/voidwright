# Voidwright Multiplayer Protocol v1

## Transport Overview
- **HTTP API** (JSON UTF-8, CORS configurable via `CORS_ORIGINS`)
- **WebSocket Gateway** (`/ws`, authenticated via `?token=<token>` or first-frame `auth` envelope). `&z=1` turns on compression, which the phone app uses. `&d=1` asks for `delta` messages instead of whole snapshots, and every current client should use it. `&map=1` says that the client makes version 1 of the galaxy map itself. `&p=1` is the client's version, or 0 if it is missing. A login the server no longer accepts is closed with code `4001`: sign in again instead of retrying
- **Turned away:** code `4004` means that the server is full: whoever was online in the last 5 minutes still gets in, others try again later. Code `4005` means that the client is older than `oldestClient` in `/api/status`, and must be updated. Clients without `p` don't know that code, so they get `4003`, whose reason they show. The reason is a text for the player. When commands or messages change so that an older client would fail, raise `clientVersion` in `server/internal/net/server.go` and `CLIENT_VERSION` in `src/client-view/transport.ts`, and set `oldestClient` to the oldest that still works
- **Tokens** of pilots with a password expire after 90 days. A device that connects with one older than a day finds a new one in `welcome.token`, and must use that from then on. A new password ends all older tokens. Those of guests never expire, and end when they set a password.
- **Frame Limit:** 64 KB max per WS message, counted after unpacking it; server-side token-bucket rate limiter (30/s sustained, burst 60).
- **Connections:** The server pings every 20 s and closes a connection it has not heard from for 60 s. Browsers answer by themselves. A player can have 5 connections; a sixth closes the oldest. An address can have 100 connections that have not signed in yet; more are closed.
- **Sign-in limit:** `/api/auth/*` allows 20 requests in a row per network address, then one every 10 s; otherwise `429`. The address comes from `X-Forwarded-For` only when the request arrives from a loopback or private address, such as a reverse proxy.

## HTTP Endpoints
| Method | Path | Purpose |
| :--- | :--- | :--- |
| `GET` | `/healthz` | Health check (`{ ok, tickHz, uptimeSec }`). `503` with `ok: false` and a `problem` while the game is frozen for everyone, or has failed to save for a minute |
| `GET` | `/api/status` | Shard metadata (`shardName, worldSeed, onlinePlayers, activeSystems, tickHz, protocolVersion, maxPlayers, clientVersion, oldestClient`). `maxPlayers` is 0 without a limit |
| `POST` | `/api/auth/guest` | `{ callsign, rulesAccepted? }` → `201 { playerId, callsign, token }`. Resuming an existing guest requires its token as `Bearer`; otherwise `409`. A full server makes no new pilots and answers `503`, here and below |
| `POST` | `/api/auth/register` | `{ callsign, password, rulesAccepted? }` (optional `Bearer` of a guest with the same callsign, who keeps their pilot; `409` once a password is set). Passwords have at least 8 characters and at most 72 bytes → `201 { playerId, callsign, token, recoveryCode }`. A guest's older tokens stop working |
| `POST` | `/api/auth/login` | `{ callsign, password }` → `200 { playerId, callsign, token }` |
| `POST` | `/api/auth/password` | `{ callsign, password, newPassword }` → `200 { playerId, callsign, token, recoveryCode }`. Ends every older token, and closes open connections with code `4001` |
| `POST` | `/api/auth/recover` | `{ callsign, code, newPassword }` → the same. The code works once |
| `POST` | `/api/auth/recovery-code` | `{ callsign, password }` → `200 { recoveryCode }`. The old one stops |
| `POST` | `/api/auth/export` | `{}` with a `Bearer` token → `200 { path }`, where the player's data can be downloaded for 5 minutes, without a token |
| `GET` | `/api/auth/export` | `?ticket=` from that path → a JSON file |
| `POST` | `/api/auth/callsign` | `{ callsign }` with a `Bearer` token → `200 { playerId, callsign, token }`. Only once, after the operator took the old callsign away (`snapshot.multiplayer.mustRename`), otherwise `409` |
| `POST` | `/api/auth/delete` | `{ callsign, password }` → `200 { deleted: true }`. Erases the pilot for good. An account always needs its password; a guest needs their own token as `Bearer`, otherwise `403`. Open connections close with code `4001` |
| `POST` | `/api/admin/credits` | `{ callsign, credits }` → `200 { callsign, credits }`. Used by the `give-credits` server command; requires a short-lived `Bearer` token signed with `AUTH_SECRET` |
| `POST` | `/api/admin/allowance` | `{ percent }` (50–200, or 0 for automatic) → `200 { result }`. Used by the `exchange-allowance` server command; same token |
| `POST` | `/api/admin/economy` | `{ days }` (1–90) → `200` economy report. Used by the `economy-report` server command; same token |
| `POST` | `/api/admin/item` | `{ callsign, itemId, quantity }` → `200 { result }`. Used by `give-item`; same token |
| `POST` | `/api/admin/switch` | `{ callsign, name, on }`, where `name` is `map` or `jump` → `200 { result }`. Used by `reveal-map` and `instant-jump`; same token |
| `POST` | `/api/admin/reports` | `{}` → `200 { reports }` of 30 days, newest first. `closedAtMs` is 0 for open ones. Used by `reports`; same token |
| `POST` | `/api/admin/close-report` | `{ id }` → `200 { result }`. Used by `close-report`; same token |
| `POST` | `/api/admin/rename` | `{ kind, id, name? }`, where `kind` is `station`, `contract` or `pilot`, and a pilot's `id` is the callsign → `200 { result }`. Used by `rename-station`, `rename-contract` and `rename-pilot`; same token |
| `POST` | `/api/admin/ban` | `{ callsign, hours, reason }`, where `0` ends it and `-1` never does → `200 { result }`. Used by `ban`; same token |
| `POST` | `/api/admin/chat` | `{ open }` → `200 { result }`. Used by `chat`; same token |
| `POST` | `/api/admin/mute` | `{ callsign, hours }`, where `0` ends it → `200 { result }`. Used by `mute`; same token |
| `POST` | `/api/admin/remove-chat` | `{ messageId }` → `200 { result }`. Used by `remove-chat`; same token |
| `POST` | `/api/admin/export` | `{ callsign }` → `200` with everything kept about a player. Used by `export-player`; same token |
| `POST` | `/api/admin/delete-account` | `{ callsign }` → `200 { result }`. Used by `delete-account`; same token |
| `GET` | `/metrics` | Runtime metrics (`uptime_sec, online_players, active_systems, ledger_tx_total`, and [how saving goes](DEPLOYMENT.md#when-the-database-fails): `saves_waiting, saves_failing, saves_lost`, and how long the last minute's updates took to work out, out of 50 ms each: `beat_ms_p50, beat_ms_p99, beat_ms_max`) |

## WebSocket Envelope (v1)
```json
{ "v": 1, "type": "<type>", "seq": 1, "ts": 1735350000000, "payload": {} }
```

### Client → Server
- `auth`: `{ token }` (if not supplied in query string)
- `cmd`: `{ clientSeq, command: { type, ... } }` (supports Phase 0/1 `SimCommand`s + Phase 2 `MultiplayerCommand`s)
- `ping`: `{ clientTimeMs }`
- `query`: `{ topic: "market_orders" | "contracts" | "discoveries" | "bpcs", systemId }`

#### Chat
- `SEND_CHAT { channel, text }`: `global` or `system`, 1–280 characters. Refused with `FORBIDDEN` while muted, while chat is closed, or when the word filter objects (bad words, links, phone numbers, email addresses, accounts on other apps).
- `REPORT_CHAT { messageId, reason }`: `reason` is `abuse`, `spam` or `other`. Only for a message the player can still read. A second report of the same message is ignored. 5 in a row, then one a minute.
- `REPORT { kind, id, reason }`: the same for the name of a `station`, `contract` or `pilot`. Another name of the same thing can be reported again. Reports of both sorts share the limit.
- `ACCEPT_RULES { version }`: the player is 13 or older and accepts the rules of conduct. `version` must be `conductVersion` from `rules.json`. `rulesAccepted` does the same at sign-up.
- `DISMISS_NOTICES { throughMs }`: the player has read the messages from the operator up to that time. `snapshot.multiplayer.notices` lists the unread ones, at most 10, as `{ atMs, text }`, oldest first: why something of theirs was removed or renamed, a mute, and what came of their reports.
- `SET_PHONE { token, colony, raid, done, quiet, zone, hour12 }`: where and what to send while the pilot is away. `token` is from Firebase, `zone` is a time zone such as `Europe/Dublin`, and the rest are true or false. With `colony`, `raid` and `done` all false, the server forgets the phone. Send it after every sign-in, but only if `snapshot.multiplayer.push` is true. The app then sets no alarms from `snapshot.ahead` for the online game.
- `TRY_PHONE {}`: sends one message to the pilot's phones now.
- `BLOCK_PLAYER { playerId, on }`: up to 200 pilots. `chat` messages from them are no longer sent. `snapshot.multiplayer.chat` is shared by everyone in a system and still has their messages, so clients leave out those from `snapshot.multiplayer.blocked` (`{ playerId, callsign }`). A server without this field has no reporting or blocking. Clients also hide the names those pilots gave to stations and contracts.

`snapshot.multiplayer` says what the player still has to do before they can write: `guest` (set a password), `mustAccept` (accept the rules) and `chatClosed` (nothing, as the operator closed chat). Until then the server refuses chat, and gives their stations and contracts plain names. A server without `guest` has none of this, and no `REPORT`.

A banned player is refused with `403` and a notice when signing in, and connections close with code `4003` and the same notice.

A station run by the game has an `ownerId` that starts with `npc:`, such as `npc:settlers`. Relays placed by the map have an ID that starts with `npc-relay-` and are never saved. The settlers take over the stations of players who delete their account. No player ID starts like that.

#### Contracts
The server verifies the work before `COMPLETE_CONTRACT` pays the escrowed reward:

| Kind | Terms | Completed when |
| :--- | :--- | :--- |
| `haul` (called Supply in the game) | `resourceId`, `quantity`; target needs a public station | Assignee is docked in the target system with the cargo, which goes to the issuer's warehouse in that system |
| `bounty` | `quantity` drones | Paid automatically on the final kill in the target system after accepting (no `COMPLETE_CONTRACT`) |
| `chart` | target uncharted by the issuer | Assignee has charted the target; the issuer receives the chart |
| `escort` | target differs from the issuer's system | Assignee and issuer are both in the target system |

Accepting escrows `collateralCredits`, returned on completion. `CANCEL_CONTRACT` by the issuer refunds the reward and returns collateral; by the assignee it abandons the job, forfeits collateral to the issuer and reopens the contract. Only open and accepted contracts are sent; each player can have 10 posted. A player can hold 20 blueprint copies (`MINT_BPC`).

#### Haul jobs
Jobs to move goods, from NPC colonies (also in solo) and between players. Numbers are under `haul` in `rules.json`.

- `snapshot.hauls` is `{ offers, taken, record: { done, missed }, proven, atOnce, barredUntilMs? }`. `offers` are the jobs at the station where the player is docked. A job has `id`, `fromSystemId`, `toSystemId`, `from` and `to` (names of the colonies), `resourceId`, `quantity`, `loaded`, `delivered`, `rewardCredits` and, once taken, `dueAtMs`. A server without this field has no haul jobs.
- `TAKE_HAUL { jobId }` takes one of `offers`. Its pay counts towards `npcTradePaid` and `exchangeAllowance` at once.
- `CREATE_CONTRACT { kind: "move", fromSystemId, targetSystemId, resourceId, quantity, rewardCredits, provenOnly? }` moves goods from the player's warehouse in one system to the one in another. The server makes the title. Such a contract also has `loaded`, `delivered`, `provenOnly` and, once accepted, `dueAtMs` and `assigneeRecord`. It is taken with `ACCEPT_CONTRACT`, and has no `COMPLETE_CONTRACT`.
- `LOAD_HAUL { jobId }` loads as much as fits, `DELIVER_HAUL { jobId }` hands over what is in the hold, and `DROP_HAUL { jobId }` gives up. `jobId` can also be the ID of a `move` contract. For those the player must be docked if the system has a public station. For a job of a colony, being in its system is enough.
- `CANCEL_CONTRACT` by the issuer of a `move` contract works until something is loaded. By the hauler it does the same as `DROP_HAUL`.

#### Market Orders
Each player has a warehouse in every system with a market. Goods never move between systems by themselves.

- There is one book of orders for the galaxy, also in solo. `PLACE_MARKET_ORDER` (`{ side, resourceId, price, quantity, immediate? }`) requires being docked at a market. It trades at once with the best orders, always at the waiting order's price. Whoever places it pays for delivery, so `price` includes that: the most a buyer pays for each unit delivered, the least a seller gets after delivery. The rest is listed for 7 days, unless `immediate` is true. An `immediate` order passes by the player's own orders, and another is refused if it would meet one.
- Delivery costs `market.deliveryShare` times what a haul job pays for the same trip, by volume, and nothing within a system. Goods arrive at once.
- NPC colonies have orders too (`offers` in `npcs.json`, `colony_offers.go`), made from the world seed and the day. Their IDs start with `colony:`. What they pay counts towards `exchangeAllowance`. Once a minute they accept waiting orders of players that suit them.
- Goods for sale come from the hold, then the warehouse here. Bought goods go to the buyer's warehouse, in the system where they placed the order.
- Fees: 1% to list, 3% on each sale paid by the seller, plus the tax of the station the incoming player is docked at. `SET_MARKET_TAX` (`{ structureId, percent }`, 0 to 10) is for the station's owner.
- `CANCEL_MARKET_ORDER` works from anywhere. Credits are refunded, and goods return to the warehouse in the order's system.
- `DEPOSIT_GOODS` and `WITHDRAW_GOODS` (`{ resourceId, units? }`) move goods between hold and warehouse while docked at a market, or as much as fits without `units`. If the system no longer has a usable market, goods are handed over when the owner arrives.
- `SELL_CARGO` takes `from: "warehouse"` to sell stored goods to the exchange, and `units` with a `resourceId` to sell only that many. Servers from before 31 December 2026 ignore `units` and sell all of it. Without a `resourceId` it sells everything except relics and research data. The exchange pays each player at most `exchangeAllowance`, which refills to `allowanceMax` at `allowancePerHour`. The server moves both with the money supply, between 50% and 200% of the values in `rules.json`; solo keeps those values.
- `snapshot.offers` is the book as seen from the market where the player is docked, and empty elsewhere: good → `{ buy?, sell? }`, where `buy` is what others want to buy. Each has up to 5 offers, best first after delivery, `{ id, systemId, systemName, ownerId, owner, price, units, delivery }`, with `delivery` in credits for each unit. They include the player's own. Delta frames send `offers.<good>` when it changes, at most once a second, and `null` when none are left. `snapshot.orders` has the player's own orders everywhere. `snapshot.tradeHistory` has 7 days of trades between players, for each good. These replace `marketOrders` and `marketHistory` in `snapshot.multiplayer`.
- **New guests:** until `snapshot.multiplayer.giftsFromMs`, which only guests under 24 hours old have, whatever would give another pilot something is refused with code `NEW_GUEST`: `P2P_TRANSFER`, `CREATE_CONTRACT`, `ACCEPT_CONTRACT` with a deposit or for under a third of the goods' value, trades with pilots at over 3 times or under a third of `basePrice`, `GIVE_PARTS` and `GIVE_TO_PROJECT` for others, and relay tolls above 200 cr. A password ends it. Pilots under 24 hours old with a password can send 10,000 cr in all, goods counted at `basePrice`, otherwise `LIMIT`.
- Limits: price 1 to 1,000,000,000 cr, quantity 1 to 100,000, and `P2P_TRANSFER` up to 1,000,000,000,000 cr.

#### Planets
Hexes are numbered row by row. Ground the player has not seen is never sent.
- `VIEW_PLANET { planetId | null }`: opens a planet in the current system, for this connection only: another device or tab can have a different one open. The server answers with `surface`, and then sends `surface_change` after every change to it. Send it again to get the whole `surface` once more.
- `SURVEY_PLANET { planetId, focus?, sector? }`: a rough scan without `focus`, otherwise a close pass (`terrain`, `minerals` or `signals`) over region `sector`, an index into `surface.regions`. The ship must be near the planet, unless its owner has researched Survey Probes.
- `START_EXPEDITION { planetId, hex, crew?, items?, goal? }`: lands a rover, or a crew if `crew` names one to three of the pilot's people by id. `items` counts equipment (`{ camp: 1, medkit: 1 }`), and `goal` is one of `sites`, `under`, `far` and `ore`. Equipment and supplies that the pilot lacks are bought at once.
- `MOVE_ROVER { hex }`: one step, for rovers and crews.
- `END_EXPEDITION`: brings them home. At the landing hex nothing is lost. Anywhere else a rover loses its haul and a crew what it has not stored, for 150 cr. While a crew waits for a ship that has left (`expedition.waitHours`), it calls the rescue ship for 500 cr, from any system and also in transit.
- `RESOLVE_SITE { choice }`: `-1` leaves the site alone. For a vault or a way down, `0` enters it. At a rover's site, the crew's own choice comes after the normal ones. It also answers camp events and finds underground.
- `HIRE_CREW { crewId }`, `DISMISS_CREW { crewId }`: from anywhere, also in transit.
- `USE_ITEM { item }`: `camp`, `drill`, `medkit`, `flares` or `scanner`. The other equipment works by itself.
- `MOVE_LANDER`: a Pilot brings the lander to the crew, once a trip.
- `MOVE_CREW { hex }`: one step underground. On a creature it drives it off, on a door it opens it, and on the way up or down it takes that.
- `VAULT_ACTION { action, hex? }`: `move`, `power`, `wait` or `leave`
- `QUEUE_RESEARCH { researchId }`: replaces `RESEARCH_BLUEPRINT`. Takes the credits, data and relics at once. What it requires must be finished or already queued.
- `CANCEL_RESEARCH { researchId }`: refunds the full cost into the hold.
- `STUDY_RELIC {}`: turns one relic in the hold into Precursor Data.
- `TUNE_SHIP { slot, tuningId }`: needs an Exchange. A `tuningId` of `null` clears the slot.
- `START_JOB { makes, count, deep? }`: makes 1–100 of a good with a recipe (`recipes.json`) where the player is docked. With `deep` it also makes the parts that are short, as one job. Takes the goods from the hold and the player's stores in the system, plus the fee and the station owner's tax, at once.
- `CANCEL_JOB { jobId }`: works from anywhere, also in transit. What went in goes to the warehouse in the job's system; the fee is lost.
- `UNPACK_GEAR { resourceId }`: turns a crate (a resource with `unpacks`) into a module or a ship. The first module of its type is fitted, any other becomes a spare, and so do cargo holds, armour, boosters and thrusters. Needs an Exchange.
- `BUY_MODULE { moduleId, slot?, index? }`: buys a module and fits it in that place of the ship flown. `slot` is `drive`, `shield`, `scanner`, `mount` or `bay`, and `index` counts mounts and bays from 0. Refused if the same module is already there. Without `slot` it goes where the first of its type is, and an owned module is fitted instead of bought.
- `FIT_PART { shipId, slot, index, partId }`: fits a spare part, or one from another of the player's ships. What was there becomes a spare. A `partId` of `null` empties the place. Needs an Exchange or a Shipyard, or a ship that is a `home` (`ships.json`): its captain may change small ships in its hangar anywhere, and a guest their own. This and the other commands that change parts are refused with `CARGO_FULL` if the cargo would no longer fit.
- `FIT_LAYOUT { shipId, core, mounts, bays, buy? }`: sets every place of a ship at once, or changes nothing if refused. The lists must be as long as the ship's, `""` empties a place, and so does leaving out a core slot. Parts come from the ship itself, the spares, then the player's other ships. With `buy`, missing parts are bought, which needs an Exchange. Refused if a missing part is `builtOnly` or made from another module. Otherwise as `FIT_PART`.
- `SAVE_BUILD { name, chassis, core, mounts, bays }`: keeps a layout in `player.builds`, in place of the one with that name for the same chassis. Works anywhere, also for parts the player does not own. Up to `maxBuilds` for each chassis, and a name of up to `maxBuildName` characters (`rules.json`). To fit one, send its layout with `FIT_LAYOUT`.
- `DELETE_BUILD { chassis, name }`: forgets it.
- `BOARD_SHIP { shipId, bringParts? }`: needs a Shipyard. With `bringParts` the parts and tuning move along, and what the other ship had becomes spare.
- `STOW_SHIP { shipId }`: needs a Shipyard. Puts an ordinary ship in the hangar of the one the pilot flies. If it is full, the one that came in first is swapped out.
- `BUY_HULL { hullId, another? }`: buys and boards a ship with the player's parts, or boards the one already owned. With `another` it buys one in any case and leaves it in the hangar.
- `BUY_MODULE` and `BUY_HULL` are refused with `FORBIDDEN` for gear marked `builtOnly` in `ships.json`.
- `EQUIP_MODULE { moduleId }` and `EQUIP_HULL { hullId }` are from before ships had slots, and still work. The first swaps an owned module for the first of its type, the second boards with all parts.
- `snapshot.player.ships` lists `{ id, chassis, core, mounts, bays, tuning?, damage?, insuranceTier?, insuredFor? }`, `shipId` says which one is flown and `parts` counts the spares. An empty place is `""`, or missing in `core`, and means the free starter module. `tuning`, `damage` (the missing share of the hull) and the policy are only there while parked. `hullId`, `ownedHulls`, `equipped` and `ownedModules` are worked out from these for older clients.
- `BUY_INSURANCE { tierId }`: buys a policy for the ship being flown, for its value now (`player.insuredFor`). Each ship keeps its own. For the policy already held, it raises the cover for the difference in price. After a payout, `player.claimWaits` counts down to the next one for that chassis, and `player.claimWaitSec` is the wait for the chassis being flown. A loss before then gives back the premium. A policy with an `insuredFor` of 0 is from before payouts in credits, and gives back the ship.
- `DUMP_CARGO { resourceId, units }`: throws goods out of the hold for good, up to what is there. Not while docked or in transit.
- `RECALL_FLEET_SHIP { shipId }`: works from any system and in transit. The AI ship's `state` is `recalled` while it flies home and `parked` once it waits there. `REASSIGN_FLEET_SHIP` puts it back to work.
- `CALL_ESCORT { shipId }`: an AI escort flies with its pilot, after the research in `wingResearch` and for at most `wing` of its hull at a time. Changing to a smaller ship sends the rest home. Its `state` is `joining` on the way and `wing` once it is there, and its `targetSystemId` then follows the pilot. `REASSIGN_FLEET_SHIP` and `RECALL_FLEET_SHIP` end it. `damage` is the share of its hull it has lost, absent when it is whole. At 1 the ship is destroyed and leaves `fleetShips`.
- `DECOMMISSION_FLEET_SHIP { shipId, take? }`: only for a `parked` ship in the player's current system. `take` maps resource ids to units moved into the hold; the rest of the ship's cargo is lost. Refused as a whole with `CARGO_FULL` if that does not fit.
- `FIELD_REPAIR {}`: patches the hull with Ferrite from the hold, away from drones and hazards.
- `FOUND_SETTLEMENT { outpostId, hex }`: turns an outpost into a colony with its Hub on that hex.
- `PLACE_BUILDING { outpostId, kind, hex }`, `UPGRADE_BUILDING { outpostId, hex }`, `MOVE_BUILDING { outpostId, hex, to }`, `REMOVE_BUILDING { outpostId, hex }` (also a road), `BUILD_ROAD { outpostId, hex }` and `ADVANCE_STAGE { outpostId }` change a colony in the player's system. The kinds are in `buildings.json`. Goods come from the hold and the player's stores in the system. A command that would cut buildings off, or use more power than there is, is refused with `FORBIDDEN` and changes nothing.
- `SELL_TO_COLONY { planetId, hex?, resourceId, units? }` sells supplies from the hold to an NPC colony on a planet in the player's system, the one with its Hub on `hex` or the first there, all without `units`. `npcTradePaid` in the snapshot is what NPC colonies paid today, out of `creditsPerDay` in `npcs.json`. It also counts towards `exchangeAllowance`. It also takes the goods in the `works.left` of that colony, at most as many as are left, at `works.pays` in `npcs.json` times their value. `works` is in `towns` of `planetInfo`: `{ name, left?, daysLeft }`, what the colony builds this week. `BUY_FROM_COLONY { planetId, hex?, resourceId, units }` buys supplies where the colony's `sells` is set.
- `SET_DELIVERY { outpostId, own, buy, keep }` sets how a colony gets supplies by itself, from anywhere: `own` sends them from the player's warehouses in other systems, `buy` buys what they lack, and `keep` is the balance that buying leaves, one of `delivery.keeps` in `buildings.json`. An outpost's `delivery` is left out until it is set, and means the player's own goods only.
- `SUPPLY_COLONY { outpostId, resourceId, units? }` moves supplies (goods of the group `supply`) from the hold into a colony in the player's system, as many as fit without `units`. `COLLECT_OUTPOST` leaves a colony the supplies it needs soon.
- `surface` has `regions` (`{ kind, name }`, `kind` empty on planets too small to have any) and `regionOf`, a letter for each hex from `a`, once the planet has been scanned. Each of its settlements has `stage`, `buildings` (`{ hex, kind, level }`) and `roads`. Those of other players are left out before the first scan.
- `REPAIR_COLONY { outpostId }` spends maintenance parts from the colony's store, the player's warehouse in its system and, if they are there, the hold, to restore its condition as far as they go. It works from anywhere. A colony's `neglect` is 100 less its condition, `partLeft` is what is left of the part in use, and `noParts` and `noLeader` say why its condition falls. The stages are under `care` in `buildings.json`.
- At a `neglect` of 100 a colony is lost, at most one every 3 days: it is gone from `outposts` and listed in `holdings.lost` (`{ id, planetId, planetName, systemId, systemName, name?, daysLeft }`) for `care.claimDays`. With a `name` it runs itself as an NPC colony, and is listed for `care.trust.days`, with `trust` (0 to 100), `wants` (points for each unit of what its people use), `wantsLeft` (points to be had that way today) and `job` (`{ resourceId?, need, done, hoursLeft }`, to destroy drones if it names no goods). `blocked` means that another colony of the player on the planet stands in the way. Without one it is a ruin.
- `START_PROJECT { outpostId, kind, hex }` begins a grand project with its middle on `hex`, in a City of the player's in their system. It is free. The kinds are in `projects.json`. `GIVE_TO_PROJECT { planetId, hex, resourceId?, units?, credits? }` gives to the project of the colony whose Hub is on `hex`: `credits` from its owner only, or goods from anyone, from the hold and then their warehouse there. Without `resourceId` it takes all the goods that are still needed. `CANCEL_PROJECT { outpostId }` takes one down for half of what was given.
- `BUILD_MONUMENT { kind, outpostId?, hex? }` builds one of the kinds in `monuments.json` in the player's system: on `hex` of a colony of theirs, or in space without the last two. Everything is paid at once. `REMOVE_MONUMENT { outpostId? }` takes down the one in that colony, or theirs in space, in the system they are in. `monument` in `outposts` and on the `settlements` and `ruins` of a surface is `{ kind, hex }`.
- `project` on the `settlements` and `ruins` of a surface is `{ kind, hex, level, done?, credits?, given?, helpers?, more? }`. `level` is 1 for foundations, 2 half way and 3 when done, `helpers` has at most 8 names, and `more` counts the others. A colony in `outposts` has `{ kind, hex, credits, given?, done? }`.
- `HELP_COLONY { colonyId, resourceId, units? }` gives goods from the hold to such a colony in the player's system, first for the job. It takes no more than earns trust. At 100 the colony is back in `outposts`, under a new id.
- `LET_GO { outpostId }` gives a colony up at once, for good. `GO_AWAY {}` puts a Caretaker in charge of every colony, marked with `standIn`, and `COME_BACK {}` brings back who was there before. All work from anywhere.
- `surface` and `surface_change` carry `ruins` after the first scan: `{ hex, days, buildings?, roads?, claim?, mine? }`. While `claim` (days) is there, only its former owner, who sees `mine`, can found a colony within the least distance between settlements, at `care.claimShare` of the price on the same hex.
- `RESOLVE_COLONY_EVENT { outpostId, choice }`: works from any system
- `APPOINT_GOVERNOR { outpostId, governor }` puts a `tycoon`, `steward` or `caretaker` (see `governors.json`) in charge of a colony, or nobody if empty. `HOLD_COUNCIL { outpostId, choices }` answers the questions in the colony's `governor.agenda`, one number for each. Both work from anywhere. A colony's `governor` is `{ type, name, served, since, trust?, missed?, agenda? }`, with times in days, and `margin` is the percent that whoever runs the colony adds to its output and wages.

`snapshot` carries `researchQueue` (each with `secLeft` of work, before labs), `labs`, `jobs` (`{ id, makes, count, place, systemId, seconds, secLeft, used }`; the first job of each `place`, a station id, is the one being worked on), `player.tuning`, `planetInfo` for the current system (each planet's `towns`, `{ hex, stage, look?, project?, monument? }`, are the colonies whose lights everyone sees. `kept` is set where the rest of the land is for pilots without a colony, and the player has one. `project` is the kind of a finished grand project and `monument` of a monument. `look`, also on the `settlements` of a surface, says how a colony is doing: left out if it is in order, supplied and happy, 1 if it is worn, unhappy or short of something, 2 if neglected and 3 if nearly lost. One run by NPCs is at most 1, while it loses people for want of supplies. Those run by NPCs also have `name`, `owner`, `people` and `sells`, and once pilots have brought them supplies `stock` (days that each lasts), `supplied` (days supplied in this stage), `full` (no land left for homes) and `founders` (`{ stage, names }`), and `settlements` of a surface gives their `name` too), `expedition` and `holdings` (`{ administration, nextColony, outposts, unpaid, noRoom?, lost? }`: credits an hour, and why no colony can be founded in this system). `crew` is `{ members, candidates, roster, slots, camps, gear, last, memorial }`: each member is `{ id, name, role, habit, face, trips, skill, hurt?, restMin, out }`, `candidates` are the people on offer today, `gear` counts owned equipment, and `last` is the pack of the last trip (`{ crew, items, goal }`). For a trip with a crew, `expedition` also has `crew`, `maxHull`, `capacity`, `packed`, `items` (what is left, in uses for equipment that has them), `camps` (hexes), `stored`, `goal`, `done` (towards the goal), `dug`, `flown`, `trip`, `steps`, `waitHours` while the ship is away, and `under` while the crew is underground: `{ kind, width, height, tiles, level, levels, hex, air, maxAir, cells, wayOut, creatures, moving }`. In `tiles`, `?` is what the crew has not seen, `#` rock, `.` floor, `~` slow ground, `E` the way up, `>` the way down, `f` a find, `m` a creature that looks like one (shown only to a Geologist), `a` air, `c` a power cell, `D` a door, `O` an open door and `X` the core. A surface feature with site `way` is a way down that nobody has reached yet. Colonies carry `stage` (0 camp, 1 settlement, 2 town), `buildings`, `roads`, `works` (what the buildings add up to: `homes`, `jobs`, `powerMade`, `powerUsed`, `mines` in units an hour with everyone at work, `data`, `food`, `morale`, `hazard`), `supplied` (a key for each supply people have; what they want by now is under `needs` in `buildings.json`), `morale` and any `event` waiting for an answer.

#### Combat and Disconnecting
`AIM { angle, firing }` flies in combat mode: the ship points at `angle` (radians) and shoots while `firing` is true. `angle: null` leaves it. It is ignored while docked or in transit, and forgotten when a player's last connection closes, so clients send it again after reconnecting. Send it at most about 10 times a second; `MANUAL_THRUST` steers as usual. Without it, or while not firing, the ship returns fire at `combat.returnFireShare` of its rate and never steers itself, `ATTACK` included.

**Heavy ships** (`heavy` in `ships.json`) work differently, with the numbers in `combat.heavy`:

- `AIM` turns the guns, not the ship. The player's `gunAngle` is where they point, and they fire only once lined up. With `targetId`, they follow that drone by themselves, and then the nearest one that hunts the ship. `aim.targetId` in the player's state says which.
- `MANUAL_THRUST` sets a course that the ship keeps: `helm { angle, speed }`, with `speed` from 0 to 1. Zero, `STOP`, any other order and a lost connection end it.
- `BRACE` halves the damage of drones for `braceSec`, with the guns silent. `brace` and `braceWait` count down.
- Point defence fires by itself at mines and small drones. With no `AIM`, the batteries are silent, except at the target of an `ATTACK`.
- In flight the crew is paid `wagePerHour`. While `unpaid` is true, speed, damage and shield recharge are at `combat.heavy.unpaidShare`.

A heavy ship **has a place**. In `player.ships` it carries `place { systemId, stationId?, x, y, angle, fuel, cargo }` while its pilot flies another, `carries` (the ids of the ships in its hangar, the last to come in at the end; old saves have a single number), `crew`, `crippled` and `helpers`. `BOARD_SHIP` works only where it is: docked at `stationId`, or within 150 of it in open space. `activeSystem.vessels` shows everyone the ones that wait in the system: `{ id, ownerId, callsign, shipId, hullId, x, y, angle, stationId?, mounts, bays, crippled? }`. One that is being built has `siteId`, `stage` (0 to 4), `open` and `missing` instead of a `shipId`.

**Building one** (`yard` in `ships.json`). The owner's `player.sites` lists `{ id, chassis, systemId, stationId, given, stage, secLeft, open, helpers }`.

- `LAY_KEEL { chassis }` at the pilot's own station with the tile that `yard.at` names, `dry_dock` or `great_slip`. Each tile builds one ship at a time, and `yard.most` limits how many of its ships a pilot may have. `GIVE_PARTS { siteId, ownerId? }` gives everything the pilot has in the system that it still needs; other pilots name the owner, and it must be open. `OPEN_SITE { siteId, open }` and `SCRAP_SITE { siteId }` are the owner's.
- `CREW_SHIP { shipId, colony? }` hires its crew for credits, or takes them from the pilot's colony in the system. Without a crew nobody can board it.
- A beaten heavy ship is `crippled`. `REPAIR_SHIP { shipId }` takes 15% of its parts, but no ore, where it lies. `TOW_SHIP { shipId }` moves it to the pilot's nearest Dry Dock or Great Slip, or Cradle.

**Aboard a ship with `docks`.** `DOCK { targetId: "aboard-<playerId>" }` docks with a pilot's ship, and `dockedStationId` is then that id. The guest goes where the captain goes, with a copy of the captain's `jumpTransit`. `OPEN_DOCKS { open }` lets anyone in and `INVITE_ABOARD { playerId, invite }` one pilot (`player.openDocks` and `player.invited`). `SEND_OFF { playerId }` launches a guest, online or not, and takes them off the list; it is refused in a jump, in a fight and where the guest's ship would not survive. `FUEL_ABOARD {}` fills a guest's tank. Whoever loses a small ship in the system of a `home` ship of their own that waits there is put at its helm, and a friend's that would let them dock takes them aboard, in a starter ship. Neither happens in the Core. A ship with `makes` takes `START_JOB` from its captain and guests, and the job's `place` is `aboard-<captain's id>`.

Fields of `player` are never left out when they are empty: deltas only carry what changed, so an old value would stay.

`snapshot.player` carries `aim`, `weaponHeat` (0–1), `overheated`, `lanceFocus` (0–1), `missiles` (left in the rack, with the fraction of the one being rebuilt) and `hitDelay` (seconds until shields recharge normally). A drone with a `beam { angle, secLeft }` strikes everyone on that line when `secLeft` reaches 0. Until `secLeft` falls below its type's `lockSec`, the angle still follows the target. A drone's `variant` names its type in `drones.json`, which has its beam, cover, repair, mines and armour. A mine is a projectile of kind `mine` that does not move: it has armed once `life` is at most `lifeSec - armSec`. A Mender at work sends a `beams` entry of kind `repair`. `snapshot.stats.guns` has an entry for each type of weapon on the ship, the best first: its `type` (`autocannon`, `railgun`, `lance` or `missiles`), how many there are (`count`), and their joint `dps`, `range`, `fireInterval` and `magazine`. `weaponType` and `weaponFireInterval` are those of the first, `weaponDps` is the total and `weaponRange` the longest. Weapons of one type fire one joint shot, which carries the type as `kind`, and their number as `barrels` if it is more than one; a lance sends no shots, only a `beams` entry of kind `lance` while it burns.

#### Encounters
Nests have one command, `WAKE_NEST {}`: it starts the fight at the nest in this system, from within `nest.wakeRange`, and calls every player online. The server decides everything else from what pilots do. The numbers are in `encounters.json`.

- `snapshot.player.ambushRisk` (0–1) belongs to the system in `ambushSystemId`. `ambushIn` is the seconds until the drones arrive, or 0. `notice` (0–1) and `noticeIn` are the same for the Hive carrier that hunts capital ships, in any system outside the Core. Within `hold.radius` of a `snare` drone, `JUMP_SYSTEM` is refused with `INVALID_STATE`, and `jumpSpool` stops counting down. A `DOCK` order is accepted there, but the ship only docks once it is free.
- `snapshot.distress` lists the calls the player can hear: `{ id, systemId, name, x, y, hazard, hull, maxHull, wave, waves, secLeft, damageDone, damageNeed }`. `damageDone` is the player's own, and at `damageNeed` they earn a share. `secLeft` stands still while a pilot is in the system. Calls end when the server restarts.
- `snapshot.nests` lists the Hive nests the player has found, and all that are awake: `{ id, systemId, name, level, x, y, state, secLeft, wave, waves, nextWaveIn, stage, stages, hull, maxHull, helpers, damageDone, damageNeed }`. `state` is `asleep`, `waking`, `waves` or `boss`. `secLeft` counts to the first wave while waking, and to when it can be woken again while asleep. `hull` is the carrier's. A restart ends a fight, but beaten nests and their return times are kept.
- `snapshot.raids` is `{ raids, nextMin, awayMin, holdings, reports }`. `raids` lists the raids on the player's own holdings (`mine`) and those they are called to: `{ id, holdingId, name, placeId, systemId, owner, mine, hazard, need, points, free, arrived, secLeft, wave, waves, oreAtRisk, slower, credits, paid, damageDone, damageNeed }`. `placeId` is a planet or station, `need` the defence points that drive off what is left of the raid, `oreAtRisk` and `slower` are only filled in for the player's own, and `secLeft` counts to its arrival and then to its end. `nextMin` is about how many minutes of play are left until the next warning, `awayMin` the same if the player stays away, both 0 if none will come. `holdings` has, by outpost or station id outside the Core, `{ points, need, credits?, parts?, boughtParts? }`, the last three only for a damaged one: what `REPAIR_HOLDING` costs, with `boughtParts` of the parts included in the credits. `reports` are the last raids that ended, newest first. Outposts and the player's stations have `raided` (`{ slower, repairSec }`) while they are damaged. Raids outlast a restart.
- `snapshot.ahead` is what the player should hear of if they stop playing now, soonest first: `{ kind, inSec, bySec?, title, text }`. `kind` is `colony`, `raid` or `done`, and `inSec` is when to show it, counted from when it was sent. `bySec` is when a raid arrives, and the text has `{time}` where the time of day goes. It is worked out once a minute, and soon after commands. The phone app shows them while the game is closed.
- `snapshot.strongholds` lists the Hive strongholds the player has clues to, and all that are under attack: `{ id, name, level, mapX, mapY, radiusLY, clues, systemId?, x, y, state, secLeft, phase, left, hull, helpers, damageDone, damageNeed }`. Until `clues` reaches `stronghold.clues` there is only a circle on the map, of `radiusLY` around `mapX`, `mapY`, and no `systemId`. `state` is `quiet`, `waking` or `fight`. `secLeft` counts to the fight while waking, and to when it can be attacked while quiet. `phase` is 1 for pylons, 2 for hangars and 3 for the heart, `left` the parts to destroy in it, and `hull` the share left of all parts together. The parts are in `activeSystem.drones` during the fight, as the variants `hive_pylon`, `hive_hangar` and `hive_heart`, with `covered` while nothing can harm them. `raids.peaceHours` is how long the player has no raids after helping.
- `ATTACK_STRONGHOLD {}` starts the fight at the stronghold in this system, from within `stronghold.wakeRange`, and calls every player online. The numbers are under `stronghold` in `encounters.json`.
- `REPAIR_HOLDING { holdingId }` repairs raid damage at once, and `CLOSE_RAID_REPORTS {}` clears the reports. Both work from anywhere. The rules for raids are under `raid` in `encounters.json`, and the server decides everything about when they come.
- `snapshot.board` is `{ endsAtMs, jobs }`. Each job has `title`, `zone`, `variants` (absent for any drone), `count`, `credits`, `goods` and the player's `kills`.

#### Landmarks
Where landmarks are comes from the world seed (`landmarks.json`, `internal/universe/landmarks.go` and `src/sim-core/landmarks.ts`), so the server does not send it. What players change is saved with the world.

- `REPAIR_RELAY {}` gives a dead relay everything in the hold that it still needs. `TRADER_FUEL {}` and `TRADER_REPAIR {}` sell as much as the player can pay for. `TRADER_SWAP { offer, give, get }` takes the offer with that number, and is refused if its goods are no longer `give` and `get`. `SELL_TO_TRADER { resourceId, units }` sells from the hold at `trader.buysAt` times the base price, while `snapshot.landmark.purse`, which all players share, and the player's `exchangeAllowance` last. All need the ship within `useRange`.
- `JUMP_SYSTEM { targetSystemId, via, maxTollCredits }` with `via` travels a chain of linked relays in one go: `via` lists those to pass, in order, and `maxTollCredits` is for the whole trip. `fuelFrom` (`"deuterium"` or `"credits"`) covers relay jumps when the tank runs short, with Deuterium from the hold or at `rules.travel.relayFuelPrice` a unit, and works for a single relay jump too. `rules.travel.maxRelayStops` is the most jumps in one. `jumpSpool.stops` and `jumpTransit.stops` list what comes after the current jump, as `{ systemId, tollCredits }`. `jumpTransit` is replaced as each relay is passed; `currentSystemId` changes only where the ship comes out. `CANCEL_JUMP` also works in transit, and drops the remaining stops.
- `JUMP_SYSTEM` from a black hole reaches any system within `blackHole.flingLY`, charted or not. `snapshot.player.jumpSpool.hullCost` is what a fling takes from the hull on departure.
- `snapshot.landmark` is the one in the current system, or null: `{ kind, name, x, y }`, with `need`, `given`, `helpers` and `repaired` for a `relay`, and `offers` of `{ give, units, get, gets, left }` for a `trader`.
- `snapshot.readings` lists the very rare veins the player knows of: `{ id, x, y, radiusLY, systemId?, resourceId?, left, seenAtMs }`. While `radiusLY` is above 0, the vein is somewhere within that circle. `systemId` comes only once the player knows the system, and `resourceId` once they have been there. `left` is what they last saw. The `id` gives nothing away. No message says more about a vein the player has not found, and a server must keep it so: the places depend on its `AUTH_SECRET` (`server/internal/sim/deep_veins.go`). Older servers don't send the field.
- `snapshot.monuments` lists every pilot's monuments, `{ systemId, kind, by, x, y, planetId? }`. One in a colony has `planetId`, and its `x` and `y` mean nothing. A server without this field has no monuments.
- `snapshot.settled` lists the colonies run by NPCs, `{ systemId, name, stage, wants? }`, with the goods each `wants` for what it builds this week. Clients show those in charted systems. Older servers don't send it.
- `snapshot.hostHull` is the kind of ship the player is a guest aboard, or `""`. It is there while the captain is offline and so not among the `peers`.
- `snapshot.guestsAboard` lists everyone aboard the ship the player flies, `{ playerId, callsign, online }`, also those who are offline and so not among the `peers`.
- `snapshot.repairedRelays` lists the systems of working Precursor relays. `relays` includes them: each system with a relay that the player can use, and how many light years it reaches (0: any distance). Two are linked if both reach that far, which clients work out (`relayLinksOf`). A server without this field has no landmarks.
- In a nebula, clients hide pilots further away than `nebula.contactRange`. The server still sends them.

Being targeted or hit by a drone, or firing, puts a player in combat for 15 s (`snapshot.multiplayer.combatSecondsLeft`); docking or entering jump transit ends it at once. If a player's last connection closes in combat, the ship keeps its current order and stays visible and vulnerable for up to 15 s. Reconnecting takes it back over.

#### Test tools
- `TEST_TOOL` (`{ tool }`) exists only in solo, where `server/internal/solo` handles it. A server answers `INVALID_INPUT`. The tools are `everything`, `goods`, `repair`, `crew`, `jumps`, `colony`, `veins`, `project`, `hour`, `shift`, `day`, `away`, `cruiser`, `caravan`, `monolith`, `haven`, `leviathan`, `hunter`, `raid` and `stronghold`, described in `server/internal/sim/testing_tools.go`.

### Server → Client
- `welcome`: `{ protocolVersion, worldSeed, playerId, callsign, tickHz, serverTimeMs, snapshot }`
  - With `map` equal to the server's map version, the snapshot has no `knownStars` and no `clusters`. The client makes them from `worldSeed` with the same generator (`src/sim-core/galaxy.ts`). Any other client gets the systems within 350 LY of Cradle and the ones it has charted, and new ones as it charts them. Raise `MAP_VERSION` in both the server and the client whenever the generator changes. A server does not open a world made on another version (see [DEPLOYMENT.md](DEPLOYMENT.md#starting-a-new-world)).
  - `allCharted` tells the client to treat every system as charted, and `instantJump` that jumps to them take no time, fuel or range. Only an operator can turn them on.
  - `multiplayer.discoveries` lists who first charted systems within 150 LY of the player.
  - A structure with a new relay has `relayRangeLY`. Without it, the relay is from before the limit and links at any distance.
- `snapshot`: `{ tick, serverTimeMs, snapshot }` (includes `snapshot.multiplayer`). Only for clients that connected without `d=1`
- `delta`: what changed since the last one (see [Deltas](#deltas))
- `surface`: the open planet as this player knows it: `{ planetId, width, height, known, tiles, features, passes, epoch, settlements, rev }`
- `surface_change`: `{ planetId, rev, hexes, passes, epoch, settlements }` turns the open planet with one `rev` less into the next. `hexes` has only those that changed, as `{ hex, known, tile, feature }`, and one without `feature` has none now. If `rev` does not follow, a message was missed: ask with `VIEW_PLANET`.
- `event`: `{ id, category, message, ts }` (e.g., global first-chart discovery broadcast)
- `chat`: `{ id, channel, systemId, fromPlayerId, fromCallsign, text, ts }`
- `query_result`: `{ topic, data }`
- `cmd_error`: `{ clientSeq, code, message }`
- `pong`: `{ clientTimeMs, serverTimeMs }`

### Deltas
Clients that connect with `d=1` keep their own copy of the snapshot from `welcome` and apply a `delta` to it 20 times a second. This is what keeps crowded systems running: what everyone in a system sees is encoded once and shared.

```json
{ "simTime": 812.35, "full": false,
  "sys": { "set": {}, "peers": {}, "drones": {}, "shots": {} },
  "own": { "player.x": 104.2, "player.credits": 480 } }
```

- `sys.set` and `own` hold whole new values by path, such as `scanPulse` or `activeSystem.asteroids`. Everything left out is unchanged. What changes rarely is checked 4 times a second, or at once after one of the player's own commands.
- First move the copy forward by the change in `simTime`: planets by `orbitSpeed`, and other ships and shots by `vx` and `vy`. The server does the same sum and only sends a correction when the result is off.
- `sys.peers` has `join: [[motion, info]]`, `move: [motion]` and `gone: [number]`. `motion` is `[number, x, y, vx, vy, angle, shield, hull]`, and the number stands for that ship while it is in the system. The list includes the player's own ship. `info` also has `mounts` and `bays`, the parts that show on the hull, and is sent again after a refit.
- `sys.drones` has `set`, with the `id` and changed fields of each drone (`null` removes a field), and `gone` with IDs.
- `outposts`, beside `own`, has `set` and `gone` in the same way, for the player's outposts and colonies. Their numbers are rounded, and sent once a second in the player's system, every 5 seconds elsewhere, and at once after a command.
- `sys.shots` has `set`, with new or corrected shots, and `gone` with IDs.
- `full: true` replaces everything about the system, and all of `outposts`. It comes first, after a jump, and when the client missed a message. Fields in `own` that it leaves out stay as they were: after a jump only those that changed come.

If the server falls behind, it takes up to 5 steps between two messages so that game time keeps pace with real time.

## Error Codes
`INVALID_INPUT`, `FORBIDDEN`, `NOT_DOCKED`, `NOT_FOUND`, `INSUFFICIENT_FUNDS`, `INSUFFICIENT_ORE`, `INSUFFICIENT_FUEL`, `OUT_OF_RANGE`, `CARGO_FULL`, `GRID_INVALID`, `IN_TRANSIT`, `RATE_LIMITED`, `NOT_SAVING` (the game is paused until the database works again).

## Phase 3+ Schema Foundations
SQLite and PostgreSQL schemas already include foundational tables for Factions (`factions`, `faction_members` with RBAC bitflags, `faction_diplomacy` with `ALLY/TRUCE/NEUTRAL/ENEMY`), Orbital Siege states (`structure_sieges`), and per-system `TimeScale` (TiDi) hooks.
