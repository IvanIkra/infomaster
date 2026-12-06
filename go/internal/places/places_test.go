package places

import "testing"

func TestEnglish(t *testing.T) {
	for _, c := range []struct{ ru, en string }{
		{"Покровский б-р, д.11", "Pokrovsky Blvd, 11"},
		{"Б. Трехсвятительский пер., д. 3", "B. Trekhsvyatitelsky Ln, 3"},
		{"Старая Басманная ул., д. 21/4, корпус А", "Staraya Basmannaya St, 21/4, Bldg A"},
		{"Старая Басманная ул., д.21/4 - Корпус Б", "Staraya Basmannaya St, 21/4 - Bldg B"},
		{"Армянский пер., д.4, стр.2", "Armyansky Ln, 4, bldg 2"},
		{"Хитровский пер., д. 2/8, корп. 5", "Khitrovsky Ln, 2/8, Bldg 5"},
		{"Хитровский пер., д. 4 корп. 10", "Khitrovsky Ln, 4 Bldg 10"},
		{"Шаболовка ул., д. 28/11 стр.9", "Shabolovka St, 28/11 bldg 9"},
		{"Таллинская ул., д. 34 (МИЭМ)", "Tallinskaya St, 34 (MIEM)"},
		{"М. Пионерская ул., д. 12/4", "M. Pionerskaya St, 12/4"},
		{"Трёхсвят", "Trekhsvyat"},
		{"Кочновский", "Kochnovsky"},
		{"Хитровский", "Khitrovsky"},
		{"Славянская", "Slavyanskaya"},
		{"Покровка", "Pokrovka"},
		{"Строгино", "Strogino"},
		{"Москва, Покровский б-р, д.11", "Moskva, Pokrovsky Blvd, 11"},
		{"R", "R"},
		{"", ""},
	} {
		if got := English(c.ru); got != c.en {
			t.Errorf("English(%q) = %q, want %q", c.ru, got, c.en)
		}
	}
}

// Every building HSE App X listed in Moscow (06.12.2026) comes out without a Cyrillic letter.
func TestEnglishLeavesNoCyrillic(t *testing.T) {
	for _, name := range []string{
		"Старая Басманная ул., д. 21/4, корпус А", "Старая Басманная ул., д.21/4 - Корпус Б",
		"Старая Басманная ул., д.21/4, корпус В", "Армянский пер., д.4, стр.2", "Кривоколенный пер., д. 3",
		"Мясницкая ул., д. 11", "Мясницкая ул., д. 13, стр. 4", "Мясницкая ул., д. 18", "Мясницкая ул., д. 20",
		"Б. Ордынка ул., д. 47/7, стр.1", "Б. Ордынка ул., д. 47/7, стр.2", "М. Ордынка ул., д. 17",
		"М. Ордынка ул., д. 29", "М. Пионерская ул., д. 12/4", "Б. Трехсвятительский пер., д. 3",
		"М. Трехсвятительский пер., д. 8/2", "Покровский б-р, д.11", "Хитровский пер., д. 2/8, корп. 5",
		"Хитровский пер., д. 4 корп. 10", "Таллинская ул., д. 34 (МИЭМ)", "Шаболовка ул., д. 26-28",
		"Шаболовка ул., д. 28", "Шаболовка ул., д. 28/11 стр.9", "Учебный центр партнёра", "Басманная",
		"Мясницкая", "Ордынка", "Пионерская", "Шаболовка",
	} {
		if got := English(name); cyrillic(got) {
			t.Errorf("English(%q) = %q keeps Cyrillic", name, got)
		}
	}
}

func TestName(t *testing.T) {
	if got := Name("Мясницкая", "ru"); got != "Мясницкая" {
		t.Errorf("ru: %q", got)
	}
	if got := Name("Мясницкая", "en"); got != "Myasnitskaya" {
		t.Errorf("en: %q", got)
	}
}
