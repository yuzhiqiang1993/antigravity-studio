package host

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
)

const (
	binaryScanChunkBytes    = 256 * 1024
	binaryScanOverlapBytes  = 512
	binaryFallbackMaxBytes  = 4 << 20
	hubJSONWindowLookAround = 128
	minBuildCLDigits        = 7
	maxBuildCLDigits        = 12
	minHubExecutionIDDigits = 8
	maxHubExecutionIDDigits = 24
	machoMagic32            = 0xfeedface
	machoMagic64            = 0xfeedfacf
	machoMagic32Rev         = 0xcefaedfe
	machoMagic64Rev         = 0xcffaedfe
	machoMagicFat           = 0xcafebabe
	machoMagicFatRev        = 0xbebafeca
	machoMagicFat64         = 0xcafebabf
	machoMagicFat64Rev      = 0xbfbafeca
)

type binarySectionSource struct {
	open    func() io.Reader
	scanCL  bool
	scanHub bool
}

// readBinaryBuildMetadata 按可执行格式定向流式扫描只读/数据段，避免把数百 MB 二进制整体读入内存。
func readBinaryBuildMetadata(path string, wantHub bool) (string, string) {
	file, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return "", ""
	}
	var head [4]byte
	if _, err := io.ReadFull(file, head[:]); err != nil {
		return "", ""
	}

	magicBE := binary.BigEndian.Uint32(head[:])
	switch {
	case isMachOMagic(magicBE):
		return extractMachOBuildMetadata(file, wantHub)
	case head[0] == 0x7f && head[1] == 'E' && head[2] == 'L' && head[3] == 'F':
		return extractELFBuildMetadata(file, wantHub)
	case head[0] == 'M' && head[1] == 'Z':
		return extractPEBuildMetadata(file, wantHub)
	case info.Size() <= binaryFallbackMaxBytes:
		return scanSectionSources([]binarySectionSource{{
			open:    func() io.Reader { return io.NewSectionReader(file, 0, info.Size()) },
			scanCL:  true,
			scanHub: wantHub,
		}}, wantHub)
	default:
		return "", ""
	}
}

func isMachOMagic(magic uint32) bool {
	switch magic {
	case machoMagic32, machoMagic64, machoMagic32Rev, machoMagic64Rev,
		machoMagicFat, machoMagicFatRev, machoMagicFat64, machoMagicFat64Rev:
		return true
	default:
		return false
	}
}

func extractMachOBuildMetadata(r io.ReaderAt, wantHub bool) (string, string) {
	var mf *macho.File
	if fat, err := macho.NewFatFile(r); err == nil {
		defer fat.Close()
		mf = selectMachOFatArch(fat)
	} else if errors.Is(err, macho.ErrNotFat) {
		f, err := macho.NewFile(r)
		if err != nil {
			return "", ""
		}
		defer f.Close()
		mf = f
	}
	if mf == nil {
		return "", ""
	}

	type sectionRule struct {
		name    string
		scanCL  bool
		scanHub bool
	}
	// Mach-O 优先级：__const (~450KB) 含 Blaze CL，__noptrdata (~413KB 处) 含 agy 内嵌 Hub 版本表。
	rules := []sectionRule{
		{name: "__const", scanCL: true, scanHub: wantHub},
		{name: "__noptrdata", scanCL: false, scanHub: wantHub},
		{name: "__rodata", scanCL: true, scanHub: wantHub},
		{name: "__cstring", scanCL: true, scanHub: false},
		{name: "__data", scanCL: false, scanHub: wantHub},
	}
	sources := make([]binarySectionSource, 0, len(rules))
	for _, rule := range rules {
		if !rule.scanCL && !rule.scanHub {
			continue
		}
		for _, sec := range mf.Sections {
			if sec.Name != rule.name || sec.Size == 0 {
				continue
			}
			section := sec
			sources = append(sources, binarySectionSource{
				open:    func() io.Reader { return section.Open() },
				scanCL:  rule.scanCL,
				scanHub: rule.scanHub,
			})
		}
	}
	return scanSectionSources(sources, wantHub)
}

func selectMachOFatArch(fat *macho.FatFile) *macho.File {
	if fat == nil || len(fat.Arches) == 0 {
		return nil
	}
	var preferred macho.Cpu
	switch runtime.GOARCH {
	case "arm64":
		preferred = macho.CpuArm64
	case "amd64":
		preferred = macho.CpuAmd64
	}
	for i := range fat.Arches {
		if preferred != 0 && fat.Arches[i].Cpu == preferred {
			return fat.Arches[i].File
		}
	}
	return fat.Arches[0].File
}

func extractELFBuildMetadata(r io.ReaderAt, wantHub bool) (string, string) {
	ef, err := elf.NewFile(r)
	if err != nil {
		return "", ""
	}
	defer ef.Close()

	type sectionRule struct {
		name    string
		scanCL  bool
		scanHub bool
	}
	rules := []sectionRule{
		{name: ".rodata", scanCL: true, scanHub: wantHub},
		{name: ".noptrdata", scanCL: false, scanHub: wantHub},
		{name: ".data.rel.ro", scanCL: true, scanHub: wantHub},
		{name: ".comment", scanCL: true, scanHub: false},
		{name: ".data", scanCL: false, scanHub: wantHub},
	}
	sources := make([]binarySectionSource, 0, len(rules))
	for _, rule := range rules {
		if !rule.scanCL && !rule.scanHub {
			continue
		}
		if sec := ef.Section(rule.name); sec != nil && sec.Size > 0 {
			section := sec
			sources = append(sources, binarySectionSource{
				open:    func() io.Reader { return section.Open() },
				scanCL:  rule.scanCL,
				scanHub: rule.scanHub,
			})
		}
	}
	return scanSectionSources(sources, wantHub)
}

func extractPEBuildMetadata(r io.ReaderAt, wantHub bool) (string, string) {
	pf, err := pe.NewFile(r)
	if err != nil {
		return "", ""
	}
	defer pf.Close()

	type sectionRule struct {
		name    string
		scanCL  bool
		scanHub bool
	}
	rules := []sectionRule{
		{name: ".rdata", scanCL: true, scanHub: wantHub},
		{name: ".rodata", scanCL: true, scanHub: wantHub},
		{name: ".data", scanCL: false, scanHub: wantHub},
	}
	sources := make([]binarySectionSource, 0, len(rules))
	for _, rule := range rules {
		if !rule.scanCL && !rule.scanHub {
			continue
		}
		if sec := pf.Section(rule.name); sec != nil && sec.Size > 0 {
			section := sec
			sources = append(sources, binarySectionSource{
				open:    func() io.Reader { return section.Open() },
				scanCL:  rule.scanCL,
				scanHub: rule.scanHub,
			})
		}
	}
	return scanSectionSources(sources, wantHub)
}

func scanSectionSources(sources []binarySectionSource, wantHub bool) (string, string) {
	var buildCL, hubVersion string
	buf := make([]byte, binaryScanChunkBytes+binaryScanOverlapBytes)
	for _, src := range sources {
		needCL := src.scanCL && buildCL == ""
		needHub := wantHub && src.scanHub && hubVersion == ""
		if !needCL && !needHub {
			continue
		}
		cl, hub := scanStreamForBuild(src.open(), buf, needCL, needHub)
		if buildCL == "" && cl != "" {
			buildCL = cl
		}
		if hubVersion == "" && hub != "" {
			hubVersion = hub
		}
		if buildCL != "" && (!wantHub || hubVersion != "") {
			break
		}
	}
	return buildCL, hubVersion
}

func scanStreamForBuild(r io.Reader, buf []byte, needCL, needHub bool) (string, string) {
	if r == nil || (!needCL && !needHub) {
		return "", ""
	}
	var buildCL, hubVersion string
	carry := 0
	for {
		n, err := r.Read(buf[carry:])
		if n > 0 {
			window := buf[:carry+n]
			if needCL && buildCL == "" {
				buildCL = findBlazeBuildCL(window)
			}
			if needHub && hubVersion == "" {
				hubVersion = findAgyHubVersion(window)
			}
			if (!needCL || buildCL != "") && (!needHub || hubVersion != "") {
				return buildCL, hubVersion
			}
			if len(window) > binaryScanOverlapBytes {
				copy(buf[:binaryScanOverlapBytes], window[len(window)-binaryScanOverlapBytes:])
				carry = binaryScanOverlapBytes
			} else {
				copy(buf[:len(window)], window)
				carry = len(window)
			}
		}
		if err != nil {
			return buildCL, hubVersion
		}
	}
}

var (
	blazeChangelistPrefix = []byte("changelist ")
	blazeBaselineMid      = []byte(" with baseline ")
	blazeGoogleFilePrefix = []byte("googlefile:/google_src/files/")
	blazeDepotSuffix      = []byte("/depot/")
	hubExecutionIDNeedle  = []byte(`"execution_id"`)
)

func findBlazeBuildCL(data []byte) string {
	for offset := 0; offset < len(data); {
		idx := bytes.Index(data[offset:], blazeChangelistPrefix)
		if idx < 0 {
			break
		}
		start := offset + idx + len(blazeChangelistPrefix)
		digitsLen := countLeadingDigits(data[start:])
		if digitsLen >= minBuildCLDigits && digitsLen <= maxBuildCLDigits {
			rest := data[start+digitsLen:]
			if bytes.HasPrefix(rest, blazeBaselineMid) && countLeadingDigits(rest[len(blazeBaselineMid):]) >= minBuildCLDigits {
				return string(data[start : start+digitsLen])
			}
		}
		offset = start
	}
	for offset := 0; offset < len(data); {
		idx := bytes.Index(data[offset:], blazeGoogleFilePrefix)
		if idx < 0 {
			break
		}
		start := offset + idx + len(blazeGoogleFilePrefix)
		digitsLen := countLeadingDigits(data[start:])
		if digitsLen >= minBuildCLDigits && digitsLen <= maxBuildCLDigits &&
			bytes.HasPrefix(data[start+digitsLen:], blazeDepotSuffix) {
			return string(data[start : start+digitsLen])
		}
		offset = start
	}
	return ""
}

// findAgyHubVersion 定位 agy 内嵌 JSON 版本表的首项 [{"version":"2.43.0","execution_id":"..."}, ...]。
func findAgyHubVersion(data []byte) string {
	for offset := 0; offset < len(data); {
		rel := bytes.Index(data[offset:], hubExecutionIDNeedle)
		if rel < 0 {
			return ""
		}
		pos := offset + rel
		offset = pos + len(hubExecutionIDNeedle)

		leftBound := max(0, pos-hubJSONWindowLookAround)
		objRel := bytes.LastIndexByte(data[leftBound:pos], '{')
		if objRel < 0 {
			continue
		}
		objStart := leftBound + objRel
		if !precededByArrayOpen(data, objStart) {
			continue
		}
		rightBound := min(len(data), pos+hubJSONWindowLookAround)
		endRel := bytes.IndexByte(data[pos:rightBound], '}')
		if endRel < 0 {
			continue
		}
		var entry struct {
			Version     string `json:"version"`
			ExecutionID string `json:"execution_id"`
		}
		if err := json.Unmarshal(data[objStart:pos+endRel+1], &entry); err != nil {
			continue
		}
		ver := strings.TrimSpace(entry.Version)
		execID := strings.TrimSpace(entry.ExecutionID)
		if isValidBinarySemver(ver) && isDigitsInRange(execID, minHubExecutionIDDigits, maxHubExecutionIDDigits) {
			return ver
		}
	}
	return ""
}

func precededByArrayOpen(data []byte, objStart int) bool {
	for i := objStart - 1; i >= 0 && objStart-i <= 32; i-- {
		switch data[i] {
		case ' ', '\t', '\r', '\n':
			continue
		case '[':
			return true
		default:
			return false
		}
	}
	return false
}

func countLeadingDigits(b []byte) int {
	n := 0
	for n < len(b) && b[n] >= '0' && b[n] <= '9' {
		n++
	}
	return n
}

func isDigitsInRange(s string, minLen, maxLen int) bool {
	if len(s) < minLen || len(s) > maxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isValidBinarySemver(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 4 {
		return false
	}
	for _, part := range parts {
		if !isDigitsInRange(part, 1, 6) {
			return false
		}
	}
	return true
}
