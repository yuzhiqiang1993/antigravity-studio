package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func (s *cdpHostSession) handleBridgeCall(sessionID string, contextID int64, payloadJSON string) {
	s.targetsMu.Lock()
	target := s.targetsBySess[sessionID]
	if target == nil || target.world == nil || target.world.id != contextID || target.world.install == nil {
		s.targetsMu.Unlock()
		return
	}
	world, install := target.world, target.world.install
	s.targetsMu.Unlock()

	var envelope struct {
		ReqID       string `json:"reqId"`
		Action      string `json:"action"`
		TargetReqID string `json:"targetReqId"`
	}
	if json.Unmarshal([]byte(payloadJSON), &envelope) != nil {
		return
	}

	action := strings.TrimSpace(envelope.Action)
	if action == "cancel_optimize" {
		target.cancelOptimize(cdpBridgeKey{world.uniqueID, envelope.TargetReqID})
		return
	}
	if !s.tryEnterWG() {
		return
	}
	reqCtx := world.ctx
	var finish func()
	if action == "optimize_prompt" {
		reqCtx, finish = target.beginOptimize(world.ctx, cdpBridgeKey{world.uniqueID, envelope.ReqID})
		if finish == nil {
			s.wg.Done()
			return
		}
	}
	go func() {
		defer s.wg.Done()
		if finish != nil {
			defer finish()
		}
		select {
		case <-reqCtx.Done():
			return
		case <-install.done:
		}
		if !install.ok || reqCtx.Err() != nil {
			return
		}
		s.manager.mu.RLock()
		handler := s.manager.bridgeHandler
		s.manager.mu.RUnlock()

		var resJSON string
		if handler == nil {
			if model.IsEnglishLanguage(s.manager.hudLanguage()) {
				resJSON = encodeBridgeErrorJSON(errors.New("Studio Bridge handler is not ready"))
			} else {
				resJSON = encodeBridgeErrorJSON(errors.New("Studio Bridge 处理器未就绪"))
			}
		} else {
			callTimeout := 60 * time.Second
			if action == "optimize_prompt" {
				callTimeout = model.PromptOptimizeTimeout
			}
			callCtx, cancel := context.WithTimeout(reqCtx, callTimeout)
			res, err := handler(callCtx, s.hostType, target.targetID, payloadJSON)
			cancel()
			if err != nil {
				resJSON = encodeBridgeErrorJSON(err)
			} else if strings.TrimSpace(res) == "" {
				resJSON = "{}"
			} else {
				resJSON = res
			}
		}

		if reqCtx.Err() != nil || envelope.ReqID == "" {
			return
		}

		reqLit, err1 := json.Marshal(envelope.ReqID)
		resLit, err2 := json.Marshal(resJSON)
		if err1 != nil || err2 != nil {
			return
		}
		expr := fmt.Sprintf("typeof window.__studioOnBridgeReply === 'function' && window.__studioOnBridgeReply(%s, %s)", reqLit, resLit)

		replyCtx, cancelReply := context.WithTimeout(reqCtx, 3*time.Second)
		defer cancelReply()
		if err := s.evalInHUDWorld(replyCtx, target, world, expr, nil); err != nil && reqCtx.Err() == nil {
			log.Printf("[CDP] 回传 __studioOnBridgeReply 失败 (%s/%s): %v", s.hostType, target.targetID, err)
		}
	}()
}

func encodeBridgeErrorJSON(err error) string {
	b, _ := json.Marshal(map[string]any{
		"ok":    false,
		"error": err.Error(),
	})
	return string(b)
}
