package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestRuntimePerformanceNullableMetrics(t *testing.T) {
	failure := errors.New("fake sampling failure")
	for _, tc := range []struct {
		name, goos                 string
		processCPU, systemCPU, rss string
		commandErr, fileErr        error
		want                       [4]string // process, normalized, system, RSS JSON values
	}{
		{name: "successful zero", goos: "darwin", processCPU: "0.0", systemCPU: "0\n0\n", rss: "0", want: [4]string{"0", "0", "0", "0"}},
		{name: "darwin values", goos: "darwin", processCPU: " 40.0\n", systemCPU: "10\n30\n", rss: "128", want: [4]string{"40", "10", "10", "131072"}},
		{name: "commands failed", goos: "darwin", commandErr: failure, want: [4]string{"null", "null", "null", "null"}},
		{name: "empty output", goos: "darwin", want: [4]string{"null", "null", "null", "null"}},
		{name: "invalid process only", goos: "darwin", processCPU: "NaN", systemCPU: "0", rss: "1", want: [4]string{"null", "null", "0", "1024"}},
		{name: "partial system output is invalid", goos: "darwin", processCPU: "0", systemCPU: "5\ninvalid\n", rss: "0", want: [4]string{"0", "0", "null", "0"}},
		{name: "system sum overflow", goos: "darwin", processCPU: "0", systemCPU: "1e308\n1e308", rss: "0", want: [4]string{"0", "0", "null", "0"}},
		{name: "RSS multiplication overflow", goos: "darwin", processCPU: "0", systemCPU: "0", rss: "9223372036854775807", want: [4]string{"0", "0", "0", "null"}},
		{name: "linux partial support", goos: "linux", processCPU: "20", rss: "100 3 0 0 0 0 0\n", want: [4]string{"20", "5", "null", strconv.Itoa(3 * os.Getpagesize())}},
		{name: "linux zero", goos: "linux", processCPU: "0", rss: "100 0 0 0 0 0 0", want: [4]string{"0", "0", "null", "0"}},
		{name: "linux file failure", goos: "linux", processCPU: "0", fileErr: failure, want: [4]string{"0", "0", "null", "null"}},
		{name: "linux incomplete statm", goos: "linux", processCPU: "0", rss: "100", want: [4]string{"0", "0", "null", "null"}},
		{name: "unknown unsupported", goos: "other", want: [4]string{"null", "null", "null", "null"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := func(name string, args ...string) ([]byte, error) {
				if tc.goos != "darwin" && tc.goos != "linux" {
					t.Fatal("unsupported platform must not execute ps")
				}
				if name != "ps" || len(args) < 2 {
					t.Fatalf("unexpected command: %q %q", name, args)
				}
				switch {
				case args[0] == "-A":
					if tc.goos != "darwin" {
						t.Fatal("unsupported system CPU must not execute ps")
					}
					return []byte(tc.systemCPU), tc.commandErr
				case args[1] == "%cpu=,rss=":
					if tc.goos != "darwin" {
						t.Fatal("combined cpu+rss query is darwin-only")
					}
					if tc.processCPU == "" && tc.rss == "" {
						return nil, tc.commandErr
					}
					return []byte(tc.processCPU + " " + tc.rss), tc.commandErr
				case args[1] == "%cpu=":
					return []byte(tc.processCPU), tc.commandErr
				default:
					t.Fatalf("unexpected ps arguments: %q", args)
					return nil, failure
				}
			}
			readFile := func(path string) ([]byte, error) {
				if tc.goos != "linux" || path != "/proc/self/statm" {
					t.Fatalf("unexpected file read: %q", path)
				}
				return []byte(tc.rss), tc.fileErr
			}
			snapshot := sampleRuntimePerformance(tc.goos, 4, output, readFile)
			data, err := json.Marshal(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			for i, key := range []string{"process_cpu_percent", "normalized_cpu_percent", "system_cpu_percent", "physical_rss_bytes"} {
				if got := string(fields[key]); got != tc.want[i] {
					t.Errorf("%s = %q, want %q (null fields must not be omitted)", key, got, tc.want[i])
				}
			}
			if snapshot.SysBytes <= 0 || snapshot.NumGoroutine < 1 || snapshot.AvailableProcessors != 4 {
				t.Fatal("unavailable OS metrics must not discard Go runtime metrics")
			}
		})
	}
}

func TestCPUCounterDeltas(t *testing.T) {
	start := time.Now()
	base := cpuCounters{at: start, process: time.Second, total: 1_000, idle: 600}
	next := cpuCounters{at: start.Add(time.Second), process: 3 * time.Second, total: 1_400, idle: 700}
	process, system := next.since(base)
	sample := performanceSnapshot(4, process, system, new(int64(4096)))
	if process == nil || *process != 200 || sample.NormalizedCPUPercent == nil || *sample.NormalizedCPUPercent != 50 ||
		system == nil || *system != 75 || *sample.PhysicalRSSBytes != 4096 {
		t.Fatalf("invalid multi-core sample: %+v", sample)
	}
	for _, prev := range []cpuCounters{{}, next, {at: next.at.Add(time.Second), total: 1_600}} {
		if p, s := next.since(prev); p != nil || s != nil {
			t.Error("missing or non-increasing counters must not report zero CPU")
		}
	}
	next.process, next.idle = base.process, base.idle+400
	if p, s := next.since(base); p == nil || s == nil || *p != 0 || *s != 0 {
		t.Fatal("idle CPU must be reported as zero")
	}
	next.at = time.Time{}
	if p, s := next.since(base); p != nil || s == nil {
		t.Fatal("missing process counters discarded the system sample")
	}
}

func TestPerformanceMetricParsingRejectsInvalidSamples(t *testing.T) {
	for _, raw := range []string{"", "invalid", "NaN", "Inf", "-Inf", "-1", "1e999", "1 2", "1,5"} {
		if got := parseCPUPercent(raw); got != nil {
			t.Errorf("CPU %q must be unavailable, got %v", raw, *got)
		}
	}
	for _, raw := range []string{"", "invalid", "-1", "1.5", "9223372036854775808", "9223372036854775807"} {
		if got := parseRSSBytes(raw, 1024); got != nil {
			t.Errorf("RSS %q must be unavailable, got %v", raw, *got)
		}
	}
}
