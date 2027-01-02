import { defineConfig } from 'vitepress';

const SITE_ORIGIN = 'https://yuzhiqiang1993.github.io';
const SITE_BASE = '/antigravity-studio/';
const SITE_URL = `${SITE_ORIGIN}${SITE_BASE}`;
const OG_IMAGE = 'https://raw.githubusercontent.com/yuzhiqiang1993/antigravity-studio/main/img/en/overview-dark.png';

const SOFTWARE_JSON_LD = {
  '@context': 'https://schema.org',
  '@type': 'SoftwareApplication',
  name: 'Antigravity Studio',
  alternateName: ['Google Antigravity Studio', 'agy studio'],
  applicationCategory: 'DeveloperApplication',
  operatingSystem: 'macOS, Windows, Linux',
  url: SITE_URL,
  downloadUrl: 'https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest',
  codeRepository: 'https://github.com/yuzhiqiang1993/antigravity-studio',
  license: 'https://github.com/yuzhiqiang1993/antigravity-studio/blob/main/LICENSE',
  offers: {
    '@type': 'Offer',
    price: '0',
    priceCurrency: 'USD',
  },
  description:
    'Local BYOK gateway, Composer HUD, community themes & pixel sprites, local Account Vault, isolated browsers, and optional multi-account pool for Google Antigravity (agy) App, IDE, CLI, and VS Code.',
  sameAs: [
    'https://github.com/yuzhiqiang1993/antigravity-studio',
    'https://studio.agycockpit.com/',
    'https://github.com/yuzhiqiang1993/antigravity-themes',
    'https://yuzhiqiang1993.github.io/antigravity-themes/',
    'https://github.com/yuzhiqiang1993/homebrew-tap',
  ],
};

export default defineConfig({
  title: 'Antigravity Studio',
  base: SITE_BASE,
  cleanUrls: true,
  lastUpdated: true,

  sitemap: {
    hostname: SITE_URL,
  },

  head: [
    ['link', { rel: 'icon', type: 'image/png', href: '/antigravity-studio/logo.png' }],
    ['meta', { name: 'google-site-verification', content: 'fXEHUrKiZpLwY8c-y-NBRKi5TwvSqnRhcOMCAhCKSH4' }],
    ['meta', { name: 'keywords', content: 'Google Antigravity, agy, Antigravity Studio, BYOK, Composer HUD, Ollama, DeepSeek, OpenRouter, Claude, Antigravity Themes, MCP, local AI gateway' }],
    ['meta', { property: 'og:type', content: 'website' }],
    ['meta', { property: 'og:site_name', content: 'Antigravity Studio' }],
    ['meta', { property: 'og:image', content: OG_IMAGE }],
    ['meta', { name: 'twitter:card', content: 'summary_large_image' }],
    ['meta', { name: 'twitter:image', content: OG_IMAGE }],
    ['script', { type: 'application/ld+json' }, JSON.stringify(SOFTWARE_JSON_LD)],
  ],

  transformHead({ pageData }) {
    const rel = pageData.relativePath
      .replace(/(^|\/)index\.md$/, '$1')
      .replace(/\.md$/, '');
    const canonical = rel ? `${SITE_URL}${rel}` : SITE_URL;
    const isEn = pageData.relativePath.startsWith('en/');
    const title = pageData.title
      ? `${pageData.title} | Antigravity Studio`
      : isEn
        ? 'Antigravity Studio · Local BYOK Gateway & HUD for Google Antigravity (agy)'
        : 'Antigravity Studio · Google Antigravity (agy) 本地桌面网关与使用指南';
    const description =
      pageData.description ||
      (isEn
        ? 'Local BYOK gateway, Composer HUD, themes & sprites, Account Vault, and optional multi-account switching for Google Antigravity / agy (App, IDE, CLI, VS Code).'
        : 'Google Antigravity / agy 本地桌面网关与使用指南：BYOK 接入其他模型不丢上下文、Composer HUD 与主题精灵、账号密码本与独立浏览器、可选多账号切号与 AI 代配。');
    return [
      ['link', { rel: 'canonical', href: canonical }],
      ['meta', { property: 'og:url', content: canonical }],
      ['meta', { property: 'og:title', content: title }],
      ['meta', { property: 'og:description', content: description }],
      ['meta', { property: 'og:locale', content: isEn ? 'en_US' : 'zh_CN' }],
      ['meta', { name: 'twitter:title', content: title }],
      ['meta', { name: 'twitter:description', content: description }],
    ];
  },

  vite: {
    server: {
      fs: {
        allow: ['..'],
      },
    },
  },

  themeConfig: {
    logo: '/logo.png',
    socialLinks: [
      { icon: 'github', link: 'https://github.com/yuzhiqiang1993/antigravity-studio' },
    ],
    outline: { level: [2, 3] },
    search: { provider: 'local' },
  },

  locales: {
    root: {
      label: '简体中文',
      lang: 'zh-CN',
      description: 'Google Antigravity (agy) 本地桌面网关与使用指南：把其他模型接进原生客户端不丢上下文、Composer HUD 与主题精灵、账号密码本与独立浏览器、可选多账号切号与 AI 代配',
      themeConfig: {
        nav: [
          { text: '首页', link: '/' },
          { text: '3 分钟上手', link: '/01-getting-started' },
          { text: '按需求速查', link: '/README' },
          { text: '下载最新版', link: 'https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest' },
          { text: '更新日志', link: 'https://github.com/yuzhiqiang1993/antigravity-studio/blob/main/CHANGELOG.md' },
        ],
        sidebar: [
          { text: '按需求速查目录', link: '/README' },
          {
            text: '起步与接入',
            collapsed: false,
            items: [
              { text: '它能帮你干什么 & 3 分钟上手', link: '/01-getting-started' },
              { text: '接入四个客户端与中枢看板', link: '/02-overview-and-hosts' },
            ],
          },
          {
            text: '账号、密码本与浏览器',
            collapsed: false,
            items: [
              { text: '账号密码本与独立浏览器', link: '/12-vault-and-browsers' },
              { text: '多账号额度管理与异常处理', link: '/04-accounts-and-quotas' },
              { text: '多账号自动切号（可选）', link: '/05-account-pool-scheduling' },
            ],
          },
          {
            text: '接入其他模型与省额度',
            collapsed: false,
            items: [
              { text: '把其他模型接进原生客户端', link: '/06-models-and-byok' },
              { text: '子代理与安全审查分流', link: '/07-subagent-routing' },
            ],
          },
          {
            text: '界面增强与外观定制',
            collapsed: false,
            items: [
              { text: '输入框状态栏、优化与预测', link: '/03-composer-hud' },
              { text: '主题广场、互动精灵与实验开关', link: '/13-customize-and-themes' },
            ],
          },
          {
            text: '记录、设置与多机同步',
            collapsed: false,
            items: [
              { text: '跨端聊天记录整理与 AI 起名', link: '/08-sessions-and-ai-titles' },
              { text: '用量统计、计费与日志排障', link: '/09-usage-and-activity-logs' },
              { text: '设置、快捷键、网络与排障', link: '/10-settings-tray-and-faq' },
              { text: '换机备份与加密同步', link: '/11-backup-and-sync' },
            ],
          },
        ],
        outline: { level: [2, 3], label: '本页目录' },
        search: {
          provider: 'local',
          options: {
            translations: {
              button: { buttonText: '搜索文档', buttonAriaLabel: '搜索文档' },
              modal: {
                noResultsText: '没有找到相关内容',
                resetButtonTitle: '清除搜索条件',
                footer: { selectText: '选择', navigateText: '切换', closeText: '关闭' },
              },
            },
          },
        },
        docFooter: { prev: '上一篇', next: '下一篇' },
        lastUpdated: { text: '最后更新' },
        darkModeSwitchLabel: '外观',
        lightModeSwitchTitle: '切换到浅色模式',
        darkModeSwitchTitle: '切换到深色模式',
        sidebarMenuLabel: '目录',
        returnToTopLabel: '回到顶部',
        editLink: {
          pattern: 'https://github.com/yuzhiqiang1993/antigravity-studio/edit/main/docs/:path',
          text: '在 GitHub 上编辑此页',
        },
        footer: {
          message: '基于 MIT 协议发布 · 数据全部留在你本机，没有中转服务器',
          copyright: 'Antigravity Studio',
        },
      },
    },
    en: {
      label: 'English',
      lang: 'en-US',
      link: '/en/',
      description: 'Local desktop gateway & manual for Google Antigravity / agy (App, IDE, CLI, VS Code): BYOK models inside native Antigravity without losing context, Composer HUD, themes & sprites, Account Vault, isolated browsers, and optional multi-account switching.',
      themeConfig: {
        nav: [
          { text: 'Home', link: '/en/' },
          { text: 'Start here', link: '/en/01-getting-started' },
          { text: 'Find a chapter', link: '/en/README' },
          { text: 'Latest release', link: 'https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest' },
          { text: 'Changelog', link: 'https://github.com/yuzhiqiang1993/antigravity-studio/blob/main/CHANGELOG.md' },
        ],
        sidebar: [
          { text: 'Find a chapter', link: '/en/README' },
          {
            text: 'Start',
            collapsed: false,
            items: [
              { text: 'What it does, in 3 minutes', link: '/en/01-getting-started' },
              { text: 'Connect the four clients', link: '/en/02-overview-and-hosts' },
            ],
          },
          {
            text: 'Accounts and browsers',
            collapsed: false,
            items: [
              { text: 'A password book, and a browser per account', link: '/en/12-vault-and-browsers' },
              { text: 'What is left on each account', link: '/en/04-accounts-and-quotas' },
              { text: 'Automatic switching (optional)', link: '/en/05-account-pool-scheduling' },
            ],
          },
          {
            text: 'Other models',
            collapsed: false,
            items: [
              { text: 'Use other models in the client', link: '/en/06-models-and-byok' },
              { text: 'Route subagents and safety checks', link: '/en/07-subagent-routing' },
            ],
          },
          {
            text: 'The client itself',
            collapsed: false,
            items: [
              { text: 'Status bar, rewrite, next prompt', link: '/en/03-composer-hud' },
              { text: 'Themes, pets, experiment flags', link: '/en/13-customize-and-themes' },
            ],
          },
          {
            text: 'Records and sync',
            collapsed: false,
            items: [
              { text: 'Chats and AI titles', link: '/en/08-sessions-and-ai-titles' },
              { text: 'Usage, cost, and request logs', link: '/en/09-usage-and-activity-logs' },
              { text: 'Settings, shortcuts, network', link: '/en/10-settings-tray-and-faq' },
              { text: 'Backup and encrypted sync', link: '/en/11-backup-and-sync' },
            ],
          },
        ],
        outline: { level: [2, 3], label: 'On this page' },
        search: { provider: 'local' },
        docFooter: { prev: 'Previous', next: 'Next' },
        lastUpdated: { text: 'Last updated' },
        darkModeSwitchLabel: 'Appearance',
        lightModeSwitchTitle: 'Switch to light mode',
        darkModeSwitchTitle: 'Switch to dark mode',
        sidebarMenuLabel: 'Menu',
        returnToTopLabel: 'Back to top',
        editLink: {
          pattern: 'https://github.com/yuzhiqiang1993/antigravity-studio/edit/main/docs/:path',
          text: 'Edit this page on GitHub',
        },
        footer: {
          message: 'MIT licensed. Your data stays on this machine. There is no relay server.',
          copyright: 'Antigravity Studio',
        },
      },
    },
  },
});
