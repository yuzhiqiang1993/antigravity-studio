package browser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func buildLanguageOverridesJS(lang string) string {
	trimmed := strings.TrimSpace(lang)
	if trimmed == "" {
		return ""
	}
	langs := []string{trimmed}
	if base, _, ok := strings.Cut(trimmed, "-"); ok && base != "" && !strings.EqualFold(base, trimmed) {
		langs = append(langs, strings.ToLower(base))
	}
	encodedList, err := json.Marshal(langs)
	if err != nil {
		return ""
	}
	return fmt.Sprintf(
		"  defineGetter(navProto, \"language\", () => %s);\n  defineGetter(navProto, \"languages\", () => Object.freeze(%s));\n",
		strconv.Quote(trimmed),
		string(encodedList),
	)
}

// BuildShieldScript 生成通过 CDP Page.addScriptToEvaluateOnNewDocument 注入的确定性指纹隔离脚本。
// 严格仅覆盖具体硬件与渲染属性，不篡改 Function.prototype.toString，也不触碰 navigator.webdriver。
func BuildShieldScript(fp AccountFingerprintProfile, lang string) string {
	var b strings.Builder
	b.Grow(6400)
	fmt.Fprintf(&b, `(() => {
  "use strict";
  const SYM = Symbol.for("antigravity-studio.fp.%s");
  if (window[SYM]) return;
  Object.defineProperty(window, SYM, { value: true, configurable: false, enumerable: false, writable: false });

  const CFG = Object.freeze({
    seedHi: %d >>> 0,
    seedLo: %d >>> 0,
    cores: %d,
    memory: %d,
    vendor: %s,
    renderer: %s,
    stride: %d,
    delta: %d,
    audioBias: %d * 1e-7
  });

  const defineGetter = (proto, prop, getter) => {
    if (!proto) return;
    try {
      Object.defineProperty(proto, prop, { get: getter, configurable: true, enumerable: true });
    } catch (_) {}
  };

  const navProto = Object.getPrototypeOf(navigator);
  defineGetter(navProto, "hardwareConcurrency", () => CFG.cores);
  defineGetter(navProto, "deviceMemory", () => CFG.memory);
%s`,
		fp.FingerprintID,
		fp.SeedHi,
		fp.SeedLo,
		fp.HardwareConcurrency,
		fp.DeviceMemory,
		strconv.Quote(fp.WebGLVendor),
		strconv.Quote(fp.WebGLRenderer),
		fp.CanvasStride,
		fp.CanvasDelta,
		fp.AudioBiasPPM,
		buildLanguageOverridesJS(lang),
	)
	b.WriteString(shieldScriptBody)
	return b.String()
}

const shieldScriptBody = `
  const MIN_NOISE_PIXELS = 16;

  const wrappedReadPixels = new WeakSet();
  const patchWebGL = (Proto) => {
    if (!Proto || !Proto.prototype) return;
    const origGetParameter = Proto.prototype.getParameter;
    if (typeof origGetParameter !== "function") return;
    const patchedGetParam = function getParameter(pname) {
      if (pname === 0x9245) return CFG.vendor;
      if (pname === 0x9246) return CFG.renderer;
      return origGetParameter.call(this, pname);
    };
    try {
      Object.defineProperty(Proto.prototype, "getParameter", { value: patchedGetParam, configurable: true, writable: true });
    } catch (_) {}

    const origReadPixels = Proto.prototype.readPixels;
    if (typeof origReadPixels !== "function" || wrappedReadPixels.has(origReadPixels)) return;
    const patchedReadPixels = function readPixels(x, y, width, height, format, type, pixels) {
      const result = origReadPixels.apply(this, arguments);
      try {
        if (![x, y, width, height].every(Number.isSafeInteger) ||
            x < 0 || y < 0 || width <= 0 || height <= 0 ||
            width * height < MIN_NOISE_PIXELS || format !== 0x1908 || type !== 0x1401 ||
            !(pixels instanceof Uint8Array)) return result;
        const bufferWidth = this.drawingBufferWidth;
        const bufferHeight = this.drawingBufferHeight;
        if (!Number.isSafeInteger(bufferWidth) || !Number.isSafeInteger(bufferHeight) ||
            x + width > bufferWidth || y + height > bufferHeight) return result;

        const webgl2 = typeof WebGL2RenderingContext !== "undefined" && this instanceof WebGL2RenderingContext;
        const offset = webgl2 && arguments[7] !== undefined ? arguments[7] : 0;
        const alignment = origGetParameter.call(this, 0x0d05);
        if (!Number.isSafeInteger(offset) || offset < 0 || offset > 0xffffffff ||
            ![1, 2, 4, 8].includes(alignment)) return result;
        const rowBytes = width * 4;
        const rowStride = Math.ceil(rowBytes / alignment) * alignment;
        const end = offset + rowStride * (height - 1) + rowBytes;
        if (!Number.isSafeInteger(end) || end > pixels.length) return result;

        const pixel = CFG.seedLo % (width * height);
        const index = offset + Math.floor(pixel / width) * rowStride + (pixel % width) * 4 + (CFG.seedHi % 3);
        const value = pixels[index];
        pixels[index] = value === 0 && CFG.delta < 0 ? 1 : value === 255 && CFG.delta > 0 ? 254 : value + CFG.delta;
      } catch (_) {}
      return result;
    };
    try {
      Object.defineProperty(Proto.prototype, "readPixels", { value: patchedReadPixels, configurable: true, writable: true });
      wrappedReadPixels.add(patchedReadPixels);
    } catch (_) {}
  };
  if (typeof WebGLRenderingContext !== "undefined") patchWebGL(WebGLRenderingContext);
  if (typeof WebGL2RenderingContext !== "undefined") patchWebGL(WebGL2RenderingContext);

  const applyCanvasNoise = (imgData) => {
    if (!imgData || !(imgData.data instanceof Uint8ClampedArray) || imgData.data.length < 64) return imgData;
    const d = imgData.data;
    const step = CFG.stride * 4;
    const offset = (CFG.seedHi % 7) * 4;
    for (let i = offset; i + 3 < d.length; i += step) {
      if (d[i + 3] > 0) {
        const value = d[i + 2];
        d[i + 2] = value === 0 && CFG.delta < 0 ? 1 : value === 255 && CFG.delta > 0 ? 254 : value + CFG.delta;
      }
    }
    return imgData;
  };

  if (typeof CanvasRenderingContext2D !== "undefined") {
    const origGetImageData = CanvasRenderingContext2D.prototype.getImageData;
    if (typeof origGetImageData === "function") {
      const patchedGetImageData = function getImageData(sx, sy, sw, sh, settings) {
        const data = settings !== undefined
          ? origGetImageData.call(this, sx, sy, sw, sh, settings)
          : origGetImageData.call(this, sx, sy, sw, sh);
        return applyCanvasNoise(data);
      };
      try {
        Object.defineProperty(CanvasRenderingContext2D.prototype, "getImageData", { value: patchedGetImageData, configurable: true, writable: true });
      } catch (_) {}
    }

    if (typeof HTMLCanvasElement !== "undefined" && typeof document !== "undefined" &&
        typeof document.createElement === "function" && typeof origGetImageData === "function") {
      const canvasProto = HTMLCanvasElement.prototype;
      const origToDataURL = canvasProto.toDataURL;
      if (typeof origToDataURL === "function") {
        const patchedToDataURL = function toDataURL(...args) {
          try {
            const width = this.width;
            const height = this.height;
            if (width * height >= MIN_NOISE_PIXELS && width <= 4096 && height <= 4096) {
              const copy = document.createElement("canvas");
              copy.width = width;
              copy.height = height;
              const context = copy.getContext("2d");
              if (context) {
                context.drawImage(this, 0, 0);
                const image = origGetImageData.call(context, 0, 0, width, height);
                context.putImageData(applyCanvasNoise(image), 0, 0);
                return origToDataURL.apply(copy, args);
              }
            }
          } catch (_) {}
          return origToDataURL.apply(this, args);
        };
        try {
          Object.defineProperty(canvasProto, "toDataURL", { value: patchedToDataURL, configurable: true, writable: true });
        } catch (_) {}
      }
    }
  }

  if (typeof AudioBuffer !== "undefined" && AudioBuffer.prototype.getChannelData) {
    const origGetChannelData = AudioBuffer.prototype.getChannelData;
    const touchedBuffers = new WeakSet();
    const patchedGetChannelData = function getChannelData(channel) {
      const buf = origGetChannelData.call(this, channel);
      if (buf && !touchedBuffers.has(buf) && buf.length > 0) {
        touchedBuffers.add(buf);
        const step = CFG.stride;
        for (let i = 0; i < buf.length; i += step) {
          buf[i] = buf[i] + CFG.audioBias;
        }
      }
      return buf;
    };
    try {
      Object.defineProperty(AudioBuffer.prototype, "getChannelData", { value: patchedGetChannelData, configurable: true, writable: true });
    } catch (_) {}
  }

  if (typeof MediaDevices !== "undefined" && MediaDevices.prototype.enumerateDevices) {
    const origEnumerate = MediaDevices.prototype.enumerateDevices;
    const pseudoHex = (str, salt) => {
      let h1 = (CFG.seedHi ^ salt) >>> 0;
      let h2 = (CFG.seedLo ^ (salt * 0x9e3779b1)) >>> 0;
      for (let i = 0; i < str.length; i++) {
        const c = str.charCodeAt(i);
        h1 = Math.imul(h1 ^ c, 0x85ebca6b) >>> 0;
        h2 = Math.imul(h2 ^ c, 0xc2b2ae35) >>> 0;
      }
      let out = "";
      for (let k = 0; k < 8; k++) {
        h1 = Math.imul(h1 ^ (h1 >>> 13), 0x5bd1e995) >>> 0;
        h2 = Math.imul(h2 ^ (h2 >>> 15), 0x27d4eb2d) >>> 0;
        out += ((h1 ^ h2 ^ k) >>> 0).toString(16).padStart(8, "0");
      }
      return out;
    };

    const patchedEnumerate = async function enumerateDevices() {
      const list = await origEnumerate.call(this);
      if (!Array.isArray(list)) return list;
      return list.map((dev, idx) => {
        if (!dev || !dev.deviceId || dev.deviceId === "default" || dev.deviceId === "communications") {
          return dev;
        }
        return Object.freeze({
          deviceId: pseudoHex(dev.deviceId, idx + 1),
          groupId: pseudoHex(dev.groupId || dev.deviceId, idx + 101),
          kind: dev.kind,
          label: dev.label,
          toJSON() {
            return { deviceId: this.deviceId, groupId: this.groupId, kind: this.kind, label: this.label };
          }
        });
      });
    };

    try {
      Object.defineProperty(MediaDevices.prototype, "enumerateDevices", { value: patchedEnumerate, configurable: true, writable: true });
    } catch (_) {}
  }
})();
`

type webrtcPrefPatch struct {
	IPHandlingPolicy      string `json:"ip_handling_policy"`
	MultipleRoutesEnabled bool   `json:"multiple_routes_enabled"`
	NonProxiedUDPEnabled  bool   `json:"nonproxied_udp_enabled"`
}

// EnsureHardenedPreferences 在 Chrome 冷启动前安全合并 Default/Preferences 中的 WebRTC 防泄露与语言首选项，
// 仅更新目标键并保留用户原有全部浏览器偏好，避免写入冲突。
func EnsureHardenedPreferences(profileDir string, lang string) error {
	if strings.TrimSpace(profileDir) == "" {
		return nil
	}
	defaultDir := filepath.Join(profileDir, "Default")
	if err := os.MkdirAll(defaultDir, 0o700); err != nil {
		return err
	}
	prefPath := filepath.Join(defaultDir, "Preferences")
	root := make(map[string]json.RawMessage)
	if raw, err := os.ReadFile(prefPath); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		if unmarshalErr := json.Unmarshal(raw, &root); unmarshalErr != nil {
			return fmt.Errorf("解析浏览器 Preferences 失败，已中止覆写以保护原配置: %w", unmarshalErr)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	webrtcBytes, err := json.Marshal(webrtcPrefPatch{
		IPHandlingPolicy:      "disable_non_proxied_udp",
		MultipleRoutesEnabled: false,
		NonProxiedUDPEnabled:  false,
	})
	if err != nil {
		return err
	}
	root["webrtc"] = json.RawMessage(webrtcBytes)

	if trimmedLang := strings.TrimSpace(lang); trimmedLang != "" {
		intlMap := make(map[string]json.RawMessage)
		if existing, ok := root["intl"]; ok && len(existing) > 0 {
			_ = json.Unmarshal(existing, &intlMap)
		}
		acceptVal := trimmedLang
		if base, _, ok := strings.Cut(trimmedLang, "-"); ok && base != "" && !strings.EqualFold(base, trimmedLang) {
			acceptVal = trimmedLang + "," + strings.ToLower(base)
		}
		if encoded, mErr := json.Marshal(acceptVal); mErr == nil {
			intlMap["accept_languages"] = json.RawMessage(encoded)
			if intlBytes, iErr := json.Marshal(intlMap); iErr == nil {
				root["intl"] = json.RawMessage(intlBytes)
			}
		}
	}

	serialized, err := json.Marshal(root)
	if err != nil {
		return err
	}
	if fi, statErr := os.Lstat(prefPath); statErr == nil && fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to write symlink Preferences %q", prefPath)
	}
	tmp, err := os.CreateTemp(defaultDir, "Preferences.studio.*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(serialized); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, prefPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
