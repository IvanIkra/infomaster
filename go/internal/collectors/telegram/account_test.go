package telegram

import "testing"

func TestParseRef(t *testing.T) {
	cases := map[string]Ref{
		"@pi_news":                       {Username: "pi_news"},
		"pi_news":                        {Username: "pi_news"},
		"t.me/pi_news":                   {Username: "pi_news"},
		"https://t.me/pi_news/123":       {Username: "pi_news", MsgID: 123},
		"https://t.me/s/pi_news":         {Username: "pi_news"},
		"https://t.me/pi_news?single":    {Username: "pi_news"},
		"https://t.me/+AbCdEf123456":     {Invite: "AbCdEf123456"},
		"t.me/joinchat/AbCdEf123456":     {Invite: "AbCdEf123456"},
		"https://t.me/c/1234567890/45":   {ID: -1001234567890, MsgID: 45},
		"https://t.me/c/1234567890/7/45": {ID: -1001234567890, MsgID: 45},
		"-1001234567890":                 {ID: -1001234567890},
		"  @Matan_Notes ":                {Username: "Matan_Notes"},
	}
	for in, want := range cases {
		got, err := ParseRef(in)
		if err != nil || got != want {
			t.Errorf("%q: %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "0", "@ab", "https://example.com/x", "t.me/+!!", "t.me/name/x", "a b"} {
		if got, err := ParseRef(bad); err == nil {
			t.Errorf("%q: %+v, want an error", bad, got)
		}
	}
}
