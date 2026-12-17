package telegram

import (
	"testing"

	"github.com/gotd/td/tg"
)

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

// A chat with several usernames has them in Usernames only: the first active one is its username.
func TestUsernameOfMany(t *testing.T) {
	channel := &tg.Channel{ID: 5, Title: "Конспекты", Usernames: []tg.Username{{Username: "old_notes"},
		{Username: "notes_main", Active: true}, {Username: "notes_more", Active: true}}}
	if name := Username(channel); name == nil || *name != "notes_main" {
		t.Fatalf("username %v", name)
	}
	if name := Username(&tg.Channel{ID: 6, Username: "plain"}); name == nil || *name != "plain" {
		t.Fatalf("username %v", name)
	}
	if name := Username(&tg.Channel{ID: 7}); name != nil {
		t.Fatalf("username %v", *name)
	}
}
