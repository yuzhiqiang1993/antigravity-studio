package cdp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/cdpws"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestCDPDuplicateSessionCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, peer := net.Pipe()
		defer peer.Close()
		mgr := NewCDPManager()
		defer mgr.Close()
		s := newCDPHostSession(mgr, mgr.rootCtx, model.HostTypeIDE, 0, cdpws.NewConn(client, bufio.NewReader(client), hostCDPLimits))
		s.startReadLoop()
		defer s.stop(false)
		ws := &mockWSConn{conn: peer, br: bufio.NewReader(peer)}
		const info = `{"targetId":"page","type":"page","url":"about:blank"}`
		send := func(message string) {
			t.Helper()
			if err := ws.writeText([]byte(message)); err != nil {
				t.Fatal(err)
			}
		}
		command := func(method, parent string) cdpWireMessage {
			t.Helper()
			raw, err := ws.readText()
			var cmd cdpWireMessage
			if err != nil || json.Unmarshal(raw, &cmd) != nil || cmd.Method != method || cmd.SessionID != parent {
				t.Fatalf("want %s on %q, got %s (%v)", method, parent, raw, err)
			}
			return cmd
		}
		attached := func(parent, session string) {
			send(fmt.Sprintf(`{"method":"Target.attachedToTarget","sessionId":%q,"params":{"sessionId":%q,"targetInfo":%s}}`, parent, session, info))
		}
		reply := func(cmd cdpWireMessage) { send(fmt.Sprintf(`{"id":%d,"result":{}}`, cmd.ID)) }
		detach := func(parent, session string) cdpWireMessage {
			t.Helper()
			cmd := command("Target.detachFromTarget", parent)
			var p struct {
				SessionID string `json:"sessionId"`
			}
			if json.Unmarshal(cmd.Params, &p) != nil || p.SessionID != session {
				t.Fatalf("want detach of %q, got %s", session, cmd.Params)
			}
			return cmd
		}

		send(fmt.Sprintf(`{"method":"Target.targetCreated","params":{"targetInfo":%s}}`, info))
		manual := command("Target.attachToTarget", "")
		attached("", "owner")
		reply(command("Target.setAutoAttach", "owner"))
		reply(command("Runtime.enable", "owner"))

		// 不给嵌套 detach 回包；读循环仍须接收下一条事件并从根 session 清理另一个副本。
		start := time.Now()
		attached("webview", "child-copy")
		child := detach("webview", "child-copy")
		attached("", "root-copy")
		root := detach("", "root-copy")
		if elapsed := time.Since(start); elapsed != 0 {
			t.Fatalf("read loop waited %v for the nested detach", elapsed)
		}
		reply(child)
		reply(root)
		send(`{"method":"Target.detachedFromTarget","params":{"sessionId":"root-copy"}}`)
		synctest.Wait()
		if s.attachedTargets["page"] != "owner" || len(s.targetsBySess) != 1 {
			t.Fatalf("duplicate detach changed owner: %v", s.attachedTargets)
		}

		// 只丢 owner、target 仍存活；下一轮已有的 rediscovery 应能接管。
		send(`{"method":"Target.detachedFromTarget","params":{"sessionId":"owner"}}`)
		done := make(chan error, 1)
		go func() { done <- s.discoverAndAttachExisting(s.ctx) }()
		scan := command("Target.getTargets", "")
		send(fmt.Sprintf(`{"id":%d,"result":{"targetInfos":[%s]}}`, scan.ID, info))
		replacement := command("Target.attachToTarget", "")
		// 上一轮的成功回包此刻才到，不能占用 replacement 的登记位置。
		send(fmt.Sprintf(`{"id":%d,"result":{"sessionId":"late-copy"}}`, manual.ID))
		reply(detach("", "late-copy"))
		attached("", "replacement")
		reply(command("Target.setAutoAttach", "replacement"))
		reply(command("Runtime.enable", "replacement"))
		send(fmt.Sprintf(`{"id":%d,"result":{"sessionId":"replacement"}}`, replacement.ID))
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if s.attachedTargets["page"] != "replacement" || len(s.pending) != 0 {
			t.Fatal("replacement should be the sole owner with no detach pending")
		}
	})
}
