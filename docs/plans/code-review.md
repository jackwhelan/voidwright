# What is left of the code review

On 31 December 2026 a reviewer opened 24 issues, 92 and 94 to 116. Jack left it to Claude which to do. The bugs are fixed, but for one. This page says when the rest fits, so that nobody has to sort them again.

| Issue | When | Why then |
|---|---|---|
| [100](https://github.com/jackwhelan/voidwright/issues/100), two devices looking at different planets | Right after [expeditions](next-ten.md) | Expeditions change the same code. Until then, opening a planet on one device can stop the other from showing changes on its own planet. Opening it again helps. |
| [114](https://github.com/jackwhelan/voidwright/issues/114), test the client against real server messages | After the features now being built | They all add to the messages. |
| [112](https://github.com/jackwhelan/voidwright/issues/112) and [113](https://github.com/jackwhelan/voidwright/issues/113), split up `app.ts` | With the later pass over the interface | It rewrites these screens anyway, and splitting them now would collide with every feature. |
| [115](https://github.com/jackwhelan/voidwright/issues/115), compare more previews with the server | With the next change to routes or workshops | The test already fails if a whole table is left out. |
| [116](https://github.com/jackwhelan/voidwright/issues/116), browser tests | Add to `npm run test:browser` as needed | It covers offline play and resetting. Touch controls and losing the connection are missing. |
| [110](https://github.com/jackwhelan/voidwright/issues/110), drawing on phones | When an old phone is tried | It needs measuring on one. |
| [12](https://github.com/jackwhelan/voidwright/issues/12), load tests | [Launch step 2](launch.md#step-2-load-tests) | Before strangers join. |

## Server speed

Issues 105 to 109 asked whether some loops are too slow. They were measured with 100 pilots online and 400 registered (`BenchmarkLoad`), and closed. A step has 50 ms, and took 12 to 16 ms on a 4-core machine.

| Part | Share of the time |
|---|---|
| Building what each pilot is sent | 56% |
| - of which turning the pilot's own fields into JSON, changed or not | 36% |
| - of which looking through every pilot for those in sight (106) | 4% |
| - of which stations and market orders (107) | 5% |
| Playing the step itself (108) | 11% |

What colonies demand (109) took 2% with 20,000 colonies. So if the server ever needs to be faster, start with the pilot's own fields.
