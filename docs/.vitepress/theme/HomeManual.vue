<script setup lang="ts">
import { computed, ref } from 'vue';
import { useData, withBase } from 'vitepress';
import overviewDark from '../../../img/zh/overview-dark.png';
import accountVaultImg from '../../../img/zh/account_vault.png';
import providerPresetsImg from '../../../img/zh/provider_presets.png';
import activityLogsImg from '../../../img/zh/activity_logs.png';
import { enAiPrompt, enChapterGroups, enStages, enUi } from './enHome';

type StageId = 'ai' | 'vault' | 'models' | 'hub';

interface StageItem {
  id: StageId;
  tab: string;
  headline: string;
  summary: string;
  points: string[];
  linkText: string;
  link: string;
  image?: string;
  imageAlt?: string;
  caption?: string;
}

const aiPrompt = `请帮我从零下载、安装并配置本机的 Antigravity Studio（https://github.com/yuzhiqiang1993/antigravity-studio），每一步用大白话告诉我你在做什么：
1. 检查系统和 CPU 架构，如有旧版正在运行先提醒我从托盘退出；
2. 优先用包管理器安装（macOS 有 brew 时用 brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio；Windows 有 winget 且源已收录时用 winget install --id yuzhiqiang1993.AntigravityStudio -e）；否则读取官方最新 Release 并核对 SHA-256 后安装（涉及 sudo、信任 Tap 或系统弹窗先问我，不全局关闭安全防护）；
3. 引导我在侧栏「AI 助手与指南」点「一键安装」（已装未启点「一键启用」），确认 studioctl status --json 通了之后，问我想先接客户端、配密码本与独立浏览器，还是接其他模型。
全程不要在聊天里向我要账号密码、Token 或 API Key。`;

const stages: StageItem[] = [
  {
    id: 'ai',
    tab: '丢给 AI 帮配',
    headline: '不想研究端口和参数，直接丢给 AI 搞定',
    summary:
      '支持 Antigravity、Claude Code、Codex、Cursor。装软件、接客户端、配独立浏览器和查报错都能让它带你做完。',
    points: [
      '自动识别系统架构并核对官方 SHA‑256 校验值',
      '内置 22 套场景提示词，失败日志一键点「帮我查这次」',
      '密码、2FA 密钥和 API Key 只在本机填，不进聊天框',
    ],
    linkText: '看 AI 接入说明',
    link: '/01-getting-started#让-ai-帮你接入',
  },
  {
    id: 'vault',
    tab: '密码本与浏览器',
    headline: '当本机密码本用，顺手一号配独立浏览器',
    summary:
      '邮箱、密码、实时 2FA 动态码、冷静期和备选代理统一收在「账号管理」里；每个号绑自己的隔离浏览器和代理，登录验证不串号。',
    points: [
      '复制密码或动态码 30 秒自动清剪贴板，锁屏自动上锁',
      '独立环境支持 4 种代理模式、15 个常用区域与指纹隔离',
      '申诉、验证和 18 条 Google 常用链接自动走对应浏览器',
    ],
    linkText: '看密码本与独立浏览器',
    link: '/12-vault-and-browsers',
    image: accountVaultImg,
    imageAlt: 'Antigravity Studio 账号管理与本机密码本界面：集中展示邮箱、独立浏览器代理、实时 2FA 动态码与恢复信息',
    caption: '本机加密密码本与独立浏览器入口合并在「账号管理」，实时 2FA 动态码与代理环境一目了然。',
  },
  {
    id: 'models',
    tab: '接入其他模型',
    headline: '把 DeepSeek、Claude 或 Ollama 接进原生',
    summary:
      '内置 34 个常见服务商预设和自定义入口，接好后直接出现在原生 Antigravity 下拉框里。中途换模型接着聊，上下文和工具全不丢。',
    points: [
      '支持 OpenAI、Anthropic、DeepSeek、Vertex 赠金与本地模型',
      '走外部模型扣对应服务商额度或本机算力，不动 Google 账号',
      '支持连通测试、Fast 档位实测、自动降级与压缩上限配置',
    ],
    linkText: '看外部模型接入方法',
    link: '/06-models-and-byok',
    image: providerPresetsImg,
    imageAlt: 'Antigravity Studio 添加模型服务商预设列表：支持 OpenAI、Anthropic、DeepSeek、Ollama、Vertex AI 等',
    caption: '内置 34 个服务商与本地模型预设，填好 Key 或本机地址即可直接出现在原生下拉框里。',
  },
  {
    id: 'hub',
    tab: '日志、用量与会话',
    headline: '走了哪个号、花了多少钱，本机查得明白',
    summary:
      'App、IDE、VS Code 和 CLI 四个端统一走本机 127.0.0.1:8321，没有中转服务器。调用明细、账单拆解与跨端记录全留在本机。',
    points: [
      '调用日志记录耗时分段、流式卡顿、错误来源与选号决策',
      '用量页按模型、项目、会话拆解 Token、缓存省费与套餐估值',
      '跨端会话支持全文搜索、安全清理、跨端接力与 AI 起名',
    ],
    linkText: '看用量统计与日志排障',
    link: '/09-usage-and-activity-logs',
    image: activityLogsImg,
    imageAlt: 'Antigravity Studio 本地调用日志：按会话展示客户端、实际模型、承接账号、首字与耗时',
    caption: '本地调用日志实景：每次请求走的客户端、模型、账号、首字、缓存与上下文一目了然。',
  },
];

const { lang } = useData();
const isEn = computed(() => String(lang.value || '').toLowerCase().startsWith('en'));
const stageList = computed(() => (isEn.value ? enStages : stages));
const groupList = computed(() => (isEn.value ? enChapterGroups : chapterGroups));
const promptText = computed(() => (isEn.value ? enAiPrompt : aiPrompt));

const zhUi = {
  hero: [
    { text: '把 Antigravity ' },
    { text: '用顺手', nowrap: true },
    { text: '的本地助手' },
  ],
  lead: '管账号密码本与独立浏览器、把其他模型直接接进原生且不丢上下文、查日志算用量；懒得自己配，直接丢给 AI 帮你搞定。',
  start: '3 分钟上手',
  toc: '翻看全部 13 篇目录',
  stageLabel: '核心能力演示',
  tabLabel: '切换查看核心场景',
  promptLabel: '发给 Antigravity / Claude Code / Codex / Cursor',
  copy: '复制这段话',
  copied: '已复制 ✓',
  promptFoot: '数据全部留在你本机 127.0.0.1:8321，没有中转服务器。',
  inkTitle: '先说清楚：你不一定需要很多账号',
  inkSub: '看到「调度」二字，很多人会以为手里囤了一堆号才用得上 Studio。其实多账号自动切号只是个随时能关的开关，只有一个号照样很顺手。',
  singleTitle: '手里只有一个号',
  singleBody: '直接把多账号调度关掉。你可以把 DeepSeek、Claude、GPT 或本机 Ollama 接进原生客户端用，顺手查账单、管聊天记录、给输入框挂状态栏和互动精灵。',
  multiTitle: '手头有好几个号',
  multiBody: '先把「账号管理」当本机密码本和独立浏览器用，登录、过验证、去申诉一键直达不串号；需要自动接力时，再打开账号池按策略自动切号。',
  bandAlt: 'Antigravity Studio 调度中枢深色界面：四端接入与实时请求连线',
  bandCaption: '调度中枢实时看板：左边四端客户端、中间本地网关、右边实际承接账号或外部服务商，开不开账号池都一目了然。',
  indexTitle: '按眼下要解决的事直接翻页',
  indexBefore: '全手册共 13 篇，也可以直接进',
  indexLink: '按需求速查表',
  indexAfter: '对照问题找章节。',
  closeTitle: '装好就能跑通，不用啃完所有文档',
  closeBody: '纯 Go 原生桌面应用，支持 macOS、Windows、Linux 和 10 种界面语言，所有配置与历史日志都在你本地。',
  closeCta: '从 3 分钟上手开始',
  footer: 'Antigravity Studio · MIT 协议开源 · 纯本地运行，没有中转服务器',
  github: 'GitHub 仓库 ↗',
  themes: '主题广场 ↗',
  issues: '问题反馈 ↗',
  overviewDark,
};
const ui = computed(() => (isEn.value ? enUi : zhUi));

const activeStageId = ref<StageId>('ai');
const copied = ref(false);
let copyTimer: ReturnType<typeof setTimeout> | undefined;

const activeStage = computed(
  () => stageList.value.find((item) => item.id === activeStageId.value) ?? stageList.value[0],
);

async function copyPrompt() {
  const text = promptText.value;
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const area = document.createElement('textarea');
    area.value = text;
    area.style.position = 'fixed';
    area.style.opacity = '0';
    document.body.appendChild(area);
    area.select();
    document.execCommand('copy');
    document.body.removeChild(area);
  }
  copied.value = true;
  if (copyTimer) clearTimeout(copyTimer);
  copyTimer = setTimeout(() => {
    copied.value = false;
  }, 2200);
}

interface ChapterGroup {
  name: string;
  items: { num: string; title: string; desc: string; link: string }[];
}

/* 与 config.mts 内页左侧栏 5 个分组名称逐字保持一致 */
const chapterGroups: ChapterGroup[] = [
  {
    name: '起步与接入',
    items: [
      {
        num: '01',
        title: '它能帮你干什么 & 3 分钟上手',
        desc: 'AI 一键安装与配置、三平台首次放行、分清本地端口与出站代理',
        link: '/01-getting-started',
      },
      {
        num: '02',
        title: '接入四个客户端与中枢看板',
        desc: 'App / IDE / VS Code / CLI 接入生效规则、本地 Key 冲突清理与拓扑看板',
        link: '/02-overview-and-hosts',
      },
    ],
  },
  {
    name: '账号、密码本与浏览器',
    items: [
      {
        num: '03',
        title: '账号密码本与独立浏览器',
        desc: '存密码、实时 2FA、冷静期与备选代理；一号一隔离浏览器与防串号配置',
        link: '/12-vault-and-browsers',
      },
      {
        num: '04',
        title: '多账号额度管理与异常处理',
        desc: '导入导出、双池额度、6 类红标异常处理、单号代理、禁用与重置 RT',
        link: '/04-accounts-and-quotas',
      },
      {
        num: '05',
        title: '多账号自动切号（可选）',
        desc: '单号关调度直用；多号四策略选择、智能 429 冷却与默认热切登录号',
        link: '/05-account-pool-scheduling',
      },
    ],
  },
  {
    name: '接入其他模型与省额度',
    items: [
      {
        num: '06',
        title: '把其他模型接进原生客户端',
        desc: '第三方 API、Vertex 赠金与本机 Ollama 接入，不丢上下文，调压缩上限',
        link: '/06-models-and-byok',
      },
      {
        num: '07',
        title: '子代理与安全审查分流',
        desc: '把后台调研、审查和 PolicyGuardian 分流到便宜模型，保留自动回退',
        link: '/07-subagent-routing',
      },
    ],
  },
  {
    name: '界面增强与外观定制',
    items: [
      {
        num: '08',
        title: '输入框状态栏、优化与预测',
        desc: '看路由额度与速度、一键优化提示词、下一句预测与聊天文件右键菜单',
        link: '/03-composer-hud',
      },
      {
        num: '09',
        title: '主题广场、互动精灵与实验开关',
        desc: '双模式社区主题、照片取色做主题、三形态互动精灵与 28 项实验开关',
        link: '/13-customize-and-themes',
      },
    ],
  },
  {
    name: '记录、设置与多机同步',
    items: [
      {
        num: '10',
        title: '跨端聊天记录整理与 AI 起名',
        desc: '四端会话统一搜、安全清理、弹窗看正文、跨端接力与导入工作区',
        link: '/08-sessions-and-ai-titles',
      },
      {
        num: '11',
        title: '用量统计、计费与日志排障',
        desc: 'Token 拆解、套餐估值、给中转模型配单价、测模型速度与 AI 查失败',
        link: '/09-usage-and-activity-logs',
      },
      {
        num: '12',
        title: '设置、快捷键、网络与排障',
        desc: '场景预设、全局快捷键、网络分层体检、筛可用节点与托盘轻量模式',
        link: '/10-settings-tray-and-faq',
      },
      {
        num: '13',
        title: '换机备份与加密同步',
        desc: '同步账号、密码本、全量浏览器与模型策略，支持云盘/Git/S3/WebDAV',
        link: '/11-backup-and-sync',
      },
    ],
  },
];
</script>

<template>
  <div class="ag-home">
    <!-- 1. 满宽通栏上下堆叠首屏（单主操作，不与顶栏重复） -->
    <section class="ag-hero">
      <div class="ag-container">
        <div class="ag-hero-grid">
          <h1 class="ag-hero-title">
            <template v-for="(part, i) in ui.hero" :key="i">
              <span v-if="part.nowrap" class="ag-nowrap">{{ part.text }}</span>
              <template v-else>{{ part.text }}</template>
            </template>
          </h1>
          <div class="ag-hero-meta">
            <p class="ag-hero-lead">{{ ui.lead }}</p>
            <div class="ag-hero-actions">
              <a class="ag-btn-primary" :href="withBase(isEn ? '/en/01-getting-started' : '/01-getting-started')">
                <span class="ag-nowrap">{{ ui.start }}</span>
                <span class="ag-arrow" aria-hidden="true">→</span>
              </a>
              <a class="ag-link-quiet" href="#chapters">
                <span>{{ ui.toc }}</span>
                <span aria-hidden="true">↓</span>
              </a>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 2. 宽幅交互式实景工作台 -->
    <section class="ag-stage-section" :aria-label="ui.stageLabel">
      <div class="ag-container">
        <div class="ag-stage-shell">
          <div class="ag-stage-bar" role="tablist" :aria-label="ui.tabLabel">
            <button
              v-for="item in stageList"
              :key="item.id"
              type="button"
              role="tab"
              :aria-selected="activeStageId === item.id"
              class="ag-stage-tab"
              :class="{ 'is-active': activeStageId === item.id }"
              @click="activeStageId = item.id"
            >
              {{ item.tab }}
            </button>
          </div>

          <Transition name="ag-stage-fade">
            <div :key="activeStage.id" class="ag-stage-body" role="tabpanel">
              <div class="ag-stage-copy">
                <h2 class="ag-stage-title">{{ activeStage.headline }}</h2>
                <p class="ag-stage-summary">{{ activeStage.summary }}</p>
                <ul class="ag-stage-points">
                  <li v-for="pt in activeStage.points" :key="pt">{{ pt }}</li>
                </ul>
                <a class="ag-stage-link" :href="withBase(activeStage.link)">
                  <span>{{ activeStage.linkText }}</span>
                  <span class="ag-arrow" aria-hidden="true">→</span>
                </a>
              </div>

              <div class="ag-stage-visual">
                <template v-if="activeStage.id === 'ai'">
                  <div class="ag-prompt-sheet">
                    <div class="ag-prompt-head">
                      <span class="ag-prompt-label">{{ ui.promptLabel }}</span>
                      <button
                        type="button"
                        class="ag-copy-btn"
                        :class="{ 'is-copied': copied }"
                        @click="copyPrompt"
                      >
                        {{ copied ? ui.copied : ui.copy }}
                      </button>
                    </div>
                    <pre class="ag-prompt-code"><code>{{ promptText }}</code></pre>
                    <p class="ag-prompt-foot">{{ ui.promptFoot }}</p>
                  </div>
                </template>

                <template v-else>
                  <figure class="ag-shot-frame">
                    <img
                      :src="activeStage.image"
                      :alt="activeStage.imageAlt"
                      class="ag-shot-img"
                      loading="eager"
                    />
                    <figcaption v-if="activeStage.caption" class="ag-shot-caption">
                      {{ activeStage.caption }}
                    </figcaption>
                  </figure>
                </template>
              </div>
            </div>
          </Transition>
        </div>
      </div>
    </section>

    <!-- 3. 反差暗章：上下分层强化“单号 vs 多号”对比张力 + 深色中枢实景融底 -->
    <section class="ag-ink-band">
      <div class="ag-container">
        <div class="ag-ink-header">
          <h2 class="ag-ink-title">{{ ui.inkTitle }}</h2>
          <p class="ag-ink-sub">{{ ui.inkSub }}</p>
        </div>

        <div class="ag-ink-compare">
          <div class="ag-ink-panel is-single">
            <h3 class="ag-ink-item-title">{{ ui.singleTitle }}</h3>
            <p class="ag-ink-item-desc">{{ ui.singleBody }}</p>
          </div>
          <div class="ag-ink-panel is-multi">
            <h3 class="ag-ink-item-title">{{ ui.multiTitle }}</h3>
            <p class="ag-ink-item-desc">{{ ui.multiBody }}</p>
          </div>
        </div>

        <figure class="ag-band-shot">
          <img
            :src="ui.overviewDark"
            :alt="ui.bandAlt"
            class="ag-band-img"
            loading="lazy"
          />
          <figcaption class="ag-band-caption">{{ ui.bandCaption }}</figcaption>
        </figure>
      </div>
    </section>

    <!-- 4. 瑞士通栏结构线手册目录（与内页 5 组导航逐字统一） -->
    <section id="chapters" class="ag-index-section">
      <div class="ag-container">
        <div class="ag-index-head">
          <h2 class="ag-index-title">{{ ui.indexTitle }}</h2>
          <p class="ag-index-sub">
            {{ ui.indexBefore }}<a :href="withBase(isEn ? '/en/README' : '/README')">{{ ui.indexLink }}</a>{{ ui.indexAfter }}
          </p>
        </div>

        <div class="ag-index-groups">
          <div v-for="group in groupList" :key="group.name" class="ag-index-group">
            <h3 class="ag-group-name">{{ group.name }}</h3>
            <div class="ag-group-list">
              <a
                v-for="item in group.items"
                :key="item.link"
                class="ag-index-row"
                :href="withBase(item.link)"
              >
                <span class="ag-row-num">{{ item.num }}</span>
                <span class="ag-row-title">{{ item.title }}</span>
                <span class="ag-row-desc">{{ item.desc }}</span>
                <span class="ag-row-arrow" aria-hidden="true">→</span>
              </a>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 5. 极简收尾 + 页脚 -->
    <section class="ag-closing">
      <div class="ag-container ag-closing-inner">
        <div class="ag-closing-copy">
          <h2 class="ag-closing-title">{{ ui.closeTitle }}</h2>
          <p class="ag-closing-desc">{{ ui.closeBody }}</p>
        </div>
        <a class="ag-btn-primary" :href="withBase(isEn ? '/en/01-getting-started' : '/01-getting-started')">
          <span>{{ ui.closeCta }}</span>
          <span class="ag-arrow" aria-hidden="true">→</span>
        </a>
      </div>
    </section>

    <footer class="ag-footer">
      <div class="ag-container ag-footer-inner">
        <span>{{ ui.footer }}</span>
        <div class="ag-footer-links">
          <a href="https://github.com/yuzhiqiang1993/antigravity-studio" target="_blank" rel="noopener">{{ ui.github }}</a>
          <a href="https://yuzhiqiang1993.github.io/antigravity-themes/" target="_blank" rel="noopener">{{ ui.themes }}</a>
          <a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues" target="_blank" rel="noopener">{{ ui.issues }}</a>
        </div>
      </div>
    </footer>
  </div>
</template>
