package control

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

const (
	mcpProfileFull     = "full"
	mcpProfileStandard = "standard"
	mcpProfileCore     = "core"
)

var validMCPDomains = []string{
	"core",
	"account",
	"host",
	"network",
	"usage",
	"session",
	"models",
	"byok",
	"settings",
	"hud",
	"theme",
	"browser",
	"sync",
}

var mcpCoreProfileTools = map[string]bool{
	"studio_status":         true,
	"studio_doctor":         true,
	"studio_failure":        true,
	"studio_verify":         true,
	"studio_hosts_list":     true,
	"studio_accounts_list":  true,
	"studio_account_check":  true,
	"studio_network_status": true,
	"studio_usage":          true,
	"studio_usage_insights": true,
	"studio_models_list":    true,
	"studio_settings_get":   true,
	"studio_hud_status":     true,
	"studio_sessions_list":  true,
	"studio_issue_draft":    true,
}

var mcpStandardExcludedDomains = map[string]bool{
	"browser": true,
	"theme":   true,
	"sync":    true,
}

// MCPToolFilter 控制 MCP Server 通过 tools/list 和 tools/call 暴露的工具子集。
type MCPToolFilter struct {
	Profile        string
	Domains        map[string]bool
	ExcludeDomains map[string]bool
}

func defaultMCPToolFilter() MCPToolFilter {
	return MCPToolFilter{Profile: mcpProfileFull}
}

func parseMCPFilterFromEnvAndFlags(profileFlag, domainsFlag, excludeFlag string) (MCPToolFilter, error) {
	profile := strings.ToLower(strings.TrimSpace(profileFlag))
	if profile == "" {
		profile = strings.ToLower(strings.TrimSpace(os.Getenv("STUDIO_MCP_PROFILE")))
	}
	if profile == "" {
		profile = mcpProfileFull
	}
	switch profile {
	case mcpProfileFull, mcpProfileStandard, mcpProfileCore:
	default:
		return MCPToolFilter{}, fmt.Errorf("无效的 --profile 值 %q，仅支持 core | standard | full", profile)
	}

	rawDomains := strings.TrimSpace(domainsFlag)
	if rawDomains == "" {
		rawDomains = strings.TrimSpace(os.Getenv("STUDIO_MCP_DOMAINS"))
	}
	rawExclude := strings.TrimSpace(excludeFlag)
	if rawExclude == "" {
		rawExclude = strings.TrimSpace(os.Getenv("STUDIO_MCP_EXCLUDE_DOMAINS"))
	}

	domains, err := parseMCPDomainSet(rawDomains)
	if err != nil {
		return MCPToolFilter{}, err
	}
	exclude, err := parseMCPDomainSet(rawExclude)
	if err != nil {
		return MCPToolFilter{}, err
	}
	return MCPToolFilter{
		Profile:        profile,
		Domains:        domains,
		ExcludeDomains: exclude,
	}, nil
}

func parseMCPDomainSet(raw string) (map[string]bool, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	out := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		d := strings.ToLower(strings.TrimSpace(part))
		if d == "" {
			continue
		}
		if !slices.Contains(validMCPDomains, d) {
			return nil, fmt.Errorf("未知的 MCP 工具域 %q，可选值: %s", d, strings.Join(validMCPDomains, ","))
		}
		out[d] = true
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func mcpToolDomain(name string) string {
	switch {
	case name == "studio_status" || name == "studio_doctor" || name == "studio_failure" ||
		name == "studio_verify" || name == "studio_issue_draft" || name == "studio_maintenance" ||
		name == "studio_system" || name == "studio_update":
		return "core"
	case strings.HasPrefix(name, "studio_account") || name == "studio_accounts_list" || name == "studio_quota_refresh":
		return "account"
	case strings.HasPrefix(name, "studio_host") || name == "studio_hosts_list":
		return "host"
	case name == "studio_network" || name == "studio_network_status" || strings.HasPrefix(name, "studio_outbound_proxy"):
		return "network"
	case strings.HasPrefix(name, "studio_usage") || name == "studio_pricing":
		return "usage"
	case strings.HasPrefix(name, "studio_session") || name == "studio_sessions_list":
		return "session"
	case strings.HasPrefix(name, "studio_models"):
		return "models"
	case strings.HasPrefix(name, "studio_byok"):
		return "byok"
	case strings.HasPrefix(name, "studio_settings") || strings.HasPrefix(name, "studio_experiments"):
		return "settings"
	case strings.HasPrefix(name, "studio_hud"):
		return "hud"
	case strings.HasPrefix(name, "studio_theme"):
		return "theme"
	case strings.HasPrefix(name, "studio_browser") || name == "studio_vault_tracking":
		return "browser"
	case name == "studio_sync":
		return "sync"
	default:
		return "core"
	}
}

func (f MCPToolFilter) allows(toolName string) bool {
	domain := mcpToolDomain(toolName)
	if len(f.ExcludeDomains) > 0 && f.ExcludeDomains[domain] {
		return false
	}
	if len(f.Domains) > 0 && !f.Domains[domain] {
		return false
	}
	switch f.Profile {
	case mcpProfileCore:
		return mcpCoreProfileTools[toolName]
	case mcpProfileStandard:
		return !mcpStandardExcludedDomains[domain]
	default:
		return true
	}
}

func filteredMCPToolDefinitions(filter MCPToolFilter) []mcpToolSpec {
	all := mcpToolDefinitions()
	if (filter.Profile == "" || filter.Profile == mcpProfileFull) && len(filter.Domains) == 0 && len(filter.ExcludeDomains) == 0 {
		return all
	}
	out := make([]mcpToolSpec, 0, len(all))
	for _, spec := range all {
		if filter.allows(spec.Name) {
			out = append(out, spec)
		}
	}
	return out
}

func mcpInstructionsForFilter(filter MCPToolFilter) string {
	if filter.Profile == mcpProfileCore {
		return "Control local Antigravity Studio safely (core read-only/diagnostic profile). Start with studio_status or studio_failure. Check actual results and warnings before claiming success. Never share private logs or credentials without explicit consent."
	}
	return mcpFullInstructions
}
