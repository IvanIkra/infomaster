// Package places writes HSE's buildings in the owner's language (D111). RUZ and HSE App X name them in Russian
// ("Трёхсвят", "Покровский б-р, д.11", the area «Мясницкая»); the English app shows them in Latin letters, the
// street words shortened as in English addresses: "Trekhsvyat", "Pokrovsky Blvd, 11", "Myasnitskaya".
//
// The names are kept in Russian (the database, the cache of the directory, the connector, which matches Russian
// words); only an output that knows its language turns them.
package places

import (
	"strings"
	"unicode"
)

// Name is a building's name, an address or an area in the language: as it is in Russian, in Latin letters else.
func Name(name, lang string) string {
	if lang == "ru" {
		return name
	}
	return English(name)
}

// words are the street words of Russian addresses, by the word in lower case without its comma: "" drops it (the
// house's «д.» before its number).
var words = map[string]string{
	"ул.": "St", "ул": "St", "улица": "St",
	"пер.": "Ln", "пер": "Ln", "переулок": "Ln",
	"б-р": "Blvd", "бульвар": "Blvd",
	"пр-т": "Ave", "просп.": "Ave", "проспект": "Ave", "пр.": "Ave",
	"пл.": "Sq", "площадь": "Sq",
	"наб.": "Emb", "набережная": "Emb",
	"ш.": "Hwy", "шоссе": "Hwy",
	"д.": "", "дом": "",
	"стр.": "bldg", "строение": "bldg",
	"корп.": "Bldg", "корп": "Bldg", "корпус": "Bldg",
}

// prefixes are the same words written together with their number: "д.11", "стр.1", "корп.5".
var prefixes = []struct{ ru, en string }{{"д.", ""}, {"стр.", "bldg "}, {"корп.", "Bldg "}}

// English is NAME with its street words in English and every Cyrillic letter in Latin ones.
func English(name string) string {
	if !cyrillic(name) {
		return name
	}
	name = strings.NewReplacer("ё", "е", "Ё", "Е").Replace(name)
	out := []string{}
	for _, token := range strings.Fields(name) {
		word := strings.TrimRight(token, ",;")
		tail := token[len(word):]
		lower := strings.ToLower(word)
		if en, ok := words[lower]; ok {
			if en == "" {
				continue // «д.» goes; a comma after it, as in "д., 3", is lost with it
			}
			out = append(out, en+tail)
			continue
		}
		done := false
		for _, p := range prefixes {
			if rest, ok := strings.CutPrefix(lower, p.ru); ok && rest != "" && unicode.IsDigit([]rune(rest)[0]) {
				out = append(out, p.en+latin(word[len(p.ru):])+tail)
				done = true
				break
			}
		}
		if !done {
			out = append(out, latin(word)+tail)
		}
	}
	return strings.Join(out, " ")
}

func cyrillic(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}
	return false
}

// letters are the Cyrillic letters in Latin ones, as street names are written in English (a simplified BGN/PCGN).
var letters = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ж': "zh", 'з': "z", 'и': "i", 'й': "y",
	'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e",
	'ю': "yu", 'я': "ya",
}

// latin writes a word in Latin letters: «Покровский» → "Pokrovsky", «МИЭМ» → "MIEM". An adjective's «-ий», «-ый»
// is "-y"; capitals stay capitals, and a word all in capitals stays so.
func latin(word string) string {
	runes := []rune(word)
	upper, count := true, 0
	for _, r := range runes {
		if unicode.IsLetter(r) {
			count++
			upper = upper && unicode.IsUpper(r)
		}
	}
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		lower := unicode.ToLower(r)
		en, ok := letters[lower]
		if !ok {
			b.WriteRune(r)
			continue
		}
		if (lower == 'и' || lower == 'ы') && i+1 < len(runes) && unicode.ToLower(runes[i+1]) == 'й' &&
			(i+2 == len(runes) || !unicode.IsLetter(runes[i+2])) {
			en = "y"
			i++
		}
		switch {
		case en == "":
		case count > 1 && upper:
			en = strings.ToUpper(en)
		case unicode.IsUpper(r):
			en = strings.ToUpper(en[:1]) + en[1:]
		}
		b.WriteString(en)
	}
	return b.String()
}
