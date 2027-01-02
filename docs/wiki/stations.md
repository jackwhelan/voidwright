# Stations

A Town or City with a [Spaceport](colonies.md#spaceport) works like a station with a market: you land there instead of docking. This page is about stations in space.

Build your own station in any system, from parts on a field of 5×5 squares. Use **Empire → Stations**.

## How to build

1. Fly to the system and press **Build a station**.
2. Start from a design: **Small base**, **Trading post** or **Jump relay**.
3. To change it, pick a part and tap a square. **Remove** takes a part out. The line under the parts says what the picked part does and costs.
4. Press **Build it**. If you can't yet, the line above the button says why.

The rules:

- The **core hub** sits in the middle.
- Every part touches another, side to side, all the way to the core hub.
- The parts can't use more power than the station makes. Reactors make more.

Ore can come from your hold, your warehouse, outposts and stations in that system. Parts that need research first are listed under **Parts that open later**.

Later you can open the station in **Empire → Stations**, press **Add or remove parts** while you are in its system, and pay only for what you add. Removing parts refunds nothing.

## Parts

| Part | Gives | Price | Ore | Power | Most | Research |
|---|---|---|---|---|---|---|
| **Core hub** | Docking, 120 m³ storage | 1,800 cr | 20 Ferrite | +2 | 1 | – |
| **Reactor** | Power | 900 cr | 8 Silicate | +4 | Any | – |
| **Jump relay** | Cheaper and faster jumps | 3,200 cr | 15 Silicate, 10 Deuterium | -3 | 1 | Phase-Fold Jump Relays |
| **Storage** | 220 m³ storage | 650 cr | 16 Ferrite | -1 | Any | – |
| **Market** | Trading, fuel, repairs, fitting, warehouse | 1,600 cr | 10 Silicate | -2 | 1 | – |
| **Shield** | 280 shield | 1,100 cr | 12 Silicate | -2 | Any | – |
| **Turret** | 28 damage a second to drones | 1,350 cr | 14 Ferrite | -2 | Any | – |
| **Shipyard** | Hulls and AI ships, and [building the Kestrel](crafting.md) | 2,600 cr | 20 Ferrite, 12 Silicate | -3 | 1 | Autonomous Fleet Cores |
| **Research lab** | 10% faster research | 4,000 cr | 20 Silicate, 10 Deuterium | -3 | 1 | – |
| **Refinery** | [Makes refined goods](crafting.md#refined-goods) | 2,200 cr | 24 Ferrite, 12 Carbon | -2 | 1 | Basic Refining |
| **Assembly plant** | [Makes components and modules](crafting.md#components) | 3,400 cr | 24 Ferrite, 12 Silicate, 8 Titanite | -3 | 1 | Component Assembly |
| **Dry dock** | [Builds cruisers](cruisers.md#building-one), one at a time, for its owner | 25,000 cr | 60 Titan Alloy | -4 | 1 | Dry Docks |
| **Great slip** | [Builds capital ships](capital-ships.md#building-one), one at a time, for its owner | 40,000 cr | 4 Keel Section | -6 | 1 | Great Slips |

In space you see each part as it is: turning guns on a turret, a glowing reactor, rings of light from a relay. All turrets of a station fire at the drone nearest to the station, up to 400 units away.

Anyone may dock at a public station. If its owner closes it while you are there, you can finish and undock, but not come back. **Fuel, repairs, trading and buying modules all need a market.** Hulls and AI ships need a Shipyard. You can fit modules you own at either. Making things needs a Refinery, an Assembly Plant or a Shipyard, but no market.

## Useful designs

| Purpose | Parts | Cost |
|---|---|---|
| Market | Core, Market | 3,400 cr, 20 Ferrite, 10 Silicate |
| Relay | Core, Reactor, Relay | 5,900 cr, 20 Ferrite, 23 Silicate, 10 Deuterium |
| Relay and market | Core, Reactor, Relay, Market | 7,500 cr, 20 Ferrite, 33 Silicate, 10 Deuterium |
| Research lab | Core, Reactor, Lab | 6,700 cr, 20 Ferrite, 28 Silicate, 10 Deuterium |
| Factory | Core, Reactor, Refinery, Assembly Plant | 8,300 cr, 68 Ferrite, 20 Silicate, 12 Carbon, 8 Titanite |
| Factory and market | Core, 2 Reactors, Refinery, Assembly Plant, Market | 10,800 cr, 68 Ferrite, 38 Silicate, 12 Carbon, 8 Titanite |

## Jump relays

Needs **Phase-Fold Jump Relays** research. It links to Cradle Prime and to every other relay you can use, up to **150 LY** away. Within 150 LY of Cradle one relay is enough. Further out you need a chain. See [how relay jumps work](travel.md#jump-relays).

A relay in the system also lets you found [colonies](colonies.md) outside the Core, if it is joined to Cradle, directly or through other relays.

## Access, tolls and tax (multiplayer)

**Everyone** may use a new station, for free. Open yours in **Empire → Stations** to:

- Choose **Friends** or **Only you** under who may dock. Everyone else can no longer dock there or use its relay. [Friends](multiplayer.md#friends) are pilots you both agreed on.
- Charge a **toll** of up to 50,000 cr on relay jumps. Type the amount and press **Set**. Friends pay nothing.

If the station has a market, dock there and open **Trade**, **The tax of your station**, to set a **tax** of up to 10%. Pilots who accept offers while docked there pay it. You receive it even while offline. Pilots who [make things](crafting.md) at that station pay the same share of the item's value.

### Free Settlers

The **Free Settlers**, like those who run the [relays that are already there](travel.md#relays-that-are-already-there), are run by the game, not by a player. When a pilot deletes their account, the settlers take over their stations and give them new names.

- Anyone can dock there and use the market, with no market tax.
- If the station has a jump relay, it charges a [toll](travel.md#jump-relays) like any other: 40 cr at hazard 0 or 1, 90 cr at hazard 2 or 3, and 200 cr at hazard 4 or 5.
- In dangerous systems they add turrets and shield pylons.
- Nobody else can change these or take them apart stations.
- A station that nobody uses for 60 days closes. Docking, relay jumps, AI ships working in its system, things being made there and haul contracts to its system all count as use.

## Taking a station apart

Open it in **Empire → Stations**, from anywhere, and press **Take it apart** twice. You get back 50% of the credits and ore. Empty its storage first. Ore that does not fit in your hold, or in your outposts and other stations in that system, is lost.

## Defence

Turrets shoot drones within 400 units. Outside the Core, [drones raid stations](raids.md) now and then, for the ore in its storage. Each turret is worth 2 defence points against them and each shield 1. Open the station in **Empire → Stations** to see whether that is enough. Turrets and shields can be shot down in the fight and stand again after it. They also [wear out slowly](raids.md#defences-wear-out), and one tap in Empire restores them. During and after a raid, docking, markets and relays go on working.
