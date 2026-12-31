package words

import (
	"strings"
	"testing"
)

// Words that hold a refused one, and the kind of thing pilots say.
func TestInnocentTextPasses(t *testing.T) {
	f := New("", "")
	for _, text := range []string{
		"Scunthorpe Station", "Essex Relay", "Peacock Dock", "Hancock's Rest", "Cockpit Repairs", "Class Assets", "Bass Strait", "Assassin", "Grass Harbour",
		"Therapist", "He sniggered", "Grape Hauler", "Drapes", "Raccoon", "Cocoon", "Spice Run", "Spices and Cumin", "A Chinking Sound", "Spicy Noodles", "Niger Delta", "Nigeria", "Montenegro",
		"Titan's Reach", "Titanite Haul", "Constitution", "Analysis Lab", "Canal Works", "Cumulus", "Document 7", "Circumference", "Accumulator", "Sextant Point", "Sussex",
		"Dickens Yard", "Mishit", "Push it 2 the limit", "Finish.It", "who're you with?", "he'll", "Pakistan", "Chinking sound", "Chin K",
		"Swank", "Wankel Engine", "Button", "Buttress", "Arsenal", "Parse", "Embarrass", "Bassoon", "Fire Foam", "Pennine",
		"a b c d", "I X I", "5 x 455 units at 14 cr", "mk2 v1.0", "gg wp!", "ok.no problem", "Buy 3.5k ferrite", "Isister", "Crisis",
		"Support Ship Needed"} {
		if p := f.Problem(text, Name); p != "" {
			t.Errorf("%q: %s", text, p)
		}
	}
	for _, name := range []string{"Pilot-481", "Ace", "xX_Raven_Xx", "Admiral", "Badminton", "Supporter7", "RedDwarf", "Analyst", "Ass4ssin", "Hitch"} {
		if p := f.Problem(name, Callsign); p != "" {
			t.Errorf("callsign %q: %s", name, p)
		}
	}
	for _, text := range []string{"oh shit, drones", "there is a chink in its armour", "that was fucking close", "kill the drones before they kill you", "you will kill yourself in that hull"} {
		if p := f.Problem(text, Chat); p != "" {
			t.Errorf("chat %q: %s", text, p)
		}
	}
}

// Written with the mild end of the list, shifted as in the file where it is not.
func TestDisguisesAreSeenThrough(t *testing.T) {
	f := New("", "")
	for _, text := range []string{
		"bastard", "BASTARD", "Bastards!", "The.Bastard", "b a s t a r d", "b.a.s.t.a.r.d", "bas-tard", "b4st4rd", "b@st@rd", "ba$tard", "baaastard", "bästard", "bаstаrd", "BАSTАRD", "ΒΑSΤΑRD",
		"bas\u200btard", "ｂａｓｔａｒｄ", "BigBastard99", "xX_bastard_Xx", "Bastard42", "a$$", "assss", "sh1t", "$h!t", "FuckThis", "ohfuckno", "s1ut"} {
		if f.Problem(text, Name) == "" {
			t.Errorf("%q got through", text)
		}
	}
	for _, shifted := range []string{"avttre", "AVTTREF", "a1ttre", "a v t t r e", "avvvttttre", "fnaqavttre", "lbh ner n sntttbg", "ergneqf", "tb xvyy lbhefrys", "Fvrt Urvy!", "tb   XVYY  lbhefrys abj", "xlf"} {
		if text := strings.Map(rot13, shifted); f.Problem(text, Chat) == "" {
			t.Errorf("%s got through", shifted)
		}
	}
	for _, text := range []string{"https://x.example", "see WWW.example.org", "join discord.gg/abc", "free-credits.xyz now", "mysite.com"} {
		if f.Problem(text, Chat) != badLink {
			t.Errorf("%q got through", text)
		}
	}
	for _, name := range []string{"Admin", "admin_1", "Voidwright", "VoidwrightSupport", "Moderator7", "4dmin"} {
		if f.Problem(name, Callsign) != reserved {
			t.Errorf("callsign %q got through", name)
		}
	}
}

func TestOwnWords(t *testing.T) {
	f := New("Flurb, *zonk*,", " bastard")
	for text, ok := range map[string]bool{"flurbs": false, "megazonker": false, "bastard": true, "flurbish": true} {
		if (f.Problem(text, Name) == "") != ok {
			t.Errorf("%q: %v", text, !ok)
		}
	}
}
