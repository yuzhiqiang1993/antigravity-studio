package customize

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type cssMotionHints struct {
	classOpacity  map[string]float64
	classDur      map[string]float64
	classNoRotate map[string]bool
	classVarPath  map[string]bool
	kfPathD       map[string]string
}

var (
	cssKFNameRe     = regexp.MustCompile(`(?i)@keyframes\s+([a-zA-Z0-9_-]+)\s*\{`)
	cssPathFnRe     = regexp.MustCompile(`(?i)(?:^|[\s;])(offset-path|--path)\s*:\s*path\(\s*['"]([^'"]+)['"]\s*\)`)
	cssKFPathDRe    = regexp.MustCompile(`(?i)\bd\s*:\s*path\(\s*['"]([^'"]+)['"]\s*\)`)
	cssAnimSecRe    = regexp.MustCompile(`(-?\d*\.?\d+)s\b`)
	cssWordIdentRe  = regexp.MustCompile(`\b[a-zA-Z_][a-zA-Z0-9_-]*\b`)
	cssOpenTagRe    = regexp.MustCompile(`<([a-zA-Z][a-zA-Z0-9:-]*)(\s[^>]*?)?(/?)>`)
	cssAttrNameRe   = regexp.MustCompile(`(?i)\b([a-zA-Z_:][a-zA-Z0-9_.:-]*)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	cssDurationUnit = regexp.MustCompile(`(?i)(?:^|\s)(\d*\.?\d+)(ms|s)\b`)
)

func (h cssMotionHints) active() bool {
	return len(h.classOpacity) > 0 || len(h.kfPathD) > 0 || len(h.classDur) > 0 || len(h.classVarPath) > 0
}

func parseCSSMotionHints(css string, classOpacity map[string]float64) cssMotionHints {
	hints := cssMotionHints{
		classOpacity:  classOpacity,
		classDur:      map[string]float64{},
		classNoRotate: map[string]bool{},
		classVarPath:  map[string]bool{},
		kfPathD:       map[string]string{},
	}
	if css == "" {
		return hints
	}
	stripped := stripKeyframesAndCollectD(css, hints.kfPathD)
	for _, m := range svgStyleBlkRe.FindAllStringSubmatch(stripped, -1) {
		selList, decls := m[1], m[2]
		dur, hasDur := parseCSSDeclDuration(decls, "animation")
		lower := strings.ToLower(decls)
		usesVarPath := strings.Contains(lower, "offset-path") && strings.Contains(lower, "var(--path)")
		hasRot0 := strings.Contains(lower, "offset-rotate:0") || strings.Contains(lower, "offset-rotate: 0")
		hasRotAuto := strings.Contains(lower, "offset-rotate:auto") || strings.Contains(lower, "offset-rotate: auto")
		if !hasDur && !usesVarPath && !hasRot0 && !hasRotAuto {
			continue
		}
		for part := range strings.SplitSeq(selList, ",") {
			p := strings.TrimSpace(part)
			if !strings.HasPrefix(p, ".") {
				continue
			}
			cls := strings.TrimPrefix(p, ".")
			if strings.ContainsAny(cls, " :>+~[.") {
				continue
			}
			if hasDur {
				hints.classDur[cls] = dur
			}
			if usesVarPath {
				hints.classVarPath[cls] = true
			}
			if hasRot0 {
				hints.classNoRotate[cls] = true
			}
			if hasRotAuto {
				delete(hints.classNoRotate, cls)
			}
		}
	}
	return hints
}

func stripKeyframesAndCollectD(css string, kfPathD map[string]string) string {
	var out strings.Builder
	pos := 0
	for {
		loc := cssKFNameRe.FindStringSubmatchIndex(css[pos:])
		if loc == nil {
			out.WriteString(css[pos:])
			break
		}
		out.WriteString(css[pos : pos+loc[0]])
		name := css[pos+loc[2] : pos+loc[3]]
		bodyStart := pos + loc[1]
		depth := 1
		i := bodyStart
		for i < len(css) && depth > 0 {
			switch css[i] {
			case '{':
				depth++
			case '}':
				depth--
			}
			i++
		}
		body := css[bodyStart:max(bodyStart, i-1)]
		if dm := cssKFPathDRe.FindStringSubmatch(body); dm != nil {
			kfPathD[name] = dm[1]
		}
		pos = i
	}
	return out.String()
}

func parseCSSDeclDuration(decls, prop string) (float64, bool) {
	for decl := range strings.SplitSeq(decls, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok || strings.TrimSpace(strings.ToLower(k)) != prop {
			continue
		}
		if m := cssDurationUnit.FindStringSubmatch(v); m != nil {
			val, err := strconv.ParseFloat(m[1], 64)
			if err == nil && val > 0 {
				if strings.EqualFold(m[2], "ms") {
					val /= 1000
				}
				return val, true
			}
		}
	}
	return 0, false
}

func evalMotionTransform(cls, style string, hints cssMotionHints) (aff2d, string, bool) {
	if style == "" || !strings.Contains(style, "path(") {
		return affIdentity, "", false
	}
	m := cssPathFnRe.FindStringSubmatch(style)
	if m == nil {
		return affIdentity, "", false
	}
	prop, pathData := strings.ToLower(m[1]), m[2]
	if prop == "--path" {
		uses := false
		for c := range strings.FieldsSeq(cls) {
			if hints.classVarPath[c] {
				uses = true
				break
			}
		}
		if !uses {
			return affIdentity, "", false
		}
	}
	t := evalMotionProgress(cls, style, hints)
	px, py, angleDeg, ok := parseMotionPath(pathData).sample(t)
	if !ok {
		return affIdentity, "", false
	}
	lower := strings.ToLower(style)
	noRotate := strings.Contains(lower, "offset-rotate:0") || strings.Contains(lower, "offset-rotate: 0")
	if !noRotate {
		for c := range strings.FieldsSeq(cls) {
			if hints.classNoRotate[c] {
				noRotate = true
				break
			}
		}
	}
	if noRotate {
		angleDeg = 0
	}
	tr := aff2d{a: 1, d: 1, e: px, f: py}
	if math.Abs(angleDeg) < 0.05 {
		return tr, fmt.Sprintf("translate(%.2f %.2f)", px, py), true
	}
	rad := angleDeg * math.Pi / 180
	cs, sn := math.Cos(rad), math.Sin(rad)
	return tr.mul(aff2d{a: cs, b: sn, c: -sn, d: cs}), fmt.Sprintf("translate(%.2f %.2f) rotate(%.2f)", px, py, angleDeg), true
}

func evalMotionProgress(cls, style string, hints cssMotionHints) float64 {
	var dur, delay float64
	var hasDelay bool
	for decl := range strings.SplitSeq(style, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(strings.ToLower(k)) {
		case "animation":
			first, _, _ := strings.Cut(v, ",")
			secs := cssAnimSecRe.FindAllStringSubmatch(first, -1)
			if len(secs) >= 1 {
				if val, err := strconv.ParseFloat(secs[0][1], 64); err == nil && val > 0 {
					dur = val
				}
			}
			if len(secs) >= 2 {
				if val, err := strconv.ParseFloat(secs[1][1], 64); err == nil {
					delay, hasDelay = val, true
				}
			}
		case "animation-delay", "--phase":
			if m := cssAnimSecRe.FindStringSubmatch(v); m != nil {
				if val, err := strconv.ParseFloat(m[1], 64); err == nil {
					delay, hasDelay = val, true
				}
			}
		case "--period":
			if m := cssAnimSecRe.FindStringSubmatch(v); m != nil {
				if val, err := strconv.ParseFloat(m[1], 64); err == nil && val > 0 {
					dur = val
				}
			}
		}
	}
	if dur <= 0 {
		for c := range strings.FieldsSeq(cls) {
			if d := hints.classDur[c]; d > 0 {
				dur = d
				break
			}
		}
	}
	if dur <= 0 || !hasDelay {
		return 0.5
	}
	t := math.Mod(-delay, dur) / dur
	if t < 0 {
		t += 1
	}
	return t
}

// materializeStaticCSSMotion 将 CSS offset-path、@keyframes 首帧 d:path(...) 与 class 初始 opacity 物化为静态 SVG 属性。
func materializeStaticCSSMotion(buf []byte, hints cssMotionHints) []byte {
	if !hints.active() {
		return buf
	}
	if !bytes.Contains(buf, []byte("offset-path")) && !bytes.Contains(buf, []byte("--path")) && len(hints.kfPathD) == 0 && len(hints.classOpacity) == 0 {
		return buf
	}
	var out bytes.Buffer
	out.Grow(len(buf) + 4096)
	pos := 0
	inDefs, inStyle := false, false
	for pos < len(buf) {
		lt := bytes.IndexByte(buf[pos:], '<')
		if lt < 0 {
			out.Write(buf[pos:])
			break
		}
		out.Write(buf[pos : pos+lt])
		tagStart := pos + lt
		if bytes.HasPrefix(buf[tagStart:], []byte("<!--")) {
			end := bytes.Index(buf[tagStart:], []byte("-->"))
			if end < 0 {
				out.Write(buf[tagStart:])
				break
			}
			out.Write(buf[tagStart : tagStart+end+3])
			pos = tagStart + end + 3
			continue
		}
		gt := bytes.IndexByte(buf[tagStart:], '>')
		if gt < 0 {
			out.Write(buf[tagStart:])
			break
		}
		tagEnd := tagStart + gt + 1
		tag := buf[tagStart:tagEnd]
		lowerTag := strings.ToLower(string(tag))
		switch {
		case strings.HasPrefix(lowerTag, "<defs"):
			inDefs = true
		case strings.HasPrefix(lowerTag, "</defs"):
			inDefs = false
		case strings.HasPrefix(lowerTag, "<style"):
			inStyle = true
		case strings.HasPrefix(lowerTag, "</style"):
			inStyle = false
		}
		if !inDefs && !inStyle && !bytes.HasPrefix(tag, []byte("</")) && !bytes.HasPrefix(tag, []byte("<?")) {
			tag = patchVectorOpenTag(tag, hints)
		}
		out.Write(tag)
		pos = tagEnd
	}
	return out.Bytes()
}

func patchVectorOpenTag(tag []byte, hints cssMotionHints) []byte {
	m := cssOpenTagRe.FindSubmatch(tag)
	if m == nil {
		return tag
	}
	name := strings.ToLower(string(m[1]))
	switch name {
	case "g", "path", "ellipse", "circle", "rect", "polygon", "polyline", "line":
	default:
		return tag
	}
	attrs := string(m[2])
	if attrs == "" {
		return tag
	}
	var cls, style, origTransform string
	var hasD, hasOpacity, hasTransform bool
	var trStart, trEnd int
	for _, am := range cssAttrNameRe.FindAllStringSubmatchIndex(attrs, -1) {
		k := strings.ToLower(attrs[am[2]:am[3]])
		var v string
		if am[4] >= 0 {
			v = attrs[am[4]:am[5]]
		} else {
			v = attrs[am[6]:am[7]]
		}
		switch k {
		case "class":
			cls = v
		case "style":
			style = v
		case "d":
			hasD = true
		case "opacity":
			hasOpacity = true
		case "transform":
			hasTransform = true
			origTransform = v
			trStart, trEnd = am[0], am[1]
		}
	}

	var extra strings.Builder
	if name == "path" && !hasD && len(hints.kfPathD) > 0 {
		if pathD := lookupKeyframePathD(cls, style, hints.kfPathD); pathD != "" {
			extra.WriteString(` d="`)
			extra.WriteString(pathD)
			extra.WriteByte('"')
		}
	}
	if !hasOpacity && cls != "" {
		for c := range strings.FieldsSeq(cls) {
			if op, ok := hints.classOpacity[c]; ok {
				fmt.Fprintf(&extra, ` opacity="%.3f"`, op)
				break
			}
		}
	}
	var trPrefix string
	if _, prefix, ok := evalMotionTransform(cls, style, hints); ok {
		trPrefix = prefix
	}
	if extra.Len() == 0 && trPrefix == "" {
		return tag
	}
	patchedAttrs := attrs
	if trPrefix != "" {
		if hasTransform {
			patchedAttrs = attrs[:trStart] + `transform="` + trPrefix + " " + origTransform + `"` + attrs[trEnd:]
		} else {
			extra.WriteString(` transform="`)
			extra.WriteString(trPrefix)
			extra.WriteByte('"')
		}
	}
	return []byte("<" + string(m[1]) + patchedAttrs + extra.String() + string(m[3]) + ">")
}

func lookupKeyframePathD(cls, style string, kfPathD map[string]string) string {
	for _, tok := range cssWordIdentRe.FindAllString(style, -1) {
		if d, ok := kfPathD[tok]; ok {
			return d
		}
	}
	for c := range strings.FieldsSeq(cls) {
		if d, ok := kfPathD[c]; ok {
			return d
		}
	}
	return ""
}
