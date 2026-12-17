// Package pricing implements deterministic rate selection used when a session starts.
// Rules are evaluated at check-in (and on machine switch) and the chosen price is
// locked into the session, so a session never changes price in the middle of use.
package pricing

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Rule scopes: "time" matches a daily time window, "member" a membership tier,
// "room" a room type (e.g. private). Higher priority wins; ties use the order
// room > member > time, then the rule ID, so results are always reproducible.
type Rule struct {
	ID          string
	Name        string
	Scope       string
	Match       string
	HourlyPrice float64
	DailyCap    float64
	Priority    int
	Active      bool
}

// Input describes the context used to select a rule.
type Input struct {
	MemberLevel string
	RoomType    string
	At          time.Time
}

// Match reports whether the rule applies to the input.
func (r Rule) MatchInput(in Input) bool {
	switch r.Scope {
	case "time":
		return inWindow(r.Match, in.At)
	case "member":
		return r.Match != "" && strings.EqualFold(strings.TrimSpace(r.Match), strings.TrimSpace(in.MemberLevel))
	case "room":
		return r.Match != "" && strings.EqualFold(strings.TrimSpace(r.Match), strings.TrimSpace(in.RoomType))
	}
	return false
}

// Select chooses the winning rule. The boolean is false when no active rule matches
// and the caller should fall back to the default rate.
func Select(rules []Rule, in Input) (Rule, bool) {
	matches := make([]Rule, 0, len(rules))
	for _, r := range rules {
		if r.Active && r.HourlyPrice > 0 && r.MatchInput(in) {
			matches = append(matches, r)
		}
	}
	if len(matches) == 0 {
		return Rule{}, false
	}
	sort.SliceStable(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		if a.Priority != b.Priority {
			return a.Priority > b.Priority
		}
		sa, sb := scopeRank(a.Scope), scopeRank(b.Scope)
		if sa != sb {
			return sa > sb
		}
		return a.ID < b.ID
	})
	return matches[0], true
}

func scopeRank(scope string) int {
	switch scope {
	case "room":
		return 3
	case "member":
		return 2
	case "time":
		return 1
	}
	return 0
}

// inWindow parses "HH:MM-HH:MM" (24h). A window whose end is not after its start
// wraps past midnight, e.g. "22:00-06:00".
func inWindow(expr string, at time.Time) bool {
	parts := strings.Split(strings.TrimSpace(expr), "-")
	if len(parts) != 2 {
		return false
	}
	start, err1 := parseHM(parts[0])
	end, err2 := parseHM(parts[1])
	if err1 != nil || err2 != nil {
		return false
	}
	m := at.Hour()*60 + at.Minute()
	if start <= end {
		return m >= start && m < end
	}
	return m >= start || m < end
}

func parseHM(s string) (int, error) {
	s = strings.TrimSpace(s)
	if len(s) != 5 || s[2] != ':' {
		return 0, fmt.Errorf("非法时间 %q，应为 HH:MM", s)
	}
	h, err := strconv.Atoi(s[:2])
	if err != nil || h < 0 || h > 23 {
		return 0, fmt.Errorf("非法小时 %q", s[:2])
	}
	m, err := strconv.Atoi(s[3:])
	if err != nil || m < 0 || m > 59 {
		return 0, fmt.Errorf("非法分钟 %q", s[3:])
	}
	return h*60 + m, nil
}

// Charge computes the charge for a number of seconds, rounded to cents and
// capped at rule.DailyCap when the cap is positive.
func Charge(seconds float64, rule Rule) float64 {
	if seconds < 0 || rule.HourlyPrice <= 0 {
		return 0
	}
	v := float64(int(seconds/3600*rule.HourlyPrice*100+0.5)) / 100
	if rule.DailyCap > 0 && v > rule.DailyCap {
		return float64(int(rule.DailyCap*100+0.5)) / 100
	}
	return v
}
