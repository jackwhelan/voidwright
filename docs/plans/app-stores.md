# Plan: app stores

[Back to overview](README.md). Phase **8**, after the late game. **Partly built.** Puts Voidwright on Google Play and in Apple's App Store.

It comes last so that the main features have settled and the screenshots and store pages don't go out of date quickly. **Account deletion and chat reporting are built already.**

Store rules and prices change. Check them again when this starts.

## Needed by both stores

- Account deletion, in the app and from a web page (**built**)
- Chat reporting, blocking players, and basic moderation (**built**, for chat only: names of stations and contracts cannot be reported yet)
- A public privacy policy, and the stores' forms about what data is collected
- Icons, screenshots, descriptions and an age rating

## Google Play

- A developer account ($25 once)
- A signed app bundle (AAB). Today the build makes an APK. The key must be permanent and backed up.
- A way to move solo saves for people who already have the APK, if the signing key changes. Android won't install an app over one signed with another key, and removing the old one deletes its solo save.
- A closed test. New personal accounts probably need 12 testers for 14 days.

## Apple

- The Developer Program ($99 a year)
- An iOS project, and builds on a Mac
- Connecting to the server from iOS, native solo saves, fixes for the notch and gestures, and testing on a real iPhone
- TestFlight, then App Store review

## Build order

1. What both stores need
2. Google Play
3. Apple

## Questions to settle first

| # | Question | Why it matters |
|---|---|---|
| 1 | Publish as yourself or as a registered business? | It decides Google's testing rule and the name shown in the stores. |
| 2 | Free, paid, or with purchases? | Purchases are extra work, and both stores take a cut. |
| 3 | Is there a Mac and an iPhone to test with? | Without them, builds need a rented Mac, and nobody can check the app on a real iPhone. |
