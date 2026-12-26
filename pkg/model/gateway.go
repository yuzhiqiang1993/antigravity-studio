package model

import "strconv"

const (
	// 由网关和诊断探针共用的健康检查响应读取上限。
	GatewayHealthBodyBytes   = 4 << 10
	DefaultGoProxyPort       = 8321
	DefaultOutboundProxyPort = 7890
	GatewayPortFallbackCount = 20
	MaxTCPPort               = 65535
	MinGatewayPort           = 1024
	GatewayHealthPath        = "/health"
	GatewayHealthAliasPath   = "/healthz"
	CDPVersionPath           = "/json/version"
	LoopbackIPv4             = "127.0.0.1"
)

// IsLoopbackHost 只接受已去除端口和方括号、转成小写的三个精确主机名。
func IsLoopbackHost(host string) bool {
	return host == LoopbackIPv4 || host == "localhost" || host == "::1"
}

// ValidTCPPort 适用于已有监听端口。只有本地网关额外排除特权端口。
func ValidTCPPort(port int) bool { return port > 0 && port <= MaxTCPPort }

func ValidGoProxyPort(port int) bool { return port >= MinGatewayPort && port <= MaxTCPPort }

func LoopbackAddress(port int) string { return LoopbackIPv4 + ":" + strconv.Itoa(port) }

func LoopbackHTTPURL(port int) string { return "http://" + LoopbackAddress(port) }
