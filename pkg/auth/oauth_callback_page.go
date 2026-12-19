package auth

import (
	_ "embed"
	"encoding/base64"
	"html"
	"net/http"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// appIcon 是回调页顶部展示的应用图标，源自 build/appicon.png（缩至 256px 以控制二进制体积）。
//
//go:embed assets/app-icon.png
var appIcon []byte

var (
	appIconDataURIOnce sync.Once
	appIconDataURI     string
)

func getAppIconDataURI() string {
	appIconDataURIOnce.Do(func() {
		appIconDataURI = "data:image/png;base64," + base64.StdEncoding.EncodeToString(appIcon)
	})
	return appIconDataURI
}

// handleAppIcon 在同一回调服务器上返回应用图标，避免页面引用外部资源。
func handleAppIcon(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set(model.HeaderContentType, "image/png")
	w.Header().Set(model.HeaderCacheControl, "public, max-age=3600")
	_, _ = w.Write(appIcon)
}

// 浏览器授权回调的结果页。页面完全自包含（不引用任何外部字体或 CDN），
// 因为回调发生在本机浏览器，可能处在离线或受限网络环境；
// 同时跟随系统深浅色，成功与失败共用同一套视觉，只替换主色与图标。

const oauthCallbackPageTemplate = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="icon" type="image/png" href="{{APP_ICON_SRC}}">
<title>{{TITLE}} · Antigravity Studio</title>
<style>
  :root {
    color-scheme: light dark;
    --bg-a: #eef4fc;
    --bg-b: #f9fbff;
    --glow-a: rgba(2, 132, 199, .20);
    --glow-b: rgba(13, 148, 136, .16);
    --card: linear-gradient(180deg, rgba(255, 255, 255, .95), rgba(255, 255, 255, .80));
    --card-highlight: rgba(255, 255, 255, .8);
    --text: #0d1523;
    --muted: #55647a;
    --accent: #0284c7;
    --accent-line: rgba(2, 132, 199, .22);
    --border: rgba(13, 21, 35, .09);
    --dot: rgba(2, 132, 199, .17);
    --card-ring: #ffffff;
    --icon-ring: rgba(13, 21, 35, .07);
    --shadow: 0 32px 70px -38px rgba(13, 21, 35, .42), 0 2px 10px rgba(13, 21, 35, .04);
  }
  @media (prefers-color-scheme: dark) {
    :root {
      --bg-a: #070c14;
      --bg-b: #04070d;
      --glow-a: rgba(56, 189, 248, .15);
      --glow-b: rgba(45, 212, 191, .11);
      --card: linear-gradient(180deg, rgba(20, 30, 46, .88), rgba(13, 20, 32, .78));
      --card-highlight: rgba(255, 255, 255, .06);
      --text: #e9eff9;
      --muted: #9aa8bd;
      --accent: #38bdf8;
      --accent-line: rgba(56, 189, 248, .26);
      --border: rgba(148, 163, 184, .14);
      --dot: rgba(56, 189, 248, .16);
      --card-ring: #121b2c;
      --icon-ring: rgba(255, 255, 255, .09);
      --shadow: 0 40px 90px -44px rgba(0, 0, 0, .95), 0 2px 12px rgba(0, 0, 0, .45);
    }
  }
  body.fail {
    --accent: #e11d48;
    --accent-line: rgba(225, 29, 72, .22);
    --glow-a: rgba(244, 63, 94, .13);
  }
  @media (prefers-color-scheme: dark) {
    body.fail {
      --accent: #fb7185;
      --accent-line: rgba(251, 113, 133, .26);
      --glow-a: rgba(244, 63, 94, .12);
    }
  }

  * { box-sizing: border-box; }

  body {
    margin: 0;
    min-height: 100vh;
    min-height: 100dvh;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 40px 20px;
    overflow-x: hidden;
    color: var(--text);
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC",
                 "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif;
    background:
      radial-gradient(880px 460px at 50% -12%, var(--glow-a), transparent 64%),
      radial-gradient(720px 420px at 102% 112%, var(--glow-b), transparent 60%),
      linear-gradient(180deg, var(--bg-a), var(--bg-b));
    background-attachment: fixed;
    -webkit-font-smoothing: antialiased;
    -moz-osx-font-smoothing: grayscale;
  }

  .orb {
    position: fixed;
    z-index: 0;
    border-radius: 50%;
    filter: blur(70px);
    pointer-events: none;
  }
  .orb-a {
    width: 400px; height: 400px; top: -150px; left: -120px;
    background: var(--glow-a);
    animation: drift 18s ease-in-out infinite alternate;
  }
  .orb-b {
    width: 360px; height: 360px; right: -110px; bottom: -170px;
    background: var(--glow-b);
    animation: drift 23s ease-in-out infinite alternate-reverse;
  }
  @keyframes drift {
    from { transform: translate3d(0, 0, 0) scale(1); }
    to   { transform: translate3d(34px, 26px, 0) scale(1.08); }
  }

  /* 细点阵：给大面积留白一点技术感，向边缘渐隐 */
  body::before {
    content: '';
    position: fixed;
    inset: 0;
    z-index: 0;
    pointer-events: none;
    background-image: radial-gradient(circle at 1px 1px, var(--dot) 1px, transparent 0);
    background-size: 22px 22px;
    opacity: .55;
    -webkit-mask-image: radial-gradient(circle at 50% 44%, #000 12%, transparent 70%);
    mask-image: radial-gradient(circle at 50% 44%, #000 12%, transparent 70%);
  }

  /* 细颗粒，避免大色块发空 */
  body::after {
    content: '';
    position: fixed;
    inset: 0;
    z-index: 3;
    pointer-events: none;
    opacity: .035;
    mix-blend-mode: overlay;
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='180' height='180'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='.85' numOctaves='3'/%3E%3C/filter%3E%3Crect width='180' height='180' filter='url(%23n)'/%3E%3C/svg%3E");
  }

  .card {
    position: relative;
    z-index: 1;
    width: 100%;
    max-width: 432px;
    min-width: 0;
    padding: 38px 38px 30px;
    text-align: center;
    border: 1px solid var(--border);
    border-radius: 30px;
    background: var(--card);
    box-shadow: var(--shadow), inset 0 1px 0 var(--card-highlight);
    backdrop-filter: blur(24px) saturate(150%);
    -webkit-backdrop-filter: blur(24px) saturate(150%);
    animation: rise .7s cubic-bezier(.16, .84, .24, 1) both;
  }
  .card::before {
    content: '';
    position: absolute;
    top: 0; left: 12%; right: 12%;
    height: 1px;
    background: linear-gradient(90deg, transparent, var(--accent-line), transparent);
  }
  @keyframes rise {
    from { opacity: 0; transform: translateY(16px) scale(.985); }
    to   { opacity: 1; transform: none; }
  }

  .stage {
    position: relative;
    width: 96px;
    height: 96px;
    margin: 4px auto 24px;
  }
  .app-icon {
    display: block;
    width: 96px;
    height: 96px;
    border-radius: 22.5%;
    box-shadow: 0 20px 34px -16px rgba(13, 21, 35, .45), 0 0 0 1px var(--icon-ring);
    animation: pop .55s .06s cubic-bezier(.2, 1.15, .35, 1) both;
  }
  /* 图标右下角的状态徽标：成功打钩、失败打叉 */
  .status {
    position: absolute;
    right: -7px;
    bottom: -7px;
    width: 34px;
    height: 34px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--accent);
    color: #fff;
    box-shadow: 0 0 0 3px var(--card-ring), 0 6px 14px -6px rgba(13, 21, 35, .45);
    animation: pop .42s .38s cubic-bezier(.2, 1.3, .4, 1) both;
  }
  .status svg { width: 20px; height: 20px; }
  .status svg path { stroke-width: 2.8; }
  @keyframes pop {
    from { opacity: 0; transform: scale(.82); }
    to   { opacity: 1; transform: scale(1); }
  }

  .draw {
    animation: draw .55s .36s cubic-bezier(.65, 0, .35, 1) forwards;
  }
  .draw.delay { animation-delay: .5s; }
  @keyframes draw { to { stroke-dashoffset: 0; } }

  h1 {
    margin: 0;
    font-size: 26px;
    line-height: 1.25;
    font-weight: 600;
    letter-spacing: -.015em;
    text-wrap: balance;
  }

  .message {
    margin: 10px 0 0;
    font-size: 14.5px;
    line-height: 1.75;
    color: var(--muted);
    text-wrap: pretty;
  }

  .hint {
    margin: 26px 0 0;
    padding-top: 18px;
    border-top: 1px solid var(--border);
    font-size: 13px;
    line-height: 1.6;
    color: var(--muted);
    text-wrap: pretty;
  }

  @media (prefers-reduced-motion: reduce) {
    *, *::before, *::after {
      animation: none !important;
      transition: none !important;
    }
    .draw { stroke-dashoffset: 0 !important; }
  }
</style>
</head>
<body class="{{TONE}}">
  <div class="orb orb-a"></div>
  <div class="orb orb-b"></div>

  <main class="card">
    <div class="stage">
      <img class="app-icon" src="{{APP_ICON_SRC}}" width="96" height="96" alt="Antigravity Studio">
      <span class="status">{{ICON}}</span>
    </div>

    <h1>{{TITLE}}</h1>
    <p class="message">{{MESSAGE}}</p>
    <p class="hint">{{HINT}}</p>
  </main>
</body>
</html>`

const oauthSuccessIcon = `<svg viewBox="0 0 24 24" fill="none" aria-hidden="true">
        <path class="draw" d="M5 12.6 10 17.6 19 7.6" style="stroke-dasharray:22;stroke-dashoffset:22" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round"/>
      </svg>`

const oauthFailureIcon = `<svg viewBox="0 0 24 24" fill="none" aria-hidden="true">
        <path class="draw" d="M7 7 17 17" style="stroke-dasharray:15;stroke-dashoffset:15" stroke="currentColor" stroke-linecap="round"/>
        <path class="draw delay" d="M17 7 7 17" style="stroke-dasharray:15;stroke-dashoffset:15" stroke="currentColor" stroke-linecap="round"/>
      </svg>`

// writeOAuthCallbackPage 渲染浏览器回调结果页。
// 所有文案都经过转义，避免把回调参数里的内容当成 HTML 执行。
func writeOAuthCallbackPage(w http.ResponseWriter, status int, success bool, title, message, hint string) {
	tone, icon := "ok", oauthSuccessIcon
	if !success {
		tone, icon = "fail", oauthFailureIcon
	}

	page := strings.NewReplacer(
		"{{TONE}}", tone,
		"{{APP_ICON_SRC}}", getAppIconDataURI(),
		"{{ICON}}", icon,
		"{{TITLE}}", html.EscapeString(title),
		"{{MESSAGE}}", html.EscapeString(message),
		"{{HINT}}", html.EscapeString(hint),
	).Replace(oauthCallbackPageTemplate)

	w.Header().Set(model.HeaderContentType, "text/html; charset=utf-8")
	w.Header().Set(model.HeaderCacheControl, "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(page))
}
