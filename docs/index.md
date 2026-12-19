---
layout: home

hero:
  name: Antigravity Studio
  text: 使用指南
  tagline: 本地多账号调度、自带 Key 和四个客户端的操作说明。
  image:
    src: /logo.png
    alt: Antigravity Studio
  actions:
    - theme: brand
      text: 开始阅读
      link: /01-getting-started
    - theme: alt
      text: 查看目录
      link: /README
    - theme: alt
      text: 下载最新版
      link: https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest

features:
  - title: 四个客户端
    details: App、IDE、VS Code 插件和 CLI。接入本地网关，支持启动代理透传与本地 Key 冲突检测。
    link: /02-overview-and-hosts
  - title: 账号池
    details: Gemini 和 Claude 分开看 5 小时、周额度，支持 Ultra 5x/20x 倍率加权和 4 种调度策略。
    link: /05-account-pool-scheduling
  - title: 自带 Key
    details: OpenAI、Anthropic、Gemini、Vertex、DeepSeek、Ollama 等。支持 GPT Fast 档位开关实测与工具调用探测。
    link: /06-models-and-byok
  - title: 输入框上的状态
    details: 看当前账号、额度、速度和上下文。子代理和 PolicyGuardian 工具安全审查都支持独立路由。
    link: /03-composer-hud
  - title: 会话和用量
    details: 四个端的会话放在一张表里。清理、改标题，按模型、项目、会话三个维度看 Token 和估算费用。
    link: /08-sessions-and-ai-titles
  - title: 网络和托盘
    details: 侧栏常驻网络状态、分层体检、可用节点筛选、出站代理，以及托盘轻量模式。
    link: /10-settings-tray-and-faq
---
