# Concepts: the big ships

[Back to bigger ships](../capital-ships.md). Pictures of the seven ships of classes 3 to 6, drawn from the "Looks" paragraph of that plan. **All of them are in the game now, with a shape for every part they carry.** They are drawn in `src/client-view/art/ship-hulls.ts`.

Jack saw them on 30 December 2026 and said "They look great". That covers the looks. Names, classes and numbers are still proposals.

![All seven ships to scale, beside a Kestrel and a planet](scale.jpg)

| Frigates | |
|---|---|
| ![Halberd](halberd.jpg) | ![Auger](auger.jpg) |

| Cruisers | |
|---|---|
| ![Rampart](rampart.jpg) | ![Caravan](caravan.jpg) |

| Capital ships | |
|---|---|
| ![Monolith](monolith.jpg) | ![Haven](haven.jpg) |

| Flagship |
|---|
| ![Leviathan](leviathan.jpg) |

## What is here

| File | What it is |
|---|---|
| `hulls.js` | The shape and paint of each ship, in the same form as `src/client-view/art/ship-hulls.ts`, and helpers for batteries, deck houses and parked ships |
| `draw.js` | Puts those shapes into the game's own ship shader and lays out the pictures |
| `render.mjs` | Draws the pictures again: `node docs/plans/ship-concepts/render.mjs`, with ship names or `scale` to draw only some. It needs Playwright, which this repository does not install. |

`draw.js` changes the game's shader by searching for pieces of its text. If the shader changes, it stops with "no match" and needs adjusting.

## Still missing

**Part bays.** The mounts and batteries match the plan on every ship. The bays do not yet:

| Ship | Bays in the plan | Bays drawn |
|---|---|---|
| Halberd, Auger, Rampart | 5, 6, 6 | All |
| Caravan | 10 | All, as its ten round tanks |
| Monolith | 8 | 6 here, all in the game |
| Haven | 12 | 4 here, all in the game |
| Leviathan | 14 | None here, all in the game |

**Before they can go in the game**, in [steps 6 to 10](../capital-ships.md#steps):

- Hangar openings on the Caravan, Monolith and Leviathan. Only the Haven shows where small ships go.
- Batteries and bays as small pictures of their own, as [the plan](../capital-ships.md#drawing-them) asks from class 4. Here they are part of the hull, always filled, and the batteries cannot turn.
- Outlines, both for devices without a graphics chip and for hits along the hull.
- The damaged, dark and crippled looks, and the building stages. The damage shader has not been tried on these hulls.
- Speed. These drawings take up to 220 steps for each ray of light, where the game takes 64. Nothing has been timed on a phone.
