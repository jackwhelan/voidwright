# Voidwright — Technical Architecture & MVP-to-MMO Roadmap

> [!NOTE]
> This blueprint translates Voidwright's locked-in design pillars into a buildable, horizontally scalable architecture—engineered so you can ship a fun **playable solo vertical slice** first without painting yourself into a rewrite corner when transitioning to a **single persistent MMO universe**.

---

## 1. Design Summary & Built-In Engineering Superpowers

Your design choices accidentally (or brilliantly!) solve three of the hardest technical bottlenecks in space MMOs:

| Locked-In Design Pillar | Architectural Advantage |
| :--- | :--- |
| **Command / autopilot-first flight** (with optional manual override) | Eliminates 60–128 Hz twitch-shooter netcode. A server-authoritative **10–20 Hz tactical simulation tick** comfortably handles massive fleet battles and automated ships per CPU core. |
| **Star-Cluster Archipelago** separated by **Void Gulfs** | Creates natural **spatial sharding boundaries**. Each Star System runs as an isolated simulation worker; crossing a Void Gulf or Jump Relay provides a clean, natural server handoff point. |
| **Infinite procedural universe** + **Stylized tactical visuals** | Deterministic generation costs **zero storage** until a system is explored or modified (sparse delta persistence), while clean vector/low-poly rendering keeps client memory small and seamless local-to-galactic zooming crisp. |
| **Progression split** (Chassis+Slots for small ships; Modular Grids for capitals & stations) | Keeps 90% of moving entities (scouts, haulers, fighters, drones) lightweight, reserving heavier structural-graph physics for capital ships, Jump Relays, and orbital fortresses. |
| **Physical locality economy** + **Distance-scaled insurance & wrecks** | Enforces strong resource sinks and localizes market load per hub rather than bottlenecking a single global auction table. |

---

## 2. High-Level MMO Architecture

Even during early single-player development, structure the game around a **clean Client ↔ Server boundary** (running the server locally in-process for Phase 0–1). When you move to multiplayer, the architecture scales horizontally like this:

```mermaid
flowchart TD
    Client["Game Client (Tactical Renderer + Seamless Zoom + Interpolation)"]
    Gateway["Edge Gateway (WebSocket / QUIC + Auth + Routing)"]

    subgraph SimTier["Horizontally Scaled Simulation Tier"]
        SysA["System Worker: Core Star A (10-20 Hz Active Tick)"]
        SysB["System Worker: Frontier Star B (10-20 Hz Active Tick)"]
        Macro["Background Macro Simulator (Unobserved Colonies & Automated Haulers)"]
    end

    Bus["Message Bus (NATS / Redis Streams: Handoffs, Alerts, Market Events)"]

    subgraph CoreServices["Stateful Domain Services"]
        Econ["Economy & Ledger Service (Double-Entry ACID + Local Markets + Contracts)"]
        Factions["Faction & Siege Service (Diplomacy, RBAC Vaults, Relay Tolls, Raid Windows)"]
        Carto["Universe & Cartography Service (Seeded Generator + Sparse Delta Store)"]
    end

    DB[("PostgreSQL (Ledger, Factions, Sparse Deltas)")]
    Cache[("Redis (Sessions, Diplomacy Bitmasks, Hot Market Cache)")]

    Client <--> Gateway
    Gateway <--> SysA
    Gateway <--> SysB
    SysA <--> Bus
    SysB <--> Bus
    Macro <--> Bus
    Bus <--> Econ
    Bus <--> Factions
    Bus <--> Carto
    Econ <--> DB
    Factions <--> DB
    Carto <--> DB
    Factions <--> Cache
    Econ <--> Cache
```

### Core Separation of Concerns
* **Client (Thin Presentation):** Sends player *intent* (`OrbitTarget`, `ActivateModule`, `PlotJump`, `PlaceBlock`, `CreateSellOrder`). Never computes authoritative hit detection, loot rolls, or inventory changes. Uses smooth client-side interpolation between 10–20 Hz server state snapshots and renders deterministic planets/stars locally from the system seed.
* **Star System Workers (Stateful Simulation):** Each occupied Star System (or small group of quiet systems) is owned by a single worker process/actor. It owns local physics, command steering, weapon firing, shields, mining lasers, salvage wrecks, and orbital siege collisions.
* **Background Macro Simulator:** When no player is physically inside a system, its worker hibernates (0 local physics CPU). Automated extractors, living colonies, and AI freighter routes advance via lightweight **throughput equations and transit timers**, hydrating back into physical ships the moment any player enters the system.
* **Core Services:** Handle durable, cross-system state—item ownership, wallets, contracts, faction membership, diplomacy stances, Jump Relay permissions, and territory deltas.

---

## 3. Deep Dives on Voidwright's 5 Hardest Technical Problems

### 3.1 Deterministic Star-Cluster Archipelago (Infinite Space, Zero Bloat)

Instead of pre-generating a static galaxy file, compute the universe procedurally on demand from a single `WORLD_SEED`:

1. **Macro Cell Grid `(cx, cy)`:** Divide infinite 2D space into large grid cells (e.g., 100 light-years across). Hash `(WORLD_SEED, cx, cy)` with a fast deterministic PRNG (e.g., `ChaCha8` or `SplitMix64`) to place jittered cluster centers (Worley/Voronoi style).
2. **Cluster & Void Gulf Sculpting:**
   * Near `(0, 0)`, force a dense, sheltered **Core Archipelago** with short inter-system hops and mild hazards.
   * Outside the Core, generate **Star Clusters** (5–25 tightly linked stars) separated by wide, dark **Void Gulfs** whose width and environmental hostility scale with radial distance $R = \sqrt{x^2 + y^2}$.
   * Inside each cluster, build a local minimum spanning tree plus a few loop edges for natural intra-cluster navigation; leave Void Gulfs unlinked until players chart deep-space bearings and construct **Jump Relays** across them.
3. **Distance-Driven Progression Curve:** Distance $R$ deterministically modulates:
   * **Hazard Tier:** Radiation flux, gravitational shear, and ion storms (gating required shield/hull tech).
   * **Sensor Floor:** Minimum scanner strength needed to resolve jump vectors and anomalies across the gulf.
   * **Resource & Relic Tables:** Basic metals in Core → rare alloys, exotic isotopes, and ancient derelict megastructures in outer clusters.
   * **Insurance Premium Curve:** e.g., $\text{Premium} = \text{BaseHullValue} \times \min(0.85,\; 0.05 + k \cdot R^\alpha)$, making deep frontier expeditions a real economic risk calculation.
4. **Sparse Delta Persistence:** Unexplored space takes **0 bytes** in PostgreSQL. Only when a player charts a system, drops an outpost, builds a Jump Relay, leaves a wreck, or depletes a major deposit do you write a lightweight delta record keyed by `system_id`.

---

### 3.2 Dual-Scale Simulation (Active Combat vs. Background Automation)

A major risk in games with automated colonies, refineries, and AI freighters across an infinite MMO is CPU meltdown. Solve this by splitting simulation into **two seamless fidelity tiers**:

* **Tier 1 — Active / Hydrated System (10–20 Hz):**
  * Runs whenever at least one player is present, a siege is active, or an active combat encounter is unfolding.
  * Simulates command-driven ship movement (orbit, approach, keep-at-range, warp alignment), manual flight override vectors, projectiles/beams, shields, wrecks, and modular station damage.
* **Tier 2 — Unobserved / Hibernated System (Lazy / 1 Hz Graph Tick):**
  * Runs for player colonies, automated extractors, and automated haulers moving along charted lanes or Jump Relays when no player is watching.
  * Colonies compute production/consumption lazily using `elapsed_time = now - last_simulated_at` (capped and chunked so resource bottlenecks, power outages, or fuel starvation still evaluate accurately).
  * Automated freighters move along spline/waypoint timestamps. **Crucial PvP/PvE synergy:** If a pirate player or AI raid camps a Jump Relay or star system, that system becomes **Active**, and any automated hauler whose transit timer enters the system **hydrates into a real, targetable ship** with its real physical cargo—making convoy escorts and patrol networks genuinely meaningful.

---

### 3.3 Unified Ship & Modular Construction Engine

To support both **Chassis + Slots** (small/medium ships) and **Modular Grids** (capital ships, orbital stations, trade hubs, Jump Relays) without maintaining two separate combat systems, compile both into one runtime representation:

```text
Small / Medium Ship (Fast)                 Capital / Station / Jump Relay (Modular)
──────────────────────────                 ────────────────────────────────────────
Chassis Definition + Fitted Slots          2D/3D Sparse Grid of Structural & Functional Modules
        │                                                   │
        ▼ (Compiled on Undock)                              ▼ (Compiled on Edit / Damage)
Single Hull Collider + Stat Sheet          Compound Collider + Connectivity & Power Graph
+ Subsystem Health Pools                   (Knock out Reactor Wing → Turrets/Shields Depower)
```

* **Validation Rules for Modular Builds:** Validate power balance, structural connectivity (no floating detached armor shields), thrust-to-mass ratios (for mobile capitals), and siege-module caps **server-side** when a blueprint is saved or built.
* **Blueprint Copies (BPCs):** Store player-created modular designs as compact JSON/binary grid manifests hashed by content ID. Explorers who reverse-engineer alien/ancient relics unlock rare **component blueprints** or limited-run BPCs that can be sold physically on player-run trade hub markets.

---

### 3.4 Cheat-Proof Physical Economy & Cross-System Handoff

Because every item physically exists at a specific station, colony, wreck, or ship cargo hold, **duplication bugs are existential threats** to an MMO economy.

1. **Strict Double-Entry Ledger:** Never mutate `player.credits += 100` or `cargo.iron -= 50` in isolation. Every economic event (mining tick deposit, market order match, contract escrow, Jump Relay toll, insurance payout, wreck salvage) writes balanced debit/credit entries inside an ACID database transaction.
2. **Safe Cross-System Jump Protocol:** When a player crosses a Void Gulf or activates a player-built Jump Relay, transfer authority cleanly so a crash mid-jump can never duplicate or delete a ship and its cargo:

```mermaid
sequenceDiagram
    participant C as Client
    participant A as System Worker A
    participant F as Faction & Ledger Service
    participant B as System Worker B

    C->>A: RequestJump(target_system, relay_id)
    A->>F: CheckRelayAccessAndChargeToll(player, relay_id)
    F-->>A: Approved (Toll escrowed / Diplomatic ACL passed)
    A->>A: Lock ship entity & freeze cargo mutations
    A->>F: Persist snapshot checkpoint (ship_id, state=IN_TRANSIT)
    A->>B: TransferEntity(ship_snapshot, entry_vector)
    B->>B: Spawn ship in System B & mark ACTIVE
    B-->>A: AckHandoffComplete(ship_id)
    A->>A: Remove ship from System A
    B-->>C: SwitchWorkerRoute(System B) + InitialSnapshot
```

---

### 3.5 Faction Sovereignty, Relay Tolls & Raid-Window Sieges

Translating the high-stakes feel of Minecraft Factions into space—without toxic 3 AM offline wipes—comes down to an explicit **Station & Relay Siege State Machine** plus fast diplomacy lookups:

```mermaid
stateDiagram-v2
    [*] --> Online: Constructed & Fueled
    Online --> ShieldUnderSiege: Attacker breaches defense grid
    ShieldUnderSiege --> Online: Attackers repelled (shields regen)
    ShieldUnderSiege --> Reinforced: Outer shield hits 0%
    Reinforced --> FinalVulnerability: Defender's configured Raid Window opens (24h-48h later)
    FinalVulnerability --> Online: Defenders hold & repair core
    FinalVulnerability --> BreachedWreck: Core destroyed (Vault loot drops & Relay disabled)
    BreachedWreck --> [*]
```

* **Diplomacy & Jump Relay ACLs:** Store faction stances (`ALLY`, `TRUCE`, `NEUTRAL`, `ENEMY`) in PostgreSQL and mirror them into an in-memory Redis cache / broadcast diff to System Workers so turret targeting, friendly-fire rules, and custom Jump Relay tolls resolve in $O(1)$ time with zero DB queries during combat.
* **Vaults & Permissions (RBAC):** Model faction permissions as bitflags per rank (`ACCESS_HANGAR_TIER_1`, `PILOT_CAPITALS`, `SET_RELAY_TOLLS`, `DECLARE_WAR`, `MANAGE_RAID_WINDOW`). Every hangar withdrawal logs to a faction audit feed so internal espionage/theft is traceable (and dramatic!).
* **Concentric Security Enforcement:**
  * **Core Cluster:** Automated Core Defense NPCs immediately warp in and neutralize unprovoked PvP aggressors; ship insurance is cheap and wrecks are protected.
  * **Inner Frontier:** Formal Faction Wars allow legal PvP; neutral piracy carries heavy security penalties.
  * **Outer Clusters & Void Gulfs:** Full lawless space—player factions set the rules through diplomacy, Jump Relay chokepoints, and siege fleets.

---

## 4. Tech Stack Recommendations

Pick based on what you already enjoy coding in—the architecture works across all three, and **sharing simulation code (or deterministic math)** between client and server will save months of headaches:

| Stack Option | Client | Server | Best For |
| :--- | :--- | :--- | :--- |
| **Option A: Web-First Tactical MMO** | TypeScript + PixiJS (2D/2.5D) or Three.js (low-poly 3D) | Rust (Axum/Tokio) or Go + PostgreSQL + NATS + Redis | **Zero-download friction** (huge for getting players into a persistent MMO!), ultra-fast UI iteration for markets/maps/factions, stylized tactical graphics shine in WebGL/WebGPU. |
| **Option B: Godot 4 + Dedicated Backend** | Godot 4 (C# or GDScript) | C# (.NET) or Rust + PostgreSQL + NATS + Redis | **Rich desktop feel**, built-in shaders/particles/scene tools for ship grids and tactical zoom, easy Steam release. Sharing C# structs between Godot client and .NET server is super clean. |
| **Option C: Unified Rust / C# Engine** | Bevy (Rust) or Unity (C#) | Same language authoritative headless server + PostgreSQL + NATS | **100% shared simulation & proc-gen code** between local single-player server and MMO cluster workers; maximum raw simulation throughput for massive fleet battles. |

> [!TIP]
> **The Golden Rule for Day 1:** Even when building the single-player MVP, structure your codebase into two strictly separated modules: `sim-core` (pure headless game logic, tick loop, proc-gen, economy) and `client-view` (rendering, camera zoom, HUD, sending commands). In Phase 0–1, run `sim-core` on a background thread in the same app. In Phase 2, wrap `sim-core` in a WebSocket/QUIC socket—no rewrite required.

---

## 5. Phased MVP-to-MMO Roadmap

Build in strict vertical slices so **every single phase is fun to play on its own**:

### Phase 0: The "One-Gulf" Vertical Slice (Playable Solo Loop)
* **Goal:** Prove the core fantasy—mine, upgrade, cross a dangerous Void Gulf, survive, and profit.
* **Build:**
  * Deterministic generator for the **Core Cluster + 1 Void Gulf + 2 Outer Clusters**.
  * Stylized minimalist tactical renderer + seamless zoom between local system view and archipelago map.
  * Command-first ship controls (`Move`, `Orbit`, `Warp`, `Scan`, `Mine`, `Engage`) + optional WASD manual thrust override.
  * 3–4 small ship chassis (Scout, Miner/Hauler, Frigate) with swappable slots (drive, fuel tank, scanner, shield, cargo, weapons).
  * 4 travel limiters active in miniature: sensor range to detect the outer cluster, fuel/drive range to jump the gulf, radiation hazard requiring upgraded shields, and basic PvE rogue drones guarding exotic ore + a derelict wreck.
* **Exit Criteria:** You genuinely enjoy running your first blind expedition across a Void Gulf and limping home with rare ore.

### Phase 1: Voidwrighting, Colonies & Automation (Full Solo Sandbox)
* **Goal:** Turn the exploration loop into a self-sustaining space empire sim.
* **Build:**
  * Planetary settlement loop: deploy **Automated Industrial Outposts** (extractors, refineries, fuel depots) → explore the surface and found **Living Colonies** on relay-linked worlds (population, habitats, local market demand).
  * **Modular Grid Builder (v1):** Construct player-built **Jump Relays** (bridging Void Gulfs permanently!) and modular orbital stations/shipyards.
  * Blueprint research, relic reverse-engineering, localized dynamic system markets, distance-scaled ship insurance, and salvageable wrecks.
  * Automated AI haulers/miners/escorts + **Tier-2 unobserved system macro simulation**.
* **Exit Criteria:** You have a replayable, deep single-player space economy/exploration game (already shippable as Early Access or standalone solo mode!).

### Phase 2: Persistent Dedicated Shard (First Multiplayer Milestone — 20–100 Players)
* **Goal:** Validate networking, economy integrity, and real player interaction before worrying about MMO sharding.
* **Build:**
  * Extract `sim-core` into a standalone authoritative server process backed by **PostgreSQL (Double-Entry Ledger)** and **Redis**.
  * Physical player-to-player trading, localized station order books, **Contracts & Bounties** (hauling, escorts, chart sales, kills), and Blueprint Copy (BPC) trading.
  * Shared discovery feed ("First charted by…") and public/private Jump Relay navigation.
* **Exit Criteria:** 20–50 playtesters can explore, trade, contract haulers, and expand a shared archipelago for a week with zero item dupes or crashes.

### Phase 3: Player Factions, Modular Capitals & Siege Warfare
* **Goal:** Introduce the social, political, and high-stakes PvP layer.
* **Build:**
  * Player Factions: Diplomacy stances (`Ally / Truce / Neutral / Enemy`), RBAC roles, shared vaults & audit logs.
  * Player-built **Trade Hubs** (custom docking/market taxes) and **Jump Relay Toll Networks** enforced via diplomatic ACLs.
  * Modular Grid Capital Ships + layered orbital defense structures (shields, turrets, minefields).
  * **Reinforcement / Raid-Window Siege State Machine** + Core Cluster automated security enforcement vs. Frontier lawlessness.
* **Exit Criteria:** Two rival factions can contest a Jump Relay chokepoint, enforce a blockade, trigger a reinforcement timer, and fight a scheduled siege battle cleanly.

### Phase 4: Horizontal MMO Scaling (Infinite Single-Universe Frontier)
* **Goal:** Remove the single-server ceiling so thousands of players can expand infinitely outward.
* **Build:**
  * Split the monolithic shard into dynamically spawned **Star System Workers** coordinated via Gateway + NATS/Redis Streams.
  * Implement the **Two-Phase Cross-System Handoff** for seamless Jump Relay and Void Gulf transits.
  * Auto-hibernation for empty systems + on-demand hydration when players warp in.
  * **Graceful Mega-Battle Fallback (Time Dilation):** If 300+ players pile into a single major faction siege, smoothly slow that one system worker's simulation tick (like EVE's TiDi) without lagging any other cluster in the universe.

---

## 6. Key Open Decisions Before Writing Code

1. **Primary Platform & Tech Stack:** Do you want **Voidwright** to run directly in the **browser** (zero-friction WebGL/WebGPU MMO), as a **desktop app** (Godot 4 / Unity / Rust), or cross-platform?
2. **Your Coding Background:** Which languages or engines are you most comfortable with (TypeScript, C#, Python, Rust, Go, Godot, Unity, etc.)?
3. **2D Orbital Plane vs. 3D Low-Poly Space:** Even with stylized tactical visuals and command-first controls, a **2D/2.5D orbital plane** cuts physics, UI, and modular-grid complexity roughly in half compared to full 3D—while still allowing sleek 3D low-poly ship models and camera tilt.
