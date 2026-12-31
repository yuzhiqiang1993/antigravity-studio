package wire

// 旧版本会忽略新的写入条件，不能只按产品版本判断是否支持。
const Version = 3

const MaxBodyBytes = 2 << 20

type PingResponse struct {
	Protocol  int    `json:"control_protocol"`
	Product   string `json:"product"`
	Version   string `json:"version"`
	ProxyPort int    `json:"proxy_port"`
	Running   bool   `json:"is_proxy_running"`
}
