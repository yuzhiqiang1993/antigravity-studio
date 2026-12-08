; Antigravity Studio Windows NSIS 安装包 PE VERSIONINFO 元数据。
; MyGo 0.7 默认生成的 NSIS 脚本不包含 VIProductVersion / VIAddVersionKey，
; 导致外层 Setup 安装包缺失全部文件属性（易触发 Windows Defender !ml 启发式误报）。
; 每次发版修改 mygo.config.ts 版本号时同步更新此处（由 scripts/sign-manifest_test.go 自动校验一致性）。

VIProductVersion "1.22.3.0"
VIFileVersion "1.22.3.0"
VIAddVersionKey /LANG=1033 "ProductName" "Antigravity Studio"
VIAddVersionKey /LANG=1033 "CompanyName" "yuzhiqiang"
VIAddVersionKey /LANG=1033 "FileDescription" "Antigravity Studio Setup"
VIAddVersionKey /LANG=1033 "LegalCopyright" "Copyright (C) 2026 yuzhiqiang. All rights reserved."
VIAddVersionKey /LANG=1033 "FileVersion" "1.22.3"
VIAddVersionKey /LANG=1033 "ProductVersion" "1.22.3"
VIAddVersionKey /LANG=1033 "OriginalFilename" "Antigravity-Studio-1.22.3-windows-x64.exe"
