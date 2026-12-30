import assert from 'node:assert/strict';
import { test } from 'bun:test';
import { createFakeDOMSandbox } from './composer-hud-harness.mjs';

test('章鱼随当前会话起止巡游、立即休眠，切换主题或卸载时清理动画', async () => {
  const conv = '11111111-1111-4111-8111-111111111111';
  const env = createFakeDOMSandbox({ cascadeId: conv });
  const lane = () => env.document.querySelector('.agy-studio-octo');
  const pose = () => lane()?.getAttribute('data-pose');
  const caption = () => lane()?.querySelector('.agy-studio-octo-caption-text')?.textContent;
  const captionSub = () => lane()?.querySelector('.agy-studio-octo-caption-sub')?.textContent;
  const captionHidden = () => Boolean(lane()?.querySelector('.agy-studio-octo-caption')?.hidden);
  const minis = () => lane()?.querySelectorAll('.agy-studio-octo-mini')?.length ?? 0;
  const trips = [];
  const create = env.document.createElement;
  env.document.createElement = (tag) => {
    const node = create(tag);
    node.animate = (frames, options) => {
      const animation = {
        frames, options, playState: 'running', playbackRate: 1,
        play() { this.playState = 'running'; }, pause() { this.playState = 'paused'; },
        cancel() { this.playState = 'idle'; }, updatePlaybackRate(rate) { this.playbackRate = rate; },
      };
      trips.push(animation);
      return animation;
    };
    return node;
  };
  let ts = 1000;
  const send = (status, action_kind = '', id = conv, subagents = { active_count: 0 }, extraPerf = {}) => {
    const sub = typeof subagents === 'number' ? { active_count: subagents } : subagents;
    env.window.__studioOnMetricsUpdate({ conversation_id: id, updated_at: ++ts, source_kind: 'gateway',
      performance: { status, action_kind, ...extraPerf }, subagents: sub });
    env.flushRAF();
  };
  const reply = async (call, mode, reduce_motion = false) => {
    env.window.__studioOnBridgeReply(call.reqId, { conversation_id: conv, source_kind: 'gateway',
      updated_at: ++ts, octopus_mode: mode, reduce_motion, performance: { status: 'ok' } });
    await Promise.resolve();
    env.flushRAF();
  };
  const refresh = () => {
    env.window.__studioOnMetricsUpdate({ request_refresh: true });
    return env.bridgeCalls.at(-1);
  };
  try {
    const initial = env.bridgeCalls[0];
    send('streaming', 'thinking');
    assert.equal(lane(), null);
    await reply(initial, 'light');
    assert.equal(pose(), 'think', '较早的定向请求只补充主题，不覆盖新的会话推送');
    assert.equal(lane().getAttribute('aria-hidden'), 'true');
    const trip = trips.at(-1);
    assert.equal(trip.playState, 'running', '思考时应慢速踱步，不僵在原地');
    const originalLane = lane();
    const initialPos = [lane().style.left, lane().style.top, lane().style.width];
    const perf = env.topHud().querySelector('.agy-studio-hud-perf-pop');
    const topInner = env.topHud().querySelector('.agy-studio-hud-top-inner');
    topInner.getBoundingClientRect = () => ({ left: 120, right: 840, top: 590, bottom: 636, width: 720, height: 46 });
    env.topHud().querySelector('.agy-studio-hud-top-trigger').click();
    assert.ok(perf.classList.contains('is-open'));
    assert.equal(perf.parentNode, env.document.body, '顶栏弹窗提升到 body 顶层以稳盖精灵');
    assert.equal(perf.classList.contains('is-top-portal'), true);
    assert.equal(lane(), originalLane);
    assert.equal(lane().hidden, false);
    assert.deepEqual([lane().style.left, lane().style.top, lane().style.width], initialPos, '打开弹窗时精灵原地不动，由弹窗自然遮挡');
    assert.equal(trip.playState, 'running');
    const subPop = env.topHud().querySelector('.agy-studio-hud-subagent-pop');
    env.topHud().querySelector('.agy-studio-hud-subagent-trigger').click();
    env.triggerResizeFor(env.card);
    assert.ok(subPop.classList.contains('is-open'));
    assert.equal(subPop.parentNode, env.document.body);
    assert.equal(perf.parentNode, topInner, '关闭后的弹窗自动归位');
    assert.deepEqual([lane().style.left, lane().style.top, lane().style.width], initialPos, '切换弹窗时精灵位置仍不变');
    env.document.dispatchEvent({ type: 'keydown', key: 'Escape' });
    assert.equal(subPop.parentNode, topInner);
    assert.deepEqual([lane().style.left, lane().style.top, lane().style.width], initialPos);
    assert.equal(trips.at(-1), trip, '切换和关闭弹窗不应重启巡游动画');
    const thinkRate = trip.playbackRate;
    assert.equal(thinkRate, 0.4);
    const workRate = 1.1;
    assert.equal(caption(), '思考中…');
    assert.equal(captionHidden(), false);
    send('streaming', 'dispatching', conv, 0, { action_label: '分发请求' });
    assert.equal(caption(), '分发请求', '仅开始调度时显示当前动作，不抢先提示开干');
    assert.equal(trip.playbackRate, workRate, '调慢思考不改变执行速度');
    send('streaming', 'thinking');
    assert.equal(trip.playState, 'running');
    assert.equal(trip.playbackRate, thinkRate);
    send('streaming', 'tool_call', conv, 0, { action_label: '编辑文件', action_target: '/repo/pkg/host/hud/octopus.js' });
    assert.equal(trip.playState, 'running', '执行工具应恢复巡游');
    assert.equal(trip.playbackRate, workRate);
    assert.equal(caption(), '想到了，开干', '灵感提示和工具启动同一帧显示');
    assert.ok(lane().classList.contains('is-idea'));
    await new Promise((r) => setTimeout(r, 1300));
    assert.equal(caption(), '编辑文件 · octopus.js', '灵感提示结束后应无缝切回当前细粒度工具文案');
    assert.equal(lane().classList.contains('is-idea'), false);
    send('streaming', 'thinking', conv, { active_count: 2, items: [
      { id: 's1', role: 'Research', status: 'streaming', action_label: '检索文件' },
      { id: 's2', role: 'Browser', status: 'streaming', action_label: '操作浏览器' },
    ] });
    assert.equal(trip.playbackRate, thinkRate);
    assert.equal(caption(), '思考中…', '新一轮思考立即替换上次提示');
    assert.equal(captionSub(), '+2 子代理', '思考同时有子代理运行应在气泡角标体现');
    assert.equal(minis(), 2, '身后跟出对应数量的迷你小章鱼');
    send('streaming', 'responding');
    assert.equal(pose(), 'reply');
    assert.ok(trip.playbackRate > workRate);
    assert.equal(caption(), '想到了，开干');
    assert.equal(minis(), 0);
    await new Promise((r) => setTimeout(r, 1300));
    assert.equal(caption(), '输出中…');
    for (const [kind, label, target, want] of [
      ['tool_call', '编辑文件', '/a/b/identity.go', '编辑文件 · identity.go'],
      ['local_tool', '执行命令', 'go test ./pkg/host/cdp', '执行命令 · go test ./pkg/hos…'],
      ['background_task', '2 后台任务', '', '2 后台任务'],
    ]) {
      send('streaming', kind, conv, 0, { action_label: label, action_target: target });
      assert.equal(pose(), 'tool');
      assert.equal(trip.playState, 'running');
      assert.equal(trip.playbackRate, workRate);
      assert.equal(caption(), want);
    }
    send('ok', '', conv, { active_count: 1, items: [
      { id: 's1', role: 'Codebase Researcher', status: 'streaming', action_kind: 'thinking', action_label: '模型思考' },
    ] });
    assert.equal(pose(), 'subagent');
    assert.equal(trip.playState, 'running', '子代理思考中应慢速巡游');
    assert.equal(trip.playbackRate, thinkRate, '子代理思考速度应与主代理一致');
    assert.equal(caption(), '1 个子代理 · 思考中…');
    assert.equal(minis(), 1);
    assert.ok(lane().querySelector('.agy-studio-octo-mini').classList.contains('is-thinking'));
    send('ok', '', conv, { active_count: 5, items: [
      { id: 's1', status: 'streaming', action_kind: 'thinking' },
      { id: 's2', status: 'streaming', action_kind: 'thinking' },
      { id: 's3', status: 'streaming', action_kind: 'thinking' },
      { id: 's4', status: 'streaming', action_kind: 'thinking' },
      { id: 's5', status: 'streaming', action_kind: 'thinking' },
    ] });
    assert.equal(minis(), 5, '5 个子代理后面就应跟着 5 只迷你小章鱼');
    assert.equal(trip.playbackRate, thinkRate, '5 个子代理都在思考时速度与主代理一致');
    assert.equal(caption(), '5 个子代理并行 · 思考中…');
    send('ok', '', conv, { active_count: 5, items: [
      { id: 's1', status: 'streaming', action_kind: 'tool_call' },
      { id: 's2', status: 'streaming', action_kind: 'thinking' },
      { id: 's3', status: 'streaming', action_kind: 'tool_call' },
      { id: 's4', status: 'streaming', action_kind: 'responding' },
      { id: 's5', status: 'streaming', action_kind: 'tool_call' },
    ] });
    assert.equal(minis(), 5);
    assert.equal(trip.playbackRate, workRate, '子代理开始执行工具后恢复执行速度');
    assert.equal(caption(), '想到了，开干');
    send('ok');
    assert.equal(pose(), 'sleep', '收到结束状态的这一帧就应休眠');
    assert.equal(captionHidden(), true, '未配置休息文案时隐藏气泡');
    assert.equal(minis(), 0);
    // 休眠后再来单个执行中的子代理，直接显示细粒度动作而不触发「想到了，开干」
    send('ok', '', conv, { active_count: 1, items: [
      { id: 's1', role: 'Codebase Researcher', status: 'streaming', action_kind: 'tool_call', action_label: '检索文件', action_target: 'pkg/host/hud/octopus.js' },
    ] });
    assert.equal(caption(), '1 个子代理 · 检索文件 · octopus.js');
    assert.equal(captionSub(), '');
    assert.equal(minis(), 1);
    send('ok', '', conv, { active_count: 5, items: [
      { id: 's1', status: 'streaming', action_kind: 'tool_call' },
      { id: 's2', status: 'streaming', action_kind: 'tool_call' },
      { id: 's3', status: 'streaming', action_kind: 'tool_call' },
      { id: 's4', status: 'streaming', action_kind: 'tool_call' },
      { id: 's5', status: 'streaming', action_kind: 'tool_call' },
    ] });
    assert.equal(caption(), '5 个子代理并行');
    assert.equal(minis(), 5);
    send('ok');
    assert.equal(pose(), 'sleep');
    assert.equal(minis(), 0);
    assert.equal(trip.playState, 'paused');
    assert.equal(lane().getAttribute('data-result'), 'done');
    const beforeFinish = ts - 1;
    send('streaming', 'responding', '22222222-2222-4222-8222-222222222222');
    env.window.__studioOnMetricsUpdate({ conversation_id: conv, updated_at: beforeFinish, performance: { status: 'streaming' } });
    env.flushRAF();
    assert.equal(pose(), 'sleep', '其他会话和过期推送不能唤醒');
    env.document.dispatchEvent({ type: 'input', target: env.document.body });
    assert.equal(pose(), 'sleep');
    env.input.textContent = '准备';
    env.document.dispatchEvent({ type: 'input', target: env.input });
    assert.equal(pose(), 'typing');
    assert.equal(caption(), '准备干点什么大事？');
    assert.equal(captionHidden(), false);
    assert.equal(trip.playState, 'paused');
    send('ok');
    assert.equal(caption(), '准备干点什么大事？', '空闲快照不打断输入气泡');
    env.input.textContent = '';
    env.document.dispatchEvent({ type: 'input', target: env.input });
    assert.equal(pose(), 'sleep');
    assert.equal(captionHidden(), true, '清空输入后立即收起气泡');
    env.input.textContent = '继续';
    env.document.dispatchEvent({ type: 'compositionend', target: env.input });
    assert.equal(pose(), 'typing');
    send('retrying');
    assert.equal(trip.playState, 'running', '活动状态直接打断探头');
    env.document.dispatchEvent({ type: 'input', target: env.input });
    assert.equal(pose(), 'walk', '提前输入下一条消息不打断当前巡游');
    assert.equal(caption(), '重试中…');
    send('canceled');
    assert.equal(pose(), 'sleep');
    assert.equal(lane().getAttribute('data-result'), '');
    send('streaming', 'responding');
    assert.equal(caption(), '输出中…', '没有经过思考的输出直接显示输出中');
    send('streaming', 'thinking');
    send('network_error');
    assert.equal(caption(), '网络断了', '活跃会话刚中断时给出细分错误短提示，不误弹想到了开干');
    assert.ok(lane().classList.contains('is-danger'));
    assert.equal(lane().classList.contains('is-idea'), false);
    assert.equal(pose(), 'sleep');
    assert.equal(lane().getAttribute('data-result'), 'error');
    const button = env.footer.appendChild(env.document.createElement('button'));
    const setLabel = (label) => {
      button.setAttribute('aria-label', label);
      env.triggerMutations([{ target: button, type: 'attributes', attributeName: 'aria-label' }]);
      env.flushRAF();
    };
    setLabel('停止');
    assert.equal(trip.playState, 'running', '宿主只改按钮属性也能及时唤醒，不受上一轮报错干扰');
    send('streaming', 'thinking');
    send('ok');
    assert.equal(pose(), 'walk', '前一条请求完成，宿主仍在执行任务');
    assert.equal(caption(), '执行中…');
    send('streaming', 'local_tool', conv, 0, { action_label: '执行命令', action_target: 'bun test' });
    assert.equal(caption(), '想到了，开干', '短暂的宿主运行态不丢失思考上下文');
    send('ok');
    setLabel('发送');
    assert.equal(pose(), 'sleep');
    setLabel('停止');
    send('streaming', 'thinking');
    const calls = env.bridgeCalls.length;
    setLabel('发送');
    assert.equal(env.bridgeCalls.length, calls + 1, '停止按钮先消失时，应主动确认仍在流式的快照');
    await reply(env.bridgeCalls.at(-1), 'light');
    assert.equal(pose(), 'sleep');
    send('streaming', 'local_tool');
    const flow = env.convView.insertBefore(env.document.createElement('div'), env.topHud());
    const block = flow.appendChild(env.document.createElement('pre'));
    const scroll = (target, scrollTop) => {
      Object.assign(target, { scrollHeight: 900, clientHeight: 240, scrollTop });
      env.document.dispatchEvent({ type: 'scroll', target });
    };
    scroll(block, 10);
    assert.equal(lane().hidden, false, '只滚动代码块时继续巡游');
    scroll(flow, 100);
    assert.equal(lane().hidden, false, '向上滚动对话历史时精灵仍保持可见');
    assert.equal(trips.at(-1).playState, 'running', '滚动对话历史不应暂停或隐藏精灵');
    scroll(flow, 660);
    assert.equal(lane().hidden, false);
    assert.equal(trips.at(-1).playState, 'running');
    env.convView.removeChild(flow);
    env.setFooterWidth(550);
    assert.equal(lane().hidden, false);
    assert.equal(trips.length, 1, '动作切换和滚动不应重启巡游');
    trips.at(-1).onfinish();
    assert.equal(lane().getAttribute('data-direction'), 'left');
    assert.notEqual(trips.at(-1).frames[0].transform, trips.at(-1).frames[1].transform, '到达边缘直接折返');
    env.setFooterWidth(355);
    assert.equal(lane().style.width, '355px');
    env.advanceTime(61000);
    trips.at(-1).onfinish();
    assert.equal(trips.at(-1).playState, 'running', '长时间无输入不代表会话结束');
    send('ok');
    assert.equal(pose(), 'sleep');
    assert.equal(trips.at(-1).playState, 'paused');
    env.document.dispatchEvent({ type: 'input', target: env.input });
    assert.equal(pose(), 'typing');
    env.topHud().querySelector('.agy-studio-hud-top-fold').click();
    assert.equal(lane(), null);
    env.topHud().querySelector('.agy-studio-hud-fold-btn').click();
    assert.equal(pose(), 'sleep');
    await reply(refresh(), 'both', true);
    assert.ok(lane().classList.contains('is-still'));
    env.window.__studioOnMetricsUpdate({ conversation_id: conv, language: 'en-US', updated_at: ++ts,
      performance: { status: 'streaming', actionKind: 'thinking' } });
    env.flushRAF();
    assert.equal(caption(), 'Thinking…');
    send('streaming', 'background_task', conv, 0, { action_label: '2 Background Tasks' });
    assert.equal(caption(), 'Got it, on it!');
    send('canceled');
    assert.equal(captionHidden(), true);
    assert.ok(trips.every((t) => t.playState === 'idle'));
    const old = refresh();
    await reply(refresh(), undefined);
    await reply(old, 'light');
    assert.equal(lane(), null, '旧回复不能重新启用已关闭的章鱼');
    await reply(refresh(), 'dark');
    assert.equal(lane(), null);
    await reply(refresh(), 'both');
    assert.equal(env.document.querySelectorAll('.agy-studio-octo').length, 1);
    env.document.hidden = true;
    env.document.dispatchEvent({ type: 'visibilitychange' });
    assert.equal(lane(), null);
    env.document.hidden = false;
    env.document.dispatchEvent({ type: 'visibilitychange' });
    assert.equal(pose(), 'sleep');
    send('streaming', 'tool_call');
    assert.equal(trips.at(-1).playState, 'running');
    env.convView.setAttribute('data-cascade-id', '22222222-2222-4222-8222-222222222222');
    env.window.history.pushState({}, '', '/next');
    env.flushRAF();
    assert.equal(pose(), 'sleep', '转到空闲会话不沿用上个会话的活动状态');
    assert.equal(trips.at(-1).playState, 'paused', '切换会话时应在原地暂停休眠并保留巡游进度');
  } finally {
    env.window.__studioHudUnmount();
  }
  assert.equal(lane(), null);
  assert.ok(trips.every((t) => t.playState === 'idle'));
  assert.equal(env.globalListenerCount(), 0);
  assert.ok(env.mutationObservers.every((obs) => obs.targets.size === 0));
});

test('章鱼随实时速率冲刺，并细分等待确认、切号重试、深度思考与异常原因', async () => {
  const conv = '33333333-3333-4333-8333-333333333333';
  const env = createFakeDOMSandbox({ cascadeId: conv });
  const lane = () => env.document.querySelector('.agy-studio-octo');
  const pose = () => lane()?.getAttribute('data-pose');
  const caption = () => lane()?.querySelector('.agy-studio-octo-caption-text')?.textContent;
  const captionHidden = () => Boolean(lane()?.querySelector('.agy-studio-octo-caption')?.hidden);
  const trips = [];
  const create = env.document.createElement;
  env.document.createElement = (tag) => {
    const node = create(tag);
    node.animate = (frames, options) => {
      const animation = {
        frames, options, playState: 'running', playbackRate: 1,
        play() { this.playState = 'running'; }, pause() { this.playState = 'paused'; },
        cancel() { this.playState = 'idle'; }, updatePlaybackRate(rate) { this.playbackRate = rate; },
      };
      trips.push(animation);
      return animation;
    };
    return node;
  };
  let ts = 2000;
  const push = (perf, routing = {}) => {
    env.window.__studioOnMetricsUpdate({
      conversation_id: conv, updated_at: ++ts, source_kind: 'gateway',
      performance: perf, routing,
    });
    env.flushRAF();
  };
  try {
    // 历史已经报错的会话首次打开时，安静休眠不误弹错误气泡
    env.window.__studioOnBridgeReply(env.bridgeCalls[0].reqId, {
      conversation_id: conv, source_kind: 'gateway', updated_at: ++ts,
      octopus_mode: 'both', performance: { status: 'rate_limited' },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(pose(), 'sleep');
    assert.equal(captionHidden(), true, '历史旧报错会话首次打开不应弹出警示气泡');

    // 输出速率三档联动 + 估算前缀 + 回退均值保护
    push({ status: 'streaming', action_kind: 'responding', tokens_per_second: 18.5 });
    const trip = trips.at(-1);
    assert.equal(pose(), 'reply');
    assert.equal(trip.playbackRate, 1.15);
    assert.equal(caption(), '输出中 · 18.5 t/s');
    assert.equal(lane().classList.contains('is-turbo'), false);

    push({ status: 'streaming', action_kind: 'responding', tokens_per_second: 62.4, tps_estimated: true });
    assert.equal(trip.playbackRate, 1.55);
    assert.equal(caption(), '输出中 · ≈62.4 t/s');

    push({ status: 'streaming', action_kind: 'responding', tokens_per_second: 158.6 });
    assert.equal(trip.playbackRate, 2.15, '高 tok/s 触发飙速冲刺');
    assert.equal(caption(), '飙速输出 · 159 t/s');
    assert.ok(lane().classList.contains('is-turbo'));

    push({ status: 'streaming', action_kind: 'responding', tokens_per_second: 180, tps_fallback_used: true });
    assert.equal(trip.playbackRate, 1.45, '回退历史均值不能触发飙速');
    assert.equal(caption(), '输出中…');
    assert.equal(lane().classList.contains('is-turbo'), false);

    // 等待确认停步招手 + 暖色高亮
    push({ status: 'streaming', action_kind: 'local_tool', action_label: '等待确认', action_target: 'run_command' });
    assert.equal(pose(), 'wait');
    assert.equal(trip.playState, 'paused', '等待用户确认时应原地停住招手');
    assert.ok(lane().classList.contains('is-warn'));
    assert.equal(caption(), '等你确认 · run_command');

    // 上下文压缩 & 账号池切号重试
    push({ status: 'streaming', action_kind: 'compression_task', action_label: '上下文压缩' });
    assert.equal(trip.playState, 'running');
    assert.equal(caption(), '整理记忆中…');

    push({ status: 'retrying' }, { is_relayed: true, retry_count: 1 });
    assert.equal(caption(), '换号重试中…');
    assert.ok(lane().classList.contains('is-warn'));

    // 长思考：超过 15 秒自动过渡为深度思考 · Ns
    push({ status: 'streaming', action_kind: 'thinking', duration_ms: 2000 });
    assert.equal(caption(), '思考中…');
    env.advanceTime(14000);
    assert.equal(caption(), '深度思考 · 16s');
    assert.equal(trip.playbackRate, 0.4);
    assert.equal(trip.options.duration, 10400, '默认巡游基准时长已提速至 10.4s');
    env.window.__studioOnMetricsUpdate({ request_refresh: true });
    const speedReq = env.bridgeCalls.at(-1);
    env.window.__studioOnBridgeReply(speedReq.reqId, {
      conversation_id: conv, source_kind: 'gateway', updated_at: ++ts,
      octopus_mode: 'light', pet_speed_scale: 150,
      performance: { status: 'streaming', action_kind: 'thinking' },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(trip.playbackRate, 0.6, '150% 行走速度倍率应将思考慢步从 0.4 提升至 0.6');
    push({ status: 'streaming', action_kind: 'tool_call' });
    assert.equal(trip.playbackRate, 1.65, '150% 行走速度倍率应将工具巡游从 1.1 提升至 1.65');
    env.window.__studioOnMetricsUpdate({ request_refresh: true });
    const resetSpeedReq = env.bridgeCalls.at(-1);
    env.window.__studioOnBridgeReply(resetSpeedReq.reqId, {
      conversation_id: conv, source_kind: 'gateway', updated_at: ++ts,
      octopus_mode: 'light', pet_speed_scale: 0,
      performance: { status: 'streaming', action_kind: 'thinking' },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(trip.playbackRate, 0.4, '复位 pet_speed_scale 后应恢复默认速率');

    // 活跃会话突发各类细分异常 -> 立刻休眠 + 红色细分原因
    push({ status: 'quota_exhausted' });
    assert.equal(pose(), 'sleep');
    assert.ok(lane().classList.contains('is-danger'));
    assert.equal(caption(), '额度见底了');

    push({ status: 'streaming', action_kind: 'responding' });
    push({ status: 'context_overflow' });
    assert.equal(caption(), '上下文满了');
  } finally {
    env.window.__studioHudUnmount();
  }
  assert.equal(lane(), null);
  assert.equal(env.activeIntervalCount(), 0, '卸载后必须清理思考计时器');
  assert.equal(env.globalListenerCount(), 0);
});

test('发送消息起步准确区分等待响应与真实思考，深度思考仅按真实思考起点计时', async () => {
  const conv = '34343434-3434-4434-8434-343434343434';
  const env = createFakeDOMSandbox({ cascadeId: conv });
  const lane = () => env.document.querySelector('.agy-studio-octo');
  const pose = () => lane()?.getAttribute('data-pose');
  const caption = () => lane()?.querySelector('.agy-studio-octo-caption-text')?.textContent;
  const trips = [];
  const create = env.document.createElement;
  env.document.createElement = (tag) => {
    const node = create(tag);
    node.animate = (frames, options) => {
      const animation = {
        frames, options, playState: 'running', playbackRate: 1,
        play() { this.playState = 'running'; }, pause() { this.playState = 'paused'; },
        cancel() { this.playState = 'idle'; }, updatePlaybackRate(rate) { this.playbackRate = rate; },
      };
      trips.push(animation);
      return animation;
    };
    return node;
  };
  let ts = 2500;
  const push = (perf, routing = {}) => {
    env.window.__studioOnMetricsUpdate({
      conversation_id: conv, updated_at: ++ts, source_kind: 'gateway',
      performance: perf, routing,
    });
    env.flushRAF();
  };
  try {
    // 上一轮已完成且持续 25s，当前处于空闲休眠
    env.window.__studioOnBridgeReply(env.bridgeCalls[0].reqId, {
      conversation_id: conv, source_kind: 'gateway', updated_at: ++ts,
      octopus_mode: 'both', performance: { status: 'ok', duration_ms: 25000 },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(pose(), 'sleep');

    // 1. 发送消息瞬间，宿主先亮起停止按钮：不得再伪装成思考状态
    const button = env.footer.appendChild(env.document.createElement('button'));
    const setLabel = (label) => {
      button.setAttribute('aria-label', label);
      env.triggerMutations([{ target: button, type: 'attributes', attributeName: 'aria-label' }]);
      env.flushRAF();
    };
    setLabel('停止');
    const trip = trips.at(-1);
    assert.equal(pose(), 'walk', '宿主刚启动尚未收到思考帧时应保持巡游执行态，不得误报思考');
    assert.equal(caption(), '执行中…');

    // 2. 网关排队/等待首帧：进入舒缓等待响应态，不得误报思考
    push({ status: 'streaming', action_kind: 'waiting', action_label: '等待响应', duration_ms: 11000 });
    assert.equal(pose(), 'walk');
    assert.equal(trip.playbackRate, 0.8, '等待响应应以舒缓巡游速率区分于思考慢步和高速执行');
    assert.equal(caption(), '等待响应…');

    // 网关重试中：显示告警气泡，不误报思考
    push({ status: 'streaming', action_kind: 'retrying', action_label: '重试中' }, { is_relayed: true, retry_count: 1 });
    assert.equal(pose(), 'walk');
    assert.equal(caption(), '换号重试中…');
    assert.ok(lane().classList.contains('is-warn'));

    // 3. 网关真实思考帧到达：进入思考态；即使整轮总耗时已 18s，深度思考仍只按 action_started_at_ms 计时
    const thinkStartAt = 1700000000000 - 2000;
    push({ status: 'streaming', action_kind: 'thinking', action_label: '模型思考', duration_ms: 18000, action_started_at_ms: thinkStartAt });
    assert.equal(pose(), 'think');
    assert.equal(trip.playbackRate, 0.4);
    assert.equal(caption(), '思考中…', '等待响应的 16s 不得计入深度思考时长');
    env.advanceTime(14000);
    assert.equal(caption(), '深度思考 · 16s', '真实思考满 15s 后才进入深度思考');

    push({ status: 'streaming', action_kind: 'tool_call', action_label: '编辑文件', action_target: 'octopus.js' });
    assert.equal(pose(), 'tool');
    assert.equal(caption(), '想到了，开干', '真实思考结束后切工具应正常提示灵感');

    // 4. 无思考直出工具或回复的轮次，不得误报思考，也不得误弹「想到了，开干」
    push({ status: 'ok', duration_ms: 18000 });
    setLabel('发送');
    assert.equal(pose(), 'sleep');
    setLabel('停止');
    push({ status: 'streaming', action_kind: 'waiting', action_label: '等待响应' });
    assert.equal(pose(), 'walk');
    assert.equal(caption(), '等待响应…');
    push({ status: 'streaming', action_kind: 'responding' });
    assert.equal(pose(), 'reply');
    assert.equal(caption(), '输出中…', '无思考过程直接进入回复不得误弹想到了开干');
  } finally {
    env.window.__studioHudUnmount();
  }
  assert.equal(lane(), null);
  assert.equal(env.activeIntervalCount(), 0);
});

test('社区主题 composerPet 支持 4x8 单图、朝向、特效开关、自定义台词与 petHash 缓存复用', async () => {
  const conv = '44444444-4444-4444-8444-444444444444';
  const env = createFakeDOMSandbox({ cascadeId: conv, footerWidth: 720, initialLang: 'zh-CN' });
  const lane = () => env.document.body.children.find((node) => node.classList.contains('agy-studio-octo')) || null;
  const caption = () => lane()?.querySelector('.agy-studio-octo-caption-text')?.textContent || '';
  const minis = () => lane()?.querySelector('.agy-studio-octo-squad')?.children || [];
  let ts = 3000;
  const shibaPet = {
    hash: 'shiba-hash-1',
    mode: 'both',
    shared_sprite: 'data:image/png;base64,AAAA',
    light: {
      dual_sheet: false,
      rendering: 'auto',
      display_size: 48,
      narrow_size: 38,
      facing: 'right',
      ground_offset_y: 4,
      palette: { water: '#c89d6c', glint: '#d97706', paper: '#fffbeb', ink: '#92400e' },
      ripple: false,
      bubbles: false,
      subagent_squad: false,
      captions: {
        'zh-CN': { sleep: '打个盹…', typing: '汪，想干点啥？', thinking: '歪头想一下…', idea: '汪！想到了，开干', errQuota: '没狗粮了' },
        en: { thinking: 'Hmm…', idea: 'Woof! On it!' },
      },
    },
    dark: {
      dual_sheet: false,
      rendering: 'pixelated',
      display_size: 44,
      narrow_size: 36,
      facing: 'left',
      ground_offset_y: 9,
      ripple: true,
      bubbles: true,
      subagent_squad: true,
    },
  };
  try {
    env.window.__studioOnBridgeReply(env.bridgeCalls[0].reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      composer_pet: shibaPet,
      performance: { status: 'streaming', action_kind: 'thinking' },
      subagents: { active_count: 2, items: [{ status: 'streaming' }, { status: 'streaming' }] },
    });
    await Promise.resolve();
    env.flushRAF();

    const petLane = lane();
    assert.ok(petLane, '自定义 composerPet 必须挂载宠物轨道');
    assert.equal(petLane.style.getPropertyValue('--octo-rows'), '4');
    assert.equal(petLane.style.getPropertyValue('--octo-offset'), '0');
    assert.equal(petLane.style.getPropertyValue('--octo-wait-row'), '2');
    assert.equal(petLane.style.getPropertyValue('--octo-sheet'), 'url("data:image/png;base64,AAAA")');
    assert.equal(petLane.style.getPropertyValue('--octo-size-base'), '48px');
    assert.equal(petLane.style.getPropertyValue('--octo-ground-y'), '4%');
    assert.equal(petLane.style.getPropertyValue('--octo-paper'), '#fffbeb');
    assert.equal(petLane.classList.contains('is-smooth'), true);
    assert.equal(petLane.classList.contains('is-face-right'), true);
    assert.equal(petLane.classList.contains('no-ripple'), true);
    assert.equal(petLane.classList.contains('no-bubbles'), true);
    assert.equal(minis().length, 0, 'subagent_squad=false 时不渲染迷你跟随队伍');
    assert.equal(caption(), '歪头想一下…');

    // 下一次拉取指标应附带 petHash；服务端返回 unchanged:true 时沿用已缓存皮肤与台词
    env.window.__studioOnMetricsUpdate({
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      performance: { status: 'streaming', action_kind: 'tool_call', action_label: '编辑文件' },
    });
    env.flushRAF();
    assert.equal(caption(), '汪！想到了，开干');

    const quotaUpdate = {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      performance: { status: 'quota_exhausted' },
    };
    env.window.__studioOnMetricsUpdate(quotaUpdate);
    env.flushRAF();
    assert.equal(caption(), '没狗粮了');
    env.window.__studioOnMetricsUpdate({ request_refresh: true, language: 'en-US' });
    env.flushRAF();
    assert.equal(caption(), 'Quota exhausted', '短时警告按新语言重绘');

    // 切回页面触发新一次 get_metrics：必须携带 petHash，收到 unchanged:true 后保留已缓存皮肤与自定义台词
    env.advanceTime(1200);
    env.document.dispatchEvent({ type: 'visibilitychange' });
    const req2 = env.bridgeCalls.at(-1);
    assert.equal(req2.action, 'get_metrics');
    assert.equal(req2.petHash, 'shiba-hash-1', '后续 get_metrics 必须携带当前 petHash 以实现零重复传图');
    env.window.__studioOnBridgeReply(req2.reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      pet_locale: 'zh-Hant-HK',
      composer_pet: { hash: 'shiba-hash-1', mode: 'both', unchanged: true },
      performance: { status: 'streaming', action_kind: 'thinking' },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(petLane.style.getPropertyValue('--octo-rows'), '4');
    assert.equal(env.window.__studioHudLang, 'en-US');
    assert.equal(caption(), '歪头想一下…', '主题优先按 zh-Hant-HK 查找，缺少繁体台词时回退简体');

    env.window.__studioOnMetricsUpdate({ conversation_id: conv, updated_at: ++ts, language: 'zh-CN', performance: { status: 'ok' } });
    env.flushRAF();
    assert.equal(caption(), '打个盹…', '任务结束后显示主题的休息文案');
    assert.equal(petLane.querySelector('.agy-studio-octo-caption').hidden, false);
    env.input.textContent = '你好';
    env.document.dispatchEvent({ type: 'input', target: env.input });
    assert.equal(caption(), '汪，想干点啥？');
    await new Promise((r) => setTimeout(r, 1400));
    assert.equal(caption(), '打个盹…', '停打后恢复休息文案');
    assert.equal(petLane.getAttribute('data-pose'), 'sleep');

    // 切换到 5 行独立等待确认精灵（rows_per_mode=5，人形尺寸 58px）-> --octo-rows=5, --octo-wait-row=4, 轨道自适应 82px 且非 builtin
    env.advanceTime(1200);
    env.document.dispatchEvent({ type: 'visibilitychange' });
    const req5 = env.bridgeCalls.at(-1);
    env.window.__studioOnBridgeReply(req5.reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      composer_pet: {
        hash: 'shiba-5row-hash',
        mode: 'both',
        shared_sprite: 'data:image/png;base64,BBBB',
        light: { dual_sheet: false, rows_per_mode: 5, rendering: 'auto', facing: 'left', display_size: 58, narrow_size: 44, ground_offset_y: 8, ripple: true, bubbles: false, subagent_squad: true },
      },
      performance: { status: 'streaming', action_kind: 'tool_call', action_label: '等待确认' },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(petLane.style.getPropertyValue('--octo-rows'), '5');
    assert.equal(petLane.style.getPropertyValue('--octo-wait-row'), '4');
    assert.equal(petLane.classList.contains('has-wait-row'), true);
    assert.equal(petLane.classList.contains('is-builtin'), false);
    assert.equal(petLane.style.height, '82px');
    assert.equal(petLane.getAttribute('data-pose'), 'wait');

    // 切回内置章鱼（新 hash，builtin:true）-> 清除自定义精灵与朝向 class，恢复 8 行双模
    env.advanceTime(1200);
    env.document.dispatchEvent({ type: 'visibilitychange' });
    const req3 = env.bridgeCalls.at(-1);
    env.window.__studioOnBridgeReply(req3.reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      composer_pet: {
        hash: 'builtin-hash-2',
        mode: 'both',
        light: { builtin: true, dual_sheet: true, rendering: 'pixelated', facing: 'left', display_size: 44, narrow_size: 36, ground_offset_y: 9, ripple: true, bubbles: true, subagent_squad: true },
      },
      performance: { status: 'streaming', action_kind: 'thinking' },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(petLane.style.getPropertyValue('--octo-sheet'), '');
    assert.equal(petLane.style.getPropertyValue('--octo-rows'), '8');
    assert.equal(petLane.style.getPropertyValue('--octo-wait-row'), '2');
    assert.equal(petLane.classList.contains('is-face-right'), false);
    assert.equal(petLane.classList.contains('no-bubbles'), false);
    assert.equal(caption(), '思考中…');
  } finally {
    env.window.__studioHudUnmount();
  }
});

test('新会话存在宿主原生顶部工作区栏和外层圆角壳时，宠物轨道抬升至外壳顶边避免重叠', async () => {
  const conv = '';
  const env = createFakeDOMSandbox({ cascadeId: conv, footerWidth: 720, initialLang: 'zh-CN' });
  const FakeEl = env.card.constructor;
  const shell = new FakeEl('div');
  const workspaceBar = new FakeEl('div');
  workspaceBar.textContent = '这台电脑 antigravity-themes main';
  const top = env.topHud();
  env.convView.removeChild(top);
  env.convView.removeChild(env.card);
  shell.appendChild(workspaceBar);
  shell.appendChild(top);
  shell.appendChild(env.card);
  env.convView.appendChild(shell);
  shell.isConnected = workspaceBar.isConnected = top.isConnected = env.card.isConnected = true;

  workspaceBar.getBoundingClientRect = () => ({ left: 120, top: 530, width: 720, height: 34 });
  top.getBoundingClientRect = () => ({ left: 120, top: 564, width: 720, height: 32 });
  env.card.getBoundingClientRect = () => ({ left: 120, top: 596, width: 720, height: 96 });
  shell.getBoundingClientRect = () => ({ left: 114, top: 524, width: 732, height: 174 });
  const origStyle = env.window.getComputedStyle;
  env.window.getComputedStyle = (node) => {
    if (node === shell) return { backgroundColor: 'rgb(16, 36, 66)', borderTopWidth: '1px', borderTopLeftRadius: '18px' };
    if (node === workspaceBar) return { position: 'relative', display: 'flex', backgroundColor: 'transparent' };
    return origStyle(node);
  };

  try {
    env.window.__studioOnBridgeReply(env.bridgeCalls[0].reqId, {
      conversation_id: '',
      source_kind: 'empty',
      updated_at: 4000,
      octopus_mode: 'both',
      performance: { status: 'ok' },
    });
    await Promise.resolve();
    env.flushRAF();
    const lane = env.document.body.children.find((node) => node.classList.contains('agy-studio-octo'));
    assert.ok(lane, '新会话也应渲染休眠宠物');
    assert.equal(lane.hidden, false);
    // 轨道高 68px，底边落在 shell.top - 1 = 523px，完全位于工作区栏（530px）上方
    assert.equal(lane.style.top, '455px', '宠物轨道必须对齐外层圆角壳顶边，不得压在宿主工作区栏文字上');
    assert.equal(lane.style.left, '114px');
    assert.equal(lane.style.width, '732px');

    // 若外层没有视觉边框壳（纯透明容器），仅靠前置流式工作区栏也应抬升至工作区栏上方（530 - 4 - 68 = 458px）
    env.window.getComputedStyle = (node) => (node === shell ? { backgroundColor: 'transparent', borderTopWidth: '0px', borderTopLeftRadius: '0px', boxShadow: 'none' } : origStyle(node));
    env.setFooterWidth(721);
    assert.equal(lane.style.top, '458px', '无外壳时应沿前置工作区栏顶边抬升避免重叠');
  } finally {
    env.window.__studioHudUnmount();
  }
});

test('右栏全屏时隐藏精灵，退出全屏、切换路由和分屏重挂载时保留巡游进度', async () => {
  const conv = '44444444-4444-4444-8444-444444444444';
  const env = createFakeDOMSandbox({ cascadeId: conv, footerWidth: 680 });
  const lane = () => env.document.body.children.find((node) => node.classList.contains('agy-studio-octo')) || null;
  const trips = [];
  const create = env.document.createElement;
  env.document.createElement = (tag) => {
    const node = create(tag);
    node.animate = (frames, options) => {
      const animation = {
        frames, options, playState: 'running', playbackRate: 1,
        play() { this.playState = 'running'; }, pause() { this.playState = 'paused'; },
        cancel() { this.playState = 'idle'; }, updatePlaybackRate(rate) { this.playbackRate = rate; },
      };
      trips.push(animation);
      return animation;
    };
    return node;
  };
  let ts = 5000;
  try {
    env.window.__studioOnBridgeReply(env.bridgeCalls[0].reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      performance: { status: 'streaming', action_kind: 'tool_call', action_label: '编辑文件', action_target: 'community.go' },
    });
    await Promise.resolve();
    env.flushRAF();
    const initialLane = lane();
    assert.ok(initialLane, '活跃会话应挂载精灵');
    assert.equal(trips.length, 1);
    // 先走完右向一程折返为向左走，便于验证后续操作绝不重置方向和动画实例
    trips.at(-1).onfinish();
    assert.equal(trips.length, 2);
    assert.equal(initialLane.getAttribute('data-direction'), 'left');
    const activeTrip = trips.at(-1);

    // 右侧面板全屏时，主输入框仍挂在原位且尺寸不变，精灵浮层不能留在面板上。
    const panel = env.document.body.appendChild(env.document.createElement('div'));
    env.document.elementFromPoint = (x) => x > 360 && x < 540 ? panel : env.input;
    env.triggerResizeFor(env.convView);
    assert.equal(initialLane.hidden, false, '局部遮挡时保留精灵');
    const toggle = env.document.body.appendChild(env.document.createElement('button'));
    env.document.dispatchEvent({ type: 'click', target: toggle });
    env.document.elementFromPoint = () => panel;
    env.flushRAF();
    assert.equal(initialLane.hidden, true, '右侧全屏应隐藏整条精灵轨道');
    assert.equal(activeTrip.playState, 'paused');
    env.window.__studioOnMetricsUpdate({ conversation_id: conv, source_kind: 'gateway', updated_at: ++ts,
      performance: { status: 'streaming', action_kind: 'thinking' }, subagents: { active_count: 1 } });
    env.flushRAF();
    assert.equal(lane().hidden, true, '思考与子代理推送不能让精灵穿透全屏面板');
    env.document.dispatchEvent({ type: 'click', target: toggle });
    env.document.elementFromPoint = () => env.document.querySelector('[contenteditable="true"]');
    env.flushRAF();
    assert.equal(lane().hidden, false, '只切换右侧面板样式时，下一帧应恢复精灵');
    env.card.checkVisibility = (options) => !options.checkOpacity;
    env.triggerMutations([{ target: env.convView, type: 'attributes', attributeName: 'class' }]);
    env.flushRAF();
    assert.equal(lane().hidden, true, '输入区透明时也应隐藏精灵');
    env.card.checkVisibility = () => true;
    env.triggerMutations([{ target: env.convView, type: 'attributes', attributeName: 'style' }]);
    env.flushRAF();
    assert.equal(lane(), initialLane);
    assert.equal(lane().hidden, false);
    assert.equal(activeTrip.playState, 'running', '退出全屏应原地继续巡游');

    // 1. 点击修改的文件仅改变路由查询参数（同一会话 ID 未变）：不得清空 HUD 或重置精灵
    env.window.location.href = `http://localhost/chat/${conv}?file=pkg/service/internal/thememgr/community.go`;
    env.window.history.pushState({}, '', `/chat/${conv}?file=pkg/service/internal/thememgr/community.go`);
    env.flushRAF();
    assert.equal(lane(), initialLane, '同会话仅路由参数变化不得销毁精灵 DOM');
    assert.equal(trips.length, 2, '同会话仅路由参数变化不得重启巡游动画回到起点');
    assert.equal(activeTrip.playState, 'running');
    assert.equal(initialLane.getAttribute('data-direction'), 'left');

    // 2. 打开右侧 Diff 编辑器动态注入样式导致 accent 颜色波动：不得抢先销毁精灵
    const origStyle = env.window.getComputedStyle;
    env.window.getComputedStyle = (node) => {
      const base = origStyle(node);
      if (node === env.document.documentElement) {
        return {
          ...base,
          getPropertyValue: (prop) => (prop === '--primary' ? '#1d4ed8' : base.getPropertyValue?.(prop) || ''),
        };
      }
      return base;
    };
    const injectedStyle = env.document.createElement('style');
    env.document.head.appendChild(injectedStyle);
    env.triggerMutations([{ target: env.document.head, type: 'childList', addedNodes: [injectedStyle], removedNodes: [] }]);
    assert.equal(lane(), initialLane, '编辑器注入样式导致 accent 抖动时不得先杀掉精灵');
    assert.equal(trips.length, 2);
    assert.equal(activeTrip.playState, 'running');

    // 3. 分屏切换导致宿主把 composer card / footer 重建为新 DOM（仍在同一会话内）：原地重绑并保持巡游进度与方向
    const FakeEl = env.card.constructor;
    const newCard = new FakeEl('div');
    newCard.classList.add('surface-composer-card');
    newCard.getBoundingClientRect = () => ({ left: 20, top: 610, width: 420, height: 96 });
    const newInput = new FakeEl('div');
    newInput.setAttribute('contenteditable', 'true');
    const newFooter = new FakeEl('div');
    newFooter.classList.add('agy-composer-footer');
    newFooter.getBoundingClientRect = () => ({ left: 20, top: 672, width: 420, height: 34 });
    const newModelBtn = new FakeEl('button');
    newModelBtn.setAttribute('data-testid', 'model-selector-trigger');
    newModelBtn.textContent = 'Gemini';
    newFooter.appendChild(newModelBtn);
    newCard.appendChild(newInput);
    newCard.appendChild(newFooter);

    const oldTop = env.topHud();
    const oldCard = env.card;
    const oldFooter = env.footer;
    env.convView.removeChild(oldTop);
    env.convView.removeChild(oldCard);
    oldTop.isConnected = oldCard.isConnected = oldFooter.isConnected = false;
    env.triggerMutations([{ target: env.convView, type: 'childList', addedNodes: [], removedNodes: [oldCard] }]);
    assert.equal(lane(), initialLane, '分屏重挂载瞬间应先挂起而非销毁精灵');
    assert.equal(activeTrip.playState, 'paused');

    env.convView.appendChild(newCard);
    newCard.isConnected = newInput.isConnected = newFooter.isConnected = newModelBtn.isConnected = true;
    await new Promise((r) => setTimeout(r, 80));
    env.flushRAF();
    assert.equal(lane(), initialLane, '重挂载到同会话新输入区后应复用同一个精灵浮层');
    assert.equal(trips.length, 2, '分屏重挂载不得重启巡游动画回到左侧起点');
    assert.equal(initialLane.getAttribute('data-direction'), 'left', '分屏重挂载应保留原朝向');
    assert.equal(activeTrip.playState, 'running', '重挂载对齐后应立即继续巡游');

    // 4. 若宿主彻底离开聊天页（再无 composer footer），重挂定时器应自动清理挂起的精灵，不留孤儿节点
    const curTop = env.topHud();
    if (curTop && curTop.parentNode) {
      curTop.parentNode.removeChild(curTop);
      curTop.isConnected = false;
    }
    env.convView.removeChild(newCard);
    newCard.isConnected = newFooter.isConnected = false;
    env.triggerMutations([{ target: env.convView, type: 'childList', addedNodes: [], removedNodes: [newCard] }]);
    await new Promise((r) => setTimeout(r, 80));
    assert.equal(lane(), null, '离开聊天页无输入区后必须清理精灵浮层');
  } finally {
    env.window.__studioHudUnmount();
  }
});

test('切换会话或切后台重建后保留精灵巡游位置与朝向，同时清空上个会话的动作和气泡', async () => {
  const convA = '55555555-5555-4555-8555-555555555555';
  const convB = '66666666-6666-4666-8666-666666666666';
  const env = createFakeDOMSandbox({ cascadeId: convA, footerWidth: 680 });
  const lane = () => env.document.body.children.find((node) => node.classList.contains('agy-studio-octo')) || null;
  const pose = () => lane()?.getAttribute('data-pose');
  const captionHidden = () => Boolean(lane()?.querySelector('.agy-studio-octo-caption')?.hidden);
  const minis = () => lane()?.querySelectorAll('.agy-studio-octo-mini')?.length ?? 0;
  const trips = [];
  const create = env.document.createElement;
  env.document.createElement = (tag) => {
    const node = create(tag);
    node.animate = (frames, options) => {
      const animation = {
        frames, options, playState: 'running', playbackRate: 1, currentTime: 0,
        play() { this.playState = 'running'; }, pause() { this.playState = 'paused'; },
        cancel() { this.playState = 'idle'; }, updatePlaybackRate(rate) { this.playbackRate = rate; },
      };
      trips.push(animation);
      return animation;
    };
    return node;
  };
  let ts = 6000;
  try {
    env.window.__studioOnBridgeReply(env.bridgeCalls[0].reqId, {
      conversation_id: convA,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      performance: { status: 'streaming', action_kind: 'tool_call', action_label: '编辑文件', action_target: 'octopus.js' },
      subagents: { active_count: 2, items: [{ id: 's1', status: 'streaming' }, { id: 's2', status: 'streaming' }] },
    });
    await Promise.resolve();
    env.flushRAF();
    const initialLane = lane();
    assert.ok(initialLane);
    // 走完右向一程折返朝左，并推进到 6200ms 处
    trips.at(-1).onfinish();
    const activeTrip = trips.at(-1);
    activeTrip.currentTime = 6200;
    assert.equal(initialLane.getAttribute('data-direction'), 'left');
    assert.equal(minis(), 2);

    // 1. 切换到空闲会话 B：保留原精灵 DOM、朝向与 6200ms 进度，但立刻清空 A 的气泡/子代理并在原地休眠
    env.convView.setAttribute('data-cascade-id', convB);
    env.window.history.pushState({}, '', `/chat/${convB}`);
    env.flushRAF();
    assert.equal(lane(), initialLane, '切换会话不应销毁精灵节点');
    assert.equal(trips.length, 2, '切换会话不应取消重建巡游动画回到起点');
    assert.equal(activeTrip.playState, 'paused', '空闲会话应在原地暂停');
    assert.equal(activeTrip.currentTime, 6200, '巡游进度必须原样保留');
    assert.equal(initialLane.getAttribute('data-direction'), 'left');
    assert.equal(pose(), 'sleep');
    assert.equal(captionHidden(), true, '切换会话必须隐藏上个会话的气泡');
    assert.equal(minis(), 0, '切换会话必须清空上个会话的迷你子代理');

    // 2. 会话 B 收到活跃事件：直接从 6200ms 原地继续朝左走
    env.window.__studioOnBridgeReply(env.bridgeCalls.at(-1).reqId, {
      conversation_id: convB,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      performance: { status: 'streaming', action_kind: 'responding', tokens_per_second: 52 },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(trips.length, 2, '切到活跃会话应继续复用原巡游动画');
    assert.equal(activeTrip.playState, 'running');
    assert.equal(activeTrip.currentTime, 6200);
    assert.equal(pose(), 'reply');

    // 3. 切后台隐藏再恢复可见（触发 DOM 卸载再重建）：自动按保存的进度和朝向断点续接
    activeTrip.currentTime = 7800;
    env.document.hidden = true;
    env.document.dispatchEvent({ type: 'visibilitychange' });
    assert.equal(lane(), null, '页面隐藏时仍应卸载浮层省资源');
    env.document.hidden = false;
    env.document.dispatchEvent({ type: 'visibilitychange' });
    env.flushRAF();
    const restoredLane = lane();
    assert.ok(restoredLane, '恢复前台应重新挂载精灵');
    assert.equal(restoredLane.getAttribute('data-direction'), 'left', '重建后必须保留之前的朝向');
    assert.equal(trips.at(-1).currentTime, 7800, '重建后必须恢复之前的精确巡游进度');
    assert.equal(trips.at(-1).playState, 'running');
  } finally {
    env.window.__studioHudUnmount();
  }
});

test('HUD samples local surfaces and follows theme changes and input replacement without styling the host', async () => {
  const env = createFakeDOMSandbox({
    getComputedStyle(node) {
      const input = node.getAttribute('contenteditable') === 'true';
      const card = node.classList.contains('surface-composer-card');
      return {
        color: 'rgb(32, 33, 36)',
        backgroundColor: input ? 'rgba(255, 255, 255, 0.5)' : card ? 'rgb(246, 244, 240)' : 'rgb(220, 220, 220)',
        backgroundImage: 'none',
      };
    },
  });
  try {
    const top = env.topHud();
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), 'rgb(251, 250, 248)');
    assert.equal(env.hud().style.getPropertyValue('--hud-host-surface'), 'rgb(251, 250, 248)');
    assert.equal(top.classList.contains('has-host-surface'), true);
    assert.equal(top.getAttribute('data-theme'), 'light');
    assert.equal(env.card.style.getPropertyValue('--hud-host-surface'), '');
    assert.equal(env.convView.style.getPropertyValue('--hud-host-surface'), '');
    const observer = env.mutationObservers.find((obs) => obs.targets.has(env.input));
    assert.ok(observer?.targets.has(env.card), 'local theme ancestors must be observed');
    assert.equal(observer.targets.has(top), false, 'HUD style writes must not feed back into theme sampling');

    env.window.getComputedStyle = (node) => ({
      color: 'rgb(224, 224, 224)',
      backgroundColor: node === env.card ? 'rgb(24, 28, 32)' : 'rgba(0, 0, 0, 0)',
      backgroundImage: 'none',
    });
    env.triggerMutations([{ target: env.card, type: 'attributes', attributeName: 'style' }]);
    env.flushRAF();
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), 'rgb(24, 28, 32)');
    assert.equal(top.getAttribute('data-theme'), 'dark');
    assert.equal(top.style.getPropertyValue('--hud-host-fg'), 'rgb(224, 224, 224)');

    const replacement = env.document.createElement('div');
    replacement.setAttribute('contenteditable', 'true');
    env.card.removeChild(env.input);
    env.input.isConnected = false;
    env.card.insertBefore(replacement, env.footer);
    env.triggerMutations([{ target: env.card, type: 'childList' }]);
    await new Promise((resolve) => setTimeout(resolve, 40));
    assert.equal(observer.targets.has(env.input), false);
    assert.equal(observer.targets.has(replacement), true, 'theme observer must follow input replacement with the same footer');

    env.window.getComputedStyle = () => ({ backgroundImage: 'linear-gradient(white, black)' });
    env.triggerMutations([{ target: replacement, type: 'attributes', attributeName: 'class' }]);
    env.flushRAF();
    assert.equal(top.classList.contains('has-host-surface'), false);
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), '', 'unsupported surfaces must not retain a stale sampled color');
  } finally {
    env.window.__studioHudUnmount();
  }
  assert.ok(env.mutationObservers.every((obs) => obs.targets.size === 0), 'all theme observers must be disconnected on unmount');
});

test('HUD adapts to light wallpaper custom themes, rejects low-contrast foregrounds, and tracks head style swaps', () => {
  let themeState = {
    mode: 'light-wallpaper',
    cardBg: 'rgba(255, 255, 255, 0.92)',
    parentBgImg: 'url("data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=")',
    fg: '#243242',
    primary: '#276382',
    rootBg: '#f6f8fb',
  };
  const env = createFakeDOMSandbox({
    getComputedStyle(node) {
      const isRoot = node.tagName === 'HTML';
      const isCard = node.classList.contains('surface-composer-card');
      const isConv = node.getAttribute('data-testid') === 'conversation-view';
      const vars = {
        '--background': themeState.rootBg,
        '--foreground': themeState.fg,
        '--primary': themeState.primary,
        '--success': '#437c37',
        '--warning': '#f59e0b',
        '--error': '#dc2626',
      };
      return {
        color: themeState.fg,
        backgroundColor: isCard ? themeState.cardBg : 'rgba(0, 0, 0, 0)',
        backgroundImage: isConv ? themeState.parentBgImg : 'none',
        getPropertyValue(name) {
          return isRoot ? (vars[name] || '') : '';
        },
      };
    },
  });
  try {
    // 1. 浅色自定义主题 + 半透明卡片 + 父容器壁纸 + Tailwind dark: 类名干扰：必须准确识别为 light 并跟随主题主色
    env.document.documentElement.className = 'antialiased dark:bg-slate-950';
    env.triggerMutations([{ target: env.document.documentElement, type: 'attributes', attributeName: 'class' }]);
    const top = env.topHud();
    const hud = env.hud();
    assert.equal(top.getAttribute('data-theme'), 'light');
    assert.equal(hud.getAttribute('data-theme'), 'light');
    assert.equal(top.classList.contains('has-host-surface'), true);
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), 'rgb(255, 255, 255)');
    assert.equal(top.style.getPropertyValue('--hud-host-fg'), '#243242');
    assert.equal(top.style.getPropertyValue('--hud-host-accent'), 'rgb(39, 99, 130)');
    assert.equal(top.style.getPropertyValue('--hud-host-ok'), '', 'semantic ok color must stay aligned with Studio instead of host --success');
    assert.equal(top.style.getPropertyValue('--hud-host-warn'), '', 'semantic warn color must stay aligned with Studio instead of host --warning');
    assert.equal(top.style.getPropertyValue('--hud-host-danger'), '', 'semantic danger color must stay aligned with Studio instead of host --error');
    const styleEl = env.document.getElementById('agy-studio-hud-style');
    assert.ok(styleEl?.textContent.includes('--hud-ok:#1a764c'), 'light --hud-ok must match Studio Success');
    assert.ok(styleEl?.textContent.includes('--hud-warn:#a45909'), 'light --hud-warn must match Studio Warning');
    assert.ok(styleEl?.textContent.includes('--hud-danger:#c02e36'), 'light --hud-danger must match Studio Danger');
    assert.ok(styleEl?.textContent.includes('--hud-ok:#5cc693'), 'dark --hud-ok must match Studio Success');
    assert.ok(styleEl?.textContent.includes('--hud-warn:#e8af54'), 'dark --hud-warn must match Studio Warning');
    assert.ok(styleEl?.textContent.includes('--hud-danger:#f3797b'), 'dark --hud-danger must match Studio Danger');
    assert.ok(styleEl?.textContent.includes('--hud-family-gemini:#4338ca') && styleEl?.textContent.includes('--hud-family-claude:#c2410c'));
    assert.ok(styleEl?.textContent.includes('--hud-family-gemini:#818cf8') && styleEl?.textContent.includes('--hud-family-claude:#fb923c'));

    // 2. 纯壁纸透明卡片（alpha=0）：不留过期表面色，但凭深色前景色与 --background 仍准确判定为 light，绝不落入暗色白字隐身
    themeState = {
      mode: 'pure-wallpaper-light',
      cardBg: 'rgba(0, 0, 0, 0)',
      parentBgImg: 'url("data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=")',
      fg: '#243242',
      primary: '#276382',
      rootBg: '#f6f8fb',
    };
    env.triggerMutations([{ target: env.card, type: 'attributes', attributeName: 'style' }]);
    env.flushRAF();
    assert.equal(top.classList.contains('has-host-surface'), false);
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), '');
    assert.equal(top.getAttribute('data-theme'), 'light');
    assert.equal(top.style.getPropertyValue('--hud-host-fg'), '#243242');

    // 3. 异常低对比度前景色（白字落白底）：自动丢弃 --hud-host-fg，由浅色保底高对比色接管防止隐身
    themeState = {
      mode: 'low-contrast-guard',
      cardBg: 'rgb(255, 255, 255)',
      parentBgImg: 'none',
      fg: '#f1f5f9',
      primary: '#276382',
      rootBg: '#ffffff',
    };
    env.triggerMutations([{ target: env.card, type: 'attributes', attributeName: 'style' }]);
    env.flushRAF();
    assert.equal(top.getAttribute('data-theme'), 'light');
    assert.equal(top.style.getPropertyValue('--hud-host-fg'), '', 'low-contrast foreground must be rejected on light surface');

    // 4. <head> 动态注入/更新暗色主题 <style>：立即响应切换为 dark 与暗色强调色
    themeState = {
      mode: 'dark-plugin',
      cardBg: '#1c2533',
      parentBgImg: 'url("data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=")',
      fg: '#e7eef7',
      primary: '#7cc4e6',
      rootBg: '#141b26',
    };
    const hostStyle = env.document.createElement('style');
    env.document.head.appendChild(hostStyle);
    env.triggerMutations([{ target: env.document.head, type: 'childList', addedNodes: [hostStyle], removedNodes: [] }]);
    env.flushRAF();
    assert.equal(top.getAttribute('data-theme'), 'dark');
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), 'rgb(28, 37, 51)');
    assert.equal(top.style.getPropertyValue('--hud-host-fg'), '#e7eef7');
    assert.equal(top.style.getPropertyValue('--hud-host-accent'), 'rgb(124, 196, 230)');
  } finally {
    env.window.__studioHudUnmount();
  }
  assert.ok(env.mutationObservers.every((obs) => obs.targets.size === 0), 'all theme observers including head observer must disconnect');
});

test('composer_hud preserves host left/right footer widths and progressively trims or hides HUD when space is tight', () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111', footerWidth: 760 });
  const FakeEl = env.footer.constructor;
  const hud = env.hud();
  assert.ok(hud);

  // 还原真实 Antigravity IDE 底栏结构：leftGroup(flex-1: + 按钮 + 模型选择触发器) + HUD + rightGroup(shrink-0)
  const leftGroup = new FakeEl('div');
  leftGroup.className = 'flex min-w-0 flex-1 items-center gap-0';
  const plusBtn = new FakeEl('button');
  const modelWrap = new FakeEl('div');
  modelWrap.className = 'flex items-center gap-0 min-w-0';
  const modelBtn = env.footer.querySelector('button[data-testid="model-selector-trigger"]');
  const modelLabelSpan = new FakeEl('span');
  modelLabelSpan.className = 'min-w-0 overflow-hidden text-ellipsis whitespace-nowrap';
  modelLabelSpan.textContent = 'Gemini 4 Neon Medium';
  modelBtn.appendChild(modelLabelSpan);
  modelWrap.appendChild(modelBtn);
  leftGroup.appendChild(plusBtn);
  leftGroup.appendChild(modelWrap);

  const rightGroup = new FakeEl('div');
  rightGroup.className = 'shrink-0 flex items-center gap-0.5';
  const permBtn = env.footer.querySelector('button[data-testid="permissions-selector-trigger"]');
  rightGroup.appendChild(permBtn);

  env.footer.children = [];
  env.footer.appendChild(leftGroup);
  env.footer.appendChild(hud);
  env.footer.appendChild(rightGroup);

  // 填充完整遥测与会话均值，使 HUD 处于最宽形态
  env.window.__studioOnMetricsUpdate(
    JSON.stringify({
      conversation_id: '11111111-1111-4111-8111-111111111111',
      source_kind: 'gateway',
      context: {
        used_tokens: 423000,
        limit_tokens: 512000,
        used_percent: 83,
      },
      performance: {
        status: 'streaming',
        session_avg_first_token_ms: 14220,
        session_avg_duration_ms: 19540,
        session_avg_tokens_per_second: 214,
      },
      updated_at: 5000,
    })
  );
  env.flushRAF();

  const sessionAvg = hud.querySelector('.agy-studio-hud-session-avg');
  const avgItems = sessionAvg.children;
  const ctxSeg = hud.querySelector('.agy-studio-hud-seg');
  const hudSep = hud.querySelector('.agy-studio-hud-sep');
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  assert.equal(hud.querySelector('.agy-studio-hud-fold-btn'), null, 'Bottom footer must not carry fold button');

  // 模拟真实盒模型宽度：左侧原生红框自然宽 28 + 160 = 188px（即使被压缩到 110px，span.scrollWidth 仍暴露完整 112px 所需宽度）
  let leftSqueezed = false;
  plusBtn.getBoundingClientRect = () => ({ width: 28, height: 28 });
  modelLabelSpan.getBoundingClientRect = () => ({ width: leftSqueezed ? 44 : 112, height: 18 });
  Object.defineProperty(modelLabelSpan, 'clientWidth', { get: () => (leftSqueezed ? 44 : 112) });
  Object.defineProperty(modelLabelSpan, 'scrollWidth', { get: () => 112 });
  modelBtn.getBoundingClientRect = () => ({ width: leftSqueezed ? 92 : 160, height: 28 });
  modelWrap.getBoundingClientRect = () => ({ width: leftSqueezed ? 92 : 160, height: 28 });
  leftGroup.getBoundingClientRect = () => ({ width: leftSqueezed ? 120 : 225, height: 28 });
  rightGroup.getBoundingClientRect = () => ({ width: 143, height: 28 });
  permBtn.getBoundingClientRect = () => ({ width: 143, height: 28 });

  // 按当前 HUD 生效档位模拟各子块实际宽度（精确对应浏览器 display:none 后的重排宽度）
  avgItems[0].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') ? { width: 0, height: 0 } : { width: 69, height: 12 });
  avgItems[1].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 60, height: 12 });
  avgItems[2].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-1') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 56, height: 12 });
  sessionAvg.getBoundingClientRect = () => {
    if (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow')) return { width: 0, height: 0 };
    if (hud.classList.contains('is-trim-avg-2')) return { width: 76, height: 24 };
    if (hud.classList.contains('is-trim-avg-1')) return { width: 142, height: 24 };
    return { width: 204, height: 24 };
  };
  ctxSeg.getBoundingClientRect = () => {
    if (hud.classList.contains('is-minimal')) return { width: 0, height: 0 };
    if (hud.classList.contains('is-compact')) return { width: 23, height: 24 };
    if (hud.classList.contains('is-narrow')) return { width: 54, height: 24 };
    return { width: 121, height: 24 };
  };
  hudSep.getBoundingClientRect = () => (hud.classList.contains('is-minimal') || optBtn.classList.contains('is-hidden') ? { width: 0, height: 0 } : { width: 1, height: 11 });
  optBtn.getBoundingClientRect = () => (optBtn.classList.contains('is-hidden') ? { width: 0, height: 0 } : { width: hud.classList.contains('is-compact') ? 22 : 24, height: 24 });

  const origGetComputedStyle = env.window.getComputedStyle;
  env.window.getComputedStyle = (el) => {
    if (el === env.footer) return { display: 'flex', paddingLeft: '2px', paddingRight: '2px', columnGap: '4px', gap: '4px', backgroundColor: 'rgb(255, 255, 255)' };
    if (el === leftGroup) return { display: 'flex', flexGrow: '1', paddingLeft: '0px', paddingRight: '0px', columnGap: '0px', gap: '0px' };
    if (el === rightGroup) return { display: 'flex', flexGrow: '0', paddingLeft: '0px', paddingRight: '0px', columnGap: '2px', gap: '2px' };
    if (el === modelLabelSpan) return { display: 'inline', overflow: 'hidden', overflowX: 'hidden' };
    if (el === hud) {
      return {
        display: hud.classList.contains('is-hud-clipped') ? 'none' : 'inline-flex',
        paddingLeft: '2px',
        paddingRight: '2px',
        columnGap: hud.classList.contains('is-compact') ? '1px' : '2px',
        gap: hud.classList.contains('is-compact') ? '1px' : '2px',
      };
    }
    if (el === hudSep) {
      return {
        display: (hud.classList.contains('is-minimal') || hudSep.classList.contains('is-hidden')) ? 'none' : 'block',
        marginLeft: hud.classList.contains('is-compact') ? '2px' : '4px',
        marginRight: hud.classList.contains('is-compact') ? '2px' : '4px',
      };
    }
    if (el === sessionAvg && (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow'))) return { display: 'none' };
    if (el === ctxSeg && hud.classList.contains('is-minimal')) return { display: 'none' };
    if (el === optBtn && optBtn.classList.contains('is-hidden')) return { display: 'none' };
    return origGetComputedStyle(el);
  };

  // hostReserved = 188(left) + 143(right) + 4(footer pad) + 8(2 gaps) + 4(margin) = 347px
  // 1. 宽底栏（760px -> budget 413px >= 331px）：完整展示全部内容
  env.setFooterWidth(760);
  assert.equal(hud.style.display || '', '');
  assert.equal(hud.classList.contains('is-trim-avg-1'), false);
  assert.equal(hud.classList.contains('is-hide-avg'), false);
  assert.equal(hud.classList.contains('is-hud-clipped'), false);

  // 2. 中等底栏（670px -> budget 323px），即使模拟左侧红框当前处于被挤窄状态，仍能准确还原 188px 需求并先裁掉「速率」
  leftSqueezed = true;
  env.setFooterWidth(670);
  assert.equal(hud.classList.contains('is-trim-avg-1'), true, 'should trim 3rd session avg item first instead of squeezing host left group');
  assert.equal(hud.classList.contains('is-hide-avg'), false);
  assert.equal(hud.style.maxWidth, '323px');

  // 3. 继续收窄（540px -> budget 193px < 203px）：整组隐藏底部均值，保留上下文环+占比+容量
  env.setFooterWidth(540);
  assert.equal(hud.classList.contains('is-hide-avg'), true);
  assert.equal(hud.classList.contains('is-narrow'), false);
  assert.equal(hud.style.maxWidth, '193px');

  // 4. 收窄到 460px（budget 113px < 125px）：进入 is-narrow 隐藏容量文本，保留圆环+百分比
  env.setFooterWidth(460);
  assert.equal(hud.classList.contains('is-narrow'), true);
  assert.equal(hud.classList.contains('is-compact'), false);

  // 5. 收窄到 395px（budget 48px < 58px）：进入 is-compact 隐藏百分比，仅保留圆环
  env.setFooterWidth(395);
  assert.equal(hud.classList.contains('is-compact'), true);
  assert.equal(hud.classList.contains('is-minimal'), false);

  // 6. 极端窄（365px -> budget 18px < 23px）：彻底隐藏 HUD，100% 保证宿主红框不被挤压
  env.setFooterWidth(365);
  assert.equal(hud.classList.contains('is-hud-clipped'), true);

  // 6b. 当用户正在输入文字（optBtn 显示）且宽度 390px（budget 43px < 52px）时，进入 is-minimal 保留优化按钮；低于 22px 才整体隐藏
  env.input.textContent = 'Check prompt';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  assert.equal(hudSep.classList.contains('is-hidden'), false);
  env.setFooterWidth(390);
  assert.equal(hud.classList.contains('is-minimal'), true);
  assert.equal(hud.classList.contains('is-hud-clipped'), false);
  env.setFooterWidth(365);
  assert.equal(hud.classList.contains('is-hud-clipped'), true);
  env.input.textContent = '';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  assert.equal(hudSep.classList.contains('is-hidden'), true);

  // 7. 重新拉宽到 760px：自动恢复完整 HUD 展示
  leftSqueezed = false;
  env.setFooterWidth(760);
  assert.equal(hud.classList.contains('is-hud-clipped'), false);
  assert.equal(hud.classList.contains('is-hide-avg'), false);
  assert.equal(hud.classList.contains('is-trim-avg-1'), false);

  // 8. 连续逐像素拖拽窗口（含临界点小幅往返抖动）：不得反复切换 display:none 或来回翻动 classList 引起闪烁
  env.setFooterWidth(665);
  assert.equal(hud.classList.contains('is-trim-avg-1'), true);
  let displayNoneWrites = 0;
  let classMutations = 0;
  let displayVal = hud.style.display || '';
  Object.defineProperty(hud.style, 'display', {
    configurable: true,
    get: () => displayVal,
    set: (v) => {
      if (v === 'none') displayNoneWrites += 1;
      displayVal = v;
    },
  });
  const origAdd = hud.classList.add.bind(hud.classList);
  const origRemove = hud.classList.remove.bind(hud.classList);
  hud.classList.add = (...args) => {
    for (const cls of args) {
      if (!hud.classList.contains(cls)) classMutations += 1;
    }
    return origAdd(...args);
  };
  hud.classList.remove = (...args) => {
    for (const cls of args) {
      if (hud.classList.contains(cls)) classMutations += 1;
    }
    return origRemove(...args);
  };
  // 8a. 同一档位内逐像素连续拖拽：不得切换 display:none，也不得产生任何 classList 变更
  for (const dragW of [665, 663, 661, 659, 657, 660, 664, 658]) {
    env.setFooterWidth(dragW);
  }
  assert.equal(displayNoneWrites, 0, 'continuous border dragging must never toggle hud display:none');
  assert.equal(classMutations, 0, 'dragging within same tier/hysteresis must not mutate HUD classes or flicker');

  // 8b. 跨越阈值降入 is-trim-avg-2 后在迟滞带内（610~628px）来回抖动，应保持稳定不回弹闪烁
  env.setFooterWidth(610);
  assert.equal(hud.classList.contains('is-trim-avg-2'), true);
  classMutations = 0;
  for (const jitterW of [612, 616, 622, 628, 618, 611]) {
    env.setFooterWidth(jitterW);
  }
  assert.equal(displayNoneWrites, 0);
  assert.equal(classMutations, 0, 'jittering inside hysteresis band after downshift must not oscillate');
  assert.equal(hud.classList.contains('is-trim-avg-2'), true);

  env.window.__studioHudUnmount();
});

test('composer_hud utilizes remaining footer space without blank gap for long model names and updates cleanly on model switch', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111', footerWidth: 758 });
  const FakeEl = env.footer.constructor;
  const hud = env.hud();
  const topHud = env.topHud();
  assert.ok(hud && topHud);
  assert.ok(topHud.querySelector('.agy-studio-hud-fold-btn'));
  assert.equal(hud.querySelector('.agy-studio-hud-fold-btn'), null);

  const leftGroup = new FakeEl('div');
  leftGroup.className = 'flex min-w-0 flex-1 items-center gap-0';
  const plusBtn = new FakeEl('button');
  const modelBtn = env.footer.querySelector('button[data-testid="model-selector-trigger"]');
  modelBtn.textContent = 'Orchestrator Gemini 4 Argon High';
  leftGroup.appendChild(plusBtn);
  leftGroup.appendChild(modelBtn);

  const rightGroup = new FakeEl('div');
  rightGroup.className = 'shrink-0 flex items-center gap-0.5';
  const permBtn = env.footer.querySelector('button[data-testid="permissions-selector-trigger"]');
  rightGroup.appendChild(permBtn);

  env.footer.children = [];
  env.footer.appendChild(leftGroup);
  env.footer.appendChild(hud);
  env.footer.appendChild(rightGroup);

  let modelWidth = 222; // Orchestrator Gemini 4 Argon High
  let rightWidth = 183; // Turbo + mic + stop
  plusBtn.getBoundingClientRect = () => ({ width: 28, height: 28 });
  modelBtn.getBoundingClientRect = () => ({ width: modelWidth, height: 28 });
  leftGroup.getBoundingClientRect = () => ({ width: 325, height: 28 });
  rightGroup.getBoundingClientRect = () => ({ width: rightWidth, height: 28 });
  permBtn.getBoundingClientRect = () => ({ width: 79, height: 28 });

  const sessionAvg = hud.querySelector('.agy-studio-hud-session-avg');
  const avgItems = sessionAvg.children;
  const ctxSeg = hud.querySelector('.agy-studio-hud-seg');
  const optBtn = hud.querySelector('.agy-studio-hud-btn');

  // 真实指标尺寸：首字=56，耗时=62，速率=56（gap 6 + 1px ::after => 63 / 131 / 193）；ctx=121
  avgItems[0].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') ? { width: 0, height: 0 } : { width: 56, height: 12 });
  avgItems[1].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 62, height: 12 });
  avgItems[2].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-1') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 56, height: 12 });
  sessionAvg.getBoundingClientRect = () => {
    if (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow')) return { width: 0, height: 0 };
    if (hud.classList.contains('is-trim-avg-2')) return { width: 63, height: 24 };
    if (hud.classList.contains('is-trim-avg-1')) return { width: 131, height: 24 };
    return { width: 193, height: 24 };
  };
  ctxSeg.getBoundingClientRect = () => (hud.classList.contains('is-minimal') ? { width: 0, height: 0 } : { width: 121, height: 24 });
  optBtn.getBoundingClientRect = () => (optBtn.classList.contains('is-hidden') ? { width: 0, height: 0 } : { width: 24, height: 24 });

  const origGetComputedStyle = env.window.getComputedStyle;
  env.window.getComputedStyle = (el) => {
    if (el === env.footer) return { display: 'flex', paddingLeft: '2px', paddingRight: '2px', columnGap: '4px', gap: '4px', backgroundColor: 'rgb(255, 255, 255)' };
    if (el === leftGroup) return { display: 'flex', flexGrow: '1', paddingLeft: '0px', paddingRight: '0px', columnGap: '0px', gap: '0px' };
    if (el === rightGroup) return { display: 'flex', flexGrow: '0', paddingLeft: '0px', paddingRight: '0px', columnGap: '2px', gap: '2px' };
    if (el === hud) return { display: 'inline-flex', paddingLeft: '2px', paddingRight: '2px', columnGap: '2px', gap: '2px' };
    if (el === sessionAvg && (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow'))) return { display: 'none' };
    if (el === optBtn && optBtn.classList.contains('is-hidden')) return { display: 'none' };
    return origGetComputedStyle(el);
  };

  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    context: { used_tokens: 283000, limit_tokens: 512000, used_percent: 55 },
    performance: {
      status: 'streaming',
      session_avg_first_token_ms: 6720,
      session_avg_duration_ms: 14380,
      session_avg_tokens_per_second: 191,
    },
    updated_at: 6000,
  });
  env.flushRAF();

  // 长模型文案下 budget = 758 - (250 + 183 + 4 + 8 + 4) = 309px；移除底栏折叠按钮后可完整容纳「首字 + 耗时 + 上下文环」（258px）
  assert.equal(hud.classList.contains('is-hide-avg'), false);
  assert.equal(hud.classList.contains('is-trim-avg-2'), false, 'must not drop down to single avg item and leave blank space');
  assert.equal(hud.classList.contains('is-trim-avg-1'), true);

  // 先切为超长模型名挤压至仅剩单指标，再切回正常短模型名：签名变更后应立即免迟滞恢复三项全量指标
  modelBtn.textContent = 'Orchestrator Gemini 4 Argon Ultra Preview';
  modelWidth = 310; // budget = 758 - 537 = 221px -> is-trim-avg-2 (63 + 121 + 6 = 190px)
  env.triggerMutations([{ target: modelBtn }]);
  await new Promise((resolve) => setTimeout(resolve, 75));
  env.flushRAF();
  assert.equal(hud.classList.contains('is-trim-avg-2'), true);

  modelBtn.textContent = 'Gemini 4 Neon';
  modelWidth = 140; // budget = 758 - 367 = 391px >= 320px -> 立刻恢复完整三项均值
  env.triggerMutations([{ target: modelBtn }]);
  await new Promise((resolve) => setTimeout(resolve, 75));
  env.flushRAF();
  assert.equal(hud.classList.contains('is-trim-avg-1'), false);
  assert.equal(hud.classList.contains('is-trim-avg-2'), false);
  assert.equal(hud.classList.contains('is-hide-avg'), false);

  env.window.__studioHudUnmount();
});

test('composer_hud unwraps nested flex spacers, groups ctx seg text baseline, and detects clipped sessionAvg overflow', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111', footerWidth: 753 });
  const FakeEl = env.footer.constructor;
  const hud = env.hud();

  const leftOuter = new FakeEl('div');
  leftOuter.className = 'flex min-w-0 flex-1 items-center gap-0';
  const leftInner = new FakeEl('div');
  leftInner.className = 'flex min-w-0 flex-1 items-center';
  const plusBtn = new FakeEl('button');
  const modelBtn = env.footer.querySelector('button[data-testid="model-selector-trigger"]');
  modelBtn.textContent = 'Gemini 4 Hydrogen Extra High';
  const emptySpacer = new FakeEl('div');
  emptySpacer.className = 'flex-1';
  leftInner.appendChild(plusBtn);
  leftInner.appendChild(modelBtn);
  leftInner.appendChild(emptySpacer);
  leftOuter.appendChild(leftInner);

  const rightGroup = new FakeEl('div');
  rightGroup.className = 'shrink-0 flex items-center';
  const permBtn = env.footer.querySelector('button[data-testid="permissions-selector-trigger"]');
  rightGroup.appendChild(permBtn);

  env.footer.children = [];
  env.footer.appendChild(leftOuter);
  env.footer.appendChild(hud);
  env.footer.appendChild(rightGroup);

  plusBtn.getBoundingClientRect = () => ({ width: 28, height: 28 });
  modelBtn.getBoundingClientRect = () => ({ width: 195, height: 28 });
  emptySpacer.getBoundingClientRect = () => ({ width: 120, height: 28 });
  leftInner.getBoundingClientRect = () => ({ width: 343, height: 28 });
  leftOuter.getBoundingClientRect = () => ({ width: 343, height: 28 });
  rightGroup.getBoundingClientRect = () => ({ width: 192, height: 28 });
  permBtn.getBoundingClientRect = () => ({ width: 192, height: 28 });

  const sessionAvg = hud.querySelector('.agy-studio-hud-session-avg');
  const avgItems = sessionAvg.children;
  const ctxSeg = hud.querySelector('.agy-studio-hud-seg');
  const segText = ctxSeg.children[1];
  assert.ok(segText?.classList.contains('agy-studio-hud-seg-text'), 'context pct and cap should share a baseline-aligned seg-text container');
  assert.ok(segText.contains(ctxSeg.querySelector('.agy-studio-hud-pct')));
  assert.ok(segText.contains(ctxSeg.querySelector('.agy-studio-hud-cap')));

  let ctxW = 115;
  let unclippedAvgW = 197;
  avgItems[0].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') ? { width: 0, height: 0 } : { width: 60, height: 14 });
  avgItems[1].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 60, height: 14 });
  avgItems[2].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-1') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 61, height: 14 });
  sessionAvg.getBoundingClientRect = () => {
    if (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow')) return { width: 0, height: 0 };
    if (hud.classList.contains('is-trim-avg-2')) return { width: 66, height: 24 };
    if (hud.classList.contains('is-trim-avg-1')) return { width: 131, height: 24 };
    return { width: Math.min(unclippedAvgW, 180), height: 24 };
  };
  Object.defineProperty(sessionAvg, 'scrollWidth', {
    configurable: true,
    get: () => (hud.classList.contains('is-trim-avg-1') ? 131 : (hud.classList.contains('is-trim-avg-2') ? 66 : unclippedAvgW)),
  });
  ctxSeg.getBoundingClientRect = () => ({ width: ctxW, height: 24 });

  const origGetComputedStyle = env.window.getComputedStyle;
  env.window.getComputedStyle = (el) => {
    if (el === env.footer) return { display: 'flex', paddingLeft: '0px', paddingRight: '0px', columnGap: '4px', gap: '4px', backgroundColor: 'rgb(255, 255, 255)' };
    if (el === leftOuter || el === leftInner || el === emptySpacer) return { display: 'flex', flexGrow: '1', paddingLeft: '0px', paddingRight: '0px', columnGap: '0px', gap: '0px' };
    if (el === rightGroup) return { display: 'flex', flexGrow: '0', paddingLeft: '0px', paddingRight: '0px', columnGap: '2px', gap: '2px' };
    if (el === hud) return { display: 'inline-flex', paddingLeft: '1px', paddingRight: '1px', columnGap: '2px', gap: '2px' };
    if (el === sessionAvg) return { display: hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') ? 'none' : 'inline-flex', columnGap: '5px', gap: '5px' };
    return origGetComputedStyle(el);
  };

  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    context: { used_tokens: 78400, limit_tokens: 512000, used_percent: 15 },
    performance: {
      status: 'streaming',
      session_avg_first_token_ms: 13480,
      session_avg_duration_ms: 19400,
      session_avg_tokens_per_second: 207,
    },
    updated_at: 7000,
  });
  env.flushRAF();

  assert.equal(hud.classList.contains('is-trim-avg-1'), false, 'nested flex-1 spacer must not hide speed metric');
  assert.equal(hud.style.maxWidth, '326px');

  ctxW = 140;
  unclippedAvgW = 210;
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    context: { used_tokens: 512000, limit_tokens: 512000, used_percent: 100 },
    performance: {
      status: 'streaming',
      session_avg_first_token_ms: 13480,
      session_avg_duration_ms: 19400,
      session_avg_tokens_per_second: 207,
    },
    updated_at: 8000,
  });
  env.flushRAF();
  assert.equal(hud.classList.contains('is-trim-avg-1'), true, 'overflowing tier-0 metrics must downshift instead of visually clipping');

  env.window.__studioHudUnmount();
});

test('HUD defers footer context ring to top bar when Antigravity native context indicator is visible', () => {
  const env = createFakeDOMSandbox({
    footerWidth: 680,
    cascadeId: '22222222-2222-4222-8222-222222222222',
  });

  const hud = env.hud();
  const topHud = env.topHud();
  const ctxSeg = hud.querySelector('.agy-studio-hud-seg');
  const ctxPop = hud.querySelector('.agy-studio-hud-ctx-pop');
  const topCtxBtn = topHud.querySelector('.agy-studio-hud-top-ctx');

  env.window.__studioOnMetricsUpdate({
    conversation_id: '22222222-2222-4222-8222-222222222222',
    source_kind: 'gateway',
    context: { used_tokens: 120000, limit_tokens: 512000, used_percent: 23 },
    performance: { status: 'ok', input_tokens: 120000, output_tokens: 800 },
    updated_at: 1000,
  });
  env.flushRAF();

  assert.equal(hud.classList.contains('is-native-ctx'), false);
  assert.equal(topHud.classList.contains('is-footer-ctx-hidden'), false);

  // 开启 2.38.0 原生上下文指示器：底栏自动收起重复上下文环，顶栏切换展示 topCtxBtn 并支持固定锚点弹窗
  const nativeBtn = env.document.createElement('button');
  nativeBtn.setAttribute('data-testid', 'context-usage-indicator');
  nativeBtn.getBoundingClientRect = () => ({ left: 520, top: 600, width: 28, height: 28 });
  env.footer.appendChild(nativeBtn);
  env.setFooterWidth(681);

  assert.equal(hud.classList.contains('is-native-ctx'), true);
  assert.equal(topHud.classList.contains('is-footer-ctx-hidden'), true);
  assert.equal(topCtxBtn.classList.contains('is-hidden'), false);

  topCtxBtn.click();
  assert.equal(ctxSeg.classList.contains('is-open'), true);
  assert.equal(ctxPop.classList.contains('is-fixed-anchor'), true);

  // 关闭原生上下文指示器后自动恢复底栏展示
  env.footer.removeChild(nativeBtn);
  env.setFooterWidth(680);
  assert.equal(hud.classList.contains('is-native-ctx'), false);
  assert.equal(topHud.classList.contains('is-footer-ctx-hidden'), false);

  env.window.__studioHudUnmount();
});

test('宠物成长阶段协议随会话轮次与上下文深度自动切换精灵图与差异化文案，新会话自动复位', async () => {
  const conv = '33333333-3333-4333-8333-333333333333';
  const env = createFakeDOMSandbox({ cascadeId: conv, footerWidth: 720, initialLang: 'zh-CN' });
  try {
    let ts = 1000;
    const req = env.bridgeCalls.at(-1);
    const evoPet = {
      hash: 'dev-evo-hash-1',
      mode: 'both',
      shared_sprite: 'data:image/png;base64,JR00',
      shared_stage_sprites: {
        mid: 'data:image/png;base64,MD01',
        senior: 'data:image/png;base64,SR02',
      },
      light: {
        dual_sheet: false,
        rows_per_mode: 5,
        rendering: 'auto',
        facing: 'left',
        display_size: 54,
        narrow_size: 42,
        ground_offset_y: 8,
        ripple: true,
        bubbles: false,
        subagent_squad: true,
        captions: {
          'zh-CN': { sleep: '炫完奶茶小憩…', thinking: '有点难，查查文档…' },
        },
        stages: [
          {
            id: 'mid',
            min_turns: 6,
            min_context_pct: 30,
            rows_per_mode: 5,
            rendering: 'auto',
            display_size: 54,
            narrow_size: 42,
            facing: 'left',
            ground_offset_y: 8,
            captions: { 'zh-CN': { stageUp: '晋升中级主力！', thinking: '胸有成竹，盘下逻辑…' } },
          },
          {
            id: 'senior',
            min_turns: 16,
            min_context_pct: 60,
            rows_per_mode: 5,
            rendering: 'auto',
            display_size: 54,
            narrow_size: 42,
            facing: 'left',
            ground_offset_y: 8,
            captions: { 'zh-CN': { stageUp: '架构师觉醒！', thinking: '运筹帷幄，审视全局…' } },
          },
        ],
      },
    };
    env.window.__studioOnBridgeReply(req.reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      composer_pet: evoPet,
      context: { used_tokens: 10000, limit_tokens: 200000, used_percent: 5 },
      performance: { status: 'streaming', action_kind: 'thinking', session_steps_count: 2 },
    });
    await Promise.resolve();
    env.flushRAF();

    const petLane = env.document.body.querySelector('.agy-studio-octo');
    const caption = () => petLane.querySelector('.agy-studio-octo-caption-text').textContent;
    assert.ok(petLane, '应挂载宠物轨道');
    assert.equal(petLane.getAttribute('data-stage'), '');
    assert.equal(petLane.style.getPropertyValue('--octo-sheet'), 'url("data:image/png;base64,JR00")');
    assert.equal(caption(), '有点难，查查文档…');

    // 1. 轮次达到 6 轮 -> 晋级中级主力：切图 MD01 + 弹 stageUp 气泡；带 2 个子代理时全部由初级(JR00)担任
    env.window.__studioOnMetricsUpdate({
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      context: { used_tokens: 20000, limit_tokens: 200000, used_percent: 10 },
      performance: { status: 'streaming', action_kind: 'thinking', session_steps_count: 6 },
      subagents: { active_count: 2, items: [{ id: 's1', status: 'streaming', action_kind: 'tool_call' }, { id: 's2', status: 'streaming', action_kind: 'thinking' }] },
    });
    env.flushRAF();
    assert.equal(petLane.getAttribute('data-stage'), 'mid');
    assert.equal(petLane.style.getPropertyValue('--octo-sheet'), 'url("data:image/png;base64,MD01")');
    assert.equal(caption(), '晋升中级主力！');
    let minis = petLane.querySelectorAll('.agy-studio-octo-mini');
    assert.equal(minis.length, 2);
    assert.equal(minis[0].getAttribute('data-sub-stage'), 'base');
    assert.equal(minis[0].style.getPropertyValue('--octo-sheet'), 'url("data:image/png;base64,JR00")');
    assert.equal(minis[1].style.getPropertyValue('--octo-sheet'), 'url("data:image/png;base64,JR00")');

    // 2. 上下文达到 62%（哪怕轮次未满 16）-> 晋级资深架构师：切图 SR02 + 弹 stageUp；带 2 个子代理时依次为中级(MD01) + 初级(JR00)
    env.window.__studioOnMetricsUpdate({
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      context: { used_tokens: 124000, limit_tokens: 200000, used_percent: 62 },
      performance: { status: 'streaming', action_kind: 'thinking', session_steps_count: 10 },
      subagents: { active_count: 2, items: [{ id: 's1', status: 'streaming', action_kind: 'tool_call' }, { id: 's2', status: 'streaming', action_kind: 'thinking' }] },
    });
    env.flushRAF();
    assert.equal(petLane.getAttribute('data-stage'), 'senior');
    assert.equal(petLane.style.getPropertyValue('--octo-sheet'), 'url("data:image/png;base64,SR02")');
    assert.equal(caption(), '架构师觉醒！');
    minis = petLane.querySelectorAll('.agy-studio-octo-mini');
    assert.equal(minis.length, 2);
    assert.equal(minis[0].getAttribute('data-sub-stage'), 'mid');
    assert.equal(minis[0].style.getPropertyValue('--octo-sheet'), 'url("data:image/png;base64,MD01")');
    assert.equal(minis[1].getAttribute('data-sub-stage'), 'base');
    assert.equal(minis[1].style.getPropertyValue('--octo-sheet'), 'url("data:image/png;base64,JR00")');

    // 2.5 压缩上下文后水位降到 15%，配合用户自定义阈值覆写 [20, 45]、尺寸倍率 125% 与速度倍率 150%：自动回春至初级、放大轨道并实时缩放步频与移速
    env.advanceTime(1200);
    env.document.dispatchEvent({ type: 'visibilitychange' });
    const reqOv = env.bridgeCalls.at(-1);
    env.window.__studioOnBridgeReply(reqOv.reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      composer_pet: { hash: 'dev-evo-hash-1', mode: 'both', unchanged: true },
      pet_size_scale: 125,
      pet_speed_scale: 150,
      pet_stage_thresholds: [20, 45],
      context: { used_tokens: 30000, limit_tokens: 200000, used_percent: 15 },
      performance: { status: 'streaming', action_kind: 'thinking', session_steps_count: 10 },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(petLane.getAttribute('data-stage'), '', '自定义阈值覆写下 15% 应回春至初级');
    assert.equal(petLane.style.getPropertyValue('--octo-sheet'), 'url("data:image/png;base64,JR00")');
    assert.equal(petLane.style.getPropertyValue('--octo-size-base'), '68px', '54 * 125% 应四舍五入为 68px');
    assert.equal(petLane.style.getPropertyValue('--octo-size-narrow'), '53px', '42 * 125% 应四舍五入为 53px');
    assert.equal(petLane.style.getPropertyValue('--octo-speed-scale'), '1.5', '150% 速度倍率应写入 --octo-speed-scale');
    assert.equal(petLane.style.height, '92px', '轨道高度应同步放大为 68 + 24 = 92px');

    env.window.__studioOnMetricsUpdate({
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      context: { used_tokens: 92000, limit_tokens: 200000, used_percent: 46 },
      performance: { status: 'streaming', action_kind: 'thinking', session_steps_count: 10 },
    });
    env.flushRAF();
    assert.equal(petLane.getAttribute('data-stage'), 'senior', '自定义阈值覆写 45% 时，46% 应立即晋级资深');
    assert.equal(petLane.style.getPropertyValue('--octo-sheet'), 'url("data:image/png;base64,SR02")');

    // 2.6 将 pet_size_scale 与 pet_speed_scale 复位为 0（恢复默认）：应立即回到主题原配 54px / 42px 且清除速度覆写
    env.advanceTime(1200);
    env.document.dispatchEvent({ type: 'visibilitychange' });
    const reqReset = env.bridgeCalls.at(-1);
    env.window.__studioOnBridgeReply(reqReset.reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      composer_pet: { hash: 'dev-evo-hash-1', mode: 'both', unchanged: true },
      pet_size_scale: 0,
      pet_speed_scale: 0,
      pet_stage_thresholds: [20, 45],
      context: { used_tokens: 92000, limit_tokens: 200000, used_percent: 46 },
      performance: { status: 'streaming', action_kind: 'thinking', session_steps_count: 10 },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(petLane.style.getPropertyValue('--octo-size-base'), '54px');
    assert.equal(petLane.style.getPropertyValue('--octo-size-narrow'), '42px');
    assert.equal(petLane.style.getPropertyValue('--octo-speed-scale'), '');
    assert.equal(petLane.style.height, '78px');

    // 3. 切换到新会话 -> 立即满血回春至 Stage 0（初级），不残留资深皮肤或晋级气泡
    const conv2 = '33333333-3333-4333-8333-444444444444';
    env.convView.setAttribute('data-cascade-id', conv2);
    env.window.history.pushState({}, '', `/chat/${conv2}`);
    env.flushRAF();
    assert.equal(petLane.getAttribute('data-stage'), '');
    assert.equal(petLane.style.getPropertyValue('--octo-sheet'), 'url("data:image/png;base64,JR00")');
    assert.equal(caption(), '炫完奶茶小憩…');
  } finally {
    env.window.__studioHudUnmount();
  }
});

test('composer pet pace_mode=steady collapses movement into slow thinking and uniform normal speed without turbo', async () => {
  const conv = '44444444-4444-4444-4444-444444444444';
  const env = createFakeDOMSandbox({ cascadeId: conv, footerWidth: 720, initialLang: 'zh-CN' });
  const trips = [];
  const rawCreate = env.document.createElement.bind(env.document);
  env.document.createElement = (tag) => {
    const node = rawCreate(tag);
    node.animate = (frames, options) => {
      const animation = {
        frames, options, playState: 'running', playbackRate: 1,
        play() { this.playState = 'running'; }, pause() { this.playState = 'paused'; },
        cancel() { this.playState = 'idle'; }, updatePlaybackRate(rate) { this.playbackRate = rate; },
      };
      trips.push(animation);
      return animation;
    };
    return node;
  };
  let ts = 6000;
  const push = (perf) => {
    env.window.__studioOnMetricsUpdate({
      conversation_id: conv, updated_at: ++ts, source_kind: 'gateway', performance: perf,
    });
    env.flushRAF();
  };
  try {
    const req = env.bridgeCalls.at(-1);
    env.window.__studioOnBridgeReply(req.reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      composer_pet: {
        hash: 'steady-pace-hash-1',
        mode: 'both',
        shared_sprite: 'data:image/png;base64,JR00',
        light: {
          rows_per_mode: 5, rendering: 'auto', display_size: 64, narrow_size: 50,
          facing: 'left', ground_offset_y: 3, ripple: false, bubbles: false, subagent_squad: true,
          pace_mode: 'steady',
          waiting_pose: 'idle',
        },
        dark: {
          rows_per_mode: 5, rendering: 'auto', display_size: 64, narrow_size: 50,
          facing: 'left', ground_offset_y: 3, ripple: false, bubbles: false, subagent_squad: true,
          pace_mode: 'steady',
          waiting_pose: 'idle',
        },
      },
      performance: { status: 'streaming', action_kind: 'thinking' },
    });
    await Promise.resolve();
    env.flushRAF();

    const lane = env.document.body.children.find((n) => n.classList.contains('agy-studio-octo'));
    const trip = trips.at(-1);
    assert.ok(lane.classList.contains('is-steady-pace'), 'steady 模式应挂上 is-steady-pace 类');
    assert.ok(lane.classList.contains('is-waiting-idle'), 'waiting_pose=idle 应挂上 is-waiting-idle 类以在等待态播放 Row 0');
    assert.equal(trip.playbackRate, 0.4, '思考状态保持慢速 0.4');

    push({ status: 'streaming', action_kind: 'waiting' });
    assert.equal(trip.playbackRate, 0.65, '等待响应默认走 steady 常规速度 0.65（未锁 stationaryPoses 时平滑滑行）');

    push({ status: 'streaming', action_kind: 'local_tool', action_label: '运行命令' });
    assert.equal(trip.playbackRate, 0.65, '调工具统一为常规速度 0.65');

    push({ status: 'streaming', action_kind: 'responding', tokens_per_second: 185 });
    assert.equal(trip.playbackRate, 0.65, '高 tok/s 回复不再加速，统一为常规速度 0.65');
    assert.equal(lane.classList.contains('is-turbo'), false, 'steady 模式不应触发 is-turbo 加速类');

    // 验证显式配置 normal_speed 可覆盖 steady 默认常规档（如 0.8），且思考仍固定 0.4
    env.window.__studioOnMetricsUpdate({ request_refresh: true });
    const req2 = env.bridgeCalls.at(-1);
    env.window.__studioOnBridgeReply(req2.reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      composer_pet: {
        hash: 'steady-pace-hash-2',
        mode: 'both',
        shared_sprite: 'data:image/png;base64,JR00',
        light: {
          rows_per_mode: 5, rendering: 'auto', display_size: 64, narrow_size: 50,
          facing: 'left', ground_offset_y: 3, ripple: false, bubbles: false, subagent_squad: true,
          pace_mode: 'steady',
          normal_speed: 0.8,
          waiting_pose: 'idle',
        },
        dark: {
          rows_per_mode: 5, rendering: 'auto', display_size: 64, narrow_size: 50,
          facing: 'left', ground_offset_y: 3, ripple: false, bubbles: false, subagent_squad: true,
          pace_mode: 'steady',
          normal_speed: 0.8,
          waiting_pose: 'idle',
        },
      },
      performance: { status: 'streaming', action_kind: 'responding', tokens_per_second: 185 },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(trips.at(-1).playbackRate, 0.8, '显式声明 normal_speed=0.8 时常规移动档应走 0.8');
    push({ status: 'streaming', action_kind: 'thinking' });
    assert.equal(trips.at(-1).playbackRate, 0.4, '思考慢速档不受 normal_speed 影响，保持 0.4');
  } finally {
    env.window.__studioHudUnmount();
  }
});

test('composer pet pose_debounce_ms filters transient running pose flickers while keeping wait/sleep immediate', async () => {
  const conv = '55555555-5555-4555-8555-555555555555';
  const env = createFakeDOMSandbox({ cascadeId: conv, footerWidth: 720, initialLang: 'zh-CN' });
  let ts = 7000;
  const push = (perf) => {
    env.window.__studioOnMetricsUpdate({
      conversation_id: conv, updated_at: ++ts, source_kind: 'gateway', performance: perf,
    });
    env.flushRAF();
  };
  try {
    const req = env.bridgeCalls.at(-1);
    env.window.__studioOnBridgeReply(req.reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ++ts,
      octopus_mode: 'both',
      composer_pet: {
        hash: 'debounce-hash-1',
        mode: 'both',
        shared_sprite: 'data:image/png;base64,JR00',
        light: {
          rows_per_mode: 5, rendering: 'auto', display_size: 64, narrow_size: 50,
          facing: 'left', ground_offset_y: 5, ripple: false, bubbles: false, subagent_squad: true,
          stationary_poses: ['think', 'walk', 'reply', 'tool', 'subagent'],
          pace_mode: 'steady',
          pose_debounce_ms: 50,
        },
        dark: {
          rows_per_mode: 5, rendering: 'auto', display_size: 64, narrow_size: 50,
          facing: 'left', ground_offset_y: 5, ripple: false, bubbles: false, subagent_squad: true,
          stationary_poses: ['think', 'walk', 'reply', 'tool', 'subagent'],
          pace_mode: 'steady',
          pose_debounce_ms: 50,
        },
      },
      performance: { status: 'streaming', action_kind: 'thinking' },
    });
    await Promise.resolve();
    env.flushRAF();

    const lane = env.document.body.children.find((n) => n.classList.contains('agy-studio-octo'));
    assert.equal(lane.getAttribute('data-pose'), 'think', '从休眠唤醒进入思考应立即生效');

    // 短暂闪到 waiting 仅 15ms 后又回到 thinking：应被 50ms 防抖完全吸收，不发生闪切
    push({ status: 'streaming', action_kind: 'waiting' });
    await new Promise((r) => setTimeout(r, 15));
    assert.equal(lane.getAttribute('data-pose'), 'think', '未满防抖窗口不应提前切到 walk');
    push({ status: 'streaming', action_kind: 'thinking' });
    await new Promise((r) => setTimeout(r, 70));
    assert.equal(lane.getAttribute('data-pose'), 'think', '切回原态后应取消挂起切换');

    // 稳定进入 tool_call 满防抖窗口后平滑切换
    push({ status: 'streaming', action_kind: 'local_tool', action_label: '运行命令' });
    assert.equal(lane.getAttribute('data-pose'), 'think', '刚进入 tool_call 时应先驻留防抖');
    await new Promise((r) => setTimeout(r, 80));
    env.flushRAF();
    assert.equal(lane.getAttribute('data-pose'), 'tool', '稳定停留满防抖窗口后应切入 tool');

    // wait（等待用户审批）与 sleep（结束休眠）必须 0ms 立即响应
    push({ status: 'streaming', action_kind: 'local_tool', action_label: '等待确认', action_target: 'run' });
    assert.equal(lane.getAttribute('data-pose'), 'wait', '等待确认必须立即切态');
    push({ status: 'ok' });
    assert.equal(lane.getAttribute('data-pose'), 'sleep', '任务结束休眠必须立即切态');
  } finally {
    env.window.__studioHudUnmount();
  }
});

test('拖动分栏边框改变输入框位置或尺寸时，监听外层分栏、跳过无关主题重排并带窄模式滞回避免精灵闪动', async () => {
  const conv = '77777777-7777-4777-8777-777777777777';
  const env = createFakeDOMSandbox({ cascadeId: conv, footerWidth: 720 });
  const FakeEl = env.card.constructor;
  const splitPane = new FakeEl('div');
  const shell = new FakeEl('div');
  const top = env.topHud();
  env.document.body.removeChild(env.convView);
  env.convView.removeChild(top);
  env.convView.removeChild(env.card);
  shell.appendChild(top);
  shell.appendChild(env.card);
  env.convView.appendChild(shell);
  splitPane.appendChild(env.convView);
  env.document.body.appendChild(splitPane);
  splitPane.isConnected = env.convView.isConnected = shell.isConnected = top.isConnected = env.card.isConnected = true;

  let curLeft = 180.5;
  let curWidth = 720;
  let curTop = 560;
  const syncRects = () => {
    top.getBoundingClientRect = () => ({ left: curLeft + 6, top: curTop + 6, width: curWidth - 12, height: 32 });
    env.card.getBoundingClientRect = () => ({ left: curLeft + 6, top: curTop + 38, width: curWidth - 12, height: 96 });
    env.footer.getBoundingClientRect = () => ({ left: curLeft + 6, top: curTop + 102, width: curWidth - 12, height: 32 });
    shell.getBoundingClientRect = () => ({ left: curLeft, top: curTop, width: curWidth, height: 140 });
  };
  syncRects();
  const origStyle = env.window.getComputedStyle;
  env.window.getComputedStyle = (node) => {
    if (node === shell) return { backgroundColor: 'rgb(255, 255, 255)', borderTopWidth: '1px', borderTopLeftRadius: '16px' };
    return origStyle(node);
  };

  try {
    env.window.__studioOnBridgeReply(env.bridgeCalls[0].reqId, {
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: 7000,
      octopus_mode: 'both',
      performance: { status: 'ok' },
    });
    await Promise.resolve();
    env.flushRAF();

    const lane = env.document.body.children.find((n) => n.classList.contains('agy-studio-octo'));
    assert.ok(lane, '应挂载精灵轨道');
    assert.equal(lane.style.left, '180.5px', 'Retina 半像素居中左坐标应精准保留避免锯齿抖动');
    assert.equal(lane.style.width, '720px');

    // 1. 外层分栏祖先变化（居中输入框仅水平平移，card/top/shell 自身尺寸不变）必须被 ResizeObserver 捕获并同步对齐
    const petRO = env.resizeObservers.find((obs) => obs.targets.has(splitPane));
    assert.ok(petRO, '宠物 ResizeObserver 必须覆盖外层分栏祖先容器');
    curLeft = 142.5;
    syncRects();
    env.triggerResizeFor(splitPane);
    assert.equal(lane.style.left, '142.5px', '仅外层分栏宽度改变导致居中输入框平移时应同帧跟随');
    assert.equal(lane.style.width, '720px', '纯水平平移时轨道宽度必须恒定无 ±1px 抖动');

    // 2. 拖动边框频繁改写祖先 style 但主题未变时，themeObserver 不得抢先以半成品坐标覆写精灵位置
    curLeft = 999; // 模拟尚未 layout 完成的错位读数
    syncRects();
    env.triggerMutations([{ target: splitPane, type: 'attributes', attributeName: 'style' }]);
    assert.equal(lane.style.left, '142.5px', '主题未变时 themeObserver 不应抢跑重定位导致闪动');

    // 3. 窄模式 420px 断点具备滞回：420px 进入窄模式，回拉到 428px 保持稳定不跳变，拉到 436px 才恢复宽模式
    curLeft = 80;
    curWidth = 420;
    curTop = 540;
    syncRects();
    env.triggerResizeFor(env.footer);
    assert.equal(lane.classList.contains('is-narrow'), true, '<= 420px 应切入窄模式');
    assert.equal(lane.style.width, '420px');
    assert.equal(lane.style.top, '471px', 'footer 缩放引起顶栏位置变化应在同一回调内立即对齐');

    curWidth = 428;
    syncRects();
    env.triggerResizeFor(splitPane);
    assert.equal(lane.classList.contains('is-narrow'), true, '428px 位于 420~436px 滞回带内应保持窄模式不闪跳');

    curWidth = 436;
    syncRects();
    env.triggerResizeFor(splitPane);
    assert.equal(lane.classList.contains('is-narrow'), false, '>= 436px 才切回宽模式');
  } finally {
    env.window.__studioHudUnmount();
  }
});

test('互动精灵支持轻点击互动与真正新空白会话登场，且不抢焦点、不误触发', async () => {
  const convA = '88888888-8888-4888-8888-888888888888';
  const convB = '99999999-9999-4999-8999-999999999999';
  const env = createFakeDOMSandbox({ cascadeId: convA, footerWidth: 720, language: 'zh-CN' });
  try {
    // 初始加载历史会话时不得误触发新会话登场
    env.window.__studioOnBridgeReply(env.bridgeCalls[0].reqId, {
      conversation_id: convA,
      source_kind: 'gateway',
      updated_at: 8000,
      language: 'zh-CN',
      pet_locale: 'zh-CN',
      composer_pet: {
        hash: 'tap-pet-1',
        mode: 'both',
        shared_sprite: 'data:image/png;base64,AA==',
        light: {
          rows_per_mode: 4,
          captions: { 'zh-CN': { greet: '新局开张！' } },
          tap_captions: { 'zh-CN': ['第一句互动', '第二句互动'] },
        },
        dark: {
          rows_per_mode: 4,
          captions: { 'zh-CN': { greet: '新局开张！' } },
          tap_captions: { 'zh-CN': ['第一句互动', '第二句互动'] },
        },
      },
      performance: { status: 'ok' },
    });
    await Promise.resolve();
    env.flushRAF();

    const lane = env.document.body.children.find((n) => n.classList.contains('agy-studio-octo'));
    assert.ok(lane, '应挂载精灵轨道');
    const body = lane.querySelector('.agy-studio-octo-body');
    const capText = lane.querySelector('.agy-studio-octo-caption-text');
    assert.equal(lane.getAttribute('data-react'), null, '初始挂载历史会话不得误触发 greet');

    // 1. mousedown 必须 preventDefault 以避免抢走输入框焦点
    let prevented = false;
    body.dispatchEvent({ type: 'mousedown', preventDefault() { prevented = true; } });
    assert.equal(prevented, true, '点击精灵时 mousedown 应阻止焦点抢占');

    // 2. 点击精灵触发随机纯文本台词与轻互动状态，连续点击不重复同一句
    body.dispatchEvent({ type: 'click', button: 0, stopPropagation() {} });
    const firstLine = capText.textContent;
    assert.ok(firstLine === '第一句互动' || firstLine === '第二句互动', `应显示自定义 tap_captions，实际为 ${firstLine}`);
    assert.equal(lane.getAttribute('data-react'), 'tap');

    // 超过冷却后再次点击应切到另一句
    env.advanceTime(400);
    body.dispatchEvent({ type: 'click', button: 0, stopPropagation() {} });
    const secondLine = capText.textContent;
    assert.notEqual(secondLine, firstLine, '多条点击台词连续点击时不应立即重复');

    // 3. 切换到另一个历史会话不得触发 greet
    env.convView.setAttribute('data-cascade-id', convB);
    env.window.history.pushState({}, '', '/?conversationId=' + convB);
    assert.equal(lane.getAttribute('data-react'), null, '切换至另一个历史会话不得触发新会话登场');

    // 4. 从历史会话切入真正的新空白会话时，触发简短登场招呼与 greet 台词
    env.convView.removeAttribute('data-cascade-id');
    env.window.history.pushState({}, '', '/');
    assert.equal(lane.getAttribute('data-react'), 'greet', '从历史会话切入新空白会话应触发登场');
    assert.equal(capText.textContent, '新局开张！');
  } finally {
    env.window.__studioHudUnmount();
  }
});
