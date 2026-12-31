package logger

import (
	"fmt"
	"testing"

	"github.com/op/go-logging"
)

func TestSyslogThresholdKeepsWarningsAndErrors(t *testing.T) {
	cases := []struct {
		in   logging.Level
		want logging.Level
	}{
		{logging.DEBUG, logging.WARNING},
		{logging.INFO, logging.WARNING},
		{logging.NOTICE, logging.WARNING},
		{logging.WARNING, logging.WARNING},
		{logging.ERROR, logging.ERROR},
		{logging.CRITICAL, logging.CRITICAL},
	}
	for _, tc := range cases {
		if got := syslogThreshold(tc.in); got != tc.want {
			t.Fatalf("syslogThreshold(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

// TestGetLogs_ReturnsAtMostC guards the documented "up to c entries" contract.
// The loop condition must cap output at c (ERROR entries are queried at "debug"
// level so the level filter passes all of them, isolating the count).
func TestGetLogs_ReturnsAtMostC(t *testing.T) {
	logBufferMu.Lock()
	logBuffer = nil
	logBufferMu.Unlock()
	for i := range 5 {
		addToBuffer("ERROR", fmt.Sprintf("m%d", i))
	}

	cases := []struct{ c, want int }{
		{0, 0},
		{2, 2},
		{5, 5},
		{10, 5}, // capped at what's available
	}
	for _, tc := range cases {
		if got := GetLogs(tc.c, "debug"); len(got) != tc.want {
			t.Errorf("GetLogs(%d) returned %d entries, want %d", tc.c, len(got), tc.want)
		}
	}
}
