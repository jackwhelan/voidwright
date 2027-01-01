package words

import (
	"regexp"
	"strings"
)

// Children play too, so nobody may hand out, or ask for, a way to reach someone outside the game.
const personal = "To keep everyone safe, phone numbers, email addresses and accounts on other apps are not allowed here."

const (
	apps = `(?:snap ?chat|snap|discord|insta|instagram|ig|whats ?app|telegram|tik ?tok|kik|facebook|fb|messenger|skype|signal|viber|we ?chat|roblox|xbox|psn|twitter|facetime|imessage)`
	// Without words that pilots use for something else, such as signal.
	plainApps = `(?:snap ?chat|snap|discord|insta|instagram|whats ?app|telegram|tik ?tok|kik|facebook|skype|viber|we ?chat|facetime)`
)

var (
	email = regexp.MustCompile(`(?i)[a-z0-9._%+-]+\s*(?:@|[(\[]\s*at\s*[)\]]|\bat\b)\s*(?:(?:gmail|googlemail|hotmail|outlook|yahoo|icloud|proton ?mail)\b|[a-z0-9-]+\s*(?:[(\[]\s*dot\s*[)\]]|\bdot\b)\s*[a-z]{2,}|[a-z0-9-]+\.(?:com|net|org|ie|uk|eu|de|fr|es|it|io|me|co|edu)\b)|[a-z0-9._%+-]+@[a-z0-9-]+\.[a-z]{2,}`)

	// A number that starts like a phone number, or is grouped like one. Prices, amounts and
	// places in space start with another digit, or have commas.
	phone = regexp.MustCompile(`(?:^\s*|[^\d\s.,]\s*)(?:\+ ?\d(?:[ .()-]{0,2}\d){7,14}|\(?0[1-9](?:[ .()-]{0,2}\d){7,13}|00[1-9](?:[ .()-]{0,2}\d){7,13}|0(?:[ .-]\d){8,13}|\(?\d{3}\)?[ .-]{1,2}\d{3}[ .-]\d{4})(?:$|\D)`)

	otherApp = regexp.MustCompile(`(?i)\b(?:add|message|msg|dm|text|call|find|follow|contact|write|pm|hmu|hit|ring) ?(?:me|us|up|you|u)?(?: up)? (?:on|via|over) (?:my |your |ur )?` + apps + `\b` +
		`|\b(?:my|your|ur|you got|you have|u got|u have|got) (?:an? |any )?` + plainApps + `\b` +
		`|\b(?:talk|chat|speak|move|go|switch|continue|come|meet)(?: \w+){0,3} (?:on|to|over) ` + plainApps + `\b` +
		`|\b` + plainApps + ` ?[:=@]`)

	spokenDigit = regexp.MustCompile(`(?i)\b(?:zero|oh|one|two|three|four|five|six|seven|eight|nine)\b[ ,-]*`)
	digits      = map[string]string{"zero": "0", "oh": "0", "one": "1", "two": "2", "three": "3", "four": "4", "five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9"}
)

// sharesContact reports whether a text, already made plain, gives or asks for a way to reach someone.
func sharesContact(text string) bool {
	numbers := spokenDigit.ReplaceAllStringFunc(text, func(w string) string {
		word := strings.TrimRight(w, " ,-")
		return digits[strings.ToLower(word)]
	})
	return email.MatchString(text) || phone.MatchString(numbers) || otherApp.MatchString(strings.Join(strings.Fields(text), " "))
}
