package model

import "strconv"

const (
	// 由网关和诊断探针共用的健康检查响应读取上限。
	GatewayHealthBodyBytes   = 4 << 10
	DefaultGoProxyPort       = 8321
	GatewayPortFallbackCount = 20
	MaxTCPPort               = 65535
	minGatewayPort           = 1024
	GatewayHealthPath        = "/health"
	LoopbackIPv4             = "127.0.0.1"
)

// ValidTCPPort 适用于已有监听端口。只有本地网关额外排除特权端口。
func ValidTCPPort(port int) bool { return port > 0 && port <= MaxTCPPort }

func ValidGoProxyPort(port int) bool { return port >= minGatewayPort && port <= MaxTCPPort }

func LoopbackAddress(port int) string { return LoopbackIPv4 + ":" + strconv.Itoa(port) }

func LoopbackHTTPURL(port int) string { return "http://" + LoopbackAddress(port) }
