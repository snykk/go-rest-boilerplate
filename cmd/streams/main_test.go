package main

import (
	"io"
	"strings"
	"testing"
)

// run refuses a subcommand it does not know, a missing or unknown flag, or an extra argument, with the usage
// before it reads the configuration; a valid command reads the configuration first.
func TestRun(t *testing.T) {
	tCases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "no subcommand is refused with the usage", wantErr: usage},
		{name: "an unknown subcommand is refused with the usage", args: []string{"replay"}, wantErr: usage},
		{
			name:    "replay-dead without an ID is refused with the usage",
			args:    []string{"replay-dead", "-stream", "events.order"},
			wantErr: usage,
		},
		{
			name:    "replay-dead without a stream is refused with the usage",
			args:    []string{"replay-dead", "-id", "1-0"},
			wantErr: usage,
		},
		{
			name:    "an unknown flag is refused with the usage",
			args:    []string{"replay-dead", "-stream", "events.order", "-id", "1-0", "-force"},
			wantErr: usage,
		},
		{
			name:    "an extra argument is refused with the usage",
			args:    []string{"replay-dead", "-stream", "events.order", "-id", "1-0", "extra"},
			wantErr: usage,
		},
		{
			name:    "a valid command reads the configuration first",
			args:    []string{"replay-dead", "-stream", "events.order", "-id", "1-0"},
			wantErr: "REDIS_URL",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("REDIS_URL", "")

			err := run(tc.args, io.Discard)

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("run(%q) = %v, want an error holding %q", tc.args, err, tc.wantErr)
			}
		})
	}
}
