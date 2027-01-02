# Voidwright Deployment Guide

Voidwright ships in three modes from the same repository:

1. **Website** — static files, playable solo with no server.
2. **Persistent Multiplayer Shard (Go 1.24 Server + Docker Compose)** — optional authoritative MMO backend with PostgreSQL (Compose) or SQLite (standalone binary).
3. **Native Mobile Packaging (Capacitor iOS / Android)** — wraps `./dist` using `capacitor.config.json`.

---

## 1. Website

`npm run build` puts the website in `./dist`. Any web server can host it as static files, over HTTPS.

The build also compiles the server's rules for the browser, for [solo](plans/one-engine.md). It needs Go, or Docker where Go is missing. Without either, it prints a warning, and the website has **no offline play**: choosing it only shows a message. Set `SOLO_RULES=required` to make it fail instead.

- It opens on the main menu, where players sign in to a server or play offline. Solo games save in the player's browser.
- Add `?server=wss://shard.example.com/ws` to the address to fill in the server. Without it, the menu offers `wss://voidwright.jackwhelan.dev/ws`, unless you build with `VITE_SERVER_URL`.
- A site on HTTPS can only connect to a `wss://` server.

https://voidwright.jackwhelan.dev is served by the same machine as the game server: Caddy sends `/ws`, `/healthz`, `/api/status` and `/api/auth/*` to port `8080`, serves `dist` for everything else, and redirects `/` to the address with this server filled in. Running `voidwright-update` on that machine updates both, and goes back if the new version [does not work](#updating).

---

## 2. Authoritative Go Server (Docker Compose)

1. Copy `.env.example` to `.env`, generate a secret and set it as `AUTH_SECRET`:
   ```bash
   cp .env.example .env
   openssl rand -hex 32
   ```
   The server refuses to start without one. Anyone who knows it can log in as any player, so keep it private.
   Changing it logs everyone out: registered players can log back in, but **guests lose access to their characters**.
2. Make another secret with `openssl rand -hex 24` and set it as `POSTGRES_PASSWORD`. The database takes it when it is first created. To change it later, see [below](#changing-the-database-password).
   Then start the server and PostgreSQL (data lives in the `pgdata` volume):
   ```bash
   docker compose up --build -d
   ```
3. Verify health:
   ```bash
   curl http://localhost:8080/healthz
   curl http://localhost:8080/api/status
   ```
4. Port `8080` is only open to the machine itself, so that players have to come through the web server, and `/metrics` and the operator's addresses stay private. If your web server runs in a container of its own or on another machine, change `127.0.0.1` in the `ports` of `docker-compose.yml` to an address it can reach. Terminate TLS in front of port `8080` (Caddy, Nginx, or Cloudflare Tunnel) so WebSocket clients can connect via `wss://your-domain/ws`.
   - Ensure the reverse proxy forwards `Upgrade` and `Connection: upgrade` headers for `/ws`.
   - Set `CORS_ORIGINS` to your website's address (e.g. `https://voidwright.jackwhelan.dev`) in production.

### Updating

Existing data is kept. This gets the latest code, builds the server and the website, and starts them:
```bash
scripts/voidwright-update.sh
```
**It goes back by itself.** If the new server does not answer well at `/healthz` within 2 minutes, the script shows its last messages, and starts the version from before again, with its website. Nothing on the running server changes while it builds, so a build that fails does no harm. It needs Node, npm, curl and Go or Docker, and builds the website into `dist`.

**Install the newest app first.** The server refuses apps and websites older than `oldestClient` in `server/internal/net/server.go`, and shows them **Update the game**. Since 2 January 2027 that is every app from before this rule. The script updates the website along with the server, and a new app still plays on the server from before. `/api/status` shows `oldestClient`, so you can check what a running server accepts.

If an update redraws the galaxy, the new server refuses to start until you [start a new world](#starting-a-new-world), and the script goes back as well. Follow the steps there instead.

To run it from anywhere as `voidwright-update`, link it once. If you have a script with that name already, read it first, keep a copy, and check that it does nothing that this one leaves out:
```bash
sudo ln -sf "$PWD/scripts/voidwright-update.sh" /usr/local/bin/voidwright-update
```

**Going back to an earlier version by hand:** back up first. Since 31 December 2026 outposts, colonies and explored ground have a table of their own, `player_parts`. An earlier server does not read it, so players seem to have lost them until you update again.

### Changing the Database Password

The server refuses to start with `voidwright_dev_pw`, the password this repository used to suggest, because everyone can read it. Nothing is lost by changing it, and players are away for a minute. Run this in the folder of the repository:

1. Make a new password:
   ```bash
   openssl rand -hex 24
   ```
2. Open `.env` and put it after `POSTGRES_PASSWORD=`. Add that line if it is missing, and never share it.
3. Tell the database. This reads the password from `.env`, so that it does not stay in your shell's history:
   ```bash
   sed -n "s/^POSTGRES_PASSWORD=\(.*\)$/ALTER USER voidwright PASSWORD '\1';/p" .env | docker compose exec -T postgres psql -U voidwright -d voidwright
   ```
   It answers `ALTER ROLE`.
4. Restart the server at once, as it still has the old password:
   ```bash
   docker compose up -d
   ```

To run a server for development with the old password, set `DEVELOPMENT=1`.

### How Many Can Play

`MAX_PLAYERS` in `.env` is how many pilots can be online at once, 140 if you leave it out. That is 70% of what a development machine [could carry](plans/load-tests.md). `0` is no limit. After a change, run `docker compose up -d`. Whoever was online in the last 5 minutes still gets in when the server is full, and nobody can make a new pilot until there is room.

### Alerts

The server can write to a private Discord channel when something is wrong. Set it up once:

1. In Discord, make a server of your own, and a private channel in it. On your phone, turn on notifications for that channel.
2. On a computer, open **Server Settings → Integrations → Create Webhook**. Choose the channel, then press **Copy Webhook URL**.
3. On the server's machine, open `.env` and add the address after `ALERT_URL=`. **Treat it like a password:** anyone who has it can write in your channel. Never put it in the repository or a chat.
4. Restart the server and send a test message:
   ```bash
   docker compose up -d
   docker compose exec voidwright-server /app/voidwright-server test-alert
   ```

If the address ever leaks, delete the webhook in Discord and make a new one.

| Message | Sent when |
| :--- | :--- |
| The game cannot save | Saves have failed for a minute. Nothing is lost while the server keeps running, so repair the database first and don't restart |
| The database refuses part of a trade | At once. Nothing more is saved until it is settled: see [what to do](#when-the-database-fails) |
| The database refused changes | At most one an hour |
| The game has frozen | Players got no update for 10 seconds |
| The game is running slowly | Under three quarters of the usual updates a second, for 2 minutes |
| The disk is more than 80% full | At once |
| Reports are waiting | Players [reported](#reports-bans-and-names) something. At most one every 5 minutes. It says how many, never who or what |
| Players reported danger to someone | At once, and again every 12 hours until you deal with it. This is for danger and harm to children |
| Waiting for over 48 hours | Another report is that old. Again each day until you deal with it |
| Voidwright is running again | At every start. It says whether the server was stopped or went down by itself |

Each problem gives one message when it starts and one when it is over. Messages never hold anything about players.

**A server that is down cannot tell you so.** For that, have an outside service open `https://your-domain/healthz` every few minutes. [UptimeRobot](https://uptimerobot.com/pricing/) does so for free, every 5 minutes. `/healthz` answers with status `503` and the reason while the game is frozen or cannot save.

### Phone notifications

The phone app [warns players](plans/notifications.md) by itself. With a Firebase project, the server sends the warnings of the online game instead, so they stay right when somebody also plays on another device, and players hear of sold offers and finished contracts. Firebase Cloud Messaging is free and needs no payment method. Without it everything else works.

The official app's project exists, so start at step 3 for it. Steps 1 and 2 are for an app of your own.

1. Open the [Firebase console](https://console.firebase.google.com/), create a project, and turn Google Analytics off when asked. Stay on the free Spark plan.
2. In the project, add an Android app with the package name `com.voidwright.app`. Download `google-services.json` and skip the other steps. The file goes into `android/app/` in the repository, and the next build of the app can then receive messages. [It is not a secret](https://firebase.google.com/docs/android/google-services-plugin-and-file.md).
3. Open **Project settings → Service accounts** and press **Generate new private key**. **Treat this file like a password:** anyone who has it can write to your players. Never put it in the repository or a chat.
4. Turn the file into one line, and add that line after `PUSH_KEY=` in `.env` on the server's machine. Then delete the file.
   ```bash
   base64 -w0 the-key.json
   ```
5. Restart with `docker compose up -d`. In the new app, sign in online, turn notifications on in the settings and press **Send me one now**.

If something is wrong, the server's log says so, in a line with `PUSH_KEY` or `Firebase`. If the key ever leaks, delete it in the [Google Cloud console](https://console.cloud.google.com/iam-admin/serviceaccounts) and make a new one.

### Starting a New World

**This deletes every account, ship, station and colony, for good.** It is needed when an update changes the galaxy map, as the systems have moved. Until then the server logs "this world was made on another version of the galaxy map" and stops, without touching the data.

1. Stop the server, so that it cannot save its players again. The database keeps running:
   ```bash
   docker compose stop voidwright-server
   ```
2. Make a backup, and check that the file is not empty:
   ```bash
   docker compose exec -T postgres pg_dump -U voidwright voidwright > voidwright-before-new-world.sql
   ls -lh voidwright-before-new-world.sql
   ```
3. Build the new version and clear the world:
   ```bash
   docker compose build voidwright-server
   docker compose run --rm voidwright-server new-world yes
   ```
4. Start it again:
   ```bash
   docker compose up -d
   ```

Without Docker, stop the server, copy the SQLite file and run `voidwright-server new-world yes` with the same `DB_DRIVER`, `DB_PATH` and `DATABASE_URL` as the server.

Players sign up again. Solo games start again too, and the device keeps a copy of the old save.

### Giving Players Credits

Run this on the server's machine while it is up. It works whether or not the player is online, and callsigns ignore case:
```bash
docker compose exec voidwright-server /app/voidwright-server give-credits <callsign> <amount>
```
Without Docker, run `voidwright-server give-credits <callsign> <amount>` with the same `AUTH_SECRET` and `PORT` as the server. Grants are recorded in the ledger as `admin_grant`.

### When the Database Fails

What each command changes is saved together or not at all, so a crash never keeps half of a trade. While the database is down the game goes on, and the server keeps trying to save. Restart the database and everything that waited is saved in order.

**If the database works but refuses part of a trade**, the server saves nothing more, because saving the rest would leave somebody without what they paid for. You get a message on Discord, and `saves_refused` is `true`. This should never happen, so there is a bug to find:

1. Look for "the database refuses part of a trade" in the log. It says what was refused and why. Keep a copy of the log.
2. If the cause is in the database, repair it. The server tries again every few seconds, and then saves everything that waited.
3. If not, restart the server. The game goes back to the moment before that trade, and everything since is gone for everyone, so the sooner the better.

Other changes that the database refuses, such as a chat message, are given up, and the rest is saved.

Don't restart the game server while the database is down: what waits is only in its memory. If more than 4,096 changes wait, the game pauses until saving works again.

`/metrics` shows how it goes:

| Name | Meaning |
|---|---|
| `saves_waiting` | Changes not saved yet. Normally close to 0. |
| `saves_failing` | `true` while the database does not take them. The log says why. |
| `saves_refused` | `true` while the database works but refuses part of a trade, and everything after it waits. |
| `saves_lost` | Changes the database refused although it took others, since the server started. Should stay 0. Look for "gave up saving a change" in the log. |

### Giving Players Items

Give goods, a module or a ship by its ID. Leave out the quantity for one:
```bash
docker compose exec voidwright-server /app/voidwright-server give-item <callsign> <item> [quantity]
```
Goods go into the hold, and what does not fit goes to the player's warehouse at Cradle Prime. A player can own only one of each module and ship, and fits them at a market or shipyard as usual.

List every ID, or search for one. This works at any time:
```bash
docker compose exec voidwright-server /app/voidwright-server list-items [search]
```

Every item ID:

| Goods | ID |
|---|---|
| Aegis Crate | `packed_aegis` |
| Aether Lattice | `lattice` |
| Aetherite Alloy | `aetherite` |
| Alloy Armour II Crate | `packed_armour_t2` |
| Auger Crate | `packed_auger` |
| Bulwark Armour III Crate | `packed_armour_t3` |
| Carbon | `carbon` |
| Cargo Rack I Crate | `packed_hold_t1` |
| Chronite | `chronite` |
| Circuitry | `circuitry` |
| Cobalt | `cobalt` |
| Combat Data | `data_combat` |
| Consumer Goods | `consumer_goods` |
| Coolant | `coolant` |
| Cryo-Pressurized Tank II Crate | `packed_tank_t2` |
| Deuterium Ice | `deuterium` |
| Expanded Hold II Crate | `packed_hold_t2` |
| Ferrite Ore | `ferrite` |
| Ferrite Plate | `plate` |
| Focused Lance II Crate | `packed_lance_t2` |
| Folded Hold III Crate | `packed_hold_t3` |
| Food | `food` |
| Freighter Crate | `packed_freighter` |
| Fusion Core | `fusion_core` |
| Fusion Thrusters II Crate | `packed_thrusters_t2` |
| Grav Coil | `grav_coil` |
| Grav Thrusters III Crate | `packed_thrusters_t3` |
| Grav-Null Matrix III Crate | `packed_shield_t3` |
| Graviton Array II Crate | `packed_scanner_t2` |
| Halberd Crate | `packed_halberd` |
| Heavy Frame | `heavy_frame` |
| Heavy Armour Crate | `packed_armour_h` |
| Heavy Booster Crate | `packed_booster_h` |
| Heavy Fold Drive Crate | `packed_drive_h` |
| Heavy Grav Shield Crate | `packed_shield_h` |
| Heavy Hold Crate | `packed_hold_h` |
| Heavy Tank Crate | `packed_tank_h` |
| Lance Battery Crate | `packed_lance_h` |
| Seeker Battery Crate | `packed_missiles_h` |
| Siege Battery Crate | `packed_railgun_h` |
| Storm Battery Crate | `packed_autocannon_h` |
| Helion-3 Isotope | `helion3` |
| Hive Core | `hive_core` |
| Biosample | `biosample` |
| Hive Lance IV Crate | `packed_lance_t4` |
| Hull Frame | `hull_frame` |
| Industrial Data | `data_industrial` |
| Iridium | `iridium` |
| Keel Section | `keel_section` |
| Kestrel Crate | `packed_kestrel` |
| Lattice Booster III Crate | `packed_booster_t3` |
| Life Support | `life_support` |
| Luxuries | `luxuries` |
| Main Reactor | `main_reactor` |
| Armour Belt | `armour_belt` |
| Maintenance Parts | `maintenance_parts` |
| Mass Driver III Crate | `packed_railgun_t3` |
| Medicine | `medicine` |
| Meridian Crate | `packed_meridian` |
| Neutronium | `neutronium` |
| Neutronium Ward Crate | `packed_ward_t3` |
| Optical Glass | `glass` |
| Particle Lance III Crate | `packed_weapon_t3` |
| Phase-Slip Drive II Crate | `packed_drive_t2` |
| Plasma Extractor II Crate | `packed_mining_t2` |
| Plate Armour I Crate | `packed_armour_t1` |
| Power Unit | `power_unit` |
| Precursor Data | `data_precursor` |
| Precursor Relic | `relic` |
| Rad-Hardened Aegis II Crate | `packed_shield_t2` |
| Rail-Pulse Turret II Crate | `packed_weapon_t2` |
| Reactor Cell | `reactor_cell` |
| Resonance Siphon III Crate | `packed_mining_t3` |
| Seeker Rack II Crate | `packed_missiles_t2` |
| Shield Booster I Crate | `packed_booster_t1` |
| Shield Booster II Crate | `packed_booster_t2` |
| Side Thrusters I Crate | `packed_thrusters_t1` |
| Silicate Crystal | `silicate` |
| Storm Autocannon III Crate | `packed_autocannon_t3` |
| Survey Data | `data` |
| Swarm Rack III Crate | `packed_missiles_t3` |
| Thorium | `thorium` |
| Titan Alloy | `alloy` |
| Titanite | `titanite` |
| Twin Autocannon II Crate | `packed_autocannon_t2` |
| Void Interferometer III Crate | `packed_scanner_t3` |
| Void-Fold Capacitor III Crate | `packed_drive_t3` |
| Voidglass | `voidglass` |
| Voidglass Ward Crate | `packed_ward_t2` |
| Zero-Boil Deep Reservoir III Crate | `packed_tank_t3` |

| Modules | ID |
|---|---|
| Alloy Armour II | `armour_t2` |
| Bulwark Armour III | `armour_t3` |
| Cargo Rack I | `hold_t1` |
| Coil Railgun I | `railgun_t1` |
| Cryo-Pressurized Tank II | `tank_t2` |
| Cutting Lance I | `lance_t1` |
| Dart Rack I | `missiles_t1` |
| Expanded Hold II | `hold_t2` |
| Focused Lance II | `lance_t2` |
| Folded Hold III | `hold_t3` |
| Fusion Thrusters II | `thrusters_t2` |
| Grav Thrusters III | `thrusters_t3` |
| Grav-Null Matrix III | `shield_t3` |
| Graviton Array II | `scanner_t2` |
| Hive Autocannon IV | `autocannon_t4` |
| Hive Driver IV | `railgun_t4` |
| Hive Fold Drive IV | `drive_t4` |
| Hive Lance IV | `lance_t4` |
| Hive Lattice IV | `shield_t4` |
| Hive Rack IV | `missiles_t4` |
| Hive Siphon IV | `mining_t4` |
| Kinetic Deflector I | `shield_t1` |
| Lattice Booster III | `booster_t3` |
| Mass Driver III | `railgun_t3` |
| Neutronium Ward | `ward_t3` |
| Particle Lance III | `weapon_t3` |
| PD Autocannon I | `weapon_t1` |
| Phase-Slip Drive II | `drive_t2` |
| Plasma Extractor II | `mining_t2` |
| Plate Armour I | `armour_t1` |
| Pulse Jump Coil I | `drive_t1` |
| Rad-Hardened Aegis II | `shield_t2` |
| Rail-Pulse Turret II | `weapon_t2` |
| Resonance Siphon III | `mining_t3` |
| Seeker Rack II | `missiles_t2` |
| Shield Booster I | `booster_t1` |
| Shield Booster II | `booster_t2` |
| Short-Band Array I | `scanner_t1` |
| Side Thrusters I | `thrusters_t1` |
| Standard Fuel Cell I | `tank_t1` |
| Storm Autocannon III | `autocannon_t3` |
| Swarm Rack III | `missiles_t3` |
| Thermal Bore Laser I | `mining_t1` |
| Twin Autocannon II | `autocannon_t2` |
| Void Interferometer III | `scanner_t3` |
| Void-Fold Capacitor III | `drive_t3` |
| Voidglass Ward | `ward_t2` |
| Zero-Boil Deep Reservoir III | `tank_t3` |
| Heavy Armour | `armour_h` |
| Heavy Booster | `booster_h` |
| Heavy Fold Drive | `drive_h` |
| Heavy Grav Shield | `shield_h` |
| Heavy Hold | `hold_h` |
| Heavy Tank | `tank_h` |
| Lance Battery | `lance_h` |
| Seeker Battery | `missiles_h` |
| Siege Battery | `railgun_h` |
| Storm Battery | `autocannon_h` |

| Ships | ID |
|---|---|
| Aegis | `aegis` |
| Auger | `auger` |
| Caravan | `caravan` |
| Monolith | `monolith` |
| Haven | `haven` |
| Freighter | `freighter` |
| Halberd | `halberd` |
| Kestrel | `kestrel` |
| Leviathan | `leviathan` |
| Meridian | `meridian` |
| Rampart | `rampart` |
| Vesper Mk.I | `vesper` |

### Testing Travel

Both are saved with the player and stay on until you turn them off with `off`. The player needs a game version that knows them, so update the website and app too.

Show a player the whole map, as if they had charted every system. What they chart themselves still counts, and is all they see once you turn it off:
```bash
docker compose exec voidwright-server /app/voidwright-server reveal-map <callsign> [on|off]
```

Let a player jump to any system on their map at once, however far, without fuel or tolls:
```bash
docker compose exec voidwright-server /app/voidwright-server instant-jump <callsign> [on|off]
```

### Comets and Supernovas

They come by themselves, about one a month, and only while a pilot is online. See what goes on, or step in:
```bash
docker compose exec voidwright-server /app/voidwright-server sky [start comet|start nova|stop|pause|resume]
```

`stop` ends an event as if it had never come, and `pause` keeps new ones away until `resume`. A supernova destroys places that players have within 15 light years and did not shield, a week after it began. So don't start one that players can't be told of.

### Reports, Bans and Names

Players are promised an answer within 72 hours, and danger or harm to a child first. With [alerts](#alerts) set up, a message tells you when reports are waiting, and again once one is 48 hours old. **Look at reports of danger as soon as you hear of them.** The law gives no number of hours, but expects you to act quickly once you know.

Until you look, the game hides a chat message that one pilot reported as danger, or three pilots for anything else. Guests don't count. A pilot with three hidden messages, reported by two others, can't write for up to 72 hours. `close-report` shows a message again, and `remove-chat` takes it away for good. Names are not hidden by themselves. If you will be away for longer than 72 hours, close chat with `chat off` first.

See what is open, danger first and then newest first, with the command that deals with each:
```bash
docker compose exec voidwright-server /app/voidwright-server reports
```
`reports all` shows everything from the last 30 days. The other commands work the same way:

| Command | What it does |
| :--- | :--- |
| `close-report <report>` | Nothing was wrong. It also closes the other reports about the same thing |
| `remove-chat <message>` | Takes a message away from everyone |
| `rename-station <station> [name]` | A plain name, or the one you give |
| `rename-contract <contract>` | A plain title, such as "SUPPLY Contract". Haul jobs always have one |
| `rename-pilot <callsign>` | They become `Pilot-` and a number, and may choose another callsign once. Until then, the old one still signs them in |
| `mute <callsign> <hours\|off>` | Keeps a pilot out of chat, for up to 8,760 hours (a year) |
| `ban <callsign> <hours\|forever\|off> [reason]` | Keeps a pilot out of the game. **They see the reason**, which can be 60 characters long |
| `chat <on\|off>` | Opens or closes chat for everyone, such as for a night when nobody can answer. They can still read it |

**Say why:** add `because` and a reason to `remove-chat`, `mute` or any of the three renames, such as `remove-chat chat-12 because it insults someone`. The player reads it in Comms, with what was removed. Without a reason, they only read that it broke the rules. EU law asks for a clear reason, so give one.

**Those who reported it hear what came of it:** that you took it away, or, after `close-report`, that you left it as it is. They are not told about a mute or ban.

Removing or renaming something also closes the reports about it. Reports keep a copy of the text for 30 days.

Suggested steps, as the [rules](https://voidwright.jackwhelan.dev/rules.html) tell players: take the text away, then mute for a day (24), then for a week (168), then ban. Ban at once for threats, hate, and anything sexual about children. **Before you delete anything that may involve harm to a child, save the output of `reports` and tell the authorities.**

The game is run from Ireland, so the police to tell are the **Gardaí**:

- **If someone is in danger now,** call 999 or 112.
- **A threat to someone's life or safety** must be reported [as soon as possible](https://cnam.ie/?p=334) under the EU's Digital Services Act.
- **Information about a crime against a child** must go to the Gardaí [as soon as you can](https://revisedacts.lawreform.ie/eli/2012/act/24/section/2/revised/en/html). Not telling them can itself be a crime. Child abuse material can also be reported at [hotline.ie](https://hotline.ie/report).
- **An order to remove terrorist content** from an EU authority must be carried out [within one hour](https://www.techagainstterrorism.org/hubfs/TCO-Guide.pdf), by services of any size. Before a first order, the authority should tell you how it works at least 12 hours ahead. If you could not act in time, tell the authority why without delay.
- **Child abuse content with a link to the UK**, such as where it was sent from, must also go to the UK's [National Crime Agency](https://www.ofcom.org.uk/online-safety/illegal-and-harmful-content/duty-to-report-child-sexual-exploitation-and-abuse-csea-content-know-the-rules-and-how-to-comply). You register on its reporting portal before your first report, not before launch.

Keep what you reported somewhere safe, because the game deletes its own copy after 30 days.

A ban is for the pilot, not the person: the game knows no email or real name, so someone banned can start again with a new pilot. Ban that one too, or close chat for a while if it goes on.

**The word filter** refuses bad words and links in chat, and bad words in callsigns, station names and contract titles. It also refuses phone numbers, email addresses and invitations to other apps, because children play too. That part has no setting. Its list of words is in the server. Add your own words, or allow some, in `.env`, with commas between them, then restart. A word with stars around it, such as `*word*`, is also refused inside other words:
```bash
BLOCKED_WORDS=
ALLOWED_WORDS=
```

### Rules and Privacy Policy

`rules.html` and `privacy.html` are pages of the website. What both share is in `legal.json`: the public contact address, the date, and whether they are still drafts. Build the website again after a change.

Players accept the rules before they write or name anything. To ask everyone again after a change that matters, raise `conductVersion` in `server/internal/catalog/data/rules.json`, and update the server, website and app together.

### Giving Someone Their Data

Players press **Download my data** in settings. For someone who asks you instead, or asks whether others reported them, first make sure the pilot is theirs. Then:
```bash
docker compose exec -T voidwright-server /app/voidwright-server export-player <callsign> > data.json
```
Read the file before you send it, and take out anything that names or points to another person. `reportsAboutYou` lists reports about them, never who made them. Answer within a month.

### Deleting an Account

Players do this themselves, in the game's settings or at `/delete-account.html` on the website. For someone who asks you instead, such as a guest who lost their device, first make sure the pilot is theirs. **This erases them for good:**
```bash
docker compose exec voidwright-server /app/voidwright-server delete-account <callsign> yes
```
The [wiki](wiki/multiplayer.md#deleting-your-account) lists what is erased and what stays. The ledger keeps the amounts under `player:deleted`. Database backups made before still hold the account, so delete old ones, and delete the account again if you ever restore one.

### Checking the Economy

See where credits came from and went, by day and by reason, on the running server (last 7 days unless you give another number, up to 90):
```bash
docker compose exec voidwright-server /app/voidwright-server economy-report
```

It also lists pilots who sent others more than half of what they earned in the last 7 days. That can be a friend helping out, or someone who feeds one pilot from many accounts. And it counts the colonies in the Core and Frontier, where new pilots need room.

The exchange buys a limited amount from each player. Once a day the server lowers or raises that limit, between 50% and 200% of normal, to keep the credits per active player steady. The report above shows where it stands. Credits you give with `give-credits` do not count as growth. To fix the limit yourself, or hand it back to the server:
```bash
docker compose exec voidwright-server /app/voidwright-server exchange-allowance 80
docker compose exec voidwright-server /app/voidwright-server exchange-allowance auto
```

Test the game's prices and costs with scripted players. This never touches the live game or its database. It runs 3, 20 and 50 players for 30 days, which takes a few minutes and up to three CPU cores, so prefer your own machine over a busy server:
```bash
docker compose exec voidwright-server /app/voidwright-server simulate-economy
```
Add a player count and a number of days for one quicker run, such as `simulate-economy 20 14`. With 56 days or more, it also shows growth over 28 days, which is the number to judge by. End with `stop`, as in `simulate-economy 10 90 stop`, to have one player in five stop spending. With `monuments` instead, they buy only monuments. Add `no-wards` to leave out wards, or `no-ports` to leave out Spaceports.

`simulate-plans` tests the prices planned in `docs/plans/`, which the game does not have yet. See [its page](plans/simulator.md).

### Without Docker

The server stores data in SQLite unless told otherwise:

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `AUTH_SECRET` | none, required | Signs login tokens (16+ characters). It also decides what lies on every planet and where the very rare ores are, so changing it signs everyone out, moves those ores and redraws the ground under existing colonies. |
| `DB_DRIVER` | `sqlite` | `sqlite` or `postgres` |
| `DB_PATH` | `./voidwright.db` | SQLite file |
| `CPU_PROFILE` | none | File for a profile of the processor time, written when the server stops. For [load tests](plans/load-tests.md) |
| `DATABASE_URL` | none | Required with `DB_DRIVER=postgres` |
| `DEVELOPMENT` | none | `1` allows the published database password |
| `MAX_PLAYERS` | `140` | [How many](#how-many-can-play) can be online at once. `0` is no limit |
| `ALERT_URL` | none | The secret address of a Discord channel, for [alerts](#alerts) |
| `BLOCKED_WORDS`, `ALLOWED_WORDS` | none | Your changes to the [word filter](#reports-bans-and-names) |

```bash
cd server
AUTH_SECRET=$(openssl rand -hex 32) go run ./cmd/voidwright-server
```
Reuse the same secret between runs to keep players logged in.

### Tests

Tests use SQLite. Set `TEST_DATABASE_URL` to run the same tests on PostgreSQL; each test gets its own temporary schema. CI runs both.
```bash
cd server
go vet ./...
go test -race ./...
TEST_DATABASE_URL='postgres://user:password@127.0.0.1:5432/postgres?sslmode=disable' go test -race ./...
```

---

## 3. Android App

The app is the same client in a native shell ([Capacitor](https://capacitorjs.com)), in `android/`. It opens on the same main menu, for `wss://voidwright.jackwhelan.dev/ws`, or plays offline. It needs Android 8 or newer.

`.github/workflows/android.yml` builds it on every change to the client and starts it on an emulator. On `main` it also publishes `voidwright.apk` as a GitHub release, once the signing key below exists. The newest version is always at:

https://github.com/jackwhelan/voidwright/releases/latest/download/voidwright.apk

Update the server whenever a new app is published, so both understand the same commands. If the server's `oldestClient` was raised, publish the app first and [then update the server](#updating). The app tells players when a newer version is out.

### Signing Key

Android only installs an update signed with the same key as the version it replaces. **Keep the key and its password safe: without them, players have to uninstall the app before they can install a new version.** Anyone who has them can publish updates that look like yours.

Make the key once, on any Linux machine:
```bash
mkdir -m 700 ~/app-key && cd ~/app-key
openssl rand -hex 16 > password.txt
openssl req -x509 -newkey rsa:2048 -nodes -days 10000 -subj "/CN=Voidwright" -keyout key.pem -out cert.pem
openssl pkcs12 -export -inkey key.pem -in cert.pem -name voidwright -passout file:password.txt -out voidwright.p12
```
On GitHub, open Settings → Secrets and variables → Actions, and add two repository secrets:

| Name | Value |
| :--- | :--- |
| `ANDROID_KEYSTORE` | Output of `base64 -w0 voidwright.p12` |
| `ANDROID_KEYSTORE_PASSWORD` | Contents of `password.txt` |

Then copy `voidwright.p12` and `password.txt` somewhere safe and delete the folder.

### Building It Yourself

This needs the Android SDK and Java 21. The result is a debug app for testing:
```bash
npm ci
npm run android
cd android && ./gradlew assembleDebug
```
Set `VITE_SERVER_URL` during `npm run android` to use another server.

### iPhone

Not built yet. It needs a Mac to build and a paid Apple developer account to share. Until then, iPhone players can open the website and use Share → Add to Home Screen.
