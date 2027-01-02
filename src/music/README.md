# The game's music

Put a track in with the script, which makes every track equally loud and small enough for a phone:

```bash
scripts/add-music.sh ambush "Some Track.wav"
```

That makes `ambush-some-track.mp3` here. Nothing else has to change: **the first word of the name decides when it plays.** With several tracks for one situation the game picks a different one each time. Without a track of its own, a situation uses the next one in the last column. While this folder has no tracks, the game has no music and the settings don't mention it.

| Name | Plays | How | Without one |
|---|---|---|---|
| `explore` | Flying around, the map, and everything not below | Goes on where it stopped | Silence |
| `jump` | From charging a jump until arrival | From the start each time, at once | `explore` goes on |
| `fight` | Small fights that aren't an ambush: drones that live here and hunt you | From the start, at once | `ambush`, then `battle`, then `explore` |
| `ambush` | Drones of an ambush, on their way or here | From the start, at once | `fight`, then `battle`, then `explore` |
| `battle` | Hive nests, strongholds, raids, convoys under attack, and a Hive carrier after you | From the start, at once | `ambush`, then `fight`, then `explore` |
| `menu` | The main menu | Goes on where it stopped | `explore` |
| `station` | Docked | Goes on where it stopped | `explore` |
| `planet` | Looking at a planet, with its rover, crew or colony | Goes on where it stopped | `explore` |

- Fight music lasts 7 seconds longer than the danger. Docking or jumping away ends it at once.
- A track that reaches its end begins again, or the next one does.
- **Write down below where each track comes from and under which licence.** This repository is public, and the app and the website hand the files out, so the licence has to allow that.

The code is in `src/client-view/music.ts`.

## Where the tracks come from

None yet. Jack brings them.
