package service

import (
	"bufio"
	"io"
	"strings"
)

// transcriptHasSubagentMarker checks only the first five lines. ReadString keeps
// arbitrarily long lines valid; the buffered reader may read ahead into the tail.
func transcriptHasSubagentMarker(transcript io.Reader) bool {
	reader := bufio.NewReader(transcript)
	for i := 0; i < 5; i++ {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return false
		}
		if i == 0 && (strings.Contains(line, `When you are done, call the finish tool with your result.\n</USER_REQUEST>`) ||
			strings.Contains(line, "When you are done, call the finish tool with your result.\n</USER_REQUEST>")) {
			return true
		}
		if strings.Contains(line, "reply to your parent") ||
			strings.Contains(line, "You are a specialized") ||
			strings.Contains(line, "You are an agent") ||
			strings.Contains(line, "pipeline coordinator") ||
			(strings.Contains(line, "**Task**:") && strings.Contains(line, "**Additional Context**:")) {
			return true
		}
		if err != nil {
			return false
		}
	}
	return false
}
