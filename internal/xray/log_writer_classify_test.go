package xray

import "testing"

func TestClassifyXrayLogLineDemotesInfoAndNoisyFailures(t *testing.T) {
	cases := []struct {
		name  string
		level string
		body  string
		want  xrayLogSeverity
	}{
		{name: "info connection", level: "Info", body: "connection accepted", want: xrayLogDebug},
		{name: "info failed", level: "Info", body: "dial failed while retrying", want: xrayLogDebug},
		{name: "debug", level: "Debug", body: "debug trace", want: xrayLogDebug},
		{name: "debug failed", level: "Debug", body: "probe failed", want: xrayLogDebug},
		{name: "warning", level: "Warning", body: "something odd", want: xrayLogWarning},
		{name: "warning failed", level: "Warning", body: "reload failed", want: xrayLogError},
		{name: "error", level: "Error", body: "listener stopped", want: xrayLogError},
		{name: "error failed", level: "Error", body: "dial failed", want: xrayLogError},
		{name: "unknown", level: "Notice", body: "x", want: xrayLogDebug},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyXrayLogLine(tc.level, tc.body); got != tc.want {
				t.Fatalf("classifyXrayLogLine(%q, %q) = %v, want %v", tc.level, tc.body, got, tc.want)
			}
		})
	}
}
