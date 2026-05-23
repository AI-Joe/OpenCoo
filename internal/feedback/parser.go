package feedback

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const HelpText = "Commands: HELP; FEED <infant> <breast|bottle|solid> [amount] [note]; DIAPER <infant> <wet|dirty|both> [note]; REMIND <infant> <feed|diaper|intervention> in <duration>; DONE <code> [note]; NO <code> [correction]; SNOOZE <code> <minutes>"

type Command struct {
	Name string
	Args map[string]string
	Raw  string
}

func Parse(input string) (*Command, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return nil, commandError("empty command")
	}

	fields := strings.Fields(raw)
	name := strings.ToUpper(fields[0])
	cmd := &Command{Name: name, Args: make(map[string]string), Raw: raw}

	switch name {
	case "HELP":
		if len(fields) != 1 {
			return nil, commandError("HELP does not take arguments")
		}
		return cmd, nil
	case "FEED":
		return parseFeed(cmd, fields)
	case "DIAPER":
		return parseDiaper(cmd, fields)
	case "REMIND":
		return parseRemind(cmd, fields)
	case "DONE":
		return parseCodeNote(cmd, fields, "note")
	case "NO":
		return parseCodeNote(cmd, fields, "correction")
	case "SNOOZE":
		return parseSnooze(cmd, fields)
	default:
		return nil, commandError(fmt.Sprintf("unknown command %q", fields[0]))
	}
}

func parseFeed(cmd *Command, fields []string) (*Command, error) {
	if len(fields) < 3 {
		return nil, commandError("FEED requires infant and feed type")
	}
	feedType := strings.ToLower(fields[2])
	if !oneOf(feedType, "breast", "bottle", "solid") {
		return nil, commandError("FEED type must be breast, bottle, or solid")
	}
	cmd.Args["infant"] = fields[1]
	cmd.Args["type"] = feedType
	if len(fields) >= 4 {
		cmd.Args["amount"] = fields[3]
	}
	if len(fields) >= 5 {
		cmd.Args["note"] = strings.Join(fields[4:], " ")
	}
	return cmd, nil
}

func parseDiaper(cmd *Command, fields []string) (*Command, error) {
	if len(fields) < 3 {
		return nil, commandError("DIAPER requires infant and diaper type")
	}
	diaperType := strings.ToLower(fields[2])
	if !oneOf(diaperType, "wet", "dirty", "both") {
		return nil, commandError("DIAPER type must be wet, dirty, or both")
	}
	cmd.Args["infant"] = fields[1]
	cmd.Args["type"] = diaperType
	if len(fields) >= 4 {
		cmd.Args["note"] = strings.Join(fields[3:], " ")
	}
	return cmd, nil
}

func parseRemind(cmd *Command, fields []string) (*Command, error) {
	if len(fields) < 5 {
		return nil, commandError("REMIND requires infant, reminder type, in, and duration")
	}
	reminderType := strings.ToLower(fields[2])
	if !oneOf(reminderType, "feed", "diaper", "intervention") {
		return nil, commandError("REMIND type must be feed, diaper, or intervention")
	}
	if strings.ToLower(fields[3]) != "in" {
		return nil, commandError("REMIND must include in <duration>")
	}
	duration := strings.Join(fields[4:], "")
	parsed, err := time.ParseDuration(duration)
	if err != nil || parsed <= 0 {
		return nil, commandError("REMIND duration must be positive, for example 30m or 1h")
	}
	cmd.Args["infant"] = fields[1]
	cmd.Args["type"] = reminderType
	cmd.Args["duration"] = duration
	return cmd, nil
}

func parseCodeNote(cmd *Command, fields []string, noteKey string) (*Command, error) {
	if len(fields) < 2 {
		return nil, commandError(cmd.Name + " requires a code")
	}
	cmd.Args["code"] = fields[1]
	if len(fields) >= 3 {
		cmd.Args[noteKey] = strings.Join(fields[2:], " ")
	}
	return cmd, nil
}

func parseSnooze(cmd *Command, fields []string) (*Command, error) {
	if len(fields) != 3 {
		return nil, commandError("SNOOZE requires code and minutes")
	}
	minutes, err := strconv.Atoi(fields[2])
	if err != nil || minutes < 1 || minutes > 120 {
		return nil, commandError("SNOOZE minutes must be between 1 and 120")
	}
	cmd.Args["code"] = fields[1]
	cmd.Args["minutes"] = strconv.Itoa(minutes)
	return cmd, nil
}

func commandError(reason string) error {
	return errors.New(reason + ". " + HelpText)
}

func oneOf(value string, allowed ...string) bool {
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}
