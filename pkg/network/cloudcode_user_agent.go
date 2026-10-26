package network

import (
	"runtime"
	"strings"
)

// CloudCodeUserAgent formats a native CloudCode UA using the local host version.
// subclient is "hub" for the App and may be empty for the IDE. An unknown version
// is omitted; neither a release version nor a build CL is invented.
func CloudCodeUserAgent(version, subclient string) string {
	product := "antigravity"
	if subclient = cloudCodeUserAgentToken(subclient); subclient != "" {
		product += "/" + subclient
	}
	if version = cloudCodeUserAgentToken(version); version != "" {
		product += "/" + version
	}
	return product + " (aidev_client; os_type=" + runtime.GOOS + "; arch=" + runtime.GOARCH + ")"
}

// FallbackCloudCodeUserAgent returns the fixed App UA used when no local host
// version can be read.
func FallbackCloudCodeUserAgent() string {
	return CloudCodeUserAgent("2.26.0", "hub")
}

// Only accept a single product token, never header lines or comment delimiters.
func cloudCodeUserAgentToken(value string) string {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return ""
	}
	token := fields[0]
	for _, c := range token {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("._+-", c)) {
			return ""
		}
	}
	return token
}
