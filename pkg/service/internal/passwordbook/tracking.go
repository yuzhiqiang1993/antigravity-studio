package passwordbook

import "errors"

var ErrCooling = errors.New("invalid cooling period")

// 冷静期仅用于密码本内的浏览器启动提醒，每天按 24 小时计算。
func (e Entry) validCooling() bool {
	if e.CoolingStart == 0 && e.CoolingDays == 0 {
		return true
	}
	const lastSecond = 253402300799 // 9999-12-31 23:59:59 UTC
	return e.CoolingStart > 0 && e.CoolingDays > 0 && int64(e.CoolingDays) <= (lastSecond-e.CoolingStart)/86400
}

func (e Entry) CoolingEnd() int64 {
	if !e.validCooling() {
		return 0
	}
	return e.CoolingStart + int64(e.CoolingDays)*86400
}

func (e Entry) Empty() bool {
	return !e.HasPassword && !e.HasTOTP && !e.HasProxyCandidates && e.Phone == "" && e.RecoveryEmail == "" && e.Note == "" &&
		e.Status == "" && e.CoolingStart == 0 && e.Profile.Mode == ""
}
