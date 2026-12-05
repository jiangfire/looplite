// Package cronexpr reads the five field cron expressions the platform uses
// to turn a timer into a work order. An expression has the shape
// 分 时 日 月 周 and is always evaluated in Location, so a schedule means the
// same thing wherever the process happens to run.
package cronexpr

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Location is the time zone every schedule is read in: the platform ticks on
// Beijing time.
var Location = platformLocation()

func platformLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.Local
	}
	return loc
}

// Schedule is a parsed expression. The zero value fires on nothing.
type Schedule struct {
	minutes  [60]bool
	hours    [24]bool
	days     [32]bool
	months   [13]bool
	weekdays [7]bool
	// Standard cron: when both day fields are restricted a time matches if
	// either one does; a field that starts with "*" defers to the other.
	dayIsWildcard     bool
	weekdayIsWildcard bool
}

// cronField describes one segment of the expression: the label that shows up
// in a parse error and the values the segment accepts.
type cronField struct {
	label   string
	lowest  int
	highest int
}

// cronFields lists the segments in expression order.
var cronFields = [5]cronField{
	{label: "分钟", lowest: 0, highest: 59},
	{label: "小时", lowest: 0, highest: 23},
	{label: "日", lowest: 1, highest: 31},
	{label: "月", lowest: 1, highest: 12},
	{label: "周", lowest: 0, highest: 7},
}

// Parse reads an expression of five segments: 分 时 日 月 周.
func Parse(expr string) (Schedule, error) {
	segments := strings.Fields(strings.TrimSpace(expr))
	if len(segments) != len(cronFields) {
		return Schedule{}, fmt.Errorf("cron 表达式必须是 5 段（分 时 日 月 周），例如 0 * * * *")
	}
	allowed := make([][]bool, len(cronFields))
	for i, spec := range cronFields {
		values, err := parseSegment(segments[i], spec)
		if err != nil {
			return Schedule{}, fmt.Errorf("%s: %w", spec.label, err)
		}
		allowed[i] = values
	}
	// 周日的两种写法：7 和 0 说的是同一件事。
	if allowed[4][7] {
		allowed[4][0] = true
	}
	var sched Schedule
	copy(sched.minutes[:], allowed[0])
	copy(sched.hours[:], allowed[1])
	copy(sched.days[:], allowed[2])
	copy(sched.months[:], allowed[3])
	copy(sched.weekdays[:], allowed[4])
	sched.dayIsWildcard = strings.HasPrefix(segments[2], "*")
	sched.weekdayIsWildcard = strings.HasPrefix(segments[4], "*")
	return sched, nil
}

// parseSegment reads one segment into the list of the values it allows.
func parseSegment(raw string, spec cronField) ([]bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("字段不能为空")
	}
	allowed := make([]bool, spec.highest+1)
	taken := 0
	for _, term := range strings.Split(raw, ",") {
		term = strings.TrimSpace(term)
		if term == "" {
			return nil, fmt.Errorf("分段不能为空")
		}
		body, step, err := splitStep(term)
		if err != nil {
			return nil, err
		}
		from, to, err := splitRange(body, spec)
		if err != nil {
			return nil, err
		}
		if from < spec.lowest || to > spec.highest || from > to {
			return nil, fmt.Errorf("取值需落在 %d-%d 之间", spec.lowest, spec.highest)
		}
		for value := from; value <= to; value += step {
			allowed[value] = true
			taken++
		}
	}
	if taken == 0 {
		return nil, fmt.Errorf("没有任何有效取值")
	}
	return allowed, nil
}

// splitStep separates the "values/step" half of one term.
func splitStep(term string) (string, int, error) {
	at := strings.IndexByte(term, '/')
	if at < 0 {
		return term, 1, nil
	}
	step, err := strconv.Atoi(term[at+1:])
	if err != nil || step <= 0 {
		return "", 0, fmt.Errorf("步长必须为正整数")
	}
	return term[:at], step, nil
}

// splitRange reads the "value", "from-to" or "*" half of one term.
func splitRange(body string, spec cronField) (int, int, error) {
	if body == "*" {
		return spec.lowest, spec.highest, nil
	}
	bounds := strings.Split(body, "-")
	if len(bounds) == 1 {
		value, err := strconv.Atoi(bounds[0])
		if err != nil {
			return 0, 0, fmt.Errorf("不是合法数字")
		}
		return value, value, nil
	}
	if len(bounds) != 2 {
		return 0, 0, fmt.Errorf("范围写法必须是 起-止")
	}
	from, errFrom := strconv.Atoi(bounds[0])
	to, errTo := strconv.Atoi(bounds[1])
	if errFrom != nil || errTo != nil {
		return 0, 0, fmt.Errorf("范围写法必须是 起-止")
	}
	return from, to, nil
}

// Matches reports whether the moment t falls on the schedule. t is read in
// Location, whichever zone it arrives in.
func (s Schedule) Matches(t time.Time) bool {
	return s.matches(t.In(Location))
}

// matches works on a time that is already in the platform time zone.
func (s Schedule) matches(local time.Time) bool {
	if !s.minutes[local.Minute()] || !s.hours[local.Hour()] || !s.months[int(local.Month())] {
		return false
	}
	dayOK := s.days[local.Day()]
	weekdayOK := s.weekdays[int(local.Weekday())]
	if s.dayIsWildcard || s.weekdayIsWildcard {
		return dayOK && weekdayOK
	}
	return dayOK || weekdayOK
}

// Next parses the expression and returns the first moment strictly after
// after that it fires on.
func Next(expr string, after time.Time) (time.Time, error) {
	sched, err := Parse(expr)
	if err != nil {
		return time.Time{}, err
	}
	return sched.Next(after)
}

// Next returns the first moment strictly after after that the schedule fires
// on. The answer comes back in UTC, so that every consumer reads the same
// clock.
func (s Schedule) Next(after time.Time) (time.Time, error) {
	cursor := after.In(Location).Truncate(time.Minute).Add(time.Minute)
	horizon := cursor.Add(366 * 24 * time.Hour)
	for moment := cursor; moment.Before(horizon); moment = moment.Add(time.Minute) {
		if s.matches(moment) {
			return moment.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("一年内没有匹配的下次执行时间")
}
