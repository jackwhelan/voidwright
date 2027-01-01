# Trading

There are two ways to trade: with the **exchange**, which is run by the game, and with **other players**, who often pay more.

## The exchange

Dock at any station with a market and open **Trade**. Goods in your hold come first, then those stored here, then the rest.

- It buys Core ores at **40%** of the market price, and everything else at **50%**. It does not buy things that pilots [make](crafting.md).
- It sells only Ferrite, Silicate, Carbon and Deuterium, at **double** the market price.
- Each unit you sell lowers the price by 0.22 percentage points. Buying raises it by the same.
- Prices drift back to normal within a few minutes.
- Prices stay between 65% and 175% of the base price.

**Sell everything**, at the top, sells everything except relics, research data and things you made, so you can't lose those by accident.

Each good is one line. Tap it to open it, pick **Sell**, **Buy**, **Store** or **Load**, set how many with the slider or type a number, then press the button below. If you have some in your hold and some in your warehouse, the hold is sold first.

### Your allowance

The exchange buys up to **24,000 cr** of goods from you, then stops. The allowance refills by **6,000 cr an hour**. Other players' orders do not count towards it. What [colonies run by the game](colonies.md#colonies-that-are-already-there) pay you for supplies does count.

**In multiplayer these amounts change.** Once a day the server compares the credits each active player holds, on average, with a week earlier:

| Credits per active player | Everyone's allowance |
|---|---|
| Grew by more than 5% | Goes down by 10% of the normal amount |
| Shrank by more than 5% | Goes up by 10% of the normal amount |
| Anything between | Stays the same |

It stays between **12,000 cr** (refilling by 3,000 an hour) and **48,000 cr** (refilling by 12,000). **How selling works**, at the bottom of the Market, shows today's amounts. When the allowance is low, selling to other players matters more.

### Where to sell

Normal price as a share of the base price:

| Good | Core | Frontier | Deep Void |
|---|---|---|---|
| Ferrite Ore | 100% | 142% | 160% |
| Silicate Crystal | 100% | 142% | 160% |
| Carbon | 100% | 142% | 160% |
| Deuterium Ice | 100% | 125% | 145% |
| Titanite | 115% | 92% | 105% |
| Cobalt | 118% | 95% | 100% |
| Helion-3 Isotope | 118% | 90% | 105% |
| Aetherite Alloy | 122% | 115% | 88% |
| Iridium | 122% | 115% | 90% |
| Thorium | 122% | 110% | 90% |
| Voidglass, Chronite and Neutronium | 122% | 115% | 90% |
| Precursor Relic | 122% | 115% | 105% |
| Research data | 100% | 110% | 120% |

So take the dearer ores back to the Core. Ferrite, Silicate and Carbon fetch more further out, once someone has built a market there. [Colonies](colonies.md) raise ore prices in their system by up to 38 percentage points.

## Warehouses

You have a private warehouse in every system with a market. Each holds **2,000 m³** (3,000 with Brokerage). A [Space Elevator](colonies.md#grand-projects) in a City of yours adds 10,000 m³ there.

- **Store** moves goods in from your hold, and **Load** takes them out.
- Goods stay where they are. To move them, carry them, use an [AI hauler](fleet.md), or [pay a pilot](hauling.md#pay-someone-to-move-your-goods-multiplayer).
- Your warehouse is safe when you lose your ship.
- If the market closes, you get your goods back when you next visit, as far as they fit in your hold.

## Player orders (multiplayer)

At a station, open **Trade**, then **Other pilots' orders**, then **Place an order**. Choose buy or sell, a price for each unit and a quantity. You can trade every ore, part and crate.

- It trades at once with the best matching orders, always at the price of the order that was already waiting.
- It never trades with your own orders. If yours is next in line, cancel it first or trade less.
- Whatever is left waits for up to **7 days**, and works while you are offline.
- Sold goods come from your warehouse first, then your hold. Bought goods go to your warehouse **in that system**.
- You can have **20** open orders (40 with Brokerage).
- You can cancel an order from anywhere and get everything back except the listing fee.

| Fee | Who pays | How much |
|---|---|---|
| Listing fee | Whoever leaves an order waiting | 1% of its value |
| Sale fee | The seller | 3% |
| Station tax | The seller | 0–10%, set by the station's owner |

**Example.** The exchange pays about 42 cr for Helion-3 in the Core. If another player buys at 60 cr, you keep about 58 cr after the sale fee.

**Prices of the last 7 days** shows averages.

To give credits to another pilot, dock in the same system and use **Send credits to a pilot** at the bottom of Orders.
