# Voidwright Multiplayer Protocol v1

## Transport Overview
- **HTTP API** (JSON UTF-8, CORS configurable via `CORS_ORIGINS`)
- **WebSocket Gateway** (`/ws`, authenticated via `?token=<token>` or first-frame `auth` envelope)
- **Frame Limit:** 64 KB max per WS message; server-side token-bucket rate limiter (30/s sustained, burst 60).

## HTTP Endpoints
| Method | Path | Purpose |
| :--- | :--- | :--- |
| `GET` | `/healthz` | Liveness check (`{ ok, tickHz, uptimeSec }`) |
| `GET` | `/api/status` | Shard metadata (`shardName, worldSeed, onlinePlayers, activeSystems, tickHz, protocolVersion`) |
| `POST` | `/api/auth/guest` | `{ callsign }` → `201 { playerId, callsign, token }`. Resuming an existing guest requires its token as `Bearer`; otherwise `409` |
| `POST` | `/api/auth/register` | `{ callsign, password }` (optional `Bearer` guest upgrade) → `201 { playerId, callsign, token }` |
| `POST` | `/api/auth/login` | `{ callsign, password }` → `200 { playerId, callsign, token }` |
| `POST` | `/api/admin/credits` | `{ callsign, credits }` → `200 { callsign, credits }`. Used by the `give-credits` server command; requires a short-lived `Bearer` token signed with `AUTH_SECRET` |
| `POST` | `/api/admin/economy` | `{ days }` (1–90) → `200` economy report. Used by the `economy-report` server command; same token |
| `GET` | `/metrics` | Runtime metrics (`uptime_sec, online_players, active_systems, ledger_tx_total`) |

## WebSocket Envelope (v1)
```json
{ "v": 1, "type": "<type>", "seq": 1, "ts": 1735350000000, "payload": {} }
```

### Client → Server
- `auth`: `{ token }` (if not supplied in query string)
- `cmd`: `{ clientSeq, command: { type, ... } }` (supports Phase 0/1 `SimCommand`s + Phase 2 `MultiplayerCommand`s)
- `ping`: `{ clientTimeMs }`
- `query`: `{ topic: "market_orders" | "contracts" | "discoveries" | "bpcs", systemId }`

#### Contracts
The server verifies the work before `COMPLETE_CONTRACT` pays the escrowed reward:

| Kind | Terms | Completed when |
| :--- | :--- | :--- |
| `haul` | `resourceId`, `quantity`; target needs a public station | Assignee is docked in the target system with the cargo, which is transferred to the issuer |
| `bounty` | `quantity` drones | Paid automatically on the final kill in the target system after accepting (no `COMPLETE_CONTRACT`) |
| `chart` | target uncharted by the issuer | Assignee has charted the target; the issuer receives the chart |
| `escort` | target differs from the issuer's system | Assignee and issuer are both in the target system |

Accepting escrows `collateralCredits`, returned on completion. `CANCEL_CONTRACT` by the issuer refunds the reward and returns collateral; by the assignee it abandons the job, forfeits collateral to the issuer and reopens the contract.

#### Market Orders
Goods never move between systems by themselves. Goods bought by a buy order, or left over from a cancelled sale, wait in the order's system as `uncollected` until the owner docks at a market there and sends `COLLECT_MARKET_ORDER` (`{ orderId }`), which takes as much as fits. If the owner is already docked there, they are delivered at once. If the system no longer has a usable market, they are handed over when the owner arrives.

- `marketOrders` lists open orders in your system plus your own orders everywhere. Only the owner sees `uncollected`.
- `CANCEL_MARKET_ORDER` works from anywhere and refunds escrowed credits at once.
- `FILL_MARKET_ORDER` requires being docked at a market in that system, with hold space when buying.
- Limits: price 1 to 1,000,000,000 cr, quantity 1 to 100,000, and `P2P_TRANSFER` up to 1,000,000,000,000 cr.

#### Combat and Disconnecting
Being targeted or hit by a drone, or firing, puts a player in combat for 15 s (`snapshot.multiplayer.combatSecondsLeft`); docking or entering jump transit ends it at once. If a player's last connection closes in combat, the ship keeps its current order and stays visible and vulnerable for up to 15 s. Reconnecting takes it back over.

### Server → Client
- `welcome`: `{ protocolVersion, worldSeed, playerId, callsign, tickHz, serverTimeMs, snapshot }`
- `snapshot`: `{ tick, serverTimeMs, snapshot }` (includes `snapshot.multiplayer`)
- `event`: `{ id, category, message, ts }` (e.g., global first-chart discovery broadcast)
- `chat`: `{ id, channel, systemId, fromPlayerId, fromCallsign, text, ts }`
- `query_result`: `{ topic, data }`
- `cmd_error`: `{ clientSeq, code, message }`
- `pong`: `{ clientTimeMs, serverTimeMs }`

## Error Codes
`INVALID_INPUT`, `FORBIDDEN`, `NOT_DOCKED`, `NOT_FOUND`, `INSUFFICIENT_FUNDS`, `INSUFFICIENT_ORE`, `INSUFFICIENT_FUEL`, `OUT_OF_RANGE`, `CARGO_FULL`, `GRID_INVALID`, `IN_TRANSIT`, `RATE_LIMITED`.

## Phase 3+ Schema Foundations
SQLite and PostgreSQL schemas already include foundational tables for Factions (`factions`, `faction_members` with RBAC bitflags, `faction_diplomacy` with `ALLY/TRUCE/NEUTRAL/ENEMY`), Orbital Siege states (`structure_sieges`), and per-system `TimeScale` (TiDi) hooks.
