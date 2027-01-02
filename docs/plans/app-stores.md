# Plan: app stores

[Back to overview](README.md). Phase **8**, part two. **Partly built.** Puts Voidwright on Google Play, then in Apple's App Store.

[Getting ready for strangers](launch.md) is part one: backups, load tests, moderation, privacy and phones. Both stores depend on it.

Store facts were checked on the stores' own sites on **30 December 2026** and are linked. Check them again when each step starts.

**Labels:** *Decided* means Jack chose it. *Proposed* is a default that Jack can change. *Open* needs an answer.

## Decisions

| # | Question | Answer |
|---|---|---|
| 1 | Which phases come before strangers? | **Everything up to living colonies.** The late game follows as updates. Decided by Jack on 30 December 2026. |
| 2 | Publish as whom? | **Under Jack's own name.** Decided by Jack on 30 December 2026. |
| 3 | Free or paid? | **Free, with nothing to buy.** Decided by Jack on 30 December 2026. |
| 4 | Which store first? | **Google Play.** Proposed: the Android app exists, and it costs $25 once. |
| 5 | What age? | **13 and over.** Proposed. See [age](launch.md#age). |
| 6 | Which languages? | **English only** at first. Proposed. |

No choice is open. Jack has a Mac laptop, and can easily get an iPhone when it is needed (said on 30 December 2026).

### If money is wanted later

A free app [can't become paid](https://support.google.com/googleplay/android-developer/answer/6334373?hl=en), but purchases can be added. They need payment code, tax details and support, and Google then [shows Jack's full address](https://support.google.com/googleplay/android-developer/answer/13628312?hl=en).

The stores' shares: Google takes [10% of the first $1 million a year](https://support.google.com/googleplay/android-developer/answer/16954621?hl=en), plus 5% when its own payment system is used in the regions launched so far. Apple takes [15%](https://developer.apple.com/app-store/small-business-program/) from small developers who apply.

## Who does what, and what it costs

| Only Jack can do | Cost |
|---|---|
| Open a [Google developer account](https://support.google.com/googleplay/android-developer/answer/6112435?hl=en): be 18, show ID, and confirm an Android phone | $25 once |
| Join the [Apple Developer Program](https://developer.apple.com/help/account/membership/program-enrollment): be an adult, with two-factor sign-in | $99 a year |
| Find at least 12 testers with Android phones. Aim for 20. | Time |
| Keep the signing key and its password safe | None |
| Declare trader status, and sign the stores' agreements | None |
| Confirm the privacy answers and the age questions | None |
| Press the final button for each release | None |

Claude can write the code, the build steps, the store texts, the pictures and draft answers to the forms. Claude sends nothing to a store without Jack's go-ahead.

Builds should cost nothing. The repository is public, and GitHub's [standard machines are free](https://docs.github.com/en/billing/concepts/product-billing/github-actions) for public ones. A private repository would pay [about $0.06 a minute](https://docs.github.com/en/billing/reference/actions-runner-pricing) for a Mac.

### What the public sees

- **Google Play:** Jack's legal name, country and developer email. The full address appears only if the app earns money, and the phone number with trader status or in some regions.
- **App Store:** Jack's legal name as the seller.
- **In the EU**, someone who [acts as a business](https://developer.apple.com/help/app-store-connect/manage-compliance-information/manage-european-union-digital-services-act-trader-requirements/) must show an address or PO box, phone and email. Apple says a hobbyist with no plan to earn from the app is unlikely to be one. Jack has to judge this. Google has asked for the same declaration since November 2026.

## Google Play

**Before it starts:** launch steps [1, 3 and 4](launch.md) are done, phases 5, 5A and 6 are built, and Jack has the account.

Opening the account can happen now. It also prepares for Android's [developer check](https://support.google.com/android-developer-console/answer/16561738?hl=en), which spreads worldwide from 2027 and will block new installs of apps from unknown developers, including today's download.

### 1. The signing key

Android installs an update only if it has the same key as the version before. Google normally makes a new key, and today's players would then have to uninstall and **lose their solo save**.

So: give Google the key that signs today's download. Google [allows this](https://support.google.com/googleplay/android-developer/answer/9842756?hl=en) for a new app, but only **before the first open test or full release**. Today's key is RSA 2048, which is the smallest it accepts.

- Make a second key, used only to upload. If that one leaks, Google can replace it.
- Test before anything goes public: install today's download, play solo, then install the closed test version over it. The save must still be there.
- Copy the main key to two safe places first. The deployment guide says how it was made.

### 2. A store version of the app

| Today | Store version |
|---|---|
| An APK | A bundle (AAB), from the same workflow |
| Asks GitHub for newer versions and links to a download | Never does. The store updates it. |
| Solo saves in the web view's storage | Saved as a file through the phone's own storage, moved over once. The old copy stays until the new one has been read back. |
| Version 0.1.x | 1.0.x. The build number keeps rising across both versions. |

- It targets [Android 16](https://support.google.com/googleplay/android-developer/answer/11926878?hl=en), which is what Google asks for now.
- Check what the phone's own backup copies. The sign-in should not end up in it unless the privacy policy says so.
- The GitHub download stays until the app is open to everyone on Google Play, then its page points there.

### 3. Forms and pictures

- **Data safety form**, filled in from the [table of what is kept](launch.md#what-the-game-keeps), with the privacy policy and the [deletion page](https://voidwright.jackwhelan.dev/delete-account.html). Google wants that page to [name the app and say what is kept](https://support.google.com/googleplay/android-developer/answer/13327111?hl=en). It names the app, but doesn't yet mention backups, and [must change](launch.md#what-gets-written) when NPCs take over what deleted players leave.
- **Age rating** questionnaire, free. Say yes to players talking to each other.
- **Audience:** 13 and over.
- **For the reviewer:** a ready-made pilot with a password and some progress, on the live server.
- **Pictures:** icon, banner, and screenshots of a phone and a folding phone. From April 2027 Google asks for [3 from a folding phone and 1 from a phone](https://developer.android.com/blog/posts/elevating-game-quality-foldables-large-screens-google-play).
- A script takes every screenshot from a prepared game, so they can be made again after each big update.
- **Texts:** a short line, a description and release notes, checked against the wiki. They promise only what is in the game.

### 4. Closed test

New personal accounts must run a test with [at least 12 people for 14 days in a row](https://support.google.com/googleplay/android-developer/answer/14151465?hl=en). Someone who leaves and comes back starts their 14 days again, so invite 20 or more. Google also looks at whether they really used the app.

- Testers get a short list of things to try each few days, and one place to report problems.
- Keep notes on what they said and what was changed. The application asks for it.
- Then Jack presses **Apply for production**. Google says the review usually takes 7 days or less.

### 5. Release

1. An open test, or a release in a few countries first.
2. All chosen countries, once two calm weeks have passed.
3. Later updates go to a small share of players first, then to all. Stop if crashes rise. Google's limit is [1.09% of users with a crash and 0.47% with a freeze](https://support.google.com/googleplay/android-developer/answer/17492799?hl=en).

### Google's coming deadlines

| From | Rule | Effect here |
|---|---|---|
| 15 February 2027 | [Memory limits](https://support.google.com/googleplay/android-developer/answer/18852573?hl=en). For games in use, 2.25 GB on a 4 GB phone. | Measure in the [phone test](launch.md#step-5-phones). The code-shrinking rule applies to games with over 50 MB of Android code, far more than this one should have. Check the first bundle. |
| April 2027 | Folding phone screenshots | Part of the script |
| August 2027 | Games must [work on folding and large screens](https://developer.android.com/games/large-screen/tier-3) | Part of the phone test |
| August 2027 | Apps must target [Android 17](https://developer.android.com/blog/posts/google-play-adaptive-quality-standards) | A Capacitor update, probably. Plan one each summer. |

**Tests:** the emulator check also runs on the store build. An update over today's download keeps the solo save and sign-in. No request goes to GitHub. The reviewer's pilot can sign in.

**Done when** a stranger can find, install and play it, and the first update has reached them.

## Apple

**Before it starts:** Google's version is out and calm. Parts 1 and 2 need only Jack's Mac. Part 3 needs the paid program and a real iPhone.

### 1. An iPhone project

- Add Capacitor's iOS project to the repository, using its default package manager.
- GitHub's Mac machines build it, and Jack's Mac runs it in the iPhone Simulator. Apple requires [Xcode 26 or later](https://developer.apple.com/support/upcoming-requirements/) today. The next version of Capacitor [will need Xcode 27](https://capacitorjs.com/docs/getting-started/environment-setup). That needs [macOS 26.6 or later](https://developer.apple.com/xcode/system-requirements/), so check that Jack's Mac can run it.
- Signing files live in GitHub's secrets, as Android's do.
- The server already accepts the iPhone app's address.

### 2. What an iPhone needs

- Solo saves in the phone's own storage, as built for Android. iOS may clear a web view's storage when space is short.
- Notch, home bar and swipe-back. The layout already leaves room at the top and bottom, but the sides matter when the phone is turned.
- Sound that starts after the first tap and respects the silent switch.
- Reconnecting after the app was in the background, because iOS cuts connections quickly.
- A check that the picture engine works, and stays cool, on an iPhone about 5 years old.
- No mention of Android or of the download, which [Apple forbids](https://developer.apple.com/app-store/review/guidelines/).
- *Proposed:* **iPhone only at first.** Apple still wants it tried in the mode iPads use for iPhone apps, which the simulator can do. Full iPad support means more testing and [adding iPad pictures](https://developer.apple.com/help/app-store-connect/reference/app-information/screenshot-specifications/).

**Simulator or real iPhone?**

| | Simulator on the Mac | Real iPhone |
|---|---|---|
| Build, screens, notch, turning, solo saves, sign-in | Yes | Check once more |
| Speed, heat, battery and memory | No, it borrows the Mac's power | **Needed** |
| Touch feel, vibration, silent switch, calls, weak network | No | **Needed** |
| TestFlight | No | **Needed** |

Apple [reviews on real devices](https://developer.apple.com/help/app-review/before-submitting-for-review/test-compatible-devices/) and asks for tests beyond the simulator, so a real iPhone comes before the first submission. One about 5 years old is the best choice, as it also covers the speed test.

### 3. TestFlight

Up to [10,000 outside testers](https://developer.apple.com/testflight/) can join by link, once Apple has approved the first build. There is no minimum number of testers. *Proposed:* two weeks with at least 5 people.

### 4. Review

| Apple's [rule](https://developer.apple.com/app-store/review/guidelines/) | Answer |
|---|---|
| **1.2** Filter, reports, blocking, contact | [Moderation](launch.md#step-3-moderation) |
| **2.1** Finished, with a working account for the reviewer | The same prepared pilot. The server must be up during the review. |
| **4.2** More than a repackaged website | The biggest risk. The game is packed inside the app, plays offline and saves on the phone. Say so in the notes. Add light vibration on hits, which fits a phone game. |
| **4.8** Another way to sign in | Not needed, as the game has only its own accounts |
| **5.1.1** Privacy policy, deletion, and use without an account | Policy in step 4, deletion is built, and solo play needs no account |

Also needed: the privacy answers, the age questions, a support page, and one or more iPhone screenshots.

If Apple refuses, fix what it names and answer in its review centre. The website keeps working for iPhone players meanwhile.

**Tests:** a build on every change, started on a simulated iPhone, as for Android. On a real one: 20 minutes of play, a phone call in the middle, no network, and turning the phone.

**Done when** the game can be installed from the App Store and has had one update.

## Phone notifications

**The first step is built**, without a push service: see [phone notifications](notifications.md). Where that page differs from this section, it is right.

Two plans want to reach a player whose game is closed. Nothing does so today.

| Message | When | Built |
|---|---|---|
| **Neglected colony** | 7 days before disarray, and 7 days before the colony is lost | Before colonies can be lost, so before launch |
| **Raid** | When a raid is on its way | With raids, after launch |

*Proposed:* **phone notifications only, and no email at first.** The game keeps no email addresses today. Email would need a confirmed address, a company to send it, an unsubscribe link, and another entry in the policy and both stores' forms. Players who use only the website see these warnings when they next open the game. If too many of them lose colonies, add email then, as an optional extra that could also recover a lost password.

| | Android | iPhone |
|---|---|---|
| Sent through | Google's Firebase, [free](https://firebase.google.com/pricing) | Apple's own service, with a key from the paid program |
| Jack sets up | A Firebase project | A key in the Apple account |
| Permission | [Off until the player agrees](https://developer.android.com/develop/ui/compose/notifications/notification-permission), on Android 13 and newer | Off until the player agrees |

Capacitor has [a plugin](https://capacitorjs.com/docs/apis/push-notifications) for both. The website gets none at first. *Proposed.*

- **Ask at the right moment:** after a player founds their first colony, with a reason, and never at first start. Saying no is remembered, and settings can change it.
- **Two switches, both off until the player agrees:** colony warnings and raid warnings. Agreeing to one is not agreeing to the other. Quiet hours apply to both.
- **Few messages:** at most one an hour. Several neglected colonies share one message.
- **Never required.** Apple says the game [must work without them](https://developer.apple.com/app-store/review/guidelines/) and bans private details in them. So raids and neglect must be fair to someone who gets no warning. The text says "A colony is under attack" or "2 colonies need repairs within 7 days", without names that players wrote.
- **On the server:** a table of phone addresses for each pilot. An address is erased on sign-out, on deletion, and when Google or Apple says that it no longer works. Sending never holds up the game.
- **Privacy policy and both stores' forms** change in the same release. The game would keep an address for the phone, and Google or Apple would handle each message. Firebase also [gathers an ID for the installation, the app version and some facts about the device](https://firebase.google.com/docs/android/play-data-disclosure). Leave its analytics out.

**Tests:** permission given, refused and taken back; each switch alone; quiet hours; both colony warnings on the right day, once; a deleted pilot gets nothing; and a hundred warnings at once don't slow the game.

## Versions

Store updates arrive late: reviews take days and some players never update. **Points 1 and 2 are built.** The server accepts only apps from 2 January 2027 on, as Jack chose while nobody else plays yet. `oldestClient` in `server/internal/net/server.go` changes that, and point 3 holds from the first store version on.

1. The app sends its version when it connects. The server knows the oldest version it still supports.
2. An app that is too old shows **Update needed**, with a link to its store. Solo play still works.
3. The server supports the previous store version for at least 30 days after a new one is out. *Proposed.*
4. The order is always: server first, then website, then the stores.
5. A test plays the shared scenario with the previous app version's commands.

This is needed before the closed test, because testers will have different versions.

## Build order

| # | Step | Who | Waits for |
|---|---|---|---|
| 1 | Open the Google account, and copy the signing key to two safe places | Jack | Nothing |
| 2 | [Launch steps](launch.md) 1, 3 and 4 | Claude, with Jack | Nothing |
| 3 | First phone test and first load test, on today's game | Claude, Jack | 2 |
| 4 | Version check, and solo saves in phone storage | Claude | Nothing |
| 5 | Store build, and the test that it updates today's download | Claude, Jack | 1, 4 |
| 6 | Friends stage | Jack | 2, 5 |
| 7 | Notifications for neglected colonies, on Android | Claude, Jack | Colonies that can be lost, in phase 6 |
| 8 | Final load and phone tests | Claude, Jack | Phases 5, 5A and 6 |
| 9 | Pictures, texts and forms | Claude drafts, Jack confirms | 8 |
| 10 | Closed test, then apply | Jack, 12 or more testers | 6, 9 |
| 11 | Open on Google Play, and announce the website | Jack | 10 |
| 12 | iPhone project and fixes, in the simulator | Claude, Jack's Mac | 11 |
| 13 | Tests on a real iPhone, and fixes | Jack, Claude | 12, an iPhone, the Apple program |
| 14 | TestFlight, review, release | Jack | 13 |

Steps 1 to 6 can run beside the game phases. Phase 6 starts a fresh world, so friends who join in step 6 before then lose their progress, and are told so.

## Risks

| Risk | Answer |
|---|---|
| The signing key is lost before Google has it | Two copies, before anything else |
| Google makes its own key by default, and nobody notices | The update test in step 5 fails if so, and the key can still be changed then |
| Too few active testers | Invite 20 or more, and give them things to do |
| Apple calls it a repackaged website | Offline play, phone storage and vibration. Google and the website don't depend on Apple. |
| Jack's name becomes public | It is the price of an own-name account. A business account can come later. |
| Store pictures go out of date with each phase | A script makes them again |
| Pages and rules here grow old | Every fact has a link, and each step starts by checking it |

## Built already

- Account deletion, in the app and from a [web page](https://voidwright.jackwhelan.dev/delete-account.html)
- Chat reporting, blocking and muting
- The Android app, its signing key and an automatic start-up test
