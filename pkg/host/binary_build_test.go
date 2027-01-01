package host

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const sampleAgyHubJSON = "[\n  {\n    \"version\": \"2.43.0\",\n    \"execution_id\": \"5263520628080640\"\n  },\n  {\n    \"version\": \"2.42.0\",\n    \"execution_id\": \"6194469217894400\"\n  }\n]"

func buildMinimalMachO64(t *testing.T, constData, noptrData []byte) []byte {
	t.Helper()
	const (
		headerSize  = 32
		segCmdSize  = 72
		secDescSize = 80
		lcSegment64 = 0x19
		magic64     = 0xfeedfacf
		cpuArm64    = 0x0100000c
		mhExecute   = 2
	)
	cmdSize := segCmdSize + 2*secDescSize
	constOff := headerSize + cmdSize
	noptrOff := constOff + len(constData)

	var buf bytes.Buffer
	writeU32 := func(v uint32) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	writeU64 := func(v uint64) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	writeFixed := func(s string) {
		var fixed [16]byte
		copy(fixed[:], s)
		buf.Write(fixed[:])
	}

	// mach_header_64
	writeU32(magic64)
	writeU32(cpuArm64)
	writeU32(0)
	writeU32(mhExecute)
	writeU32(1)               // ncmds
	writeU32(uint32(cmdSize)) // sizeofcmds
	writeU32(0)               // flags
	writeU32(0)               // reserved

	// segment_command_64
	writeU32(lcSegment64)
	writeU32(uint32(cmdSize))
	writeFixed("__DATA")
	writeU64(0x100000000)
	writeU64(uint64(noptrOff + len(noptrData)))
	writeU64(0)
	writeU64(uint64(noptrOff + len(noptrData)))
	writeU32(3)
	writeU32(3)
	writeU32(2) // nsects
	writeU32(0)

	writeSec := func(sect, seg string, off, size int) {
		writeFixed(sect)
		writeFixed(seg)
		writeU64(uint64(0x100000000 + off))
		writeU64(uint64(size))
		writeU32(uint32(off))
		writeU32(0)
		writeU32(0)
		writeU32(0)
		writeU32(0)
		writeU32(0)
		writeU32(0)
		writeU32(0)
	}
	writeSec("__const", "__TEXT", constOff, len(constData))
	writeSec("__noptrdata", "__DATA", noptrOff, len(noptrData))
	buf.Write(constData)
	buf.Write(noptrData)
	return buf.Bytes()
}

func buildMinimalELF64(t *testing.T, rodata, noptrdata []byte) []byte {
	t.Helper()
	shstrtab := []byte("\x00.shstrtab\x00.rodata\x00.noptrdata\x00")
	const (
		ehdrSize = 64
		shdrSize = 64
	)
	roOff := ehdrSize
	noptrOff := roOff + len(rodata)
	strOff := noptrOff + len(noptrdata)
	shOff := strOff + len(shstrtab)

	var buf bytes.Buffer
	writeU16 := func(v uint16) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	writeU32 := func(v uint32) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	writeU64 := func(v uint64) { _ = binary.Write(&buf, binary.LittleEndian, v) }

	// e_ident
	buf.Write([]byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0})
	buf.Write(make([]byte, 8))
	writeU16(2)             // ET_EXEC
	writeU16(62)            // EM_X86_64
	writeU32(1)             // EV_CURRENT
	writeU64(0)             // e_entry
	writeU64(0)             // e_phoff
	writeU64(uint64(shOff)) // e_shoff
	writeU32(0)             // e_flags
	writeU16(ehdrSize)      // e_ehsize
	writeU16(0)             // e_phentsize
	writeU16(0)             // e_phnum
	writeU16(shdrSize)      // e_shentsize
	writeU16(4)             // e_shnum (null + shstrtab + rodata + noptrdata)
	writeU16(1)             // e_shstrndx

	buf.Write(rodata)
	buf.Write(noptrdata)
	buf.Write(shstrtab)

	writeShdr := func(nameIdx, shType uint32, off, size int) {
		writeU32(nameIdx)
		writeU32(shType)
		writeU64(0)
		writeU64(0)
		writeU64(uint64(off))
		writeU64(uint64(size))
		writeU32(0)
		writeU32(0)
		writeU64(1)
		writeU64(0)
	}
	writeShdr(0, 0, 0, 0)                      // SHT_NULL
	writeShdr(1, 3, strOff, len(shstrtab))     // .shstrtab (SHT_STRTAB)
	writeShdr(11, 1, roOff, len(rodata))       // .rodata (SHT_PROGBITS)
	writeShdr(19, 1, noptrOff, len(noptrdata)) // .noptrdata (SHT_PROGBITS)
	return buf.Bytes()
}

func buildMinimalPE64(t *testing.T, rdata, dataSec []byte) []byte {
	t.Helper()
	const (
		peOffset   = 0x40
		coffSize   = 20
		optSize    = 240
		secHdrSize = 40
	)
	rdataOff := peOffset + 4 + coffSize + optSize + 2*secHdrSize
	dataOff := rdataOff + len(rdata)

	var buf bytes.Buffer
	writeU16 := func(v uint16) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	writeU32 := func(v uint32) { _ = binary.Write(&buf, binary.LittleEndian, v) }

	// DOS header
	buf.Write([]byte{'M', 'Z'})
	buf.Write(make([]byte, 0x3c-2))
	writeU32(peOffset)

	// PE signature + COFF header
	buf.Write([]byte{'P', 'E', 0, 0})
	writeU16(0x8664)  // IMAGE_FILE_MACHINE_AMD64
	writeU16(2)       // NumberOfSections
	writeU32(0)       // TimeDateStamp
	writeU32(0)       // PointerToSymbolTable
	writeU32(0)       // NumberOfSymbols
	writeU16(optSize) // SizeOfOptionalHeader
	writeU16(0x0002)  // IMAGE_FILE_EXECUTABLE_IMAGE

	// Optional header (PE32+ magic = 0x20b, 16 data directories = 240 bytes)
	opt := make([]byte, optSize)
	binary.LittleEndian.PutUint16(opt[0:2], 0x20b)
	binary.LittleEndian.PutUint32(opt[108:112], 16)
	buf.Write(opt)

	writeSec := func(name string, off, size int, rva uint32) {
		var hdr [8]byte
		copy(hdr[:], name)
		buf.Write(hdr[:])
		writeU32(uint32(size)) // VirtualSize
		writeU32(rva)          // VirtualAddress
		writeU32(uint32(size)) // SizeOfRawData
		writeU32(uint32(off))  // PointerToRawData
		writeU32(0)
		writeU32(0)
		writeU16(0)
		writeU16(0)
		writeU32(0x40000040)
	}
	writeSec(".rdata", rdataOff, len(rdata), 0x1000)
	writeSec(".data", dataOff, len(dataSec), 0x2000)
	buf.Write(rdata)
	buf.Write(dataSec)
	return buf.Bytes()
}

func TestReadBinaryBuildMetadataFormatsAndChunkBoundary(t *testing.T) {
	dir := t.TempDir()
	// 让 CL 与 Hub JSON 恰好跨过 256 KiB 流式扫描块边界，验证重叠窗口不切裂匹配。
	constCL := append(bytes.Repeat([]byte{'A'}, binaryScanChunkBytes-12),
		[]byte("changelist 1055525670 with baseline 1055525670 in a mint client")...)
	noptrHub := append(bytes.Repeat([]byte{0}, binaryScanChunkBytes-20), []byte(sampleAgyHubJSON)...)

	machoPath := filepath.Join(dir, "sample.macho")
	if err := os.WriteFile(machoPath, buildMinimalMachO64(t, constCL, noptrHub), 0o755); err != nil {
		t.Fatal(err)
	}
	if cl, hub := readBinaryBuildMetadata(machoPath, true); cl != "1055525670" || hub != "2.43.0" {
		t.Fatalf("Mach-O extract = (%q, %q), want (1055525670, 2.43.0)", cl, hub)
	}

	elfCL := []byte("prefix googlefile:/google_src/files/1051944599/depot/google3/main.go suffix")
	elfPath := filepath.Join(dir, "sample.elf")
	if err := os.WriteFile(elfPath, buildMinimalELF64(t, elfCL, []byte(sampleAgyHubJSON)), 0o755); err != nil {
		t.Fatal(err)
	}
	if cl, hub := readBinaryBuildMetadata(elfPath, true); cl != "1051944599" || hub != "2.43.0" {
		t.Fatalf("ELF extract = (%q, %q), want (1051944599, 2.43.0)", cl, hub)
	}

	pePath := filepath.Join(dir, "sample.exe")
	if err := os.WriteFile(pePath, buildMinimalPE64(t, constCL, []byte(sampleAgyHubJSON)), 0o755); err != nil {
		t.Fatal(err)
	}
	if cl, hub := readBinaryBuildMetadata(pePath, true); cl != "1055525670" || hub != "2.43.0" {
		t.Fatalf("PE extract = (%q, %q), want (1055525670, 2.43.0)", cl, hub)
	}

	// 数组第二项或非数组首项、无效 execution_id 都不得误命中。
	for _, bad := range []string{
		`, {"version":"9.9.9","execution_id":"5263520628080640"}`,
		`[{"version":"9.9.9","execution_id":"not-digits"}]`,
		`[{"version":"bad","execution_id":"5263520628080640"}]`,
	} {
		if got := findAgyHubVersion([]byte(bad)); got != "" {
			t.Fatalf("findAgyHubVersion(%q) = %q, want empty", bad, got)
		}
	}
}

func TestCachedBinaryBuildMetadataInvalidatesOnFileChange(t *testing.T) {
	dir := t.TempDir()
	binPath := filepath.Join(dir, "agy")
	v1 := buildMinimalELF64(t, []byte("changelist 1051111111 with baseline 1051111111"), []byte(sampleAgyHubJSON))
	if err := os.WriteFile(binPath, v1, 0o755); err != nil {
		t.Fatal(err)
	}

	hm := NewHostManager(nil)
	// 先按 wantHub=false 查询，再按 wantHub=true 查询应补扫并升级缓存。
	if cl, hub := hm.cachedBinaryBuildMetadata(binPath, false); cl != "1051111111" || hub != "" {
		t.Fatalf("initial wantHub=false = (%q, %q)", cl, hub)
	}
	if cl, hub := hm.cachedBinaryBuildMetadata(binPath, true); cl != "1051111111" || hub != "2.43.0" {
		t.Fatalf("upgraded wantHub=true = (%q, %q)", cl, hub)
	}

	// 原地更新文件后签名变化，应立刻重新解析新 CL 与 Hub 版本。
	v2Hub := `[{"version":"2.44.0","execution_id":"9988776655443322"}]`
	v2 := buildMinimalELF64(t, []byte("changelist 1059999999 with baseline 1059999999"), []byte(v2Hub))
	if err := os.WriteFile(binPath, v2, 0o755); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(binPath, future, future)

	if cl, hub := hm.cachedBinaryBuildMetadata(binPath, true); cl != "1059999999" || hub != "2.44.0" {
		t.Fatalf("after file update = (%q, %q), want (1059999999, 2.44.0)", cl, hub)
	}
}

func TestResolveHostCloudCodeBuildIsolation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	hm := NewHostManager(nil)

	// 1. CLI 位于 ~/.local/bin/agy，IDE 与 VS Code 扩展在没有 ~/.gemini/bin/agy 时绝不可跨借 CLI 路径。
	cliName := "agy"
	if runtime.GOOS == "windows" {
		cliName = "agy.exe"
	}
	localCLI := filepath.Join(home, ".local", "bin", cliName)
	if err := os.MkdirAll(filepath.Dir(localCLI), 0o755); err != nil {
		t.Fatal(err)
	}
	cliBytes := buildMinimalELF64(t, []byte("changelist 1055525670 with baseline 1055525670"), []byte(sampleAgyHubJSON))
	if err := os.WriteFile(localCLI, cliBytes, 0o755); err != nil {
		t.Fatal(err)
	}

	cliStatus := &model.HostDetailedStatus{Type: model.HostTypeCLI, IsInstalled: true, Version: "1.6.7"}
	gotCLI := hm.resolveHostCloudCodeBuild(model.HostTypeCLI, cliStatus, hostInstallation{Root: filepath.Dir(localCLI), Executable: localCLI}, "")
	wantCLI := model.HostCloudCodeBuild{Subclient: "cli", Version: "1.6.7", BuildCL: "1055525670"}
	if gotCLI != wantCLI {
		t.Fatalf("CLI build = %+v, want %+v", gotCLI, wantCLI)
	}

	ideRoot := filepath.Join(home, "AntigravityIDE")
	extDir := filepath.Join(home, ".vscode", "extensions", "google.google-antigravity-1.14.0")
	if err := os.MkdirAll(ideRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ideStatus := &model.HostDetailedStatus{Type: model.HostTypeIDE, IsInstalled: true, Version: "2.10.0"}
	extStatus := &model.HostDetailedStatus{Type: model.HostTypeExtension, IsInstalled: true, Version: "1.14.0"}
	if got := hm.resolveHostCloudCodeBuild(model.HostTypeIDE, ideStatus, hostInstallation{Root: ideRoot}, ""); got != (model.HostCloudCodeBuild{}) {
		t.Fatalf("IDE unexpectedly borrowed CLI ~/.local/bin/agy: %+v", got)
	}
	if got := hm.resolveHostCloudCodeBuild(model.HostTypeExtension, extStatus, hostInstallation{}, extDir); got != (model.HostCloudCodeBuild{}) {
		t.Fatalf("Extension unexpectedly borrowed CLI ~/.local/bin/agy: %+v", got)
	}

	// 2. 安装共享 ~/.gemini/bin/agy 后，新版 IDE 与 VS Code 扩展应提取出 hub/2.43.0 + CL。
	sharedAgy := filepath.Join(home, ".gemini", "bin", cliName)
	if err := os.MkdirAll(filepath.Dir(sharedAgy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sharedAgy, cliBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	wantSharedHub := model.HostCloudCodeBuild{Subclient: "hub", Version: "2.43.0", BuildCL: "1055525670"}
	if got := hm.resolveHostCloudCodeBuild(model.HostTypeIDE, ideStatus, hostInstallation{Root: ideRoot}, ""); got != wantSharedHub {
		t.Fatalf("IDE shared hub build = %+v, want %+v", got, wantSharedHub)
	}
	if got := hm.resolveHostCloudCodeBuild(model.HostTypeExtension, extStatus, hostInstallation{}, extDir); got != wantSharedHub {
		t.Fatalf("Extension shared hub build = %+v, want %+v", got, wantSharedHub)
	}

	// 3. 若扩展自带旧版 bin/language_server，优先使用自带 LS 的 CL（绑定扩展壳版本），不覆盖为共享 Hub。
	lsName := "language_server_darwin_arm64"
	if runtime.GOOS == "windows" {
		lsName = "language_server_windows_x64.exe"
	}
	extLS := filepath.Join(extDir, "bin", lsName)
	if err := os.MkdirAll(filepath.Dir(extLS), 0o755); err != nil {
		t.Fatal(err)
	}
	lsBytes := buildMinimalELF64(t, []byte("changelist 1040000123 with baseline 1040000123"), nil)
	if err := os.WriteFile(extLS, lsBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	wantExtLS := model.HostCloudCodeBuild{Version: "1.14.0", BuildCL: "1040000123"}
	if got := hm.resolveHostCloudCodeBuild(model.HostTypeExtension, extStatus, hostInstallation{}, extDir); got != wantExtLS {
		t.Fatalf("Extension bundled LS build = %+v, want %+v", got, wantExtLS)
	}

	// 4. App 宿主从其 language_server 提取 CL；若存在 macOS 旧 shim，则读 .original。
	appRoot := filepath.Join(home, "Antigravity.app")
	appBin, appOrig := appLanguageServerPaths(appRoot, runtime.GOOS)
	if err := os.MkdirAll(filepath.Dir(appBin), 0o755); err != nil {
		t.Fatal(err)
	}
	appBytes := buildMinimalELF64(t, []byte("changelist 1051944599 with baseline 1049832763"), nil)
	if runtime.GOOS == "darwin" {
		if err := os.WriteFile(appBin, []byte("#!/bin/sh\n"+ShimMarkerTag+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(appOrig, appBytes, 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.WriteFile(appBin, appBytes, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	appStatus := &model.HostDetailedStatus{Type: model.HostTypeApp, IsInstalled: true, Version: "2.43.1"}
	wantApp := model.HostCloudCodeBuild{Subclient: "hub", Version: "2.43.1", BuildCL: "1051944599"}
	if got := hm.resolveHostCloudCodeBuild(model.HostTypeApp, appStatus, hostInstallation{Root: appRoot}, ""); got != wantApp {
		t.Fatalf("App build = %+v, want %+v", got, wantApp)
	}
}
