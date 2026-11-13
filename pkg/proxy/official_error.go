package proxy

import (
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxOfficialErrorBodyBytes    = 64 * 1024
	maxOfficialErrorMessageBytes = 1024
)

// officialErrorCapture observes the final response as it is forwarded, without
// reading ahead or retaining an oversized or incomplete response.
type officialErrorCapture struct {
	reader   io.Reader
	body     []byte
	overflow bool
	complete bool
}

func (c *officialErrorCapture) Read(p []byte) (int, error) {
	n, err := c.reader.Read(p)
	if !c.overflow {
		if n > maxOfficialErrorBodyBytes-len(c.body) {
			c.body = nil
			c.overflow = true
		} else {
			c.body = append(c.body, p[:n]...)
		}
	}
	if err == io.EOF {
		c.complete = true
	}
	return n, err
}

func (c *officialErrorCapture) Close() error {
	if closer, ok := c.reader.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

func (c *officialErrorCapture) message() string {
	if !c.complete || c.overflow || !utf8.Valid(c.body) {
		return ""
	}
	payload, ok := parseOfficialErrorPayload(c.body)
	if !ok || payload.Error.Message == "" {
		return ""
	}
	message := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, payload.Error.Message))
	if len(message) > maxOfficialErrorMessageBytes {
		message = message[:maxOfficialErrorMessageBytes]
		for !utf8.ValidString(message) {
			message = message[:len(message)-1]
		}
	}
	return message
}
