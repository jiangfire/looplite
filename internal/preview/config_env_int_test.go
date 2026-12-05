package preview

import "testing"

// The environment helpers only accept a positive base-10 number. Anything
// else falls back to the default the caller passed in.
func TestEnvNumberHelpersFallBackOnBadInput(t *testing.T) {
	const key = "LOOPLITE_PREVIEW_TEST_NUMBER"
	cases := []struct {
		label string
		raw   string
		want  int64
	}{
		{label: "not set", raw: "", want: 7},
		{label: "blank", raw: "   ", want: 7},
		{label: "plain number", raw: "42", want: 42},
		{label: "surrounded by spaces", raw: " 13 ", want: 13},
		{label: "zero", raw: "0", want: 7},
		{label: "negative", raw: "-5", want: 7},
		{label: "letters", raw: "12abc", want: 7},
		{label: "decimal point", raw: "1.5", want: 7},
		{label: "large but valid", raw: "9999999999", want: 9999999999},
		{label: "beyond int64", raw: "99999999999999999999", want: 7},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			t.Setenv(key, tc.raw)
			if got := intFromEnv(key, 7); int64(got) != tc.want {
				t.Fatalf("intFromEnv(%q) = %d, want %d", tc.raw, got, tc.want)
			}
			if got := int64FromEnv(key, 7); got != tc.want {
				t.Fatalf("int64FromEnv(%q) = %d, want %d", tc.raw, got, tc.want)
			}
		})
	}
}

// The bit size decides how large a number may be before the value counts as
// out of range.
func TestEnvNumberHelpersRespectBitSize(t *testing.T) {
	const key = "LOOPLITE_PREVIEW_TEST_BITS"
	t.Setenv(key, "70000")
	if got := positiveIntFromEnv(key, 3, 16); got != 3 {
		t.Fatalf("a value that does not fit into 16 bits = %d, want the fallback", got)
	}
	if got := positiveIntFromEnv(key, 3, 32); got != 70000 {
		t.Fatalf("a value that fits into 32 bits = %d, want 70000", got)
	}
}

// The duration helper reads a plain number of seconds or a Go duration
// string, and refuses anything that is not positive.
func TestEnvDurationHelperAcceptsSecondsAndDurations(t *testing.T) {
	const key = "LOOPLITE_PREVIEW_TEST_DURATION"
	cases := []struct {
		label string
		raw   string
		want  string
	}{
		{label: "not set", raw: "", want: "1s"},
		{label: "seconds", raw: "90", want: "1m30s"},
		{label: "duration string", raw: "2h", want: "2h0m0s"},
		{label: "zero", raw: "0", want: "1s"},
		{label: "negative", raw: "-30", want: "1s"},
		{label: "garbage", raw: "later", want: "1s"},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			t.Setenv(key, tc.raw)
			got := durationFromEnv(key, 1e9)
			if got.String() != tc.want {
				t.Fatalf("durationFromEnv(%q) = %s, want %s", tc.raw, got, tc.want)
			}
		})
	}
}
