# Load tests

How many players fit on one server, and how to measure it again. This is step 2 of the [launch plan](launch.md#step-2-load-tests) and [issue 12](https://github.com/jackwhelan/voidwright/issues/12).

## Running them

```
cd server
go build -o /tmp/server ./cmd/voidwright-server
go run ./cmd/loadtest -server /tmp/server -players 25,50,100 -saved 2000 -colonies 3000
```

The tool makes a world of its own, starts the server on it and lets simulated pilots play. They connect as the app does, keep a copy of the world from the changes they are sent, and act on what they see. **It cannot be pointed at a running server**, so it never touches the live world. It uses SQLite, or an empty PostgreSQL database named by `DATABASE_URL`, and refuses one that has pilots.

| Flag | Meaning |
|---|---|
| `-players 25,50,100` | How many play, one step after the other |
| `-for 30s` | How long each step is measured |
| `-mix miner=30,trader=20` | Roles and shares: miner, trader, fighter, settler, traveller, idler, and viewer, who opens planets at the same moment as the others |
| `-systems 100` | How many systems they are spread over |
| `-saved`, `-colonies`, `-one-owner`, `-explored` | The old world: pilots who are away, their colonies, how many of those one pilot has, and systems somebody has been to |
| `-together` | Travellers all jump at once |
| `-same-ship` | Everyone flies the same ship |
| `-restart` | At the end, restart the server and time how long everyone takes to come back |
| `-cpus 0,1` | Processors the server may use. Run the tool itself on others, with `taskset -c 2,3` |
| `-profile file` | Where the server writes what its processor time went to, for `go tool pprof`. The server itself does this with `CPU_PROFILE=file` |
| `-dir folder` | Keeps the database and the server's log |

Every pilot owns everything and each has a few AI ships, so this is late in the game and worse than a real evening. The last lines show what was sent and which commands were refused, so that a role that is stuck is noticed. The server tells how long its updates take in `/metrics`, as `beat_ms_p50`, `beat_ms_p99` and `beat_ms_max` over the last minute.

## What was measured on 1 January 2027

On a development machine, with the server on two of its processors: 2,000 pilots away with 3,000 colonies and 12,000 AI ships, 500 stations, and 100 players in the [mix](launch.md#the-tool). **These two processors are not the live server's**, so the run on a rented server still has to confirm the numbers.

| Measure | Target | Before | Now |
|---|---|---|---|
| Updates a second, for the player with the fewest | 19 | **3.8** | 20 |
| Gap between updates, 95% and 99% | 100 and 200 ms | 383 and 486 ms | 66 and 83 ms |
| Working out one update, middle | 50 ms | over 180 ms at 100 players | 25 ms |
| Game clock behind | 1% | 11% | 0.1% |
| Traffic for each player | 50 KB/s | 34 KB/s, at a fifth of the updates | 8 KB/s |
| Ledger entries | - | 129,000 an hour | 27,000 an hour |
| Everyone back after a restart | 60 s | 5 s | 5 s |

What had made it slow, and what changed:

1. **Relay links were sent as every pair of relays that reach each other**, 800 KB for each player with 500 relays, and compared four times a second. The server now sends each relay and its reach, and the client pairs them up.
2. **Every AI ship was looked at once for each system with a player in it.** It is now one look for all of them.
3. **Everyone was saved in the same step** every three seconds, a hitch of 0.1 to 0.15 s. Pilots now take turns, at most eight in a step.
4. **A market's whole order list went to everyone in its system** whenever one order changed. The exchange that replaced it sends the 5 best offers of each good, and a pilot's own orders, and takes under 3% of the server's time.
5. **After a jump, all of a player's own data came again.** The client kept it all along, so only changes come.
6. **Each shot of a mining laser was two ledger rows.** What a pilot mines is now added up for a minute.

The other runs, all after the changes:

| Run | Updates a second | Gap, 99% | Traffic |
|---|---|---|---|
| Each role alone, 100 players | 19.8 to 20 | 76 to 91 ms | 5 to 15 KB/s, and 32 for idlers who chat all the time |
| The mix in one system, 100 players | 20 | 83 ms | 12 KB/s |
| 100 jump at the same moment, every 20 s | 20 | 100 ms | 8 KB/s |
| 25 open the same big planet at once | 20 | 76 ms | 3 KB/s |
| 50 fighters in one system, mixed ships or the same one | 20 | 91 and 72 ms | 22 and 23 KB/s |
| 20,000 colonies, 100 of one pilot, 100 players | 20 | 80 ms | 10 KB/s |

**Steady play** was measured in windows of 5 minutes with 100 players, after the exchange had been built. Over the first 20 minutes the server kept to 20 updates a second and its memory stayed between 439 and 444 MB. The database grew by 11 to 17 MB an hour. A run of several hours is still to do on the rented server.

**The longest step misses its target.** With 20,000 colonies the middle update takes 29 ms, but one in a hundred takes 59 ms and some in the first seconds after a start take longer. Players don't notice: the longest gap any of them had was 114 ms.

**The breaking point** is a little over 200 players: 200 get 19.2 updates a second, 250 get 16.3 and 300 get 13.7. Nobody loses the connection, the game only gets slower. 70% of that is **140 for `MAX_PLAYERS`**, until the rented server gives its own number.

If more must fit, more than half of the time goes into turning what each pilot is sent into JSON. About 45 fields of the ship are encoded for each player in each update, changed or not. That is where to start.

## Not done yet

- The final run on a rented server like the live one, which Jack arranges, with PostgreSQL on the same machine, and several hours of steady play.
- Capital ships, strongholds and raids, runs 10 to 12 of the plan.
- Adding up old ledger entries by day. At 27,000 entries an hour with 100 players, a ledger row takes about 120 bytes with its indexes, so 6 MB an hour. With 30 players online on average that is about 17 GB a year. Decide once the size of the live server's disk is known.
