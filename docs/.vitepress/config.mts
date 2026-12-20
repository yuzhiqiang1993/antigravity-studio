import { defineConfig } from 'vitepress';

export default defineConfig({
  lang: 'zh-CN',
  title: 'Antigravity Studio',
  description: '面向 Antigravity 四端客户端的桌面端多账号调度与模型代理使用指南',
  base: '/antigravity-studio/',
  cleanUrls: true,
  lastUpdated: true,

  head: [
    ['link', { rel: 'icon', type: 'image/png', href: '/antigravity-studio/logo.png' }],
  ],

  vite: {
    server: {
      fs: {
        allow: ['..'],
      },
    },
  },

  themeConfig: {
    logo: '/logo.png',

    nav: [
      { text: '首页', link: '/' },
      { text: '快速上手', link: '/01-getting-started' },
      { text: '全书目录', link: '/README' },
      { text: '下载安装包', link: 'https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest' },
      { text: '更新日志', link: 'https://github.com/yuzhiqiang1993/antigravity-studio/blob/main/CHANGELOG.md' },
    ],

    sidebar: [
      {
        text: '全书封面与阅读路线',
        link: '/README',
      },
      {
        text: '第一卷 · 起步与总控',
        collapsed: false,
        items: [
          { text: '第 1 章：安装与 3 分钟上手', link: '/01-getting-started' },
          { text: '第 2 章：中枢与四端接入', link: '/02-overview-and-hosts' },
          { text: '第 3 章：客户端界面增强 (Composer HUD)', link: '/03-composer-hud' },
        ],
      },
      {
        text: '第二卷 · 账号与调度池',
        collapsed: false,
        items: [
          { text: '第 4 章：多账号管理与额度诊断', link: '/04-accounts-and-quotas' },
          { text: '第 5 章：账号池自动调度与切号', link: '/05-account-pool-scheduling' },
        ],
      },
      {
        text: '第三卷 · 模型与子代理',
        collapsed: false,
        items: [
          { text: '第 6 章：模型管理与自带 Key (BYOK)', link: '/06-models-and-byok' },
          { text: '第 7 章：子代理与安全审查路由', link: '/07-subagent-routing' },
        ],
      },
      {
        text: '第四卷 · 会话与观测',
        collapsed: false,
        items: [
          { text: '第 8 章：跨端会话整理与 AI 起名', link: '/08-sessions-and-ai-titles' },
          { text: '第 9 章：用量统计、自定义计费与日志排障', link: '/09-usage-and-activity-logs' },
        ],
      },
      {
        text: '第五卷 · 配置、备份与排障',
        collapsed: false,
        items: [
          { text: '第 10 章：系统设置、网络代理、托盘与高频排障', link: '/10-settings-tray-and-faq' },
          { text: '第 11 章：多机备份与加密同步', link: '/11-backup-and-sync' },
        ],
      },
    ],

    outline: {
      level: [2, 3],
      label: '本页目录',
    },

    search: {
      provider: 'local',
      options: {
        translations: {
          button: {
            buttonText: '搜索文档',
            buttonAriaLabel: '搜索文档',
          },
          modal: {
            noResultsText: '没有找到相关内容',
            resetButtonTitle: '清除搜索条件',
            footer: {
              selectText: '选择',
              navigateText: '切换',
              closeText: '关闭',
            },
          },
        },
      },
    },

    docFooter: {
      prev: '上一章',
      next: '下一章',
    },

    lastUpdated: {
      text: '最后更新',
    },

    darkModeSwitchLabel: '外观',
    lightModeSwitchTitle: '切换到浅色模式',
    darkModeSwitchTitle: '切换到深色模式',
    sidebarMenuLabel: '目录',
    returnToTopLabel: '回到顶部',

    socialLinks: [
      { icon: 'github', link: 'https://github.com/yuzhiqiang1993/antigravity-studio' },
    ],

    editLink: {
      pattern: 'https://github.com/yuzhiqiang1993/antigravity-studio/edit/main/docs/:path',
      text: '在 GitHub 上编辑此页',
    },

    footer: {
      message: '基于 MITNC-1.0 (MIT + NO CLAUDE) 协议发布 · 纯本地运行，无遥测',
      copyright: 'Antigravity Studio',
    },
  },
});
