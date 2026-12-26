package cdp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	defaultBridgeCallTimeout = 60 * time.Second
	fileSaveAsBridgeTimeout  = 5 * time.Minute
	bridgeReplyTimeout       = 3 * time.Second
	maxBridgePayloadBytes    = 128 * 1024
	maxBridgeReqIDLen        = 128
	maxConcurrentBridgeCalls = 8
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

	if len(payloadJSON) > maxBridgePayloadBytes {
		return
	}
	var envelope struct {
		ReqID       string `json:"reqId"`
		Action      string `json:"action"`
		TargetReqID string `json:"targetReqId"`
	}
	if json.Unmarshal([]byte(payloadJSON), &envelope) != nil {
		return
	}
	if len(envelope.ReqID) > maxBridgeReqIDLen {
		return
	}

	action := strings.TrimSpace(envelope.Action)
	if action == "cancel_optimize" || action == "cancel_prediction" {
		target.cancelOptimize(cdpBridgeKey{world.uniqueID, envelope.TargetReqID})
		return
	}
	if !s.tryEnterWG() {
		return
	}
	reqCtx := world.ctx
	var finish func()
	if action == "optimize_prompt" || action == "predict_prompt" {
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
		if s.bridgeSem != nil {
			select {
			case s.bridgeSem <- struct{}{}:
				defer func() { <-s.bridgeSem }()
			case <-reqCtx.Done():
				return
			}
		}
		select {
		case <-reqCtx.Done():
			return
		case <-install.done:
		}
		if !install.ok || reqCtx.Err() != nil {
			return
		}
		resJSON := s.invokeBridge(reqCtx, target.targetID, action, payloadJSON)
		if reqCtx.Err() != nil || envelope.ReqID == "" {
			return
		}

		reqLit, err1 := json.Marshal(envelope.ReqID)
		resLit, err2 := json.Marshal(resJSON)
		if err1 != nil || err2 != nil {
			return
		}
		expr := fmt.Sprintf("typeof window.__studioOnBridgeReply === 'function' && window.__studioOnBridgeReply(%s, %s)", reqLit, resLit)

		replyCtx, cancelReply := context.WithTimeout(reqCtx, bridgeReplyTimeout)
		defer cancelReply()
		if err := s.evalInHUDWorld(replyCtx, target, world, expr, nil); err != nil && reqCtx.Err() == nil {
			log.Printf("[CDP] 回传 __studioOnBridgeReply 失败 (%s/%s): %v", s.hostType, target.targetID, err)
		}
	}()
}

func (s *cdpHostSession) invokeBridge(ctx context.Context, targetID, action, payloadJSON string) string {
	s.manager.mu.RLock()
	handler, lang := s.manager.bridgeHandler, s.manager.hudLang
	s.manager.mu.RUnlock()
	if handler == nil {
		return encodeBridgeErrorJSON(errors.New(msgBridgeNotReady.Text(lang)))
	}

	timeout := bridgeCallTimeout(action, payloadJSON)
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	res, err := handler(callCtx, s.hostType, targetID, payloadJSON)
	cancel()
	if err != nil {
		return encodeBridgeErrorJSON(err)
	}
	if strings.TrimSpace(res) == "" {
		return "{}"
	}
	return res
}

func bridgeCallTimeout(action, payloadJSON string) time.Duration {
	if action == "optimize_prompt" {
		return model.PromptOptimizeTimeout
	}
	if action == "predict_prompt" {
		return model.PromptPredictionTimeout + 2*time.Second
	}
	if action == "file_action_run" {
		var sub struct {
			FileAction    string `json:"fileAction"`
			FileActionAlt string `json:"file_action"`
		}
		if json.Unmarshal([]byte(payloadJSON), &sub) == nil {
			op := strings.TrimSpace(model.FirstNonEmptyTrimmed(sub.FileAction, sub.FileActionAlt))
			if op == "save_as" {
				return fileSaveAsBridgeTimeout
			}
		}
	}
	return defaultBridgeCallTimeout
}

func encodeBridgeErrorJSON(err error) string {
	b, _ := json.Marshal(struct {
		Error string `json:"error"`
		OK    bool   `json:"ok"`
	}{Error: err.Error()})
	return string(b)
}
