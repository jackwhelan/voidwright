# Outposts and colonies

An **outpost** digs a little by itself and needs no attention. A **colony** is a town that you build on the ground, one hex at a time. It digs much more, and its people sometimes ask you to decide something.

| | Outpost | Colony |
|---|---|---|
| Cost | 1,600 cr in the Core, 2,320 elsewhere | [3,800 cr more](#what-more-colonies-cost), and then what you build |
| Digs | A little of the planet's two ores | The deposits under its mines |
| Earns credits | No | A little |
| Events | None | One every few hours, unless a [governor](#governors) runs it |
| Upkeep | Your first 2 are free, each further one costs 60 cr an hour | Your first 2 are free, then [administration](#what-more-colonies-cost) |
| Limit | One for each planet | One for each planet |

## Outposts

1. Research **Automated Extraction Rigs**.
2. Fly to the system.
3. Open **Empire → Colonies and outposts**, tap the planet and press **Deploy an outpost**. The planet's own screen offers it too, once you have explored a little.

Your first two outposts cost nothing to keep. Each further one costs **60 cr an hour**, wherever it is.

What a new outpost digs depends on how rare the planet's ores are:

| Ore | As the main ore | As the second ore |
|---|---|---|
| Ferrite, Silicate, Carbon, Deuterium | 20 an hour | 8 an hour |
| Titanite, Cobalt, Helion-3 | 5 an hour | 2 an hour |
| Aetherite, Iridium, Thorium | 1.5 an hour | 0.6 an hour |

Richness and the planet's output change this. Storage holds 240 m³. Digging stops for an ore once there is no room for it.

Tap it in **Empire → Colonies and outposts** to see what it digs, how full it is and its upgrades. To empty it, fly there and press **Collect ore**, or send an [AI hauler](fleet.md).

### Upgrades

You can upgrade an outpost from anywhere. Costs vary with the planet, and Surface Engineering cuts them by 15%.

| Upgrade | Each level gives | Price of each level | Levels |
|---|---|---|---|
| **Extractor** | +30% output (of the first level), +120 m³ storage | 1,100, 1,750, 2,800 cr | 1 to 4 |
| **Refinery** | +10% output, makes 24 fuel a minute, stores 120 fuel | 1,400, 2,250, 3,600 cr | 0 to 3 |
| **Defence** | Cancels 1 hazard level, 14 damage a second to drones | 1,250, 2,000, 3,200 cr | 0 to 3 |

**Hazards:** outside the Core, each hazard level cuts output by 15%, down to 55% at worst. Each defence level or [AI escort](fleet.md) in the system cancels one.

**Raids:** outside the Core, [drones raid](raids.md) outposts and colonies for their ore. Each defence level is worth 3 points against them, or 4 with [Fortified Outposts](research.md#defence). Defences [wear out slowly](raids.md#defences-wear-out), and a governor or one tap in Empire restores them.

## Founding a colony

You need all of these:

- An outpost on the planet. It becomes the colony, and you get half of what its upgrades cost back
- **Closed-Loop Colony Domes** research
- A system in the Core, or one with a [jump relay](stations.md#jump-relays) you can use that is joined to Cradle Prime, directly or through other relays. Some near the Core have [one from the start](travel.md#relays-that-are-already-there)
- A buildable hex that your [rover](planets.md) has explored
- At least 6 hexes to the nearest colony, yours or anyone else's
- [Room near Cradle](#what-more-colonies-cost), if you already have a colony there

Open the planet, or tap your outpost in **Empire → Colonies and outposts** and then **Found a colony here**. The card at the top leads you through it:

1. **Scan the planet.**
2. **Land a rover.** *Show me where to land* picks a place. A colony can stand only on ground that a rover has seen, and landing already shows the ground around it.
3. **Bring the rover back,** tap ground it has seen and press **Found a colony**. *Show me a good spot* picks one with deposits and room to build.

The **Hub** stands there for good, so choose well. Look for these within 2 hexes, 3 once it is a Town, or 4 once it is a City:

- **Ore deposits** that you can build on. A mine digs only what is under it, and a deposit of size 3 gives three times as much as one of size 1.
- **A heat vent**, where a Generator makes half as much power again.
- **Water**, which makes homes and parks beside it more pleasant. Each hex of water within 2 hexes also gives +6% growth.
- **Fertile soil**, +12% growth each. Growth stops at 160%.
- **Room to build.** Nothing can stand on mountains, liquid, lava or storm walls.

The founder sees all the ground the colony may ever build on.

## Building

Fly to the system, select the planet and press **Explore**, or tap **Buildings** on the colony's page in **Empire → Colonies and outposts**. Tap a free hex inside your borders. The list shows what can stand there, what it does and what it costs, or why it can't be built. Tap a line for its full price and the button **Build it**. Tap a building to upgrade, move or remove it, or a road to remove it. The cross in the corner takes you back to the colony.

- **Goods** come from your hold and your stores in that system. Most buildings need Ferrite Plate, Optical Glass, Coolant or Circuitry, which you [make](crafting.md) or buy from other pilots.
- **Everything must touch** the Hub, another building or a road, in one group. A road costs 100 cr and takes no building place.
- **Power:** you can't build what the colony has no power for. Build a Generator first.
- **People** fill the jobs. 60 in 100 of them work. If half the jobs are filled, mines and Labs do half their work.
- **Levels:** tap a building to upgrade it. Level 2 costs 1.6 times as many credits and twice the goods, level 3 costs 2.6 times and three times.
- **Move** a building for 20% of the credits spent on it. **Remove** it and half of its credits and goods come back.
- **Remove a road** by tapping it. Its 100 cr don't come back.
- **What holds others together stays.** You can't remove a road or a building that is the only link between something else and the Hub, or a Generator whose power is in use. The card says why. Remove or move what depends on it first.

Credits change with the planet's building cost, and Surface Engineering cuts them by 15%.

| Building | Level 1 costs | Power | Jobs | At level 1 / 2 / 3 |
|---|---|---|---|---|
| **Hub** | Comes with the colony | +6 | – | Homes for 100, 300 m³ of storage |
| **Habitat** | 900 cr, 6 plate, 4 glass | -1 / -2 / -3 | – | Homes for 120 / 270 / 480 |
| **Generator** | 900 cr, 4 plate, 1 circuitry | +8 / +14 / +20 | – | Half as much again on a heat vent |
| **Mine** | 1,100 cr, 8 plate | -2 / -3 / -4 | 40 / 90 / 160 | [Digs what is under it](#mines) |
| **Farm** | 800 cr, 4 glass, 2 coolant | -1 / -2 / -3 | 40 / 90 / 160 | 2 / 3.5 / 5 Food an hour, [more on good ground](#supplies) |
| **Warehouse** | 700 cr, 8 plate | -1 | 40 / 90 / 160 | 400 / 900 / 1,600 m³ of storage |
| **Lab** | 1,600 cr, 6 glass, 2 circuitry | -2 / -3 / -4 | 40 / 90 / 160 | 1 / 2 / 3 Survey Data an hour |
| **Clinic** | 1,200 cr, 4 glass, 1 circuitry | -1 / -2 / -3 | 40 / 90 / 160 | +3 / 5 / 7 morale |
| **Park** | 600 cr, 4 glass | None | – | +2 / 3 / 4 morale, double beside water or a Habitat |
| **Turret** | 1,200 cr, 6 plate, 1 circuitry | -1 / -2 / -3 | 40 / 90 / 160 | 14 / 28 / 42 damage a second to drones, 42 at most for a colony |
| **Storm Shield** | 1,500 cr, 6 glass, 2 circuitry | -3 / -4 / -5 | 40 / 90 / 160 | Cancels 1 / 2 / 3 hazard levels. At level 3 it can hold [a ward](#a-ward-for-a-colony). One to a colony |

### What each building looks like

You can tell buildings apart on the ground without tapping them. Each keeps one colour on every world, and grows with its level.

| Building | Look for | What higher levels add |
|---|---|---|
| **Hub** | A green beacon | It grows with the colony's stage, from a small hall in a Camp to the tallest tower or widest dome in a City |
| **Habitat** | Homes with lit windows | Higher towers, or more domes |
| **Generator** | A reactor with yellow rings | One cooling tower, then two, with steam |
| **Mine** | An orange derrick over a pit | A deeper pit and a taller derrick, then a conveyor |
| **Farm** | Fields, or greenhouses, with a silo | More of them |
| **Warehouse** | Stacked containers | Higher stacks and a hall, then a yellow crane |
| **Lab** | An observatory with a blue ring | A dish, then more buildings |
| **Clinic** | A green cross | An ambulance, then a landing pad |
| **Park** | Trees and grass | A pond, then a fountain and more trees |
| **Turret** | A gun on a red ring | A second barrel and a wall, then bastions |
| **Storm Shield** | A violet pylon in a bubble | More rings |
| **[Spaceport](#spaceport)** | Seven hexes with ships on pads: towers on gentle worlds, a harbour in the ground on harsh ones | More pads, and more ships coming and going |

**The style follows the planet.** Garden, Ocean, Tidal Arid and Precursor Worlds have towers, trees and open parks. The six harsher worlds have domes and greenhouses. Most worlds add their own colours, such as snow on the roofs of a Cryo-Crust. On a Gas Dwarf the whole town floats.

Tall towers cover a little of the hex behind them. A tap always goes to the hex you touch, not to the tower that reaches into it.

### Seeing how a colony is doing

A colony that is supplied and happy is bright, with traffic in its streets. Otherwise whole districts go dark, by day and at night:

| What you see | What it means |
|---|---|
| Everything lit, busy streets | In order |
| A fifth of the buildings dark, half the traffic | [Condition](#condition-and-maintenance) under 75, morale under 50, or more people live there than can without a [supply](#supplies) that has been missing for an hour. Also after [a raid](raids.md) that slowed it a little |
| Half dark, hardly any traffic | Condition under 50, or [a raid](raids.md) that halved its work |
| All dark, even the Hub | Condition under 25: it will soon be lost |

Everyone who looks at the planet sees this, also from orbit. It is only a sign: a dark building works as well as the others. A [colony run by the game](#colonies-that-are-already-there) has a fifth of its buildings dark while it loses people because its supplies ran out. Otherwise it looks well.

### Mines

A level 1 mine with all its workers digs this much an hour, **for each size of its deposit**. Level 2 gives 1.6 times as much, and level 3 gives 2.2 times.

| Ore | Units |
|---|---|
| Ferrite, Silicate, Carbon, Deuterium | 12 |
| Titanite, Cobalt, Helion-3 | 3 |
| Aetherite, Iridium, Thorium | 1, and only one such mine to a colony |

A mine digs 10% more for each mine beside it. The planet, morale and events together add at most 50%. Hazards cut the output, as for outposts.

### A ward for a colony

A **Storm Shield** of level 3 can hold one of your [ships' wards](ships.md#wards). It protects the colony in two ways:

| Ward | Against [raids](raids.md#being-safe) | Hazard levels it cancels, on top of the shield's 3 |
|---|---|---|
| **Voidglass Ward** | 4 points | 1 |
| **Neutronium Ward** | 9 points | 2 |

1. Take the ward off your ship, or make another, so that you have a spare one.
2. Fly to the colony's system.
3. Open the colony in **Empire**, then **All details**, and press **Put in the Voidglass Ward** or **Put in the Neutronium Ward**. You can also tap the Storm Shield on the planet.

It is free, and you can take the ward out again at any time. You also get it back if you remove the shield. **If you lose the colony or let it go, the ward is lost**, so take it out first.

### Growing up

| Stage | People | Buildings | Mines | Borders | To reach it |
|---|---|---|---|---|---|
| **Camp** | 100 | 4 | 1 | 2 hexes | Found it |
| **Settlement** | 500 | 10 | 2 | 2 hexes | 2,000 cr |
| **Town** | 1,500 | 20 | 3 | 3 hexes | 8,000 cr and 20 Hull Frames |
| **City** | 5,000 | 36 | 4 | 4 hexes | 25,000 cr, 20 Heavy Frames and 10 Power Units |

Press **Become a Settlement**, **Become a Town** or **Become a City** once the colony is full for its stage. You need homes for that many people first. A Town on a planet with 1.8 g or more, or on a Volcanic World, also needs **Extreme Habitats** research.

**A City** is the last stage. When a full Town becomes one, it must have all three [supplies](#supplies). The frames and power units are [made](crafting.md) after Heavy Hull Yards and Fusion Assembly research, or bought from other pilots.

What a full City needs of its 36 places:

- **Homes:** 11 Habitats of level 3 hold 5,000 people.
- **Food:** 5,000 people eat about 4 an hour. One Farm of level 3 grows 5, if it has all its workers.
- **Power:** 4 Generators of level 3 are enough for a mixed City.
- **Storage:** a Warehouse, because 50 hours of supplies fill the Hub's own storage, and Mines stop when there is no room.
- The rest is yours: 4 Mines, and Labs, Clinics, Parks and Turrets.

**Everyone sees it.** Anyone in the system can see a colony's lights from orbit while it is on the side of the planet turned away from the star. A Camp is a few sparks, and a City a wide web of streets. Parts of the web go dark when the colony [is not doing well](#seeing-how-a-colony-is-doing).

**Neighbours:** land between two colonies belongs to the one whose Hub is nearer. If both are as near, it goes to whoever builds there first.

### Spaceport

A Town or a City can build one **Spaceport**. Then ships land right in your city: yours, other pilots', and visitors from all over. You can trade and find [jobs](hauling.md) there without building a station.

| Level | Price | Goods | Power | Jobs | While visitors come |
|---|---|---|---|---|---|
| 1 | 12,000 cr | 40 Ferrite Plate, 20 Hull Frames, 10 Circuitry | 3 | 40 | People come 25% faster, wages +10% |
| 2 | 19,200 cr | 80 Ferrite Plate, 40 Hull Frames, 20 Circuitry | 4 | 90 | 50% faster, wages +18% |
| 3 | 31,200 cr | 120 Ferrite Plate, 60 Hull Frames, 30 Circuitry | 5 | 160 | 75% faster, wages +25% |

As with other buildings, the planet and your research change the price.

1. Open the planet of your colony, tap **Spaceport**, then **Choose a place**.
2. Places for its middle glow, and the nearest is already chosen. Tap another if you like, then press **Build it here**.

**What it looks like** depends on the world. On Garden, Ocean, Tidal Arid and Precursor Worlds, ships dock at towers high above the streets. On the six harsher worlds they sink into a harbour dug into the ground. Each level adds to it.

**Landing**

- Tap the planet in space and press **Land**. Your ship comes down into the city and stands on a pad, beside those of other pilots who are there. Tap the city, or **Open Spaceport**, for the market, your ship and jobs. **Take off** brings you back to space beside the planet.
- It works like a station with a [market](stations.md#parts): trading, fuel, repairs, fitting and your [warehouse](trading.md#warehouses). It has no shipyard and no workshop.
- You are as safe there as at any station. Cruisers and capital ships stay in orbit, and you come down in a shuttle.
- Landing also shows you the ground around the city, if you have never scanned the planet.

**Visitors** come by themselves, as long as the colony has every [supply](#supplies) it needs and its [condition](#condition-and-maintenance) is at least 50. Otherwise they stay away, and so does what they bring.

**Passengers** wait at every Spaceport. See [Passengers](hauling.md#passengers).

**Moving goods:** land in your own city and open **Trade**, then **Your city's storage**. You can move anything between the city and your warehouse in that system, without carrying it in your hold. A full city still takes the supplies that its people need.

- **The ground:** it needs a hex you can build on and the six around it with nothing on them. Those six may be mountain or water. The middle can be up to two hexes outside your border, and it has to touch the rest of the city.
- **It takes none of your building places.** It does need power, and its levels count for [Maintenance Parts](#condition-and-maintenance) and wages like those of a building.
- **Who may land:** everyone, until you tap the Spaceport and choose **Friends** or **Only you**. Pilots who are already there can stay until they take off.
- **Tax:** land there and open **Trade** to take up to 10% of what other pilots trade there. It works like the [tax of a station](stations.md#access-tolls-and-tax-multiplayer).
- **It can't be moved.** Take it down and half of the credits and goods come back.
- **[Raids](raids.md)** never close it.
- **If you lose the colony,** the Spaceport stays with it and is open to everyone, without tax. It is yours again if you [win the colony back](#winning-a-colony-back).

### Grand projects

A City can build one **grand project**: a work so large that it covers seven hexes and can be seen from orbit. It does something no other building can.

| Project | Goods | What it does once finished |
|---|---|---|
| **Space Elevator** | 200 Titan Alloy, 60 Heavy Frames, 100 Circuitry, 28 Power Units | What the city makes goes up to your [warehouse](trading.md) in this system by itself, every 10 minutes. The system needs a market that you can use, such as one on your own station. That warehouse holds 10,000 m³ more. Supplies for about 50 hours and all Maintenance Parts stay in the city |
| **Great Dome** | 700 Optical Glass, 120 Hull Frames, 120 Titan Alloy, 215 Coolant | Homes for 1,500 more people, up to 6,500 in the city. Morale never falls below 60 |
| **University** | 300 Circuitry, 400 Optical Glass, 110 Consumer Goods | All your [research](research.md) is 25% faster. Labs in this city make twice as much Survey Data |
| **Deep Core** | 90 Heavy Frames, 50 Power Units, 130 Titan Alloy | One Mine more in this city, and all its Mines dig 10% more |
| **Aegis Spire** | 90 Power Units, 170 Circuitry, 145 Titan Alloy | Cancels 3 hazard levels for each colony and outpost you have in this system. It shoots at drones up to 900 around the planet, for 84 damage a second, and is worth 6 points against [raids](raids.md#being-safe) |
| **Orbital Berth** | 100 Heavy Frames, 117 Circuitry, 45 Power Units | Your [cruisers](cruisers.md) and [capital ships](capital-ships.md) in this system are built in half the time. Its halls make their heaviest parts, and the city's people are their crew. [How it works](#the-orbital-berth) |

Each also costs **150,000 cr**.

1. Open the planet of your City and tap **Build a grand project**. Tap one of the six to read about it, then press **Choose a place**.
2. Places for its middle glow on the map, and the nearest is already chosen. Tap another if you like, then press **Begin here**. Beginning is free.
3. **Bring what it needs, as slowly as you like.** Tap the project and press **Pay** or **Give** beside a line, or **Give all the goods I have here**. Goods come from your hold and then from your warehouse in this system.
4. It rises as you give: foundations first, half built once half is paid by worth, and finished with the last piece.

- **The ground:** it needs a hex you can build on and the six around it with nothing on them. Those six may be mountain or water, because the ground is levelled. The middle can be up to one hex outside your border, and it has to touch the rest of the city.
- **It takes none of your 36 building places,** and no power.
- **One to a City,** of any kind. You can build the same kind in several Cities, and their effects add up: with two Universities, all your research is 50% faster. It can't be moved.
- **Other pilots can help.** Anyone in the system can tap the project and give goods, but only the owner pays credits. Goods given are a gift. Work stops if the City leaves its owner. The names of up to 8 helpers stay on it, in the order they first gave.
- **Take it down** and half of the credits and goods come back, whether it is finished or not. If something needs it, such as a fifth Mine, remove that first.
- **If you lose the City,** the project stays with it, and is yours again if you [win the City back](#winning-a-colony-back).

#### The Orbital Berth

It helps a yard, and doesn't replace one. You still lay the keel at a [Dry Dock](cruisers.md) or a [Great Slip](capital-ships.md#building-one) of a station in the same system.

- **Half the time.** A cruiser takes 18 hours instead of 36. A City without a Berth saves only a quarter.
- **It makes parts:** the Keel Sections, Main Reactors and Armour Belts that a ship still needs. Put what they are [made of](crafting.md#heavy-parts) in your warehouse in this system, and have the research for them. It makes one after the other, as fast as a station, also while you are away. Each part goes straight into the ship.
- **It makes nothing for stock.** Without a ship that needs these parts, your warehouse stays as it is.
- **Free crew.** A finished ship gets its whole crew from the city, if at least twice as many people live there. Otherwise you hire the crew yourself.

### Monuments

A **monument** is only for show. It does nothing, needs no upkeep, and stays on everyone's map with your callsign.

| Monument | What it looks like | Goods |
|---|---|---|
| **Great Beacon** | A lighthouse for ships, with a lamp whose beams sweep through space | 40 Power Units, 90 Circuitry, 120 Optical Glass, 22 Fusion Cores |
| **Colossus** | A hooded guard as tall as a tower, with hands on a glowing sword | 160 Titan Alloy, 22 Heavy Frames, 56 Circuitry |
| **Halo Ring** | A great ring that never stops turning | 80 Hull Frames, 30 Power Units, 100 Circuitry |
| **Star Obelisk** | Black stone, covered in writing that shines | 90 Titan Alloy, 130 Circuitry, 36 Fusion Cores |
| **Flagship Memorial** | A whole flagship set upright in the ground, like a cathedral | 45 Heavy Frames, 25 Power Units, 32 Fusion Cores |

Each also costs **100,000 cr**, however many you have.

1. Bring the goods to the system. They can lie in your hold, and in your warehouse, colonies and stations there, so you can make several trips.
2. Open **Empire → Monuments** and choose one. To build it in a colony of yours there, press **Build on** with the name of the planet, tap a glowing hex and press **Build here**. For the Great Beacon and the Halo Ring there is also **Build in space**, which puts it in a clear place in the system.

- **Statues stand on the ground.** Only the Great Beacon and the Halo Ring can float in space. In space both look different from how they do in a colony. If you have another kind in space from before, it is taken down and all that it cost comes back: the goods are in your warehouse in that system.
- **One in each system,** in space or in a colony. Up to 6 pilots can have one floating in the same system. Colonies have no such limit.
- **In a colony** it needs one free hex that touches the rest. It takes none of your building places and no power. Any stage will do, even a Camp.
- **On the map** a gold needle marks each system with a monument, with the callsigns beside it. Select the system to read what stands there.
- **Take it down** and half of what it cost comes back, the goods in your warehouse there. It can't be moved.
- **If you lose the colony,** the monument stays there but leaves the map, until you [win the colony back](#winning-a-colony-back). It is gone for good if you let the colony go or it falls into ruin.

## Colonies that are already there

About 130 colonies are run by the game, not by a player. Look for a name above a planet, and lights on its dark side. Select the planet to see how many people live there and who runs the place.

| Where | How many | Run by | What they are |
|---|---|---|---|
| Core | 3 | Cradle Authority | Towns |
| Frontier | 5 | Cradle Authority | Towns and Settlements |
| Deep Void near the Core | 9 | Free Settlers | Towns and Settlements |
| Further into the Deep Void | About 40 | Free Settlers | Settlements |
| Outer arms | About 45 | The Far Lanterns | Settlements |
| Far reaches | About 30 | The Far Lanterns | Settlements |

- They follow the same building rules as you. Scan and visit one to see how a working colony is laid out.
- You can settle on the same planet, at least 6 hexes away. Their land stays theirs.
- Their turrets shoot at drones near the planet, so one in a dangerous system is a place to run to. What they destroy without your help leaves no wreck.
- Nothing can attack or destroy them.
- Towns and Cities nearly all have a [Spaceport](#spaceport) where anyone can land, trade and find [passengers](hauling.md#passengers), with no tax. A few have no room for one. One that grows into a Town builds its own.

**They buy supplies.** Fly there with [supplies](#supplies) in your hold, open the planet, tap **Trade with** the colony's name and press **Trade** (or **Sell**) beside one. Choose how many with the slider. You need not land.

- A Settlement buys Life Support and Food. A Town also buys Consumer Goods.
- They pay **120% of what a supply is worth**, falling to 90% as you sell more that day: about 250 cr down to 187 cr for a Life Support, and 306 cr down to 230 cr for Consumer Goods.
- Together they pay you up to **5,000 cr a day**. The day starts at midnight UTC.
- It also counts towards [what the exchange pays you](trading.md), so they pay nothing while that is used up.

**They build something new each week.** A school, a water works, new docks: whatever it is, they ask for two kinds of building goods, such as Ferrite Plate and Circuitry. **Trade with** shows what is still missing and how long it is wanted.

- They pay **120% of the value**, and the price doesn't fall as you deliver more. It comes out of the same 5,000 cr a day.
- All pilots fill the same list. What you bring also counts towards your name as a founder.
- Once the list is full, the colony is **3 supplied days** closer to its next stage.
- Bigger colonies ask for more: about 1,400 cr of goods for a Settlement, and three times that for a City.

**They are on your map.** A small grey house marks each system you have visited that has one. Select the system to read its name and what it wants this week.

**They trade on the exchange.** They also [buy and sell there](trading.md#what-colonies-trade), at any market, with delivery. That has nothing to do with the 5,000 cr a day.

**They pay for transport.** Stations have [jobs](hauling.md) to bring goods from one colony to another. The pay comes out of the same 5,000 cr.

**Near the Core they also sell supplies.** Colonies in the Core and Frontier sell all three and [Maintenance Parts](#condition-and-maintenance), at twice what they are worth. That helps a first colony along, but making your own is much cheaper.

**They grow when pilots supply them.** Each makes half of what its people use. Sell it some of everything it wants, and the other half is covered: its card shows how many days each supply will last, up to 7 at a time.

- **While it has some of everything,** it gains about 4% more people a day, and builds homes on free land around it. It never takes land from a player.
- **After 14 supplied days** in a stage, and with 60% of the people its stage can have, it moves up: Settlement, Town, City. Each stage wants more kinds of supplies, and more of them. One pilot can keep a Town going, but a full City uses more than they buy from one pilot in a day.
- **Your name goes on it.** The colony names up to 5 pilots as founders of its new stage: those who brought the most, each at least a tenth of the total by worth. It pays nothing extra.
- **When something runs out,** it loses 1% of its people a day, but never falls below the size it had when pilots first supplied it, and never goes down a stage. One that nobody supplies stays as it is.
- Supplies that you bring for a [haul job](hauling.md#jobs-from-colonies) count in full, also towards your name. The colony you took them from loses nothing.
- Goods that you bought from a colony, or loaded there for a job, don't count when you sell them back to it.
- **Colonies that players had** work the same way. One that declared itself independent keeps at least half its people. One whose owner deleted their account has no such protection: it closes when it is down to 100 people, and its land is free again.

## What more colonies cost

You can have as many colonies as you can pay for. Each one costs more than the last:

- **Founding:** 15% more for each colony you already have.
- **Administration:** the first two cost nothing. The third costs 30 cr an hour, the fourth 60, and so on, up to 180 for the eighth and each one after.
- **Distance** raises both: by a tenth at 100 LY from Cradle, and to twice as much at 1,000 LY.

| Colony | Founding, near Cradle | Administration of all, an hour |
|---|---|---|
| 1st | 3,800 cr | – |
| 2nd | 4,370 cr | – |
| 3rd | 5,025 cr | 30 cr |
| 6th | 7,643 cr | 300 cr |
| 12th | 17,679 cr | 1,350 cr |

- **From the seventh on, a colony digs half as much ore.** Its wages and research data are not halved.
- Administration also rises and falls with what the [exchange](trading.md) is paying everyone. Cryo-Catalytic Refining and Precursor Slipstream Matrix each take 15% off.
- Administration and [outpost](#outposts) upkeep are taken every 10 minutes while you play, and for 8 hours after. **Empire → Colonies and outposts** shows what yours cost.
- **If you can't pay**, the two colonies you founded first and your first two outposts work on. The others stop until you can. You never go into debt, and nothing is lost.

**Land near Cradle is kept for new pilots.** You can found 1 colony in the Core and Frontier together, and 2 within 60 LY of Cradle. Further out you can have as many as you like, up to 100 in all.

**Half the land on each planet in the Core and Frontier is for first colonies** on a shared server. Once colonies have taken the other half, only a pilot without a colony can settle there. The planet's page then says that the free land is kept.

## Running a colony

Tap a colony in **Empire → Colonies and outposts**. Those with the worst problem are at the top of the list. The same page opens beside the map when you open the planet.

At the top, your [governor](#governors) tells you **what matters most now**, such as "We have Food for only 9 hours". If you run the colony yourself, its people say it. The big button under it puts that right, and the smaller ones do what comes next. If nothing is wrong, they say how long the colony can run without you.

Below is a line for each part of the colony. Red can't wait, amber can. Tap a line to see more:

| Line | What it says |
|---|---|
| **People** | Happy, content, restless or unhappy, by their [morale](#morale). Leaving, when a supply has been missing too long |
| **Supplies** | In stock, low or missing. See [supplies](#supplies) |
| **Repairs** | Only there when something is damaged, worn or short of parts. Otherwise it is under **All details**. See [condition](#condition-and-maintenance) |
| **Buildings**, **Storage** | How many there are, how full it is, and when the colony can grow into the next stage |
| Your governor, or **Choose a governor** | When the next [council](#governors) is due, or what your people [ask you](#events) |
| **Speciality** | What the colony does [better than others](#speciality) |
| **Plan**, or **Let your governor build** | What your governor [builds next](#building-plans) |

**People** start at 50. They grow by 4% an hour, and by at least 5, as long as there are homes and [supplies](#supplies). The planet, the ground nearby, morale and visitors at a [Spaceport](#spaceport) change that. If homes are removed, those without one slowly leave.

**Wages** bring about 4 cr an hour for each 100 people, less 1 cr for each level of its buildings. The planet, morale and visitors at a [Spaceport](#spaceport) change them. They go straight to your wallet. A colony is worth having for its ore and data, not for its wages.

**Market:** colonies raise ore prices in their system, more so as they grow.

### Morale

Morale starts at 70 and moves towards a resting point. That is **40, plus up to 25 from your buildings, plus up to 30 from [supplies](#supplies)**. It falls by 0.6 to 1.6 an hour, more slowly on comfortable planets, and rises by 2.

- **Clinics and Parks** raise it.
- **A Habitat beside a Park or water** adds 2.
- **A Habitat beside a mine** takes 2 away.
- **Somebody from your crew who [settled](crew.md#settling-down) there** adds 2, for at most three of them.

| Morale | Output, growth and wages |
|---|---|
| 100 | 120% |
| 71 | 100% |
| 40 | 78% |
| 0 | 50% |

Events can lift it higher for a while.

### Supplies

Supplies make people happier, and happy people work and grow faster. **Without them a colony stops growing, and then people leave.** [Deliveries](#deliveries) can look after this for you.

| Supply | Wanted from | One unit lasts 100 people | Without it, a colony holds | Where it comes from |
|---|---|---|---|---|
| **Life Support** | Camp | 100 hours | 50 people | [Made](crafting.md#supplies-for-colonies) at an Assembly Plant |
| **Food** | Settlement | 12 hours | 100 people | Farms |
| **Consumer Goods** | Town | 120 hours | 500 people | [Made](crafting.md#supplies-for-colonies) at an Assembly Plant |

With everything people want by now, morale rests 30 higher. Each supply counts the same, so a Settlement with one of its two gets 15.

When a supply runs short:

1. **About 10 hours before** it runs out, you get a message.
2. **Once it is gone,** morale rests lower, and the colony can't grow past the number in the table.
3. **After 12 hours without,** 1% of the people leave each hour, until the number in the table is left. If your Farms grow part of the Food, fewer leave. You get a message when that starts.

As soon as the supply is there again, people stop leaving and the colony grows back. The 12 hours count back only as long as the supply is there, so a unit now and then is not enough. A shortage never ends a colony or takes its buildings, but Mines and other buildings do less without workers. Only hours in which the colony runs count, so nobody leaves while it is [paused](#while-you-are-away).

New colonies start with one Life Support, which lasts a Camp about 100 hours or more. A Settlement needs Food to grow past 100 people, so build a Farm early.

- **To get them,** make them, grow Food, or buy them from [a colony near the Core](#colonies-that-are-already-there).
- **To have them sent,** see [deliveries](#deliveries).
- **To bring supplies,** fly there with them in your hold, open **Supplies and deliveries** on the colony's page, press **Unload** and choose how many. It shows how long they last.
- **People also use your warehouse** in that system, if it has one. Buy or make supplies there and you need not carry them.
- **Food:** a level 1 Farm with all its workers feeds 2,400 people. It grows a quarter more beside water, and half as much again on or beside fertile soil. What people don't eat is stored, in up to a quarter of the colony's storage, for your other colonies or for sale to other pilots.
- **Collect ore** leaves about 50 hours of supplies behind, and all Maintenance Parts. The button is off while there is nothing else, or no room in your hold.
- Nothing is used while the colony is paused.

#### Extras

From Town up, people enjoy a little more than they need. **Nothing goes wrong without extras:** nobody leaves, morale stays as it is, and no stage asks for them.

| Extra | From | While there is some | A full colony uses |
|---|---|---|---|
| **Medicine** | Town | Mines and Labs make 15% more | 1 a day in a Town, 3 in a City |
| **Luxuries** | City | People pay 20% more in wages | 2 or 3 a day |

You [make them](crafting.md#supplies-for-colonies) from the Biosamples that [crews](crew.md) bring home. Unload them like supplies, or let **Send mine** bring them from your warehouses. **Buy the rest** never buys them. **Supplies and deliveries** on the colony's page lists them below the supplies.

#### Deliveries

A colony that [relays](travel.md#jump-relays) join to Cradle Prime gets supplies sent by itself. When it has less than about 25 hours of something left, it is filled up to about 50 hours. There is always room for this, even if ore has filled the storage.

Maintenance Parts are sent the same way, for 14 days at a time.

Choose how under **Supplies and deliveries** on the colony's page, from anywhere, for each colony:

- **Send mine** takes supplies from your warehouses in the Core and in other systems that relays join, the nearest first. It leaves what your colonies there need. You pay freight: 10% of what the goods are worth, and 10% more for each 100 LY. This is on from the start.
- **Buy the rest** buys what your warehouses lack, at twice what it is worth plus freight from Cradle Prime. This is off until you turn it on. It shows what it would cost an hour. Making your own is much cheaper.
- **Keep at least** is the balance that buying never goes below: 1,000, 10,000, 100,000 or 0 cr. Press to change it. Freight for your own goods doesn't count here.

Nothing smaller than about 12 hours of a supply is sent, so with few credits a colony may have to wait.

A colony without relays gets nothing sent, so bring supplies yourself.

### Condition and maintenance

Every colony has a **condition** from 0 to 100, shown under **Repairs** on its page or in **All details**. It stays at 100 as long as the colony has two things:

1. **Maintenance Parts.** A colony uses one a day for each 40 building levels, counting the Hub as one. A small Camp uses one every week or two, a full Town about one a day and a full City about 2.7 a day.
2. **Someone in charge.** That is you, if you played in the last 14 days, or a [governor](#governors) who had a council lately.

If either is missing, condition falls by **2 a day**. If both are there, it rises by 10 a day.

| Condition | | What it does |
|---|---|---|
| 75 to 100 | **In order** | Nothing |
| 50 to 74 | **Worn** | Ore, Food, research data and wages are 10% lower |
| 25 to 49 | **Neglected** | 25% lower. Nobody moves in, and the colony can't reach its next stage |
| 1 to 24 | **Disarray** | 50% lower, and no wages. Nobody moves in |
| 0 | **Lost** | The colony [revolts or falls into ruin](#losing-a-colony) |

- **Days count, not hours of play.** Parts are used and condition moves while you are away, also in solo while the game is closed. Production still [pauses](#while-you-are-away).
- **Every colony starts with parts** for its first 30 days, at least 5.
- **To get more,** [make them](crafting.md#supplies-for-colonies), or buy them from [a colony near the Core](#colonies-that-are-already-there). Unload them at the colony, or keep them in your warehouse in that system. [Deliveries](#deliveries) can send or buy them.
- **While you are away,** deliveries go on for 8 hours, or for as long as it takes if a governor runs the colony.
- **Repair it now** uses a day's worth of parts for each 10 points and restores the condition at once. It works from anywhere, with parts in the colony or your warehouse there.
- **Empire** shows at the top how many days your colonies can run without you, and repairs all of them with one button.
- You get a message when fewer than 5 days of parts are left, when they run out, and each time a colony gets worse.

#### Losing a colony

A colony left alone in good order lasts about 64 days, or about 50 once its parts have run out. With a Steward or Caretaker it lasts 80 to 95. Under a [Tycoon](#governors) condition falls faster, and it can be lost after 23 days.

At 0 one of two things happens. The colony's card says which, once it is falling apart:

- **It declares itself independent** if it has more than 500 people, or more than 100 and [relays](travel.md#jump-relays) to Cradle Prime or a Tycoon. It takes a new name and runs itself, as [other colonies do](#colonies-that-are-already-there). You can [win it back](#winning-a-colony-back).
- **It falls into ruin** otherwise. Its people leave. For **30 days** only you can settle on the ruins, and founding a colony there costs you half. You need a new outpost on the planet first. Then **Show me my ruins** on the planet's page finds the place. Meanwhile nobody else can build close by. After that anyone can. The buildings are gone after 90 days, but the outline of the Hub stays.

What the colony had stored is lost. Your ships, credits, warehouses and other colonies are not touched.

- **Two weeks away never cost you a colony,** whatever state it was in.
- **When you come back** after a day or more, every colony you still have is at 10 or higher, so you have time to press **Repair now**.
- **At most one colony is lost every 3 days,** the smallest first.
- **The phone app can warn you** [well before](solo-and-app.md#notifications), while the game is closed.

#### Winning a colony back

A colony that declared itself independent can come back to you within **90 days**. Earn its **trust**, up to 100. **Empire** shows how far you are and how many days are left. Only you can win it back, and after that time it is gone for good.

Open its planet and use the card **Win back**. You have to be in its system to give it goods. It pays for nothing, and takes only what earns trust.

| | Trust |
|---|---|
| **The job of the day**: a load of Maintenance Parts, Ferrite Plate, Circuitry or Titan Alloy | 15 |
| Every third day the job is to destroy 5 drones instead, anywhere outside the Core | 15 |
| **Supplies its people use**, and Maintenance Parts: as much as the colony uses in a day | up to 8 a day |

- The supplies you bring also last it, so it [grows](#colonies-that-are-already-there) instead of losing people.
- You can bring a job's goods in several trips. A job lasts 24 hours, and then a new one comes.
- With everything done every day, a colony is yours again on the fifth day. With supplies alone it takes about two weeks.
- **It comes back** at condition 50, with its land, buildings and people, new Maintenance Parts for 30 days, and nobody in charge but you. Only its own Turrets defend it again, not what its settlers added. An outpost you have on the planet becomes part of it, what it stored goes to your warehouse there, and you get back half of what its upgrades cost.
- **Another colony of yours on the same planet** stands in its way. Limits on how many colonies you can found don't.

A colony you [let go](#letting-a-colony-go), or one in ruins, can't be won back.

#### Going away

Open **Going away for a while?** in **Empire** and press **I'm going away**. A free Caretaker then runs each colony for up to 45 days before it starts to decline, as long as it has parts. With [Caretaker Systems](#caretaker-systems) it is 60 days, and a reserve fund can buy the parts. Ore, Food, research data and wages are 25% lower meanwhile. Press **I'm back** when you return, and everything is run as you left it. You need [Colony Specialisation](research.md) for this.

#### Letting a colony go

If a colony is not worth the trouble, open **All details** on its page and press **Let this colony go**, from anywhere. It asks once more first. What it has stored and half of the goods in its buildings go to your warehouse in that system. If it has no market, they go to your hold if you are there, and otherwise when you next arrive. What doesn't fit waits for your next visit. You get nothing for a grand project or monument there, so take it down first if you want half of it back. A [ward](#a-ward-for-a-colony) in its Storm Shield is lost too, unless you take it out first. The colony then runs itself or falls into ruin, by the same rule as above. You can't undo it, and you have no claim on its ruins.

### Events

Every 5 to 10 hours something happens, and you have **12 hours** to choose what to do. Restless planets have events more often. The colony's page asks you, from anywhere.

Spending credits or ore from the colony's storage is usually the safe way to raise morale. Free options tend to risk it. If you don't answer, the colony picks for itself and loses 10 morale. All choices and odds are [listed here](sites-and-events.md) (spoilers).

**Your own hand:** your first two colonies make 10% more ore, Food and research data, and pay 10% more wages, for as long as you answered their last event yourself. A colony with a [governor](#governors) has no events.

### Governors

A governor runs a colony for you. Instead of events every few hours, they ask you for a **council** now and then: two questions, answered from anywhere. Those who earn more want you more often, so pick the one who suits how often you play.

| | **Tycoon** | **Steward** | **Caretaker** |
|---|---|---|---|
| Wants a council every | 2 days | 7 days | 30 days |
| Ore, Food, research data and wages | **+10%, rising to +30%** | As usual | **-25%** |
| If the council is late | The extra is gone | -5%, and 5 more each week, down to -15% | Nothing |
| If you stay away longer | After 13 days: **unrest**. Mines and Labs stop | – | After 45 days nobody moves in any more, or 60 with [Caretaker Systems](#caretaker-systems) |
| Without a council, [condition](#condition-and-maintenance) falls after | 3 days, by 5 a day | 30 days, by 2 a day | 45 days, by 2 a day |
| Maintenance Parts | Half as many again | As usual | As usual |
| You need | Colony Specialisation [research](research.md) | Three colonies | Colony Specialisation research |
| To appoint one | 1,000 cr | 1,000 cr | Free |
| How many | 3 | Any | Any |
| Runs | One colony | [Up to 5](#one-governor-for-several-colonies) | Up to 10 |

Tap **Choose a governor** on the colony's page, and pick how often you want to be asked. You see what that governor does, and **Appoint** hires them. Each is also paid 40 cr an hour out of the colony's wages. A colony of under about 1,000 people doesn't earn that much, so its wages stop, but you never pay on top.

- **Councils:** you can hold one once half the time has passed. Empire then shows a dot. Both questions stand on one page. Tap an answer to each, see what they cost and do together, and press **Give these answers**. Every answer shows what it does before you choose, nothing is left to chance, and one of them is always free. A change in mine output lasts 2 days and replaces one that is still running.
- **A Tycoon's trust:** each council on time adds 5%, up to +30% after four. If one is late, the extra is gone until you hold a council on time. It then starts again at +10%.
- **One council puts things right:** unrest ends at once, and a Steward is back to normal.
- **Defences:** they also [keep the colony's defences up](raids.md#defences-wear-out), with Maintenance Parts from its store. Deliveries bring a few more parts for that.
- **Changing:** a governor stays for at least 7 days. Only a Caretaker can take over sooner, so appoint one before a long break. **Run it yourself** brings the events back.
- **The clock runs on while you are away**, also when the colony itself is paused. These are real days, also in solo while the game is closed.

#### One governor for several colonies

With many colonies, let one governor run several of them. You then hold **one council for all of them**, instead of one for each. A Steward runs up to 5 colonies and a Caretaker up to 10. A Tycoon runs only one.

- **To add a colony,** open one that the governor runs, tap the governor and choose it under **Let … run another**. Or tap **Choose a governor** on the other colony, and pick someone you have already. This is free.
- **How far:** all colonies must be within 150 LY of the one where the governor lives.
- **A council counts for every colony,** and costs as much for each. The page shows the costs for all of them together. If a council is late, all of them feel it.
- **Pay** stays 40 cr an hour from the wages of each colony.
- **Each colony keeps its own** people, supplies, parts and condition. You set [deliveries](#deliveries) for each one by itself.
- **A colony can't change governors while a council is late.** Hold the council first. A colony that leaves a Steward needs 7 days of service first, unless it goes to a Caretaker or another Steward.
- **If the colony where the governor lives is lost** or leaves, they move to another of their colonies.
- **Appointing someone new** offers to do it for one colony, or for all that the governor runs now. That costs 1,000 cr for each.

**Empire → Colonies and outposts** lists your colonies under the governor who runs them.

### Speciality

From Town up, a colony can do one thing better and the rest a little worse. You need [Colony Specialisation](research.md). Tap **Choose a speciality** on the colony's page.

| Speciality | 25% more | 10% less |
|---|---|---|
| **Mining** | Ore from Mines | Food, research data, wages |
| **Farming** | Food from Farms | Ore, research data, wages |
| **Science** | Research data from Labs | Ore, Food, wages |
| **Trade** | Wages, and what a [Spaceport](#spaceport) brings | Ore, Food, research data |

- **Your first choice** is free and works at once. A change later costs 5,000 cr and takes a day.
- **Suits it best** marks the one that would bring the most, with what the colony makes now.
- **Mines** gain at most 50% from everything together, so a mining colony in a rich place may gain less.
- **Different specialities under one governor** make people happier: morale is 4 higher in all their colonies with two different ones, 6 with three and 8 with all four.

### Building plans

A governor can build for you, step by step. Tap **Let your governor build** on the colony's page, choose a plan, and set how much they may spend in a day. **The budget starts at nothing**, so nothing is built without your word.

| Plan | What comes first |
|---|---|
| **Mining town** | Mines, then room for the ore |
| **Farming town** | Farms |
| **Science town** | Labs, and enough Farms to feed them |
| **City** | A bit of everything |

- **Every plan** also adds Generators, Habitats and roads when they are needed, and some Parks, Clinics and Turrets.
- **Budgets** are 1,000, 2,500, 5,000, 10,000 or 25,000 cr a day. What isn't spent is saved up for the next building.
- **Goods** come from the colony, your warehouse in its system and then, as for [deliveries](#deliveries), your other warehouses. With **Buy the rest** on, the governor buys what is still missing. Freight and bought goods come out of the same budget.
- **Your money is safe:** building stops while you have less than 10,000 cr, or less than the colony's **Keep at least**.
- **What stays yours:** founding, growing into the next stage, grand projects, monuments and Spaceports. A governor never takes anything down.
- **You can still build by hand.** The plan works around what is there.
- The colony's page says what the governor is doing, or what they wait for. Like all work in a colony, building [pauses](#while-you-are-away) 8 hours after you leave.

### What the region does

Far from Cradle, the [region](travel.md#regions) changes every colony in it. The page where you found one says how.

| Region | For a colony there |
|---|---|
| **Rich veins** | Mines dig 15% more |
| **Drone-held** | [Raids](raids.md) are one level stronger, and each level of defence makes 1 Combat Data every 3 hours |
| **Ruins** | A tenth of what Labs make is Precursor Data |
| **Stormy** | Generators give half as much again |
| **Calm** | Morale rests 5 higher |
| **Quiet** | People move in a quarter faster |

### Caretaker Systems

This [research](research.md) is for pilots with many colonies, and for long breaks:

- Every colony uses **25% fewer Maintenance Parts**.
- A Caretaker lasts **60 days** without you instead of 45.
- You can fill a **reserve fund**. Open **Going away for a while?** in **Empire** and put credits in, 5,000 at a time, up to 1,000,000. While you are away, governors buy Maintenance Parts from it for colonies that [relays](travel.md#jump-relays) join to Cradle Prime, even where **Buy the rest** is off. The page says about how many days it lasts. You can take it all back at any time.

## While you are away

Outposts and colonies work for **8 hours** after you leave, then pause until you return. Events wait too. Only [maintenance](#condition-and-maintenance), the [wear of defences](raids.md#defences-wear-out) and governors' clocks go on, and up to 3 [raids](raids.md) can come, 4 days apart.
