package version

import "testing"

func TestIsAlphaVersion(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"0.3.30-alpha.about-alpha-switch.abc1234", true},
		{"v0.3.30-alpha.demo.abc1234", true},
		{"0.3.30", false},
		{"0.3.0-dev", false},
		{"0.3.30-alpha", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsAlphaVersion(tc.raw); got != tc.want {
			t.Errorf("IsAlphaVersion(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}
