// Package words decides which texts players may not write. It is a first line only: it catches the
// worst words and common ways to disguise them, and reports deal with the rest.
package words

import (
	_ "embed"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// The list is shifted by 13 letters, so that nobody has to read it who does not want to.
//
//go:embed words.rot13.txt
var builtIn string

// Kind is what a text is for. Names stay on show, so they have to be cleaner than chat.
type Kind int

const (
	Chat Kind = iota
	Name
	Callsign
)

// Why a text is refused, as the player reads it.
const (
	badWord  = "That text has a word that is not allowed here. Please change it."
	badLink  = "Links are not allowed here."
	reserved = "That callsign could be mistaken for the people who run the game. Choose another one."
)

type list struct {
	words    map[string]bool // whole words, with their usual endings
	squeezed map[string]bool // the same without repeated letters
	parts    []string        // refused inside other words too
	phrases  []string
}

// Filter holds the lists. Its methods can be used by several goroutines.
type Filter struct {
	lists   [3]list // by the Kind from which on they count
	allowed map[string]bool
}

// New reads the built-in list, and then the operator's own words, separated by commas. Those in
// blocked are refused everywhere, also inside other words if written as *word*. Those in allowed
// are never refused.
func New(blocked, allowed string) *Filter {
	f := &Filter{allowed: map[string]bool{}}
	for i := range f.lists {
		f.lists[i] = list{words: map[string]bool{}, squeezed: map[string]bool{}}
	}
	own := "\n[everywhere]\n" + strings.ReplaceAll(blocked, ",", "\n") + "\n[allowed]\n" + strings.ReplaceAll(allowed, ",", "\n")
	f.read(strings.Map(rot13, builtIn) + own)
	return f
}

func rot13(r rune) rune {
	switch {
	case r >= 'a' && r <= 'z':
		return 'a' + (r-'a'+13)%26
	case r >= 'A' && r <= 'Z':
		return 'A' + (r-'A'+13)%26
	}
	return r
}

var sections = map[string]Kind{"[everywhere]": Chat, "[names]": Name, "[callsigns]": Callsign}

func (f *Filter) read(text string) {
	in, allowed := Chat, false
	for _, line := range strings.Split(text, "\n") {
		line = strings.ToLower(strings.TrimSpace(line))
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			in, allowed = sections[line], line == "[allowed]"
			continue
		}
		l := &f.lists[in]
		switch part := strings.Trim(line, "*"); {
		case part == "":
		case allowed:
			f.allowed[line] = true
		case part != line:
			l.parts = append(l.parts, part)
		case strings.Contains(line, " "):
			l.phrases = append(l.phrases, " "+line+" ")
		case in == Callsign && !allowed:
			l.words[line] = true
		default:
			for _, end := range []string{"", "s", "es", "z", "ed", "er", "ers", "ing", "in"} {
				l.words[line+end] = true
				l.squeezed[squeeze(line+end)] = true
			}
		}
	}
}

var (
	link = regexp.MustCompile(`(?i)(https?:|www\.|\b[a-z0-9-]+\.(com|net|org|gg|io|ru|xyz|info|link|shop|site|online|app|dev|co|tv|uk|de|cn|top|club|ly)\b)`)
	// Letters of other alphabets that look like these.
	lookAlikes = withCapitals("а", "a", "е", "e", "о", "o", "р", "p", "с", "c", "у", "y", "х", "x", "і", "i", "ј", "j", "ѕ", "s", "к", "k", "м", "m", "т", "t", "в", "b", "н", "h",
		"α", "a", "β", "b", "ο", "o", "ε", "e", "η", "h", "ι", "i", "κ", "k", "μ", "m", "ν", "v", "ρ", "p", "τ", "t", "υ", "u", "χ", "x")
	leet  = strings.NewReplacer("0", "o", "1", "i", "3", "e", "4", "a", "5", "s", "7", "t", "@", "a", "$", "s", "!", "i", "|", "i", "€", "e")
	leetL = strings.NewReplacer("1", "l", "!", "l", "|", "l")
)

// Problem says why a text is refused, or returns "".
func (f *Filter) Problem(text string, kind Kind) string {
	text = plain(text)
	if sharesContact(text) {
		return personal
	}
	if link.MatchString(text) {
		return badLink
	}
	found := map[string]bool{}
	spoken := " " // the words in order, for phrases
	single := ""  // letters that stand alone, one after another
	add := func(word string) {
		if word == "" || strings.IndexFunc(word, unicode.IsLetter) < 0 {
			return
		}
		found[leet.Replace(word)] = true
		found[leet.Replace(leetL.Replace(word))] = true
		found[strings.TrimFunc(word, unicode.IsDigit)] = true
	}
	for _, chunk := range strings.Fields(text) {
		pieces := strings.FieldsFunc(chunk, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		for _, p := range pieces {
			low := strings.ToLower(p)
			add(low)
			spoken += low + " "
			for _, w := range humps(p) {
				add(w)
			}
			if len([]rune(p)) == 1 {
				single += low
			} else {
				add(single)
				single = ""
			}
		}
		if len(pieces) > 1 || strings.ContainsAny(chunk, "@$!|€") {
			// As one word, unless an apostrophe joins two, as in "who're".
			whole := strings.TrimFunc(chunk, func(r rune) bool { return unicode.IsPunct(r) && r != '@' })
			if !strings.ContainsAny(whole, "'’") {
				add(strings.ToLower(strings.Map(func(r rune) rune {
					if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("@$!|€", r) {
						return r
					}
					return -1
				}, whole)))
			}
		}
	}
	add(single)
	for from := Chat; from <= kind; from++ {
		if f.lists[from].matches(found, f.allowed, spoken) {
			if from == Callsign {
				return reserved
			}
			return badWord
		}
	}
	return ""
}

func (l *list) matches(found, allowed map[string]bool, spoken string) bool {
	for w := range found {
		if allowed[w] {
			continue
		}
		short := squeeze(w)
		if l.words[w] || dragged(w) && l.squeezed[short] {
			return true
		}
		for _, p := range l.parts {
			if strings.Contains(w, p) || dragged(w) && strings.Contains(short, squeeze(p)) {
				return true
			}
		}
	}
	for _, p := range l.phrases {
		if strings.Contains(spoken, p) {
			return true
		}
	}
	return false
}

// plain removes accents and invisible characters, and swaps letters that only look like others.
func plain(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, norm.NFKD.String(text))
	return lookAlikes.Replace(text)
}

// withCapitals also replaces the capitals, with capitals. Capital Nu is the only one that looks like another letter.
func withCapitals(pairs ...string) *strings.Replacer {
	all := []string{"Ν", "N"}
	for i := 0; i < len(pairs); i += 2 {
		all = append(all, pairs[i], pairs[i+1])
		if up := strings.ToUpper(pairs[i]); up != "Ν" {
			all = append(all, up, strings.ToUpper(pairs[i+1]))
		}
	}
	return strings.NewReplacer(all...)
}

// humps splits a name such as RedDwarf into its words.
func humps(p string) (out []string) {
	start, runes := 0, []rune(p)
	for i := 1; i < len(runes); i++ {
		if unicode.IsUpper(runes[i]) && !unicode.IsUpper(runes[i-1]) {
			out = append(out, strings.ToLower(string(runes[start:i])))
			start = i
		}
	}
	return append(out, strings.ToLower(string(runes[start:])))
}

// dragged reports whether a letter comes three times in a row.
func dragged(w string) bool {
	r := []rune(w)
	for i := 2; i < len(r); i++ {
		if r[i] == r[i-1] && r[i] == r[i-2] {
			return true
		}
	}
	return false
}

// squeeze leaves one of each run of the same letter.
func squeeze(w string) string {
	var last rune
	return strings.Map(func(r rune) rune {
		if r == last {
			return -1
		}
		last = r
		return r
	}, w)
}
