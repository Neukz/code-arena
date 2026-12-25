package sandbox

import "testing"

func TestParseRusage(t *testing.T) {
	tests := []struct {
		name       string
		report     string
		wantMaxRSS int64
		wantSignal int
	}{
		{
			name:       "normal exit",
			report:     "\tCommand being timed: \"python3 /sandbox/main.py\"\n\tMaximum resident set size (kbytes): 9380\n\tExit status: 3\n",
			wantMaxRSS: 9380,
		},
		{
			name:       "killed by signal",
			report:     "Command terminated by signal 9\n\tCommand being timed: \"python3 /sandbox/main.py\"\n\tMaximum resident set size (kbytes): 65124\n",
			wantMaxRSS: 65124,
			wantSignal: 9,
		},
		{name: "empty", report: ""},
		{name: "malformed", report: "\tMaximum resident set size (kbytes): lots\nCommand terminated by signal x\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseRusage(tt.report)
			if got.maxRSSKB != tt.wantMaxRSS || got.signal != tt.wantSignal {
				t.Fatalf("parseRusage() = %+v, want maxRSSKB %d, signal %d", got, tt.wantMaxRSS, tt.wantSignal)
			}
		})
	}
}

func TestKBToMB(t *testing.T) {
	for kb, want := range map[int64]int{0: 0, 1: 1, 1024: 1, 1025: 2, 9380: 10} {
		if got := kbToMB(kb); got != want {
			t.Errorf("kbToMB(%d) = %d, want %d", kb, got, want)
		}
	}
}
