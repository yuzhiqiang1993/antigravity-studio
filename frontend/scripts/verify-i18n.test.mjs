import assert from 'node:assert/strict';
import { test } from 'node:test';
import { dictionaryFor, formatMessage, translateMessage } from '../src/i18n/lookup.ts';
import { formatTokensExact, formatDateTime } from '../src/utils/format.ts';
import { countParams, formatCount } from '../src/domain/usage/usageNumberFormatter.ts';
import { pluralTemplate } from '../src/i18n/plural.ts';

test('选择基数词形时保留原始数量，显示时保留分组与缩写', () => {
  const forms = { one: 'one', few: 'few', many: 'many', other: 'other' };
  const counts = [0, 1, 2, 5, 11, 21, 22, 101, 1.5];
  for (const [language, expected] of [
    ['ru', 'many one few many many one few one other'],
    ['en-US', 'other one other other other other other other other'],
    ['es', 'other one other other other other other other other'],
    ['pt-BR', 'one one other other other other other other one'],
    ['id', 'other other other other other other other other other'],
    ['vi', 'other other other other other other other other other'],
  ]) {
    assert.equal(counts.map(count => pluralTemplate(language, forms, { count })).join(' '), expected, language);
  }
  assert.equal(pluralTemplate('pt-BR', forms, { count: '1.001', rawCount: 1001 }), 'other');
  assert.equal(pluralTemplate('ru', forms, { count: '1 021', rawCount: 1021 }), 'one');
  assert.equal(pluralTemplate('ru', forms, { count: '1.2K' }), undefined);
});

test('组件、纯函数和托盘使用同一套数量文案', () => {
  const s = dictionaryFor('en-GB');
  assert.equal(formatMessage(s, 'activityToolCount', { count: 1 }), '1 action');
  assert.equal(translateMessage('en-US', 'activityToolCount', { count: 0 }), '0 actions');
  assert.equal(translateMessage('en-US', 'trayDispatchPoolCountLabel', { count: '1' }), '1 account');
  assert.equal(translateMessage('en-US', 'sessionsTurnsUnit', { count: 1 }), ' turn');
  assert.equal(translateMessage('en-US', 'activityRetentionDays', { days: 1 }), 'Logs kept for 1 day');
  assert.equal(translateMessage('en-US', 'activityRetentionDays', { days: 7 }), 'Logs kept for 7 days');
  assert.equal(translateMessage('en-US', 'sessionsBatchMoveSuccess', { count: 1, folder: '$count' }), 'Moved 1 session to $count');
});

test('西语区域标签和葡语别名共用已注册的文案，数量取原值', () => {
  assert.equal(translateMessage('es-MX', 'sessionsDeleteSuccess', { count: 1 }), 'Se eliminó 1 sesión');
  assert.equal(translateMessage('es', 'sessionsDeleteSuccess', { count: 2 }), 'Se eliminaron 2 sesiones');
  assert.equal(translateMessage('pt', 'sessionsDeleteSuccess', { count: 1 }), 'Foi excluída 1 sessão');
  assert.equal(translateMessage('pt-BR', 'sessionsDeleteSuccess', countParams(1001, 'pt-BR')), 'Foram excluídas 1.001 sessões');
});

test('俄语根据原始数值选择词形，11 至 14 与 21 至 24 采用不同规则', () => {
  for (const [count, unit] of [
    [0, 'аккаунтов'], [1, 'аккаунт'], [2, 'аккаунта'], [5, 'аккаунтов'],
    [11, 'аккаунтов'], [12, 'аккаунтов'], [14, 'аккаунтов'],
    [21, 'аккаунт'], [22, 'аккаунта'], [24, 'аккаунта'], [25, 'аккаунтов'],
  ]) {
    assert.equal(translateMessage('ru-RU', 'trayDispatchPoolCountLabel', { count }), `${count} ${unit}`);
  }
  assert.equal(translateMessage('ru', 'trayDispatchPoolCountLabel', countParams(1021, 'ru')), '1 021 аккаунт');
  assert.equal(translateMessage('ru', 'sessionsTurnsUnit', { count: 22 }), ' хода');
  assert.equal(translateMessage('ru', 'providerModelSelectionHint', { total: 21 }).startsWith('Загружена 21 модель.'), true);
});

test('用量与活动日志按 Studio 语言显示数量和日期', () => {
  for (const [language, expected] of [
    ['en-US', '12,345'], ['pt_BR.UTF-8', '12.345'], ['id-ID', '12.345'], ['vi', '12.345'], ['ru', '12 345'],
  ]) {
    assert.equal(formatCount(12345, language), expected);
    assert.equal(formatTokensExact(12345, language), expected);
  }
  const stamp = new Date(2026, 9, 23, 14, 15, 16).getTime();
  assert.match(formatDateTime(stamp, 'pt-BR'), /23\/10.*14:15:16/);
  assert.match(formatDateTime(stamp, 'ru-RU'), /23\.10.*14:15:16/);
});
