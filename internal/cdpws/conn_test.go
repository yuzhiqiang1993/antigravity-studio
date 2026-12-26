package cdpws

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestMessageLimitIncludesContinuationFrames(t *testing.T) {
	for _, tc := range []struct {
		name string
		wire []byte
		want string
	}{
		{"正好满额", []byte{0x01, 2, 'a', 'b', 0x80, 2, 'c', 'd'}, "abcd"},
		{"中途收到控制帧", []byte{0x01, 3, 'a', 'b', 'c', 0x8A, 2, 'o', 'k', 0x80, 1, 'd'}, "abcd"},
		{"单帧超限", []byte{0x81, 5}, ""},
		{"分片累计超限", []byte{0x01, 3, 'a', 'b', 'c', 0x80, 2}, ""},
		{"超长声明", []byte{0x81, 127, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, ""},
		{"缺少首帧", []byte{0x80, 1, 'a'}, ""},
		{"分片未结束", []byte{0x01, 1, 'a', 0x81, 1, 'b'}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := NewConn(nil, bufio.NewReader(bytes.NewReader(tc.wire)), Limits{MessageBytes: 4})
			got, err := c.ReadText()
			if tc.want != "" {
				if err != nil || string(got) != tc.want {
					t.Fatalf("got %q, %v", got, err)
				}
			} else if err == nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("应在读取超限载荷前拒绝无效帧，得到 %q, %v", got, err)
			}
		})
	}
}
