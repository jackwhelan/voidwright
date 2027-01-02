# Combat

Drones guard derelicts in the Frontier and Deep Void, in groups that fight together. They also [ambush](#ambushes) pilots who work in one place for too long, and [attack convoys](#distress-calls). Players cannot attack each other.

## Fighting a drone

You fly, aim and shoot yourself, in **combat mode**. Press **Combat** (`F` on a keyboard), or select a drone and press **Attack**.

| | Computer | Phone |
|---|---|---|
| Steer | `W` `A` `S` `D` or arrow keys | Left thumbstick |
| Aim | Mouse | Right thumbstick |
| Fire | Hold the left button | Push the right thumbstick |
| Leave combat mode | `F` or `Esc` | **Leave combat** |

Docking or jumping also leaves combat mode. If a drone hunts you, the **Combat** button pulses, but your controls never change by themselves.

**Doing nothing loses.** Outside combat mode, or while you hold fire, your ship only shoots back at whatever hunts it, at about a fifth of your own rate. It never dodges or chases.

What matters in a fight:

- **Keep moving, and change direction.** Drones aim at where you are heading.
- **Aim ahead** of a moving drone. They weave from side to side.
- **Watch your heat.** The ring around your ship fills while you fire. A full ring means the weapon has overheated and must cool completely, so fire in bursts.
- **Break off to recover.** Shields absorb damage first, then your hull. For 4 seconds after a hit your shield recharges at a quarter of its speed. A drone's shield does not recharge at all in that time.
- **Look at the ship.** Scorch marks appear at 75% hull and spread at 50% and 25%. Below 50% a ship smokes, and below 25% it burns. Drones smoke and burn too, so you can see which one is nearly done, and which friend needs help.
- **A shot wakes the whole group.** For 6 seconds after you hit a drone, it and its group notice you from twice as far.
- **Get out of the red band.** Heavy attacks always warn you first. A Sentinel marks the path of its beam 1.5 seconds before it fires, and stops moving while it charges, so it is also your best chance to hit it.
- **Pick your target.** Some drones protect or repair the others. Deal with those first.

## Choosing a weapon

There are four kinds, each in three tiers, and a fourth tier made with [Hive cores](#hive-cores). The kind decides how you fight, and the tier how hard you hit. [Prices and numbers](ships.md#modules) are with the other modules.

| | Autocannon | Railgun | Lance | Missiles |
|---|---|---|---|---|
| Fires | A steady stream | One heavy shot every 1.2–1.4 seconds | A beam that hits at once | One missile every 1.25 seconds |
| Range | Medium | Long | Short | Medium |
| Against shields | +20% | -20% | – | -10% |
| Against hulls | -15% | +30% | – | – |
| Ignores armour | 10% | All of it | Half | Half |
| Overheats after | 8 seconds | 6 seconds | 5 seconds | Never, but the rack runs out |

- **Autocannon**: forgiving. A miss costs you little.
- **Railgun**: stay out of reach and make each shot count. Safe, but slow.
- **Lance**: the most damage, if you dare to get close. Damage doubles over 2.5 seconds on target, shown as **Focus**, and fades when you slip off. Dodge while holding the beam steady.
- **Missiles**: they turn towards the nearest drone ahead of them, so rough aim is enough. A hit does half damage to other drones close by. The rack rebuilds one missile every 5 seconds and is filled when you dock. Wardens and Sentinels shoot some of them down.

### Several weapons

You can put a weapon in every [mount](ships.md#slots). They all fire together when you hold fire.

- **Each one after the best adds less**: 25% of its damage for the second, 15% for the third and 10% each for the fourth and fifth. Four equal weapons do 1.5 times the damage of one, and five do 1.6 times. Mixing kinds does not change that.
- **The best is the one with the most damage.** Missile racks count for less there, because they run empty. A short-range weapon that is your best still leaves the others weak when you fight from further away.
- **Weapons of one kind fire as one**, at the range and rate of the best of them. Missile racks also share one magazine.
- **Weapons of different kinds** each keep their own range and rate. A thin circle shows each range. An autocannon beside a railgun covers both shields and hulls.
- **They share one heat ring.** It fills at a rate between those of your weapons, mostly that of the strongest.
- A mount with a weapon in it is a mount without a mining laser.

Change weapons on the **Your ship** page of a station, or keep [several ships](ships.md#your-ships) ready.

## Drones

Red arrows at the edge of the screen point to drones you cannot see.

Drones attack when you come close enough, and lose interest when you leave. Select one to see its armour, its attacks and a tip.

| Drone | What it does | How to beat it |
|---|---|---|
| **Patrol drone** | Circles you and shoots | Keep moving and lead your shots |
| **Swarm drone** | Weak, but 4 to 6 of them surround you | Never stand still. Missiles hit several at once. |
| **Marksman** | A dashed line follows you for 1.3 seconds, then turns into a solid band and fires 0.7 seconds later | Change direction when the band turns solid, or get close: it is slow |
| **Warden** | Drones inside its blue circle take 70% less damage | Break its shield, which ends the cover, or draw the others out |
| **Mender** | Repairs the most damaged drone near it by 9 hull a second | Destroy it early. It cannot repair itself. |
| **Minelayer** | Runs in a wide circle and drops a mine every 1.6 seconds | Do not follow it. Cut across the circle. |
| **Snare** | Nobody can jump or dock inside its violet circle, which reaches 600 in every direction. A jump that is charging waits. It hides behind the strongest drone of its group. | Fly round its guard and destroy it, or run: every small ship is faster |
| **Sentinel** | Strong gun, armour, and a wide beam | Leave the red band, and shoot while it stands still |
| **Hive carrier** | The boss of a [Hive nest](#hive-nests). Launches more drones the weaker it gets. | Bring friends |

A Marksman or Mender hides behind a Warden if its group has one. A Snare hides behind whatever is strongest.

**How to tell them apart.** The Hive grows its ships: dark red flesh, pale claws and a fire inside. Most glow orange, and three that change a fight have a light of their own:

- **Green** lights: a Mender. Shoot it first.
- **Blue** lights on a round, spiked shell: a Warden.
- **Violet** lights in an open ring: a Snare.
- One long, thin horn in front: a Marksman. Wide wings and a beak: a Sentinel.

**Mines** arm after 1.5 seconds and turn orange. Coming within the dashed circle sets one off. They vanish after 16 seconds.

| | Hull | Shield | Armour | Damage a second | Heavy hit | Weapon range | Speed | Notices you at |
|---|---|---|---|---|---|---|---|---|
| Patrol drone | 165 | 100 | – | 11 | – | 240 | 155 | 320 |
| Swarm drone | 42 | – | – | 4 | – | 150 | 205 | 340 |
| Marksman | 145 | 90 | 15% | – | 65 | 504 | 110 | 480 |
| Warden | 240 | 175 | 30% | 7 | – | 250 | 130 | 360 |
| Mender | 120 | 65 | – | 4 | – | 320 | 140 | 360 |
| Minelayer | 155 | 100 | – | 7 | 55 a mine | 280 | 185 | 380 |
| Snare | 265 | 130 | 15% | 4 | – | 320 | 90 | 640 |
| Sentinel | 460 | 265 | 35% | 24 | 120 | 310 (beam 420) | 125 | 380 |
| Hive carrier | 16,000 or 22,000 | 1,500 or 2,500 | 30% | 30 | 140 | 420 (beam 700) | 55 | 800 |

**Armour** keeps out that share of damage to the hull. It does nothing for shields.

### Where they are

- **Frontier**: one group a system. Most are 1 or 2 patrol drones, sometimes with a Mender, Marksman or Minelayer. One kind of group is a swarm of 6.
- **Deep Void**: a Sentinel leads the group at the first derelict. Near the Frontier it has 1 to 4 others with it, and further out 3 to 7. A second derelict has a Frontier group.
- **Outer arms and far reaches**: the first group usually has two Sentinels in the outer arms and up to three in the far reaches, with Wardens and Menders. In [Drone-held regions](travel.md#regions) it is one hazard level stronger, and every derelict has a full group.

### What they carry

| Drone | Goods | Combat Data |
|---|---|---|
| Patrol drone | 4–8 Helion-3, 3–6 Deuterium | 5 |
| Swarm drone | 1–2 Deuterium | 1 |
| Marksman | 5–9 Helion-3, 4–8 Silicate | 6 |
| Warden | 6–10 Helion-3, 6–12 Ferrite | 8 |
| Mender | 4–8 Helion-3, 4–8 Silicate | 6 |
| Minelayer | 5–9 Deuterium, 6–12 Ferrite | 6 |
| Snare | 2–4 Aetherite, 5–9 Helion-3 | 8 |
| Sentinel | 4–7 Aetherite, rarely a relic | 10 |
| Hive carrier | 8–14 Aetherite | 40 |

Fit **shield II** before you go looking for a fight, because Frontier radiation strips a starter shield anyway. With it, and a starter weapon, you can beat one or two patrol drones or a swarm if you keep dodging. Two patrol drones with a Mender are likely to kill you. Leave Sentinels until you have better gear.

**To do better:**

- Fit a **tier II weapon** for twice the damage. A tier I weapon of another kind costs little, so try one first.
- Fly an **Aegis** for 40% more damage, and four mounts.
- Fill your spare mounts with [more weapons](#several-weapons). Two of tier I cost less than one of tier II, but one of tier II hits harder.
- Carry a railgun or lance against armour.
- Use [research](research.md): Target Analysis, Point Defence, Quiet Running and Damage Types.
- Ion rounds strip shields and breaching rounds crack hulls. You can load only one at a time.

**To escape:** dock, jump, or fly out of range. Steering cancels a jump that is charging.

## Ambushes

Mining and salvaging outside the Core attract drones. **Ambush risk** rises only while your ship is actually doing one of the two, and shows at the top of the screen from 25%.

| | Frontier | Deep Void |
|---|---|---|
| Work until drones come | 7 minutes | 5 minutes |
| Who comes | 1 or 2 patrol drones, 4 swarm drones, or a mix | 3 to 5 drones, usually led by a Warden or Sentinel far from the Core |

Mining [very rare ore](mining.md#very-rare-ore) raises it five times as fast, so drones come after a minute.

At 100% you get a **20-second warning**. Dock or jump before it ends and they never arrive. Otherwise they appear close by and hunt you.

Inside a [nebula](travel.md#nebulae) the risk rises at half the speed, and all drones notice you from half as far.

- The risk belongs to one system. Selling your load and coming back does not lower it.
- Working in another system starts again from zero. So does an ambush, or escaping one.
- Pilots of [capital ships](capital-ships.md#the-hive-comes-looking) are also hunted for the size of their ship.
- Ambushers leave 45 seconds after they lose you. If you destroy them, they leave wrecks as usual.
- About half of all ambushes bring a **Snare**, and the message says so. You can't [jump away or dock](#drones) until you destroy it or leave its circle. In a small ship, turn and run straight away from it: you are out within 3 to 8 seconds, if you don't wait. Docking or jumping during the 20 second warning still avoids it.
- If you have found two traces of a [Hive hunter](hunters.md), it may come in place of an ambush in its region.
- Your AI miners and haulers are never ambushed.

## Distress calls

Convoys come under attack in the Frontier and Deep Void, about every 15 to 25 minutes while you are out there. In multiplayer, **every pilot within 60 light years gets the call**. It puts the system on your map, and shows the hazard and the time left.

1. Press **Show on map**, then jump there. You have **10 minutes** before the convoy is lost. That clock stops while a pilot is in the system.
2. Press **Fly there** to reach the convoy.
3. Destroy 2 or 3 waves of drones. They shoot the convoy unless they are busy with you, so draw them away.

The convoy has 1,200 hull and cannot be repaired. If it is destroyed, nobody is paid.

| Hazard | Waves | Each helper gets |
|---|---|---|
| 1 | 2 | 300 cr, 15 Combat Data, 12 Helion-3 |
| 2 | 2 | 600 cr, 30 Combat Data, 20 Helion-3 |
| 3 | 3 | 1,000 cr, 50 Combat Data, 15 Aetherite |

You count as a helper once you have done **100 damage** to the attackers. Shares are not split, so more pilots means more rewards. Each extra pilot also brings one more patrol drone in every wave, up to 4. Two pilots in [frigates](ships.md#what-is-different-about-a-frigate) count as three.

Credits are paid at once. Goods go to your warehouse at Cradle Prime. Press **✕** to hide a call you do not want.

## Raids

Drones also raid outposts, colonies and stations outside the Core. You can fight them off there for a reward: see [Drone raids](raids.md#fighting-a-raid). They come from [Hive strongholds](strongholds.md), which pilots can destroy.

## Daily bounties

The **Jobs** tab of any station lists three bounties from the game, two in the Frontier and one in the Deep Void. Everyone has the same three, and new ones appear every day at midnight UTC.

| | Credits | Goods |
|---|---|---|
| Easy, Frontier | 100 | 10 Combat Data and some common ore |
| Hard, Frontier | 200 | 15 Combat Data, 10 Helion-3 |
| Deep Void | 400 | 35–40 Combat Data, 8 Aetherite |

There is nothing to accept or hand in. A drone counts if you did at least 20% of the damage it can take, so pilots who fight together all get credit. In a [wing](wings.md#fighting-together) any damage counts. Ambushers and convoy attackers count too. Each bounty pays once a day, in the same way as a distress call.

## Hive nests

Hard fights for a group, for **Hive cores**. Only [strongholds](strongholds.md) are harder. There are three nests at a time, each asleep in a system of its own:

| Nest | Where | You need |
|---|---|---|
| Frontier | Any Frontier system | Tier II weapons and shields |
| Deep | 30–100 LY from the centre of the Core | A Meridian with shield III, and tier III weapons |
| Far | 100–180 LY from the centre of the Core | The same |

Nests are built for **3 well-equipped pilots who dodge**. Each pilot after that adds 2 drones to every wave, and makes the carrier 45% tougher once they have done their part, up to 15 pilots. A [frigate](ships.md#what-is-different-about-a-frigate) counts as one and a half pilots, a [cruiser](cruisers.md) as two and a half, and a [capital ship](capital-ships.md) as four. Beating a nest alone is possible in the Frontier with tier III gear and a lot of skill.

### Finding and waking one

1. **Scan** near it, or fly into its system. It then stays on your map.
2. Press **Fly there**, then **Wake the nest** once you are close.
3. **Every pilot online is called**, wherever they are, and has **5 minutes** to get there. If you are the only one online, or playing solo, it wakes after 10 seconds.

### The fight

- **Three waves** of up to 13 drones. The next comes about 8 seconds after you clear one.
- **The Hive carrier.** It is slow, but its beam reaches 700. It launches swarm drones every 30 seconds. At two thirds and at one third of its hull it launches more, faster, with a Mender and later a Marksman among them. No more than 14 are around it at once.
- What it launches leaves no wrecks and counts for no bounty, so go for the carrier.
- The carrier shoots down a missile every 8 seconds.
- In the Deep and the Far nest, the drones hit the biggest warships harder: a [Monolith](capital-ships.md) takes 1.4 times the damage, and a [Leviathan](capital-ships.md#the-leviathan) 1.8 times. Alone and well flown, a Leviathan loses about a quarter of its hull there and a Monolith about half. If you sit still and never brace, expect to lose about 40% and 70%. All other ships take the usual damage.

If no pilot is in space there for 2 minutes, the nest goes back to sleep at full strength, and nobody can wake it for another 2 minutes. Solo works the same way.

### What you earn

Everyone who has done **500 damage** to the nest's drones gets a full share, wherever they are when the carrier falls:

| Nest | Hive cores | Credits | Goods |
|---|---|---|---|
| Frontier | 1 | 1,500 cr | 40 Combat Data, 40 Helion-3 |
| Deep and far | 2 | 3,000 cr | 80 Combat Data, 25 Aetherite |

Cores and goods go to your warehouse at Cradle Prime. The carrier's wreck is open to anyone.

A beaten nest returns after **3 days**, in another system. It has to be found again.

### Hive cores

Cores turn a tier III module into a [tier IV one](ships.md#tier-iv-modules), the best there is. The [wreck](#wrecks) of a [named hunter](hunters.md) hides a finished Hive Lance IV about once in fifty. You can trade cores with other players.

## Wrecks

A destroyed drone leaves a wreck. Drones destroyed close together share one. Press **Salvage** to take what fits. The rest stays there. Drones come back after about a day, and never while someone is in the system. Returning drones carry no relics.

**Stay beside the wreck to find more.** A ring with two marks fills around it:

| You stay for | You get |
|---|---|
| A moment | The goods |
| 8 seconds | Half the Combat Data again |
| 20 seconds | Perhaps a part |

How likely a part is, and of which tier, depends on the **class** of the Hive ship. Parts to build with go into the [workshop](crafting.md). The rest are finished [modules](ships.md#modules) in a crate, which you unpack at a market.

| Class | Ships | Any part | To build with | Tier I | Tier II | Tier III | Tier IV |
|---|---|---|---|---|---|---|---|
| **Swarm** | Swarm drone | 3% | 3% | – | – | – | – |
| **Light** | Patrol drone, Mender, Minelayer, Marksman | 12% | 9% | 2% | 1% | – | – |
| **Heavy** | Warden, Snare | 30% | 20% | 5% | 5% | – | – |
| **Elite** | Sentinel | 45% | 33% | 4% | 8% | – | – |
| **Capital** | Hive carrier | 100% | 75% | – | 20% | 5% | – |
| **Hunter** | A [hunter with a name](hunters.md) | 100% | 42% | – | 38% | 18% | 2% |

Each ship has parts of its own, the likeliest first:

| Ship | To build with | Modules |
|---|---|---|
| Swarm drone | Circuitry | None |
| Patrol drone | Hull Frame, Circuitry | Side Thrusters I, Twin Autocannon II |
| Mender | Circuitry | Shield Booster I, Shield Booster II |
| Minelayer | Hull Frame | Cargo Rack I, Expanded Hold II |
| Marksman | Circuitry, Power Unit | Side Thrusters I, Focused Lance II |
| Warden | Heavy Frame, Power Unit | Plate Armour I, Rad-Hardened Aegis II |
| Snare | Power Unit, Reactor Cell | Side Thrusters I, Phase-Slip Drive II |
| Sentinel | Power Unit, Reactor Cell, Grav Coil | Plate Armour I, Rail-Pulse Turret II |
| Hive carrier | Reactor Cell, Grav Coil | Seeker Rack II, Bulwark Armour III, Lattice Booster III |
| Hive hunter | Reactor Cell, Grav Coil | Seeker Rack II, Rad-Hardened Aegis II, Rail-Pulse Turret II, Bulwark Armour III, Lattice Booster III, Grav Thrusters III, Hive Lance IV |

The game does not show these numbers on the ships or their wrecks.

- **Ships that share a wreck** each have their own chance, but there is **one part in it at most**, the dearest. A Warden and a Sentinel together make 62%.
- **Being hit or flying off ends the search.** You keep what you have, and can start the ring again.
- Your [ambush risk](#ambushes) rises while you search.
- Whether there is a part was settled when the ship died, so searching twice does not help. If another ship falls beside a wreck you have searched, you can search it again.
- What a carrier or a stronghold launches leaves no wreck.
- Anyone may search a wreck. Whoever gets to a mark first has what is there.
- An empty wreck that nobody searches is gone after 5 minutes.
- Wrecks of ships have nothing hidden in them. There the button says **Take the cargo**.

## Repairs

- On the **Ship** tab of a station with a market: 2.5 cr for each point of hull. Armour does not make it dearer: a ship at half hull costs the same to repair with or without it.
- **Field Repairs** research: press **Patch hull** to fix 2 points for each Ferrite in your hold. You must be clear of drones and hazards.

## Losing your ship

| | In the Core | Outside, insured | Outside, not covered |
|---|---|---|---|
| Hull and fitted modules | Kept | **Lost**, and you are paid 60% of their value | **Lost** |
| Tuning | Kept | **Lost** | **Lost** |
| Cargo | Kept | Left in your wreck | Left in your wreck |
| Rover on the ground | Lost with its haul | Lost with its haul | Lost with its haul |
| [Crew](crew.md#leaving-them-there) on the ground | Waits 7 days | Waits 7 days | Waits 7 days |
| The ship's insurance | Kept | Used up | Lost with the ship, but the Vesper keeps its own |

A [cruiser](cruisers.md#losing-one) or a [capital ship](capital-ships.md#losing-one) is never lost, only crippled. If you lose a small ship near your [Haven](capital-ships.md#the-haven-as-a-home), you wake aboard.

You wake up docked at Cradle Exchange, repaired, with at least half a tank. If you lost your ship, you fly the free Vesper with whatever you left on it. Your other ships and what is on them, spare modules, your credits and your warehouses are safe.

With **[Shielded Holds](research.md#shipwright)**, a quarter of each good in your hold goes to your warehouse at Cradle Prime instead of the wreck. Relics and Hive cores are never saved. Goods you carry for a [haul job](hauling.md) are, but you still owe all of them.

Your wreck stays where you died until someone empties it, and **anyone can take it**. Fly back and look under **Nearby** to find it.

## Leaving a fight (multiplayer)

You are in combat for **15 seconds** after a drone last targeted you, hit you, or you fired. If you disconnect during that time, your ship stays in space for up to 15 seconds and can still be destroyed. Docking or jumping ends combat at once. Neither works inside a [Snare's](#drones) circle. If you press **Dock** there, your ship waits at the station and docks as soon as it is free.

## Automatic defences

[Station turrets](stations.md), [outpost and colony turrets](colonies.md#upgrades) and [AI escorts](fleet.md) shoot drones for you while a player is in the system. Their kills leave wrecks as usual.
