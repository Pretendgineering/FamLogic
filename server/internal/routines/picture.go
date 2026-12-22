package routines

import (
	"strings"
	"unicode"
)

// pictures maps words that often appear in a step to a picture, so a child who
// cannot read yet can follow along. Only made-up everyday words; a person's own
// emoji always wins.
var pictures = []struct{ word, emoji string }{
	{"brush teeth", "🪥"}, {"teeth", "🪥"}, {"toothbrush", "🪥"}, {"shower", "🚿"}, {"bath", "🛁"}, {"wash face", "🧼"}, {"wash hands", "🧼"},
	{"hair", "💇"}, {"dress", "👕"}, {"clothes", "👕"}, {"pajamas", "👕"}, {"shoes", "👟"}, {"socks", "🧦"}, {"coat", "🧥"},
	{"breakfast", "🥣"}, {"lunch", "🥪"}, {"dinner", "🍽️"}, {"eat", "🍽️"}, {"water", "🥤"}, {"medicine", "💊"}, {"vitamin", "💊"},
	{"backpack", "🎒"}, {"homework", "📚"}, {"read", "📖"}, {"book", "📖"}, {"bed", "🛏️"}, {"sleep", "😴"}, {"lights", "💡"},
	{"toys", "🧸"}, {"tidy", "🧹"}, {"clean", "🧹"}, {"dishes", "🍽️"}, {"trash", "🗑️"}, {"pet", "🐾"}, {"dog", "🐕"}, {"cat", "🐈"},
}

// PictureFor picks a picture for a step: the emoji it starts with, or one for a
// known word. It returns an empty string when nothing fits.
func PictureFor(text string) string {
	t := strings.TrimSpace(text)
	if t == "" {
		return ""
	}
	r := []rune(t)
	if !unicode.IsLetter(r[0]) && !unicode.IsDigit(r[0]) && !unicode.IsSpace(r[0]) && !unicode.IsPunct(r[0]) {
		// Take the leading run of symbol runes, joiners and selectors as one picture.
		i := 0
		for i < len(r) && !unicode.IsLetter(r[i]) && !unicode.IsDigit(r[i]) && !unicode.IsSpace(r[i]) && !unicode.IsPunct(r[i]) {
			i++
		}
		return string(r[:i])
	}
	low := strings.ToLower(t)
	for _, p := range pictures {
		if strings.Contains(low, p.word) {
			return p.emoji
		}
	}
	return ""
}
