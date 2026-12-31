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

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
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
	mux.HandleFunc("GET "+wire.PathPing, s.handlePing)
	mux.HandleFunc("GET "+wire.PathStatus, s.handleStatus)
	mux.HandleFunc("GET "+wire.PathDoctor, s.handleDoctor)
	mux.HandleFunc("GET "+wire.PathFailure, s.handleFailure)
	mux.HandleFunc("GET "+wire.PathSessionProjects, s.handleSessionProjects)
	mux.HandleFunc("POST "+wire.PathSessionHandoff, s.handleSessionHandoff)
	mux.HandleFunc("POST "+wire.PathMaintenance, s.handleMaintenance)
	mux.HandleFunc("GET "+wire.PathVerify, s.handleVerify)
	mux.HandleFunc("GET "+wire.PathSettings, s.handleSettingsGet)
	mux.HandleFunc("GET "+wire.PathModelsList, s.handleModelsList)
	mux.HandleFunc("GET "+wire.PathUsage, s.handleUsage)
	mux.HandleFunc("GET "+wire.PathSessions, s.handleSessions)
	mux.HandleFunc("POST "+wire.PathSessionSet, s.handleSessionSet)
	mux.HandleFunc("POST "+wire.PathAccountCheck, s.handleAccountCheck)

	mux.HandleFunc("GET "+wire.PathAccounts, s.handleAccountsList)
	mux.HandleFunc("POST "+wire.PathAccountsLogin, s.handleAccountLoginStart)
	mux.HandleFunc("GET "+wire.PathAccountsLoginStatus, s.handleAccountLoginStatus)
	mux.HandleFunc("POST "+wire.PathAccountsLoginSubmit, s.handleAccountLoginSubmit)
	mux.HandleFunc("POST "+wire.PathAccountsLoginCancel, s.handleAccountLoginCancel)
	mux.HandleFunc("POST "+wire.PathAccountsPool, s.handleAccountPoolSet)
	mux.HandleFunc("POST "+wire.PathAccountsDelete, s.handleAccountDelete)
	mux.HandleFunc("POST "+wire.PathAccountsProxy, s.handleAccountProxySet)
	mux.HandleFunc("POST "+wire.PathAccountsProxyTest, s.handleAccountProxyTest)
	mux.HandleFunc("POST "+wire.PathAccountsSwitch, s.handleAccountSwitch)
	mux.HandleFunc("POST "+wire.PathAccountsMeta, s.handleAccountMeta)
	mux.HandleFunc("POST "+wire.PathAccountsQuotaRefresh, s.handleQuotaRefresh)
	mux.HandleFunc("POST "+wire.PathNetworkProxy, s.handleOutboundProxySet)
	mux.HandleFunc("POST "+wire.PathNetworkProxyTest, s.handleOutboundProxyTest)
	mux.HandleFunc("POST "+wire.PathSettings, s.handleSettings)
	mux.HandleFunc("POST "+wire.PathModelsOfficial, s.handleOfficialModels)
	mux.HandleFunc("POST "+wire.PathModelsCompression, s.handleCompression)
	mux.HandleFunc("POST "+wire.PathIssuesDraft, s.handleIssueDraft)

	mux.HandleFunc("GET "+wire.PathHosts, s.handleHostsList)
	mux.HandleFunc("POST "+wire.PathHostsConnect, s.handleHostConnect)
	mux.HandleFunc("POST "+wire.PathHostsDisconnect, s.handleHostDisconnect)
	mux.HandleFunc("POST "+wire.PathHostsControl, s.handleHostControl)
	mux.HandleFunc("POST "+wire.PathHostsClearLocalKey, s.handleHostClearLocalKey)

	mux.HandleFunc("GET "+wire.PathHUD, s.handleHUDStatus)
	mux.HandleFunc("POST "+wire.PathHUDEnable, s.handleHUDEnable)
	mux.HandleFunc("POST "+wire.PathHUDDisable, s.handleHUDDisable)
	mux.HandleFunc("POST "+wire.PathHUDTune, s.handleHUDTune)

	mux.HandleFunc("GET "+wire.PathExperiments, s.handleExperimentsGet)
	mux.HandleFunc("POST "+wire.PathExperiments, s.handleExperimentsSet)

	mux.HandleFunc("GET "+wire.PathBYOKPresets, s.handleBYOKPresets)
	mux.HandleFunc("GET "+wire.PathBYOKProviders, s.handleBYOKProviders)
	mux.HandleFunc("POST "+wire.PathBYOKFetch, s.handleBYOKFetch)
	mux.HandleFunc("POST "+wire.PathBYOKUpsert, s.handleBYOKUpsert)
	mux.HandleFunc("POST "+wire.PathBYOKTest, s.handleBYOKTest)
	mux.HandleFunc("POST "+wire.PathBYOKToggle, s.handleBYOKToggle)
	mux.HandleFunc("POST "+wire.PathBYOKRemove, s.handleBYOKRemove)

	mux.HandleFunc("GET "+wire.PathThemes, s.handleThemesList)
	mux.HandleFunc("GET "+wire.PathThemesEditable, s.handleThemesEditable)
	mux.HandleFunc("GET "+wire.PathThemesCommunity, s.handleThemesCommunityList)
	mux.HandleFunc("POST "+wire.PathThemesCommunityInstall, s.handleThemesCommunityInstall)
	mux.HandleFunc("POST "+wire.PathThemesActivate, s.handleThemesActivateHost)
	mux.HandleFunc("POST "+wire.PathThemesSave, s.handleThemesSaveDraft)
	mux.HandleFunc("POST "+wire.PathThemesValidate, s.handleThemesValidate)
	mux.HandleFunc("POST "+wire.PathThemesInstall, s.handleThemesInstall)
	mux.HandleFunc("POST "+wire.PathThemesPack, s.handleThemesPack)
	mux.HandleFunc("POST "+wire.PathThemesApply, s.handleThemesApply)
	mux.HandleFunc("POST "+wire.PathThemesExportApp, s.handleThemesExportApp)
	mux.HandleFunc("POST "+wire.PathThemesUninstall, s.handleThemesUninstall)

	mux.HandleFunc("GET "+wire.PathBrowser, s.handleBrowserList)
	mux.HandleFunc("POST "+wire.PathBrowserCandidates+"{action}", s.handleBrowserCandidates)
	mux.HandleFunc("POST "+wire.PathBrowserDefault, s.handleBrowserDefaultSet)
	mux.HandleFunc("POST "+wire.PathBrowserBind, s.handleBrowserBind)
	mux.HandleFunc("POST "+wire.PathBrowserProfileCreate, s.handleBrowserProfileCreate)
	mux.HandleFunc("POST "+wire.PathBrowserProfileUpdate, s.handleBrowserProfileUpdate)
	mux.HandleFunc("POST "+wire.PathBrowserProfileDelete, s.handleBrowserProfileDelete)
	mux.HandleFunc("POST "+wire.PathBrowserProfileClose, s.handleBrowserProfileClose)
	mux.HandleFunc("POST "+wire.PathBrowserProfileClearCache, s.handleBrowserProfileClearCache)
	mux.HandleFunc("POST "+wire.PathBrowserCustomAdd, s.handleBrowserCustomAdd)
	mux.HandleFunc("POST "+wire.PathBrowserCustomRemove, s.handleBrowserCustomRemove)
	mux.HandleFunc("POST "+wire.PathBrowserOpen, s.handleBrowserOpen)
	mux.HandleFunc("POST "+wire.PathBrowserRoot, s.handleBrowserRootSet)
	mux.HandleFunc("POST "+wire.PathBrowserLaunchURLs, s.handleBrowserLaunchURLsSet)

	s.registerExtendedRoutes(mux)
	return mux
}

func (s *Server) registerExtendedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+wire.PathAccountsTags, s.handleAccountTagsGet)
	mux.HandleFunc("POST "+wire.PathAccountsTags, s.handleAccountTagsSet)
	mux.HandleFunc("POST "+wire.PathAccountsSyncHost, s.handleAccountSyncHost)
	mux.HandleFunc("POST "+wire.PathAccountsCleanInvalid, s.handleAccountCleanInvalid)
	mux.HandleFunc("GET "+wire.PathHostsLaunchPreview, s.handleHostLaunchPreview)
	mux.HandleFunc("POST "+wire.PathHostsMigrateEnv, s.handleHostMigrateEnv)
	mux.HandleFunc("POST "+wire.PathModelsSync, s.handleModelsSync)
	mux.HandleFunc("POST "+wire.PathBYOKModelUpdate, s.handleBYOKModelUpdate)
	mux.HandleFunc("POST "+wire.PathBYOKModelRemove, s.handleBYOKModelRemove)
	mux.HandleFunc("GET "+wire.PathPricing, s.handlePricingGet)
	mux.HandleFunc("POST "+wire.PathPricing, s.handlePricingSet)
	mux.HandleFunc("GET "+wire.PathNetworkStatus, s.handleNetworkStatus)
	mux.HandleFunc("POST "+wire.PathNetworkGatewayPort, s.handleGatewayPortSet)
	mux.HandleFunc("GET "+wire.PathNetworkNodeCheck, s.handleNodeCheckGet)
	mux.HandleFunc("POST "+wire.PathNetworkNodeCheck, s.handleNodeCheckPost)
	mux.HandleFunc("GET "+wire.PathSync, s.handleSyncStatus)
	mux.HandleFunc("POST "+wire.PathSyncScope, s.handleSyncScope)
	mux.HandleFunc("POST "+wire.PathSyncTarget, s.handleSyncTarget)
	mux.HandleFunc("POST "+wire.PathSyncExecute, s.handleSyncExecute)
	mux.HandleFunc("POST "+wire.PathSyncExport, s.handleSyncArchiveExport)
	mux.HandleFunc("POST "+wire.PathSyncInspect, s.handleSyncArchiveInspect)
	mux.HandleFunc("POST "+wire.PathSyncImport, s.handleSyncArchiveImport)
	mux.HandleFunc("GET "+wire.PathUsageQuotaValue, s.handleUsageQuotaValue)
	mux.HandleFunc("GET "+wire.PathUsageLatency, s.handleUsageLatency)
	mux.HandleFunc("GET "+wire.PathSessionSubagents, s.handleSessionSubagents)
	mux.HandleFunc("POST "+wire.PathSessionGenerateTitle, s.handleSessionGenerateTitle)
	mux.HandleFunc("POST "+wire.PathSessionMove, s.handleSessionMove)
	mux.HandleFunc("POST "+wire.PathSessionDelete, s.handleSessionDelete)
	mux.HandleFunc("POST "+wire.PathSessionWorkspaceImport, s.handleSessionWorkspaceImport)
	mux.HandleFunc("POST "+wire.PathUpdates, s.handleUpdates)
	mux.HandleFunc("GET "+wire.PathUpdatesChangelog, s.handleUpdateChangelog)
	mux.HandleFunc("POST "+wire.PathAccountsAvailability, s.handleAccountAvailability)
	mux.HandleFunc("POST "+wire.PathAccountsClaimReset, s.handleAccountClaimReset)
	mux.HandleFunc("POST "+wire.PathAccountsRevoke, s.handleAccountRevoke)
	mux.HandleFunc("GET "+wire.PathAccountsWake, s.handleAccountWake)
	mux.HandleFunc("POST "+wire.PathAccountsWake, s.handleAccountWake)
	mux.HandleFunc("GET "+wire.PathAccountsClaudeScreen, s.handleAccountClaudeScreen)
	mux.HandleFunc("POST "+wire.PathAccountsClaudeScreen, s.handleAccountClaudeScreen)
	mux.HandleFunc("POST "+wire.PathVaultTrackingList, s.handleVaultTrackingList)
	mux.HandleFunc("POST "+wire.PathVaultTrackingUpdate, s.handleVaultTrackingUpdate)
	mux.HandleFunc("GET "+wire.PathActivityLogs, s.handleActivityLogs)
	mux.HandleFunc("POST "+wire.PathActivityClear, s.handleActivityClear)
	mux.HandleFunc("GET "+wire.PathSystemPerformance, s.handleSystemPerformance)
	mux.HandleFunc("GET "+wire.PathControlInstallStatus, s.handleControlInstallStatus)
	mux.HandleFunc("POST "+wire.PathControlSyncAssets, s.handleControlAssetsSync)
	mux.HandleFunc("POST "+wire.PathSystemPerformance, s.handleSystemPerformance)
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
