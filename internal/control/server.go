package control

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const maxControlBodyBytes = 2 << 20

// Server 提供仅供本机持有 0600 令牌文件客户端访问的受控管理接口。
// 独立于 8321 模型网关端口，严禁任何浏览器 Origin 访问。
type Server struct {
	handoffs      []handoffReceipt
	mu            sync.RWMutex
	studioService *service.StudioService
	statePath     string
	dataDir       string
	executable    string

	httpServer *http.Server
	listener   net.Listener
	port       int
	token      string
	startedAt  int64
	running    bool
}

// NewServer 创建本地控制面服务实例。
func NewServer(svc *service.StudioService, statePath, dataDir string) *Server {
	exe, _ := os.Executable()
	return &Server{
		studioService: svc,
		statePath:     statePath,
		dataDir:       dataDir,
		executable:    exe,
	}
}

// Start 在 127.0.0.1:0 上启动本机控制面并写入 0600 control.json。
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return nil
	}
	token, err := GenerateToken()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", model.LoopbackAddress(0))
	if err != nil {
		return fmt.Errorf("listen local control server: %w", err)
	}
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok || tcpAddr.Port <= 0 {
		_ = ln.Close()
		return errors.New("resolve local control port failed")
	}

	now := time.Now().UnixMilli()
	state := StateFile{
		Version:    StateSchemaVersion,
		PID:        os.Getpid(),
		Port:       tcpAddr.Port,
		Token:      token,
		StartedAt:  now,
		DataDir:    s.dataDir,
		Executable: s.executable,
	}
	if err := WriteStateFile(s.statePath, state); err != nil {
		_ = ln.Close()
		return fmt.Errorf("write control state file: %w", err)
	}

	srv := &http.Server{
		Handler:           s.authMiddleware(s.buildMux()),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      240 * time.Second, // 兼容 OAuth 阻塞等待与连通测试
		IdleTimeout:       60 * time.Second,
	}
	s.listener = ln
	s.httpServer = srv
	s.port = tcpAddr.Port
	s.token = token
	s.startedAt = now
	s.running = true

	go func(server *http.Server, listener net.Listener, expectedToken string) {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[ControlAPI] 本地控制面异常退出: %v", err)
			s.mu.Lock()
			if s.httpServer == server {
				s.running = false
				s.port = 0
				s.httpServer = nil
				s.listener = nil
			}
			s.mu.Unlock()
			RemoveStateFileIfOwned(s.statePath, expectedToken)
		}
	}(srv, ln, token)

	log.Printf("✅ 本地 AI 控制面已就绪，监听: %s", model.LoopbackAddress(tcpAddr.Port))
	return nil
}

// Stop 关闭本机控制面并清理 control.json。
func (s *Server) Stop() {
	s.mu.Lock()
	if !s.running {
		token := s.token
		s.mu.Unlock()
		RemoveStateFileIfOwned(s.statePath, token)
		return
	}
	srv := s.httpServer
	token := s.token
	s.running = false
	s.port = 0
	s.httpServer = nil
	s.listener = nil
	s.token = ""
	s.mu.Unlock()

	RemoveStateFileIfOwned(s.statePath, token)
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}

// RotateToken 轮换访问令牌并立即原子更新 control.json，旧令牌立刻失效。
func (s *Server) RotateToken() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return errors.New("本地控制面未运行")
	}
	nextToken, err := GenerateToken()
	if err != nil {
		return err
	}
	state := StateFile{
		Version:    StateSchemaVersion,
		PID:        os.Getpid(),
		Port:       s.port,
		Token:      nextToken,
		StartedAt:  s.startedAt,
		DataDir:    s.dataDir,
		Executable: s.executable,
	}
	if err := WriteStateFile(s.statePath, state); err != nil {
		return err
	}
	s.token = nextToken
	return nil
}

// Status 返回当前运行状态与监听端口（绝不暴露令牌）。
func (s *Server) Status() (bool, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running, s.port
}

// Token 供单元测试校验鉴权逻辑使用。
func (s *Server) Token() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.token
}

func (s *Server) buildMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+pathPing, s.handlePing)
	mux.HandleFunc("GET "+pathStatus, s.handleStatus)
	mux.HandleFunc("GET "+pathDoctor, s.handleDoctor)
	mux.HandleFunc("GET "+pathFailure, s.handleFailure)
	mux.HandleFunc("GET "+pathSessionProjects, s.handleSessionProjects)
	mux.HandleFunc("POST "+pathSessionHandoff, s.handleSessionHandoff)
	mux.HandleFunc("POST "+pathMaintenance, s.handleMaintenance)
	mux.HandleFunc("GET "+pathVerify, s.handleVerify)
	mux.HandleFunc("GET "+pathSettings, s.handleSettingsGet)
	mux.HandleFunc("GET "+pathModelsList, s.handleModelsList)
	mux.HandleFunc("GET "+pathUsage, s.handleUsage)
	mux.HandleFunc("GET "+pathSessions, s.handleSessions)
	mux.HandleFunc("POST "+pathSessionSet, s.handleSessionSet)
	mux.HandleFunc("POST "+pathAccountCheck, s.handleAccountCheck)

	mux.HandleFunc("GET "+pathAccounts, s.handleAccountsList)
	mux.HandleFunc("POST "+pathAccountsLogin, s.handleAccountLoginStart)
	mux.HandleFunc("GET "+pathAccountsLoginStatus, s.handleAccountLoginStatus)
	mux.HandleFunc("POST "+pathAccountsLoginSubmit, s.handleAccountLoginSubmit)
	mux.HandleFunc("POST "+pathAccountsLoginCancel, s.handleAccountLoginCancel)
	mux.HandleFunc("POST "+pathAccountsPool, s.handleAccountPoolSet)
	mux.HandleFunc("POST "+pathAccountsDelete, s.handleAccountDelete)
	mux.HandleFunc("POST "+pathAccountsProxy, s.handleAccountProxySet)
	mux.HandleFunc("POST "+pathAccountsProxyTest, s.handleAccountProxyTest)
	mux.HandleFunc("POST "+pathAccountsSwitch, s.handleAccountSwitch)
	mux.HandleFunc("POST "+pathAccountsMeta, s.handleAccountMeta)
	mux.HandleFunc("POST "+pathAccountsQuotaRefresh, s.handleQuotaRefresh)
	mux.HandleFunc("POST "+pathNetworkProxy, s.handleOutboundProxySet)
	mux.HandleFunc("POST "+pathNetworkProxyTest, s.handleOutboundProxyTest)
	mux.HandleFunc("POST "+pathSettings, s.handleSettings)
	mux.HandleFunc("POST "+pathModelsOfficial, s.handleOfficialModels)
	mux.HandleFunc("POST "+pathModelsCompression, s.handleCompression)
	mux.HandleFunc("POST "+pathIssuesDraft, s.handleIssueDraft)

	mux.HandleFunc("GET "+pathHosts, s.handleHostsList)
	mux.HandleFunc("POST "+pathHostsConnect, s.handleHostConnect)
	mux.HandleFunc("POST "+pathHostsDisconnect, s.handleHostDisconnect)
	mux.HandleFunc("POST "+pathHostsControl, s.handleHostControl)
	mux.HandleFunc("POST "+pathHostsClearLocalKey, s.handleHostClearLocalKey)

	mux.HandleFunc("GET "+pathHUD, s.handleHUDStatus)
	mux.HandleFunc("POST "+pathHUDEnable, s.handleHUDEnable)
	mux.HandleFunc("POST "+pathHUDDisable, s.handleHUDDisable)
	mux.HandleFunc("POST "+pathHUDTune, s.handleHUDTune)

	mux.HandleFunc("GET "+pathExperiments, s.handleExperimentsGet)
	mux.HandleFunc("POST "+pathExperiments, s.handleExperimentsSet)

	mux.HandleFunc("GET "+pathBYOKPresets, s.handleBYOKPresets)
	mux.HandleFunc("GET "+pathBYOKProviders, s.handleBYOKProviders)
	mux.HandleFunc("POST "+pathBYOKFetch, s.handleBYOKFetch)
	mux.HandleFunc("POST "+pathBYOKUpsert, s.handleBYOKUpsert)
	mux.HandleFunc("POST "+pathBYOKTest, s.handleBYOKTest)
	mux.HandleFunc("POST "+pathBYOKToggle, s.handleBYOKToggle)
	mux.HandleFunc("POST "+pathBYOKRemove, s.handleBYOKRemove)

	mux.HandleFunc("GET "+pathThemes, s.handleThemesList)
	mux.HandleFunc("GET "+pathThemesEditable, s.handleThemesEditable)
	mux.HandleFunc("GET "+pathThemesCommunity, s.handleThemesCommunityList)
	mux.HandleFunc("POST "+pathThemesCommunityInstall, s.handleThemesCommunityInstall)
	mux.HandleFunc("POST "+pathThemesActivate, s.handleThemesActivateHost)
	mux.HandleFunc("POST "+pathThemesSave, s.handleThemesSaveDraft)
	mux.HandleFunc("POST "+pathThemesValidate, s.handleThemesValidate)
	mux.HandleFunc("POST "+pathThemesInstall, s.handleThemesInstall)
	mux.HandleFunc("POST "+pathThemesPack, s.handleThemesPack)
	mux.HandleFunc("POST "+pathThemesApply, s.handleThemesApply)
	mux.HandleFunc("POST "+pathThemesExportApp, s.handleThemesExportApp)
	mux.HandleFunc("POST "+pathThemesUninstall, s.handleThemesUninstall)

	mux.HandleFunc("GET "+pathBrowser, s.handleBrowserList)
	mux.HandleFunc("POST "+pathBrowserCandidates+"{action}", s.handleBrowserCandidates)
	mux.HandleFunc("POST "+pathBrowserDefault, s.handleBrowserDefaultSet)
	mux.HandleFunc("POST "+pathBrowserBind, s.handleBrowserBind)
	mux.HandleFunc("POST "+pathBrowserProfileCreate, s.handleBrowserProfileCreate)
	mux.HandleFunc("POST "+pathBrowserProfileUpdate, s.handleBrowserProfileUpdate)
	mux.HandleFunc("POST "+pathBrowserProfileDelete, s.handleBrowserProfileDelete)
	mux.HandleFunc("POST "+pathBrowserProfileClose, s.handleBrowserProfileClose)
	mux.HandleFunc("POST "+pathBrowserProfileClearCache, s.handleBrowserProfileClearCache)
	mux.HandleFunc("POST "+pathBrowserCustomAdd, s.handleBrowserCustomAdd)
	mux.HandleFunc("POST "+pathBrowserCustomRemove, s.handleBrowserCustomRemove)
	mux.HandleFunc("POST "+pathBrowserOpen, s.handleBrowserOpen)
	mux.HandleFunc("POST "+pathBrowserRoot, s.handleBrowserRootSet)
	mux.HandleFunc("POST "+pathBrowserLaunchURLs, s.handleBrowserLaunchURLsSet)

	s.registerExtendedRoutes(mux)
	return mux
}

func (s *Server) registerExtendedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+pathAccountsTags, s.handleAccountTagsGet)
	mux.HandleFunc("POST "+pathAccountsTags, s.handleAccountTagsSet)
	mux.HandleFunc("POST "+pathAccountsSyncHost, s.handleAccountSyncHost)
	mux.HandleFunc("POST "+pathAccountsCleanInvalid, s.handleAccountCleanInvalid)
	mux.HandleFunc("GET "+pathHostsLaunchPreview, s.handleHostLaunchPreview)
	mux.HandleFunc("POST "+pathHostsMigrateEnv, s.handleHostMigrateEnv)
	mux.HandleFunc("POST "+pathModelsSync, s.handleModelsSync)
	mux.HandleFunc("POST "+pathBYOKModelUpdate, s.handleBYOKModelUpdate)
	mux.HandleFunc("POST "+pathBYOKModelRemove, s.handleBYOKModelRemove)
	mux.HandleFunc("GET "+pathPricing, s.handlePricingGet)
	mux.HandleFunc("POST "+pathPricing, s.handlePricingSet)
	mux.HandleFunc("GET "+pathNetworkStatus, s.handleNetworkStatus)
	mux.HandleFunc("POST "+pathNetworkGatewayPort, s.handleGatewayPortSet)
	mux.HandleFunc("GET "+pathNetworkNodeCheck, s.handleNodeCheckGet)
	mux.HandleFunc("POST "+pathNetworkNodeCheck, s.handleNodeCheckPost)
	mux.HandleFunc("GET "+pathSync, s.handleSyncStatus)
	mux.HandleFunc("POST "+pathSyncScope, s.handleSyncScope)
	mux.HandleFunc("POST "+pathSyncTarget, s.handleSyncTarget)
	mux.HandleFunc("POST "+pathSyncExecute, s.handleSyncExecute)
	mux.HandleFunc("POST "+pathSyncExport, s.handleSyncArchiveExport)
	mux.HandleFunc("POST "+pathSyncInspect, s.handleSyncArchiveInspect)
	mux.HandleFunc("POST "+pathSyncImport, s.handleSyncArchiveImport)
	mux.HandleFunc("GET "+pathUsageQuotaValue, s.handleUsageQuotaValue)
	mux.HandleFunc("GET "+pathUsageLatency, s.handleUsageLatency)
	mux.HandleFunc("GET "+pathSessionSubagents, s.handleSessionSubagents)
	mux.HandleFunc("POST "+pathSessionGenerateTitle, s.handleSessionGenerateTitle)
	mux.HandleFunc("POST "+pathSessionMove, s.handleSessionMove)
	mux.HandleFunc("POST "+pathSessionDelete, s.handleSessionDelete)
	mux.HandleFunc("POST "+pathSessionWorkspaceImport, s.handleSessionWorkspaceImport)
	mux.HandleFunc("GET "+pathAnnouncements, s.handleAnnouncements)
	mux.HandleFunc("POST "+pathUpdates, s.handleUpdates)
	mux.HandleFunc("GET "+pathUpdatesChangelog, s.handleUpdateChangelog)
	mux.HandleFunc("POST "+pathAccountsAvailability, s.handleAccountAvailability)
	mux.HandleFunc("POST "+pathAccountsClaimReset, s.handleAccountClaimReset)
	mux.HandleFunc("POST "+pathAccountsRevoke, s.handleAccountRevoke)
	mux.HandleFunc("GET "+pathAccountsWake, s.handleAccountWake)
	mux.HandleFunc("POST "+pathAccountsWake, s.handleAccountWake)
	mux.HandleFunc("GET "+pathAccountsClaudeScreen, s.handleAccountClaudeScreen)
	mux.HandleFunc("POST "+pathAccountsClaudeScreen, s.handleAccountClaudeScreen)
	mux.HandleFunc("POST "+pathVaultTrackingList, s.handleVaultTrackingList)
	mux.HandleFunc("POST "+pathVaultTrackingUpdate, s.handleVaultTrackingUpdate)
	mux.HandleFunc("GET "+pathActivityLogs, s.handleActivityLogs)
	mux.HandleFunc("POST "+pathActivityClear, s.handleActivityClear)
	mux.HandleFunc("GET "+pathSystemPerformance, s.handleSystemPerformance)
	mux.HandleFunc("GET "+pathControlInstallStatus, s.handleControlInstallStatus)
	mux.HandleFunc("POST "+pathControlSyncAssets, s.handleControlAssetsSync)
	mux.HandleFunc("POST "+pathSystemPerformance, s.handleSystemPerformance)
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimSpace(r.Header.Get(model.HeaderOrigin)) != "" {
			writeEnvelope(w, http.StatusForbidden, Envelope{
				OK:        false,
				Error:     "禁止带 Origin 头的浏览器跨域请求访问本机控制面",
				ErrorCode: "ORIGIN_FORBIDDEN",
			})
			return
		}
		if !isLoopbackHost(r.Host) {
			writeEnvelope(w, http.StatusForbidden, Envelope{
				OK:        false,
				Error:     "仅允许环回地址访问本机控制面",
				ErrorCode: "HOST_FORBIDDEN",
			})
			return
		}
		s.mu.RLock()
		expected := s.token
		s.mu.RUnlock()
		authz := strings.TrimSpace(r.Header.Get(model.HeaderAuthorization))
		provided := strings.TrimSpace(strings.TrimPrefix(authz, model.BearerPrefix))
		if expected == "" || !strings.HasPrefix(authz, model.BearerPrefix) ||
			subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			writeEnvelope(w, http.StatusUnauthorized, Envelope{
				OK:        false,
				Error:     "缺少或无效的本机控制面访问令牌",
				ErrorCode: "UNAUTHORIZED",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopbackHost(hostHeader string) bool {
	host := strings.ToLower(strings.TrimSpace(hostHeader))
	if host == "" {
		return true
	}
	if strings.HasPrefix(host, "[") {
		end := strings.Index(host, "]")
		if end < 0 {
			return false
		}
		host = host[1:end]
	} else if idx := strings.Index(host, ":"); idx >= 0 {
		host = host[:idx]
	}
	return model.IsLoopbackHost(host)
}

func decodeJSONBody[T controlRequest](w http.ResponseWriter, r *http.Request, dst *T) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxControlBodyBytes)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func writeEnvelope(w http.ResponseWriter, statusCode int, env Envelope) {
	w.Header().Set(model.HeaderContentType, model.ContentTypeJSONUTF8)
	w.Header().Set(model.HeaderCacheControl, "no-store")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(env)
}

func writeError(w http.ResponseWriter, statusCode int, code, message string, nextActions ...string) {
	writeEnvelope(w, statusCode, Envelope{
		OK:          false,
		Error:       message,
		ErrorCode:   code,
		NextActions: nextActions,
	})
}
