package cronexpr

import (
	"testing"
	"time"
)

// beijing builds a wall clock time in the platform time zone.
func beijing(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, Location)
}

func TestParseRefusesMalformedExpressions(t *testing.T) {
	broken := []string{
		"",
		"* * * *",
		"* * * * * *",
		"60 * * * *",
		"* 24 * * *",
		"* * 0 * *",
		"* * * 13 *",
		"* * * * 8",
		"*/0 * * * *",
		"*/x * * * *",
		"5-1 * * * *",
		"1-2-3 * * * *",
		"a * * * *",
		"1,,2 * * * *",
	}
	for _, expr := range broken {
		if _, err := Parse(expr); err == nil {
			t.Errorf("Parse(%q) 没有报错", expr)
		}
	}
}

func TestParseNamesTheSegmentThatFailed(t *testing.T) {
	cases := []struct {
		expr string
		want string
	}{
		{"60 * * * *", "分钟: 取值需落在 0-59 之间"},
		{"* 24 * * *", "小时: 取值需落在 0-23 之间"},
		{"* * 0 * *", "日: 取值需落在 1-31 之间"},
		{"* * * 13 *", "月: 取值需落在 1-12 之间"},
		{"* * * * 8", "周: 取值需落在 0-7 之间"},
		{"*/0 * * * *", "分钟: 步长必须为正整数"},
		{"* x * * *", "小时: 不是合法数字"},
		{"* * 1-2-3 * *", "日: 范围写法必须是 起-止"},
		{"* * * 1,,2 *", "月: 分段不能为空"},
		{"* * * *", "cron 表达式必须是 5 段（分 时 日 月 周），例如 0 * * * *"},
	}
	for _, tc := range cases {
		_, err := Parse(tc.expr)
		if err == nil || err.Error() != tc.want {
			t.Errorf("Parse(%q) 的报错 = %v, want %q", tc.expr, err, tc.want)
		}
	}
}

func TestMatchesListsRangesAndSteps(t *testing.T) {
	sched, err := Parse("0,30 9-17/4 * * 1-5")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		at   time.Time
		want bool
	}{
		{beijing(2026, 9, 28, 9, 0), true},   // 周一 09:00
		{beijing(2026, 9, 28, 13, 30), true}, // 周一 13:30
		{beijing(2026, 9, 28, 17, 0), true},  // 周一 17:00
		{beijing(2026, 9, 28, 11, 0), false}, // 小时不在 /4 的步长上
		{beijing(2026, 9, 28, 9, 15), false}, // 分钟没有列出来
		{beijing(2026, 9, 27, 9, 0), false},  // 周日
	}
	for _, tc := range cases {
		if got := sched.Matches(tc.at); got != tc.want {
			t.Errorf("Matches(%s) = %v, want %v", tc.at, got, tc.want)
		}
	}
}

func TestSundayCanBeWrittenAsSeven(t *testing.T) {
	sched, err := Parse("0 8 * * 7")
	if err != nil {
		t.Fatal(err)
	}
	if !sched.Matches(beijing(2026, 9, 27, 8, 0)) {
		t.Fatal("7 应该和周日对上")
	}
}

func TestDayAndWeekdayMatchEitherWhenBothAreRestricted(t *testing.T) {
	cases := []struct {
		expr string
		at   time.Time
		want bool
	}{
		// 2026-10-01 是周四，10-05 是周一，10-06 是周二。
		{"0 9 1 * 1", beijing(2026, 10, 1, 9, 0), true},
		{"0 9 1 * 1", beijing(2026, 10, 5, 9, 0), true},
		{"0 9 1 * 1", beijing(2026, 10, 6, 9, 0), false},
		// 任意一段是 * 的时候，就只看另一段。
		{"0 9 1 * *", beijing(2026, 10, 5, 9, 0), false},
		{"0 9 * * 1", beijing(2026, 10, 1, 9, 0), false},
		{"0 9 */2 * 1", beijing(2026, 10, 3, 9, 0), false},
		{"0 9 */2 * 1", beijing(2026, 10, 5, 9, 0), true},
		{"0 9 1 * */3", beijing(2026, 10, 1, 9, 0), false},
	}
	for _, tc := range cases {
		sched, err := Parse(tc.expr)
		if err != nil {
			t.Fatal(err)
		}
		if got := sched.Matches(tc.at); got != tc.want {
			t.Errorf("%q Matches(%s) = %v, want %v", tc.expr, tc.at.Format("2006-01-02 Mon"), got, tc.want)
		}
	}
	next, err := Next("0 9 1 * 1", beijing(2026, 10, 1, 9, 0))
	if err != nil || !next.Equal(beijing(2026, 10, 5, 9, 0)) {
		t.Fatalf("1 号之后的下一个执行时间应该是下一个周一，得到 %s (%v)", next, err)
	}
}

func TestSchedulesAreReadInBeijingTime(t *testing.T) {
	sched, err := Parse("0 9 * * *")
	if err != nil {
		t.Fatal(err)
	}
	if !sched.Matches(time.Date(2026, 9, 30, 1, 0, 0, 0, time.UTC)) {
		t.Fatal("01:00 UTC 就是北京时间 09:00")
	}
}

func TestNextIsStrictlyAfterAndInUTC(t *testing.T) {
	after := beijing(2026, 9, 30, 9, 0).Add(20 * time.Second)
	next, err := Next("0 9 * * *", after)
	if err != nil {
		t.Fatal(err)
	}
	want := beijing(2026, 10, 1, 9, 0).UTC()
	if !next.Equal(want) || next.Location() != time.UTC {
		t.Fatalf("Next = %s, want %s in UTC", next, want)
	}
	next, err = Next("*/15 * * * *", beijing(2026, 9, 30, 9, 14))
	if err != nil {
		t.Fatal(err)
	}
	if !next.Equal(beijing(2026, 9, 30, 9, 15)) {
		t.Fatalf("Next */15 = %s", next)
	}
}

func TestNextReportsAScheduleThatNeverFires(t *testing.T) {
	if _, err := Next("0 0 30 2 *", time.Now()); err == nil {
		t.Fatal("2 月 30 日不存在，应该报错")
	}
	if _, err := Next("bad", time.Now()); err == nil {
		t.Fatal("表达式写错时应该把错误传出来")
	}
}

func TestParseKeepsEverySegment(t *testing.T) {
	// 第 5 分钟、第 6 小时、11 日、8 月、周二。
	sched, err := Parse("5 6 11 8 2")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		at   time.Time
		want bool
	}{
		{beijing(2026, 8, 11, 6, 5), true},
		{beijing(2026, 8, 11, 6, 6), false}, // 分钟不对
		{beijing(2026, 8, 11, 7, 5), false}, // 小时不对
		{beijing(2026, 8, 12, 6, 5), false}, // 日不对
		{beijing(2026, 9, 11, 6, 5), false}, // 月不对
		{beijing(2026, 8, 14, 6, 5), false}, // 周不对
	}
	for _, tc := range cases {
		if got := sched.Matches(tc.at); got != tc.want {
			t.Errorf("Matches(%s) = %v, want %v", tc.at, got, tc.want)
		}
	}
}
