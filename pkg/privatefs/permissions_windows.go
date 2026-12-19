package privatefs

import "golang.org/x/sys/windows"

// Windows 的 Chmod 只能切换只读属性。使用当前用户 SID 设置受保护的 DACL，
// 目录同时让新日志及轮转文件继承相同的访问范围。
func restrict(path, inherit string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;" + inherit + ";FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

func RestrictDir(path string) error  { return restrict(path, "OICI") }
func RestrictFile(path string) error { return restrict(path, "") }
