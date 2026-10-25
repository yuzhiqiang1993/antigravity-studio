package auth

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsBrowserURLIsNativeData(t *testing.T) {
	const target = "https://accounts.example/auth?state=a&code_challenge=b&redirect_uri=http%3A%2F%2F127.0.0.1%3A41321&text=中文 ! % ' \" &"
	for _, result := range []uintptr{0, 2, 5, 31, 32, 33, 42} {
		err := openWindowsBrowserURL(target, func(verb, file *uint16) uintptr {
			if windows.UTF16PtrToString(verb) != "open" || windows.UTF16PtrToString(file) != target {
				t.Fatal("ShellExecuteW did not receive the exact URL as data")
			}
			return result
		})
		if result > 32 {
			if err != nil {
				t.Fatalf("native success rejected: %v", err)
			}
		} else {
			var code browserShellError
			if !errors.As(err, &code) || uintptr(code) != result {
				t.Fatalf("lost native failure code %d: %v", result, err)
			}
		}
	}
	if err := openWindowsBrowserURL("https://example.invalid/\x00", func(*uint16, *uint16) uintptr {
		t.Fatal("embedded NUL must not reach the native API")
		return 33
	}); err == nil {
		t.Fatal("embedded NUL must fail instead of truncating the URL")
	}
}
