package control

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestCLIReportsBrokenOutput(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	defer writer.Close()
	for _, args := range [][]string{{"version", "--json"}, {"version"}} {
		var stderr bytes.Buffer
		if code := RunCLI(args, writer, &stderr, strings.NewReader("")); code == 0 || stderr.Len() == 0 {
			t.Errorf("%v: broken pipe returned %d, stderr=%q", args, code, stderr.String())
		}
	}
}
