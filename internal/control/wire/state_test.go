package wire

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStateFileExcludesNegotiatedProtocol(t *testing.T) {
	state := StateFile{Version: 1, Port: 1234, Token: "fixture", NegotiatedProtocol: Version}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	const persisted = `{"version":1,"pid":0,"port":1234,"token":"fixture","started_at":0,"data_dir":""}`
	if string(raw) != persisted {
		t.Fatalf("状态文件格式变化 %s", raw)
	}

	path := filepath.Join(t.TempDir(), "control.json")
	data := persisted[:len(persisted)-1] + `,"NegotiatedProtocol":99,"control_protocol":99}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadStateFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state.NegotiatedProtocol = 0
	if *got != state {
		t.Fatal("读取控制文件应保留连接信息，协议版本只能来自本次握手")
	}
}
