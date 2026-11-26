package model

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseHostLaunchArgs(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    []string
		wantErr string
	}{
		{
			name: "empty and whitespace",
			raw:  "   \t  ",
			want: nil,
		},
		{
			name: "simple flags",
			raw:  "--remote-debugging-port=0 --disable-gpu",
			want: []string{"--remote-debugging-port=0", "--disable-gpu"},
		},
		{
			name: "windows path with spaces and backslashes",
			raw:  `--user-data-dir="C:\Program Files\Antigravity Profile" --load-extension=D:\工具\翻译`,
			want: []string{`--user-data-dir=C:\Program Files\Antigravity Profile`, `--load-extension=D:\工具\翻译`},
		},
		{
			name: "escaped quotes and trailing backslash in double quotes",
			raw:  `--arg="hello \"world\"" --dir="C:\a\b\\" --empty=""`,
			want: []string{`--arg=hello "world"`, `--dir=C:\a\b\`, `--empty=`},
		},
		{
			name: "single quoted literal",
			raw:  `--path='C:\a\b\' --note='keep "quotes"'`,
			want: []string{`--path=C:\a\b\`, `--note=keep "quotes"`},
		},
		{
			name:    "unterminated double quote",
			raw:     `--user-data-dir="C:\dir`,
			wantErr: "unterminated quote",
		},
		{
			name:    "unterminated single quote",
			raw:     `--flag='abc`,
			wantErr: "unterminated quote",
		},
		{
			name:    "reject newline",
			raw:     "--a=1\n--b=2",
			wantErr: "newline",
		},
		{
			name:    "reject null byte",
			raw:     "--a=1\x00--b=2",
			wantErr: "control",
		},
		{
			name:    "reject too many args",
			raw:     strings.TrimSpace(strings.Repeat("--flag ", maxHostLaunchArgsCount+1)),
			wantErr: "too many launch arguments",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseHostLaunchArgs(tc.raw)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("ParseHostLaunchArgs(%q) err=%v, want containing %q", tc.raw, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseHostLaunchArgs(%q) unexpected err: %v", tc.raw, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParseHostLaunchArgs(%q) = %#v, want %#v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestNormalizeCustomHostLaunchArgs(t *testing.T) {
	got, err := NormalizeCustomHostLaunchArgs(map[string]string{
		"app":       "  --remote-debugging-port=0  ",
		"ide":       "   ",
		"vscode":    "--disable-gpu",
		"extension": "--remote-debugging-port=9222",
	})
	if err != nil {
		t.Fatalf("NormalizeCustomHostLaunchArgs unexpected err: %v", err)
	}
	want := map[string]string{
		"app":       "--remote-debugging-port=0",
		"extension": "--remote-debugging-port=9222",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}

	if _, err := NormalizeCustomHostLaunchArgs(map[string]string{"cli": "--help"}); err == nil {
		t.Fatal("expected CLI custom launch args to be rejected")
	}
	if _, err := NormalizeCustomHostLaunchArgs(map[string]string{"app": `--bad="unclosed`}); err == nil {
		t.Fatal("expected unterminated quote to be rejected")
	}
}
