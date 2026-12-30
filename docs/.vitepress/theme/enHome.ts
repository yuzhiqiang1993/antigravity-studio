import overviewDark from '../../../img/en/overview-dark.png';
import accountVaultImg from '../../../img/en/account_vault.png';
import providerPresetsImg from '../../../img/en/provider_presets.png';
import activityLogsImg from '../../../img/en/activity_logs.png';

export const enAiPrompt = `Help me download, install, and configure Antigravity Studio on this machine (https://github.com/yuzhiqiang1993/antigravity-studio). Tell me in plain language what you are doing at each step:
1. Check the OS and CPU architecture; if an older copy is running, remind me to quit it from the tray first.
2. Prefer package managers when available (macOS with brew: brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio; Windows with winget once listed: winget install --id yuzhiqiang1993.AntigravityStudio -e). Otherwise read the latest GitHub Release, verify the SHA-256, and install. Ask me before sudo, trusting a tap, or any system prompt. Do not turn off security protection for the whole machine.
3. Point me at AI Setup & Guide in the sidebar and One-Click Install (One-Click Enable if it is installed but off). After studioctl status --json succeeds, ask whether I want to connect a client, set up the password book and browsers, or add another model.
Never ask me for an account password, token, or API key in the chat.`;

export const enStages = [
  {
    id: 'ai' as const,
    tab: 'Let an assistant do it',
    headline: 'Skip the ports. Hand the setup to an assistant.',
    summary:
      'Works with Antigravity, Claude Code, Codex, and Cursor. Installing, connecting a client, isolating a browser, and reading a failure can all be walked through.',
    points: [
      'It checks the CPU and the published SHA-256 before installing',
      '22 ready-made prompts, and a failed log row can be sent on as “Help me investigate this”',
      'Passwords, 2FA secrets, and API keys stay in Studio, not in the chat',
    ],
    linkText: 'How the assistant setup works',
    link: '/en/01-getting-started#let-an-assistant-set-it-up',
  },
  {
    id: 'vault' as const,
    tab: 'Passwords & browsers',
    headline: 'A password book, and a browser that does not mix accounts',
    summary:
      'Email, password, a live 2FA code, a cooldown, and spare proxies sit under Account management. Each account can keep its own browser profile and proxy.',
    points: [
      'A copied password or code is cleared from the clipboard after 30 seconds. The book locks when the screen does',
      'A profile can follow the system, reuse a proxy, or use its own, with a region preset and an isolated fingerprint',
      'Appeals, verification, and the Google shortcuts open in that account’s browser',
    ],
    linkText: 'Password book and browsers',
    link: '/en/12-vault-and-browsers',
    image: accountVaultImg,
    imageAlt: 'Account management in Antigravity Studio, with emails, browser proxies, and live 2FA codes',
    caption: 'The password book and browser profiles live under Account management. The 2FA code and the proxy are on the same row.',
  },
  {
    id: 'models' as const,
    tab: 'Other models',
    headline: 'DeepSeek, Claude, or Ollama, inside the client you already use',
    summary:
      'Built-in presets plus a custom endpoint. Once a model is on, it shows up in Antigravity’s model list. Switch mid-chat and the conversation and tools stay.',
    points: [
      'OpenAI, Anthropic, DeepSeek, Vertex credit, and a model running on this machine',
      'Those requests spend that provider’s quota, or local compute. They do not touch the Google account',
      'A connectivity check, a real Fast-tier check, automatic fallback, and a compression limit',
    ],
    linkText: 'Add a model',
    link: '/en/06-models-and-byok',
    image: providerPresetsImg,
    imageAlt: 'The provider preset list in Antigravity Studio, including OpenAI, Anthropic, DeepSeek, Ollama, and Vertex AI',
    caption: 'Pick a preset, add a key or a local address, and the model shows up in the native list.',
  },
  {
    id: 'hub' as const,
    tab: 'Logs and usage',
    headline: 'Which account answered, and what it cost, on this machine',
    summary:
      'App, IDE, VS Code, and CLI all talk to 127.0.0.1:8321. There is no relay. The request log, the cost breakdown, and the chats stay local.',
    points: [
      'Each row keeps the timing, stream stalls, the error source, and why that account was chosen',
      'Usage splits tokens, cache savings, and a plan estimate by model, project, and chat',
      'Search chats from all four clients, clean them up, hand one off, or let AI draft a title',
    ],
    linkText: 'Usage and the request log',
    link: '/en/09-usage-and-activity-logs',
    image: activityLogsImg,
    imageAlt: 'The local activity log, with client, model, account, time to first token, and duration',
    caption: 'The activity log: client, model, account, first token, cache, and context for each request.',
  },
];

export const enChapterGroups = [
  {
    name: 'Start',
    items: [
      {
        num: '01',
        title: 'What it does, in about 3 minutes',
        desc: 'Let an assistant install it, get past the first OS warning, and separate the local port from your proxy',
        link: '/en/01-getting-started',
      },
      {
        num: '02',
        title: 'Connect the four clients',
        desc: 'App, IDE, VS Code, and CLI, including the local Gemini key that bypasses Studio',
        link: '/en/02-overview-and-hosts',
      },
    ],
  },
  {
    name: 'Accounts and browsers',
    items: [
      {
        num: '03',
        title: 'A password book, and a browser per account',
        desc: 'Passwords, a live 2FA code, a cooldown, and one isolated browser per account',
        link: '/en/12-vault-and-browsers',
      },
      {
        num: '04',
        title: 'What is left on each account',
        desc: 'Import, the Gemini and Claude pools, six red states, a per-account proxy, disable, and reset the refresh token',
        link: '/en/04-accounts-and-quotas',
      },
      {
        num: '05',
        title: 'Automatic switching, if you want it',
        desc: 'Leave it off for one account. With more, pick Failover, Reset First, Sticky Session, or Round Robin',
        link: '/en/05-account-pool-scheduling',
      },
    ],
  },
  {
    name: 'Other models',
    items: [
      {
        num: '06',
        title: 'Other models in the client you already use',
        desc: 'A third-party API, Vertex credit, or local Ollama, without losing the chat',
        link: '/en/06-models-and-byok',
      },
      {
        num: '07',
        title: 'Send background work to a cheaper model',
        desc: 'Research, review, and PolicyGuardian can leave the expensive model, with a fallback if the cheap one fails',
        link: '/en/07-subagent-routing',
      },
    ],
  },
  {
    name: 'The client itself',
    items: [
      {
        num: '08',
        title: 'The status bar, rewrite, and the next prompt',
        desc: 'Quota and speed above the composer, a rewrite button, a next-prompt guess, and a file menu',
        link: '/en/03-composer-hud',
      },
      {
        num: '09',
        title: 'Themes, a pet, and experiment flags',
        desc: 'Community themes, a palette from your own photo, a pet, and 28 experiment flags',
        link: '/en/13-customize-and-themes',
      },
    ],
  },
  {
    name: 'Records and sync',
    items: [
      {
        num: '10',
        title: 'Chats from all four clients, and AI titles',
        desc: 'Search, delete safely, read a chat in a dialog, hand it to another client, or import a workspace',
        link: '/en/08-sessions-and-ai-titles',
      },
      {
        num: '11',
        title: 'What it cost, and why a request failed',
        desc: 'Token split, a plan estimate, a price for an unlisted model, speed, and an assistant that reads the failure',
        link: '/en/09-usage-and-activity-logs',
      },
      {
        num: '12',
        title: 'Settings, shortcuts, the network, and fixes',
        desc: 'Presets, global shortcuts, a layered network check, node screening, and lightweight mode',
        link: '/en/10-settings-tray-and-faq',
      },
      {
        num: '13',
        title: 'Moving to another machine',
        desc: 'Accounts, the password book, browser profiles, and model routes, via a cloud folder, Git, S3, or WebDAV',
        link: '/en/11-backup-and-sync',
      },
    ],
  },
];

export const enUi = {
  hero: [
    { text: 'A local app that makes Antigravity ' },
    { text: 'easier to live with', nowrap: true },
  ],
  lead: 'A password book and a separate browser per account. Other models in the native client, without losing the chat. Logs and a cost estimate on this machine. Or hand the whole setup to an assistant.',
  start: 'Start here',
  toc: 'All 13 chapters',
  stageLabel: 'What it actually does',
  tabLabel: 'Switch example',
  promptLabel: 'Paste into Antigravity / Claude Code / Codex / Cursor',
  copy: 'Copy this',
  copied: 'Copied',
  promptFoot: 'It only listens on 127.0.0.1:8321. There is no relay server.',
  inkTitle: 'You do not need a pile of accounts',
  inkSub: '“Scheduling” sounds like a tool for people hoarding logins. Automatic switching is a switch. One account is a normal way to use Studio.',
  singleTitle: 'One account',
  singleBody: 'Turn the pool off. You can still put DeepSeek, Claude, GPT, or a local Ollama model in the native client, check the bill, manage chats, and keep the status bar and the pet.',
  multiTitle: 'Several accounts',
  multiBody: 'Use Account management as the password book and the browser launcher first. Sign-in, verification, and appeals open in the right profile. Turn the pool on only when you want the next request to move by itself.',
  bandAlt: 'Gateway Hub in dark mode, with the four clients connected to the local gateway',
  bandCaption: 'Gateway Hub: clients on the left, the local gateway in the middle, the account or provider that actually answered on the right. The pool can be on or off.',
  indexTitle: 'Open the chapter for the thing you are stuck on',
  indexBefore: 'Thirteen chapters. Or use the ',
  indexLink: 'chapter finder',
  indexAfter: ' and match the question instead of the table of contents.',
  closeTitle: 'You can stop reading once the one thing you needed works',
  closeBody: 'A native desktop app for macOS, Windows, and Linux, with 10 interface languages. Settings and logs stay on this machine.',
  closeCta: 'Start with the 3-minute setup',
  footer: 'Antigravity Studio · MIT · local only, no relay server',
  github: 'GitHub',
  themes: 'Theme gallery',
  issues: 'Issues',
  overviewDark,
};
