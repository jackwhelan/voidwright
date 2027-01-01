# Stations

Build your own station in any system, on a 5×5 grid of tiles. Use **Empire → 5×5 Grid**.

## How to build

1. Fly to the system.
2. Pick tiles, or start from **Starter** or **Relay Citadel**.
3. Check that the panel says the structure is valid.
4. Press **Construct**.

The rules:

- The **Core Hub** sits in the middle.
- Every tile connects to it, side to side.
- Power must not go below zero.

Ore can come from your hold, your warehouse, outposts and stations in that system. Later you can press **Edit Grid** and pay only for tiles you add. Removing tiles refunds nothing.

## Tiles

| Tile | Short | Gives | Price | Ore | Power | Most | Research |
|---|---|---|---|---|---|---|---|
| **Station Core Hub** | CORE | Docking, 120 m³ storage | 1,800 cr | 20 Ferrite | +2 | 1 | – |
| **Fusion Reactor** | PWR | Power | 900 cr | 8 Silicate | +4 | Any | – |
| **Jump Relay Aperture** | RLY | Jump relay | 3,200 cr | 15 Silicate, 10 Deuterium | -3 | 1 | Phase-Fold Jump Relays |
| **Orbital Cargo Vault** | VLT | 220 m³ storage | 650 cr | 16 Ferrite | -1 | Any | – |
| **Trade Exchange Core** | MKT | Trading, fuel, repairs, fitting, warehouse | 1,600 cr | 10 Silicate | -2 | 1 | – |
| **Aegis Shield Pylon** | SHD | 280 shield | 1,100 cr | 12 Silicate | -2 | Any | – |
| **Defense Turret Array** | TUR | 28 damage a second to drones | 1,350 cr | 14 Ferrite | -2 | Any | – |
| **Automated Shipyard Bay** | SYD | Hulls and AI ships, and [building the Kestrel](crafting.md) | 2,600 cr | 20 Ferrite, 12 Silicate | -3 | 1 | Autonomous Fleet Cores |
| **Research Lab** | LAB | 10% faster research | 4,000 cr | 20 Silicate, 10 Deuterium | -3 | 1 | – |
| **Refinery** | REF | [Makes refined goods](crafting.md#refined-goods) | 2,200 cr | 24 Ferrite, 12 Carbon | -2 | 1 | Basic Refining |
| **Assembly Plant** | ASM | [Makes components and modules](crafting.md#components) | 3,400 cr | 24 Ferrite, 12 Silicate, 8 Titanite | -3 | 1 | Component Assembly |
| **Dry Dock** | DOK | [Builds cruisers](cruisers.md#building-one), one at a time, for its owner | 25,000 cr | 60 Titan Alloy | -4 | 1 | Dry Docks |

In space you see each tile as it is: turning guns on a turret, a glowing reactor, rings of light from a relay. All turrets of a station fire at the drone nearest to the station, up to 400 units away.

Anyone may dock at a public station. **Fuel, repairs, trading and buying modules all need a Market tile.** Hulls and AI ships need a Shipyard. You can fit modules you own at either. Making things needs a Refinery, an Assembly Plant or a Shipyard, but no market.

## Useful designs

| Purpose | Tiles | Cost |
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

New stations are **public** and free. In **Empire → Summary** you can:

- Set a station to **private**. Others can no longer dock there or use its relay.
- Charge a **toll** of up to 50,000 cr on relay jumps. Type the amount and press **Set Toll**.

If the station has a market, dock there and open **Orders**, **The tax of your station**, to set a **tax** of up to 10% on player trades. You receive it even while offline. Pilots who [make things](crafting.md) at that station pay the same share of the item's value.

### Free Settlers

The **Free Settlers**, like those who run the [relays that are already there](travel.md#relays-that-are-already-there), are run by the game, not by a player. When a pilot deletes their account, the settlers take over their stations and give them new names.

- Anyone can dock there and use the market, with no market tax.
- If the station has a jump relay, it charges a [toll](travel.md#jump-relays) like any other: 40 cr at hazard 0 or 1, 90 cr at hazard 2 or 3, and 200 cr at hazard 4 or 5.
- In dangerous systems they add turrets and shield pylons.
- Nobody else can change or recycle these stations.
- A station that nobody uses for 60 days closes. Docking, relay jumps, AI ships working in its system, things being made there and haul contracts to its system all count as use.

## Recycling

**Recycle** returns 50% of the credits and ore. Empty the station's vault first. Ore that does not fit in your hold, or in your outposts and other stations in that system, is lost.

## Defence

Turrets shoot drones within 400 units. Outside the Core, [drones raid stations](raids.md) now and then, for the ore in the vault. Each Turret is worth 2 defence points against them and each Shield Pylon 1. The station's row in **Empire → Summary** shows whether that is enough. The shield itself is never shot down, and docking, markets and relays go on working during and after a raid.
