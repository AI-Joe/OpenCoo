package feedback

import (
	"strings"
	"testing"
)

func TestParseValidCommands(t *testing.T) {
	tests := []struct {
		input string
		name  string
		args  map[string]string
	}{
		{input: "HELP", name: "HELP"},
		{input: "FEED Ada breast 15m calm latch", name: "FEED", args: map[string]string{"infant": "Ada", "type": "breast", "amount": "15m", "note": "calm latch"}},
		{input: "FEED Ada bottle 90ml", name: "FEED", args: map[string]string{"infant": "Ada", "type": "bottle", "amount": "90ml"}},
		{input: "FEED Ada solid puree", name: "FEED", args: map[string]string{"infant": "Ada", "type": "solid", "amount": "puree"}},
		{input: "DIAPER Ada wet small", name: "DIAPER", args: map[string]string{"infant": "Ada", "type": "wet", "note": "small"}},
		{input: "DIAPER Ada dirty", name: "DIAPER", args: map[string]string{"infant": "Ada", "type": "dirty"}},
		{input: "DIAPER Ada both changed clothes", name: "DIAPER", args: map[string]string{"infant": "Ada", "type": "both", "note": "changed clothes"}},
		{input: "REMIND Ada feed in 30m", name: "REMIND", args: map[string]string{"infant": "Ada", "type": "feed", "duration": "30m"}},
		{input: "REMIND Ada diaper in 1h", name: "REMIND", args: map[string]string{"infant": "Ada", "type": "diaper", "duration": "1h"}},
		{input: "REMIND Ada intervention in 45m", name: "REMIND", args: map[string]string{"infant": "Ada", "type": "intervention", "duration": "45m"}},
		{input: "DONE alert-1 handled", name: "DONE", args: map[string]string{"code": "alert-1", "note": "handled"}},
		{input: "NO alert-1 not fussy", name: "NO", args: map[string]string{"code": "alert-1", "correction": "not fussy"}},
		{input: "SNOOZE reminder-1 120", name: "SNOOZE", args: map[string]string{"code": "reminder-1", "minutes": "120"}},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			cmd, err := Parse(tt.input)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			if cmd.Name != tt.name {
				t.Fatalf("Name = %q, want %q", cmd.Name, tt.name)
			}
			if cmd.Raw != tt.input {
				t.Fatalf("Raw = %q, want %q", cmd.Raw, tt.input)
			}
			for key, want := range tt.args {
				if got := cmd.Args[key]; got != want {
					t.Fatalf("Args[%q] = %q, want %q", key, got, want)
				}
			}
		})
	}
}

func TestParseInvalidCommands(t *testing.T) {
	tests := []string{
		"",
		"WHAT Ada",
		"HELP extra",
		"FEED Ada",
		"FEED Ada water",
		"DIAPER Ada dry",
		"REMIND Ada feed after 30m",
		"REMIND Ada nap in 30m",
		"REMIND Ada feed in later",
		"DONE",
		"NO",
		"SNOOZE code 0",
		"SNOOZE code 121",
		"SNOOZE code soon",
	}

	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			_, err := Parse(input)
			if err == nil {
				t.Fatal("Parse() error = nil")
			}
			if !strings.Contains(err.Error(), HelpText) {
				t.Fatalf("error %q does not include help text", err.Error())
			}
		})
	}
}
