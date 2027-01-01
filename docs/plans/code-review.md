# What is left of the code review

On 31 December 2026 a reviewer opened 24 issues, 92 and 94 to 116. Jack left it to Claude which to do. The bugs are fixed. This page says when the rest fits, so that nobody has to sort them again.

| Issue | When | Why then |
|---|---|---|
| [112](https://github.com/jackwhelan/voidwright/issues/112), split up `app.ts` | After the new interface | The station, colonies, Empire, menus, guide and the selected target have their own files since 1 January 2027. What starts and ends a game still sits in `app.ts`. [113](https://github.com/jackwhelan/voidwright/issues/113) is done: `selection.ts` describes a target once, for the phone and the wide screen. |
| [12](https://github.com/jackwhelan/voidwright/issues/12), load tests | [Built and run here](load-tests.md). The final run waits for a rented server | Before strangers join. |

## Tests that hold the app to the server

- **Messages** (114): `tests/messages.test.ts` replays what the real server sent through the client's own code.
- **Previews** (115): `tests/previews.test.ts` compares jumps, relay roads and workshop jobs with what they then took, down to one credit or one unit short. Storage that is too full for what a job makes has no preview.
- **Touch** (116): `npm run test:browser` also plays online, on a server of its own: selecting, docking, sheets, pinching, the map, coming back, switching to solo and losing the connection. A failure leaves a picture and a trace in `test-results/`.

## Drawing speed

Issue 110 asked whether two parts of drawing are too slow for phones. They were measured on 1 January 2027 in Chromium with a phone's screen, its processor slowed four times, and the detailed pictures off. Two scenes were used: Cradle with 50 pilots, and a station where 20 others were in the system.

| | Cradle, 50 pilots | By a station, 20 pilots |
|---|---|---|
| The game's own work for a frame, half of them / 99% | 6.9 / 15.9 ms | 6.3 / 15.3 ms |
| Smoothing the movement of ships and beams | below 1% | below 1% |
| Working out a station's tiles | not in view | 3.6% |
| Collecting garbage | 1.0% | 0.9% |

Neither part is worth making faster. Almost everything else is painting, which depends on the graphics chip, so only a real phone tells how that goes. On **Automatic**, the game lowers its graphics quality by itself when frames are slow.

## Server speed

Issues 105 to 109 asked whether some loops are too slow. They were measured with 100 pilots online and 400 registered (`BenchmarkLoad`), and closed. A step has 50 ms, and took 12 to 16 ms on a 4-core machine.

| Part | Share of the time |
|---|---|
| Building what each pilot is sent | 56% |
| - of which turning the pilot's own fields into JSON, changed or not | 36% |
| - of which looking through every pilot for those in sight (106) | 4% |
| - of which stations and market orders (107) | 5% |
| Playing the step itself (108) | 11% |

[Load tests in an old world](load-tests.md#what-was-measured-on-1-january-2027) later found bigger costs, which are fixed.

What colonies demand (109) took 2% with 20,000 colonies. So if the server ever needs to be faster, start with the pilot's own fields.
