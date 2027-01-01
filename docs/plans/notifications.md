# Plan: phone notifications

[Back to the plans](README.md). Messages on the phone while the game is closed. **The first step is built.**

**Said by Jack:** phone notifications before strangers join (31 December 2026), and phone notifications next, first asking whether Firebase is needed (1 January 2027).

## No push service is needed for most of it

What happens to a pilot who is away follows from how they left:

| What | Known in advance | Why |
|---|---|---|
| A colony wears down, falls into disarray, is lost | Yes, to the minute | Parts, councils and the owner's absence run on fixed clocks |
| A raid arrives | Yes, when. Not which of several places | The raid clock runs at a fixed pace. The place depends on the ore there. |
| Research, workshops and shipyards finish | Yes | They run on while the pilot is away |
| The pilot played on another device since | No | Only the server knows |
| Another pilot calls for help, buys an offer or finishes a contract | No | It depends on others |
| The server was down, so its clocks stood still | No | Warnings then come too early, never too late |

So the server's rules work out a list of messages, `snapshot.ahead` (`server/internal/sim/ahead.go`). It says what to show and in how many seconds, if the pilot stopped playing now. The app keeps the newest one and hands it to the phone when the game closes, like alarms. In solo the same rules run on the phone, so it is the same there. When the player comes back, all of them are taken away.

Checking the server now and then in the background was considered and left out. Android allows it every 15 minutes at best and often much less, so it is worse than either way.

## What was built

On 1 January 2027, for Android.

- **Colonies:** a day before one starts to fall apart, 7 days before disarray, 7 days and 1 day before it is lost, and when it is lost. Colonies to which the same happens within 7 days share a message.
- **Raids:** 2 hours before the drones arrive, only if they would take something. Two hours because Android may show a message up to an hour late. Exact alarms need a permission that is meant for alarm clocks.
- **Finished work:** research, workshops, and ships that are finished or wait for parts. Within an hour they share a message.
- **Quiet from 22:00 to 08:00**, which can be turned off. Messages wait until the morning. A raid at night is told of at 21:30 the evening before.
- **Nothing is on until the player says yes.** Empire asks once, when they have an outpost or a colony. Yes turns on colonies and raids. Finished work is a switch in the settings.
- **No names that players typed** are in them. A station is "your station".
- **After 120 days** they stop.
- A tap opens the game it is about, with the Empire screen.
- Phone code: `src/client-view/phone-alerts.ts`. `android/alerts-test.mjs` tries it on an emulator with every build of the app.

## Left

- A player who also plays elsewhere gets warnings that are no longer true. The text says so. A push service can take them back.
- iPhone: the same code works there once there is an app. It keeps at most 64 messages, and the game uses at most 60.
- Supplies that run out are not announced. People use them for only 8 hours of an absence.
