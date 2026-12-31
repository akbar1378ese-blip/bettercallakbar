package job

import (
	"errors"
	"testing"
)

func TestShouldRunClientCleanup(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		err     error
		want    bool
	}{
		{name: "enabled", enabled: true, want: true},
		{name: "disabled", enabled: false, want: false},
		{name: "setting read error keeps cleanup paused", enabled: true, err: errors.New("db unavailable"), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldRunClientCleanup(tc.enabled, tc.err); got != tc.want {
				t.Fatalf("shouldRunClientCleanup(%v, %v) = %v, want %v", tc.enabled, tc.err, got, tc.want)
			}
		})
	}
}
