package words

import "testing"

func TestWaysToReachSomeoneAreRefused(t *testing.T) {
	f := New("", "")
	for _, text := range []string{
		"pilot@example.com", "write to star.pilot@mail.example", "pilot at gmail", "pilot (at) example (dot) com", "pilot at example dot com",
		"+353 85 012 3456", "call +353850123456", "085 012 3456", "0850123456", "(085) 012-3456", "0 8 5 0 1 2 3 4 5 6", "07700 900123", "555-010-1234", "(555) 010 1234", "０８５ ０１２ ３４５６",
		"zero eight five zero one two three four five six", "oh eight five 012 3456",
		"add me on snapchat", "Add me on Discord", "dm me on insta", "hmu on ig", "message me on  Signal", "my snap is starpilot", "whats your insta", "what is your discord?", "you got whatsapp?", "do you have snap", "snap: starpilot",
		"lets talk on discord", "come over to telegram"} {
		for _, kind := range []Kind{Chat, Name} {
			if p := f.Problem(text, kind); p != personal {
				t.Errorf("%q as %d: %q", text, kind, p)
			}
		}
	}
}

func TestPilotsCanStillTalkNumbers(t *testing.T) {
	f := New("", "")
	for _, text := range []string{
		"selling 1,000,000,000 ferrite", "I have 1000000000 credits", "1 000 000 000 cr", "at 3073 4077 in Sol", "x 100 y 200 z 300", "-3073, 4077", "0.123456789", "0 0 100 200 300", "007 reporting",
		"ten nine eight seven six five four three two one", "9 8 7 6 5 4 3 2 1", "buy 100 at 250, sell 300 at 410", "15000-16000-17000 cr", "back at 20:30 on 01/01/2027", "one of two, not three", "oh no, one more wave",
		"meet me at the station", "look at Dot Station", "I got a signal from my scanner", "my signal is weak", "find us at Signal Point", "discord is down", "is there a Discord?", "oh snap", "a snap decision", "add me to your crew",
		"message me when you dock", "call me in an hour", "let's go to Telegraph Hill", "got a steam leak", "talk to the messenger", "follow me on the scanner", "@Raven come here", "3 for 2 at Raven Dock"} {
		if p := f.Problem(text, Chat); p != "" {
			t.Errorf("%q: %s", text, p)
		}
	}
}
