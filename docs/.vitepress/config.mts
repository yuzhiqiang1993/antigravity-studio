import { defineConfig } from 'vitepress';

export default defineConfig({
  lang: 'zh-CN',
  title: 'Antigravity Studio',
  description: 'Antigravity 本地助手使用指南：账号密码本与独立浏览器、接入其他模型不丢上下文、多账号管理、用量日志与 AI 代配',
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
      { text: '3 分钟上手', link: '/01-getting-started' },
      { text: '按需求速查', link: '/README' },
      { text: '下载最新版', link: 'https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest' },
      { text: '更新日志', link: 'https://github.com/yuzhiqiang1993/antigravity-studio/blob/main/CHANGELOG.md' },
    ],

    sidebar: [
      {
        text: '按需求速查目录',
        link: '/README',
      },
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
      prev: '上一篇',
      next: '下一篇',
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
      message: '基于 MIT 协议发布 · 数据全部留在你本机，没有中转服务器',
      copyright: 'Antigravity Studio',
    },
  },
});
