<script setup lang="ts">
import { computed, ref } from 'vue';
import { useData, withBase } from 'vitepress';
import { enChapters, enDirUi, enGroupTabs, enQuickTasks } from './enDirectory';

interface TaskShortcut {
  question: string;
  chapter: string;
  group: string;
  link: string;
  keywords: string;
}

interface ChapterEntry {
  num: string;
  title: string;
  summary: string;
  group: string;
  link: string;
  keywords: string;
}

const groupTabs = [
  '全部',
  '起步与接入',
  '账号、密码本与浏览器',
  '接入其他模型与省额度',
  '界面增强与外观定制',
  '记录、设置与多机同步',
] as const;

const { lang } = useData();
const isEn = computed(() => String(lang.value || '').toLowerCase().startsWith('en'));
const allLabel = computed(() => (isEn.value ? 'All' : '全部'));
const tabs = computed(() => (isEn.value ? enGroupTabs : groupTabs));
const taskSource = computed(() => (isEn.value ? enQuickTasks : quickTasks));
const chapterSource = computed(() => (isEn.value ? enChapters : chapters));

const zhDirUi = {
  title: '按需求速查',
  sub: '直接输关键词筛问题，或者按模块点选，不用从头往后翻。账号、密码本和日志都在你本机，没有中转服务器。',
  start: '从 3 分钟上手开始',
  searchPlaceholder: '搜你想解决的问题，例如：密码本、Ollama、429、快捷键、换电脑…',
  searchLabel: '按关键词筛选手册章节',
  clear: '清空筛选',
  tabsLabel: '按主题模块筛选',
  empty: '没有直接匹配的章节，换个短词试试（如「代理」「模型」「日志」），或按顶栏 ⌘K 搜全文。',
  showAll: '恢复显示全部 13 篇',
  tasksTitle: '遇到什么问题，直接点对应这篇',
  tasksCount: (n: number) => `${n} 条直达`,
  chaptersTitle: '全部章节一览',
  chaptersCount: (n: number) => `${n} / 13 篇`,
  footer: 'Antigravity Studio · MIT 协议开源 · 纯本地运行，没有中转服务器',
  home: '返回首页',
  github: 'GitHub 仓库 ↗',
  issues: '问题反馈 ↗',
};
const ui = computed(() => (isEn.value ? enDirUi : zhDirUi));

const activeGroup = ref<string>(isEn.value ? 'All' : '全部');
const query = ref('');

const quickTasks: TaskShortcut[] = [
  {
    question: '刚装上懒得自己研究，想直接丢给 AI 帮我装好配好',
    chapter: '01 · 它能帮你干什么 & 3 分钟上手',
    group: '起步与接入',
    link: '/01-getting-started#让-ai-帮你接入',
    keywords: 'ai 助手 一键安装 studioctl mcp 配置 小白 提示词',
  },
  {
    question: '客户端点了接入，为什么请求还是直连官方？CLI 怎么启动？',
    chapter: '02 · 接入四个客户端与中枢看板',
    group: '起步与接入',
    link: '/02-overview-and-hosts',
    keywords: 'app ide vscode cli agy-studio 重启 端口 gemini key 冲突 黄色横幅',
  },
  {
    question: '当本机账号密码本存 2FA，给每个号配一个独立浏览器防串号',
    chapter: '03 · 账号密码本与独立浏览器',
    group: '账号、密码本与浏览器',
    link: '/12-vault-and-browsers',
    keywords: '密码本 2fa totp 验证码 冷静期 独立浏览器 指纹 代理 串号 备选代理',
  },
  {
    question: '看每个号还剩多少额度，或者卡片冒出红色异常标签怎么修',
    chapter: '04 · 多账号额度管理与异常处理',
    group: '账号、密码本与浏览器',
    link: '/04-accounts-and-quotas',
    keywords: '额度 封禁 申诉 验证 地区不支持 重置 rt 禁用 唤醒 tos 重置券 导入导出',
  },
  {
    question: '只有一个号不想自动切号，或者号多时想撞 429 自动换下一个号',
    chapter: '05 · 多账号自动切号（可选）',
    group: '账号、密码本与浏览器',
    link: '/05-account-pool-scheduling',
    keywords: '账号池 调度 策略 故障转移 重置优先 粘性会话 负载均衡 429 冷却 切号 热切',
  },
  {
    question: '把 DeepSeek、Claude、GPT、Vertex 或 Ollama 接进原生且不丢上下文',
    chapter: '06 · 把其他模型接进原生客户端',
    group: '接入其他模型与省额度',
    link: '/06-models-and-byok',
    keywords: 'byok 第三方 模型 deepseek claude gpt openai anthropic vertex ollama lm studio vllm fast 压缩上限',
  },
  {
    question: '后台子代理和 PolicyGuardian 安全审查老烧主力模型，想分流省额度',
    chapter: '07 · 子代理与安全审查分流',
    group: '接入其他模型与省额度',
    link: '/07-subagent-routing',
    keywords: '子代理 subagent policyguardian 安全审查 分流 typename 调研 审查',
  },
  {
    question: '在输入框上方看当前账号额度、速度，用提示词优化、下一句预测或文件右键菜单',
    chapter: '08 · 输入框状态栏、优化与预测',
    group: '界面增强与外观定制',
    link: '/03-composer-hud',
    keywords: 'hud 状态栏 输入框 提示词优化 下一句预测 左侧额度卡片 聊天文件 右键菜单 调试端口',
  },
  {
    question: '换社区双模式主题、用自己的图做主题、养互动精灵，或开原生中文 / Computer Use',
    chapter: '09 · 主题广场、互动精灵与实验开关',
    group: '界面增强与外观定制',
    link: '/13-customize-and-themes',
    keywords: '主题 广场 精灵 宠物 章鱼 配色 实验开关 原生中文 多语言 computer use 跨对话记忆',
  },
  {
    question: '四个端的聊天记录堆太乱，想清理、弹窗看消息、AI 起名、跨端接力或导入工作区',
    chapter: '10 · 跨端聊天记录整理与 AI 起名',
    group: '记录、设置与多机同步',
    link: '/08-sessions-and-ai-titles',
    keywords: '会话 聊天记录 清理 浅交互 ai 起名 标题 跨端接力 handoff code-workspace 迁移',
  },
  {
    question: '算每天烧了多少 Token 和钱、给中转模型配单价、测模型速度或查失败原因',
    chapter: '11 · 用量统计、计费与日志排障',
    group: '记录、设置与多机同步',
    link: '/09-usage-and-activity-logs',
    keywords: '用量 账单 token 缓存 套餐估值 折算 计费 单价 日志 速度 p50 帮我查这次 报错',
  },
  {
    question: '设全局快捷键、跑网络体检筛可用节点、开托盘轻量模式或按报错症状查原因',
    chapter: '12 · 设置、快捷键、网络与排障',
    group: '记录、设置与多机同步',
    link: '/10-settings-tray-and-faq',
    keywords: '设置 快捷键 场景预设 侧栏 网络体检 节点筛选 代理 8321 端口 托盘 轻量模式 开发者模式 排障 faq windows 闪烁 偏色 游戏加加 gamepp rtss d3d11',
  },
  {
    question: '换电脑或在公司/家里同步账号、密码本、全量浏览器与模型配置',
    chapter: '13 · 换机备份与加密同步',
    group: '记录、设置与多机同步',
    link: '/11-backup-and-sync',
    keywords: '备份 同步 换电脑 icloud onedrive github gitee s3 webdav nas 401 加密 agysync 回滚',
  },
];

const chapters: ChapterEntry[] = [
  {
    num: '01',
    title: '它能帮你干什么 & 3 分钟上手',
    summary: '用大白话讲清 Studio 能省哪些事；怎么直接丢给 AI 装好配好；三平台安装放行与三个易混概念。',
    group: '起步与接入',
    link: '/01-getting-started',
    keywords: 'ai 安装 放行 端口 代理 概念 入门 上手',
  },
  {
    num: '02',
    title: '接入四个客户端与中枢看板',
    summary: 'App / IDE / VS Code / CLI 接入生效逻辑、启动前目录预检、本地 Gemini Key 冲突清理与实时拓扑。',
    group: '起步与接入',
    link: '/02-overview-and-hosts',
    keywords: 'app ide vscode cli agy-studio 拓扑 预检 冲突',
  },
  {
    num: '03',
    title: '账号密码本与独立浏览器',
    summary: '在「账号管理」存密码、2FA 动态码、冷静期与备选代理；一号一隔离浏览器、4 种代理与指纹隔离。',
    group: '账号、密码本与浏览器',
    link: '/12-vault-and-browsers',
    keywords: '密码本 2fa 冷静期 独立浏览器 指纹 区域 代理',
  },
  {
    num: '04',
    title: '多账号额度管理与异常处理',
    summary: 'OAuth 与批量导入导出、Gemini / Claude 双池额度、6 类红标异常修复、单号代理、禁用、重置 RT 与重置券。',
    group: '账号、密码本与浏览器',
    link: '/04-accounts-and-quotas',
    keywords: '账号 额度 异常 封禁 申诉 验证 禁用 重置 rt 唤醒 tos',
  },
  {
    num: '05',
    title: '多账号自动切号（可选）',
    summary: '单号用户关调度直用；多号四策略对比、智能 429 冷却、圈选池成员，以及默认热切登录账号。',
    group: '账号、密码本与浏览器',
    link: '/05-account-pool-scheduling',
    keywords: '调度 账号池 故障转移 重置优先 粘性会话 负载均衡 429 热切',
  },
  {
    num: '06',
    title: '把其他模型接进原生客户端',
    summary: '34 个服务商与本地模型预设、Vertex 服务账号赠金、原地换模型不丢上下文、Fast 实测与自动压缩上限。',
    group: '接入其他模型与省额度',
    link: '/06-models-and-byok',
    keywords: 'byok 模型 deepseek openai anthropic vertex ollama fast 压缩上限',
  },
  {
    num: '07',
    title: '子代理与安全审查分流',
    summary: '把调研、审查、网页交互等子代理和 PolicyGuardian 安全审查分流到便宜模型，保留官方自动回退。',
    group: '接入其他模型与省额度',
    link: '/07-subagent-routing',
    keywords: '子代理 安全审查 policyguardian 路由 分流 typename',
  },
  {
    num: '08',
    title: '输入框状态栏、优化与预测',
    summary: '给 App / IDE / VS Code 挂状态栏看路由、额度、速度与上下文；一键优化提示词、下一句预测与文件右键菜单。',
    group: '界面增强与外观定制',
    link: '/03-composer-hud',
    keywords: 'hud 状态栏 优化提示词 下一句预测 左侧额度卡片 文件菜单',
  },
  {
    num: '09',
    title: '主题广场、互动精灵与实验开关',
    summary: '社区双模式主题、用自己的图片取色做主题、三形态互动精灵成长与 4 组 28 项 App 实验开关。',
    group: '界面增强与外观定制',
    link: '/13-customize-and-themes',
    keywords: '主题 广场 工坊 精灵 配色 实验开关 原生中文 computer use',
  },
  {
    num: '10',
    title: '跨端聊天记录整理与 AI 起名',
    summary: '四端会话统一搜、安全清理旧对话、弹窗直看对话正文、跨端接力续聊、导入工作区与 AI 起名。',
    group: '记录、设置与多机同步',
    link: '/08-sessions-and-ai-titles',
    keywords: '会话 清理 起名 标题 接力 handoff 工作区',
  },
  {
    num: '11',
    title: '用量统计、计费与日志排障',
    summary: '按模型/项目/会话拆解费用与缓存省费、套餐满额估值、自定义模型单价、测模型速度与 AI 查失败日志。',
    group: '记录、设置与多机同步',
    link: '/09-usage-and-activity-logs',
    keywords: '用量 费用 套餐估值 计费 日志 速度 选号决策 排障',
  },
  {
    num: '12',
    title: '设置、快捷键、网络与排障',
    summary: '设置 6 大分区、三套快速场景、全局快捷键、自定义侧栏、网络体检、可用节点筛选、托盘轻量模式与排障表。',
    group: '记录、设置与多机同步',
    link: '/10-settings-tray-and-faq',
    keywords: '设置 快捷键 场景预设 侧栏 网络体检 节点筛选 托盘 轻量模式 排障',
  },
  {
    num: '13',
    title: '换机备份与加密同步',
    summary: '同步账号、密码本、全量浏览器与模型策略；支持本地同步盘、Git 私有仓、S3、WebDAV 与离线 .agysync。',
    group: '记录、设置与多机同步',
    link: '/11-backup-and-sync',
    keywords: '备份 同步 加密 icloud github gitee s3 webdav agysync 回滚',
  },
];

function matchText(haystack: string, rawQuery: string) {
  const tokens = rawQuery
    .trim()
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean);
  if (!tokens.length) return true;
  const lower = haystack.toLowerCase();
  return tokens.every((t) => lower.includes(t));
}

const filteredTasks = computed(() =>
  taskSource.value.filter((item) => {
    if (activeGroup.value !== allLabel.value && item.group !== activeGroup.value) return false;
    return matchText(`${item.question} ${item.chapter} ${item.group} ${item.keywords}`, query.value);
  }),
);

const filteredChapters = computed(() =>
  chapterSource.value.filter((item) => {
    if (activeGroup.value !== allLabel.value && item.group !== activeGroup.value) return false;
    return matchText(`${item.num} ${item.title} ${item.summary} ${item.group} ${item.keywords}`, query.value);
  }),
);

const hasFilter = computed(() => activeGroup.value !== allLabel.value || query.value.trim().length > 0);

function resetFilters() {
  activeGroup.value = allLabel.value;
  query.value = '';
}
</script>

<template>
  <div class="ag-dir">
    <section class="ag-dir-head">
      <div class="ag-container">
        <div class="ag-dir-head-row">
          <div>
            <h1 class="ag-dir-title">{{ ui.title }}</h1>
            <p class="ag-dir-sub">{{ ui.sub }}</p>
          </div>
          <a class="ag-btn-primary" :href="withBase(isEn ? '/en/01-getting-started' : '/01-getting-started')">
            <span class="ag-nowrap">{{ ui.start }}</span>
            <span class="ag-arrow" aria-hidden="true">→</span>
          </a>
        </div>

        <div class="ag-dir-controls">
          <div class="ag-dir-search-wrap">
            <input
              v-model="query"
              type="search"
              class="ag-dir-search"
              :placeholder="ui.searchPlaceholder"
              :aria-label="ui.searchLabel"
            />
            <button
              v-if="hasFilter"
              type="button"
              class="ag-dir-reset"
              @click="resetFilters"
            >
              {{ ui.clear }}
            </button>
          </div>

          <div class="ag-dir-tabs" role="tablist" :aria-label="ui.tabsLabel">
            <button
              v-for="tab in tabs"
              :key="tab"
              type="button"
              role="tab"
              :aria-selected="activeGroup === tab"
              class="ag-dir-tab"
              :class="{ 'is-active': activeGroup === tab }"
              @click="activeGroup = tab"
            >
              {{ tab }}
            </button>
          </div>
        </div>
      </div>
    </section>

    <section class="ag-dir-body">
      <div class="ag-container">
        <div v-if="filteredTasks.length === 0 && filteredChapters.length === 0" class="ag-dir-empty">
          <p>{{ ui.empty }}</p>
          <button type="button" class="ag-dir-reset-btn" @click="resetFilters">{{ ui.showAll }}</button>
        </div>

        <template v-else>
          <div class="ag-dir-block">
            <div class="ag-dir-block-head">
              <h2>{{ ui.tasksTitle }}</h2>
              <span class="ag-dir-count">{{ ui.tasksCount(filteredTasks.length) }}</span>
            </div>

            <div class="ag-task-list">
              <a
                v-for="task in filteredTasks"
                :key="task.link"
                class="ag-task-row"
                :href="withBase(task.link)"
              >
                <span class="ag-task-q">{{ task.question }}</span>
                <span class="ag-task-target">{{ task.chapter }}</span>
                <span class="ag-row-arrow" aria-hidden="true">→</span>
              </a>
            </div>
          </div>

          <div class="ag-dir-block ag-dir-chapters">
            <div class="ag-dir-block-head">
              <h2>{{ ui.chaptersTitle }}</h2>
              <span class="ag-dir-count">{{ ui.chaptersCount(filteredChapters.length) }}</span>
            </div>

            <div class="ag-chapter-list">
              <a
                v-for="ch in filteredChapters"
                :key="ch.link"
                class="ag-chapter-row"
                :href="withBase(ch.link)"
              >
                <span class="ag-row-num">{{ ch.num }}</span>
                <div class="ag-chapter-main">
                  <span class="ag-chapter-title">{{ ch.title }}</span>
                  <span class="ag-chapter-group">{{ ch.group }}</span>
                </div>
                <span class="ag-chapter-summary">{{ ch.summary }}</span>
                <span class="ag-row-arrow" aria-hidden="true">→</span>
              </a>
            </div>
          </div>
        </template>
      </div>
    </section>

    <footer class="ag-footer">
      <div class="ag-container ag-footer-inner">
        <span>{{ ui.footer }}</span>
        <div class="ag-footer-links">
          <a :href="withBase(isEn ? '/en/' : '/')">{{ ui.home }}</a>
          <a href="https://github.com/yuzhiqiang1993/antigravity-studio" target="_blank" rel="noopener">{{ ui.github }}</a>
          <a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues" target="_blank" rel="noopener">{{ ui.issues }}</a>
        </div>
      </div>
    </footer>
  </div>
</template>
