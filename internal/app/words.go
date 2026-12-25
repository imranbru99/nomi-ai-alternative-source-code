package app

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// words splits text into lower-case words. Positions in the original text are never derived from it, because
// some letters change their length in lower case.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(hidden.Replace(s)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) })
}

// find returns the place of one run of words in another, or -1.
func find(in, what []string) int {
	if len(what) == 0 {
		return -1
	}
	for i := 0; i+len(what) <= len(in); i++ {
		if slices.Equal(in[i:i+len(what)], what) {
			return i
		}
	}
	return -1
}

func mentions(text, name string) bool { return find(words(text), words(name)) >= 0 }

var plain = map[string]bool{}

func init() {
	for _, w := range strings.Fields("the and for are was has had his her him she not you its can our who how why one two all any but say see let get got may out too yes now new way day ask did she's about after again also always another because been before being both could does doing done each even ever every from group have having here into just know known like likes love loves made make many more most much must need never next only other over play plays really said same says should since some something still such take tell than thank thanks that their them then there these they thing things think this those time told until very want wants week were what when where which while will with without would year years your yours learning learn lives comes collects good great room people member members does") {
		plain[w] = true
	}
}

// telling returns the words of a text that carry its meaning.
func telling(s string) []string {
	out := []string{}
	for _, w := range words(s) {
		if (utf8.RuneCountInString(w) >= 3 || wide(w) || strings.IndexFunc(w, unicode.IsDigit) >= 0) && !plain[w] && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// wide reports letters of scripts that write a word with few signs.
func wide(w string) bool {
	return strings.IndexFunc(w, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana, unicode.Arabic, unicode.Hebrew, unicode.Thai)
	}) >= 0
}

// alike compares two words and forgives endings, so that “climbing” meets “climb” and “gardens” meets “garden”.
func alike(a, b string) bool {
	if a == b {
		return true
	}
	x, y := []rune(a), []rune(b)
	n := min(len(x), len(y))
	if n < 5 || max(len(x), len(y))-n > 4 {
		return false
	}
	return slices.Equal(x[:n-1], y[:n-1])
}

// shared counts the telling words of one text that appear in another.
func shared(a, b []string) int {
	n := 0
	for _, x := range a {
		if slices.ContainsFunc(b, func(y string) bool { return alike(x, y) }) {
			n++
		}
	}
	return n
}

// repeats reports whether an answer says something that stands in a memory. Names do not count.
func repeats(answer, memory string, names map[int64]string) bool {
	skip := []string{}
	for _, n := range names {
		skip = append(skip, words(n)...)
	}
	in, flat := words(answer), strings.Join(words(answer), "")
	for _, w := range telling(memory) {
		if r := []rune(w); wide(w) { // no spaces between words: any two signs in a row count
			for i := 0; i+1 < len(r); i++ {
				if strings.Contains(flat, string(r[i:i+2])) {
					return true
				}
			}
			continue
		}
		if !slices.Contains(skip, w) && slices.ContainsFunc(in, func(y string) bool { return alike(w, y) }) {
			return true
		}
	}
	return false
}

var timeNow = time.Now
