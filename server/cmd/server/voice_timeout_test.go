package main

import (
	"testing"
	"time"
)

// A render still running when the stale-claim sweep fires is handed to a
// second worker and billed twice, so the job deadline must stay below it.
func TestVoiceJobTimeoutStaysBelowStaleThreshold(t *testing.T) {
	for _, tc := range []struct {
		env   string
		stale time.Duration
		want  time.Duration
	}{
		{"", 15 * time.Minute, 12 * time.Minute},
		{"600", 15 * time.Minute, 10 * time.Minute},
		{"900", 15 * time.Minute, 14 * time.Minute},
		{"3600", 15 * time.Minute, 14 * time.Minute},
		{"", 60 * time.Second, 30 * time.Second},
		{"300", 0, 5 * time.Minute}, // sweep disabled
	} {
		t.Setenv("VOICE_JOB_TIMEOUT_SECONDS", tc.env)
		if got := voiceJobTimeout(tc.stale); got != tc.want {
			t.Errorf("env=%q stale=%s: got %s want %s", tc.env, tc.stale, got, tc.want)
		}
	}
}
