package choices

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"fraudengine/internal/logic/wording"
	"fraudengine/internal/model"
	"fraudengine/internal/model/settings"
)

type safeRange struct {
	ending    string
	low, high int64
}

// The safe range of a setting is the first whose ending fits its name. A number without one is refused.
var ranges = []safeRange{
	{"decisions.verify_at", 10, 100}, {"decisions.hold_at", 30, 100}, {"decisions.block_at", 50, 100},
	{"decisions.hold_hours", 1, 72},
	{"learned_model.warn_percent", 1, 100}, {"learned_model.agree_percent", 10, 100}, {"learned_model.stop_percent", 30, 100},
	{"money_trail.steps", 1, 5}, {"money_trail.widest", 1, 200},
	{"graph.recent_payments", 10, 1_000}, {"graph.links_of_each_kind", 1, 50}, {"graph.largest_ring", 2, 500},
	{"money_chain.most_percent", 100, 200},
	{"points", 0, 100}, {"percent", 0, 100}, {"hours", 1, 24 * 90}, {"days", 1, 366}, {"years", 1, 100},
	{"payment_pattern.steadying_amount", 1, 1_000_000_000}, {"amount", 0, 1_000_000_000},
	{"small_units", 1, 1_000}, {"signs_needed", 1, 1_000}, {"repeat_from", 1, 1_000}, {"times_usual", 1, 1_000}, {"usual_times", 1, 1_000},
	{"payments", 1, 1_000}, {"least_members", 1, 1_000}, {"least_kinds_of_link", 1, 1_000}, {"from_accounts", 1, 1_000},
	{"control_signs_to_stop", 1, 1_000},
}

func outOfRange(values map[string]any) (problems []string) {
	for name, value := range flat(values) {
		switch value := value.(type) {
		case int64:
			problems = append(problems, unsafeNumber(name, value)...)
		case string:
			problems = append(problems, unknownTimeZone(name, value)...)
		case []any:
			problems = append(problems, unknownSigns(name, value)...)
		}
	}
	return problems
}

func unsafeNumber(name string, value int64) []string {
	position := slices.IndexFunc(ranges, func(r safeRange) bool { return strings.HasSuffix(name, r.ending) })
	if position < 0 {
		return []string{name + " has no safe range"}
	}
	safe := ranges[position]
	if value >= safe.low && value <= safe.high {
		return nil
	}
	return []string{fmt.Sprintf("%s must be from %s to %s, not %s", name,
		wording.Thousands(safe.low), wording.Thousands(safe.high), wording.Thousands(value))}
}

func unknownTimeZone(name, value string) []string {
	if strings.HasSuffix(name, "time_zone") && new(settings.TimeZone).UnmarshalText([]byte(value)) != nil {
		return []string{fmt.Sprintf("%s: %q is not a time zone", name, value)}
	}
	return nil
}

func unknownSigns(name string, chosen []any) (problems []string) {
	if !strings.HasSuffix(name, "signs") {
		return nil
	}
	for _, sign := range chosen {
		if !slices.Contains(selectableSigns, sign.(string)) {
			problems = append(problems, fmt.Sprintf("%s: %q is not a kind of sign", name, sign))
		}
	}
	return problems
}

// selectableSigns are the kinds a bank can name in its settings.
var selectableSigns = []string{model.SignReport, model.SignWatchlist, model.SignRing, model.SignChildOwner, model.SignNewAccount, model.SignDormant, model.SignRiskyPayer}

type step struct {
	name  string
	times int64 // brings values in different units to the same one
}

// Values that are fine alone but make no sense together: each group must go up in this order.
var inOrder = [][]step{
	{{"decisions.verify_at", 1}, {"decisions.hold_at", 1}, {"decisions.block_at", 1}},
	{{"learned_model.warn_percent", 1}, {"learned_model.agree_percent", 1}, {"learned_model.stop_percent", 1}},
	{{"rules.share_of_balance.over_percent", 1}, {"rules.share_of_balance.large_over_percent", 1}},
	{{"country.new_phone_cap_hours", 1}, {"rules.new_phone_after_cap.within_hours", 1}},
	{{"payment_history.short_window_hours", 1}, {"payment_history.long_window_hours", 1}, {"payment_history.days", 24}},
	{{"payment_pattern.days", 1}, {"money_trail.days", 1}},
	{{"second_opinion.recent_days", 1}, {"second_opinion.history_days", 1}},
}

func contradictions(values map[string]any) (problems []string) {
	all := maps.Collect(flat(values))
	for _, steps := range inOrder {
		names, numbers, wrong := []string{}, []int64{}, false
		for i, s := range steps {
			names = append(names, s.name)
			numbers = append(numbers, all[s.name].(int64)*s.times)
			wrong = wrong || i > 0 && numbers[i-1] >= numbers[i]
		}
		if wrong {
			problems = append(problems, fmt.Sprintf("%s must go up in that order, not %v", strings.Join(names, ", "), numbers))
		}
	}
	return append(problems, tooManyPaths(all)...)
}

// mostPaths is how many paths the money trail may follow from one account, because every payment waits for it.
const mostPaths = 100_000

func tooManyPaths(all map[string]any) []string {
	paths := int64(1)
	for range all["money_trail.steps"].(int64) {
		paths *= all["money_trail.widest"].(int64)
	}
	if paths <= mostPaths {
		return nil
	}
	return []string{fmt.Sprintf("money_trail.widest and steps must give at most %s paths, not %s", wording.Thousands(mostPaths), wording.Thousands(paths))}
}

// RulesThatStopAlone names the rules whose points reach the stop level without any other sign.
func RulesThatStopAlone(s settings.Settings) (names []string) {
	rules := s.Values()["rules"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(rules)) {
		rule := rules[name].(map[string]any)
		if rule["enabled"] == true && mostPoints(rule) >= int64(s.Decisions.HoldAt) {
			names = append(names, name)
		}
	}
	return names
}

func mostPoints(rule map[string]any) (most int64) {
	for _, key := range []string{"points", "repeat_points", "large_points"} {
		if points, ok := rule[key].(int64); ok {
			most = max(most, points)
		}
	}
	return most
}
