import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { mergeCredentialFiles, parseRefreshTokenInput } from '../src/screens/Accounts/lib/refreshTokenParser.ts';

const fixtures = JSON.parse(readFileSync(new URL('../../pkg/auth/testdata/credential_formats.json', import.meta.url), 'utf8'));
for (const fixture of fixtures.cases) {
  test(`共享凭据格式：${fixture.name}`, () => {
    const input = typeof fixture.input === 'string' ? fixture.input : JSON.stringify(fixture.input);
    const { entries, error } = parseRefreshTokenInput(input);
    assert.equal(error !== null, fixture.error === true);
    const normalized = entries.map((entry) => Object.fromEntries(Object.entries({
      token: entry.token, email: entry.email, name: entry.name, custom_note: entry.customNote,
    }).filter(([, value]) => value != null && value !== '')));
    assert.deepEqual(normalized, fixture.entries ?? []);
    if (fixture.error) assert.doesNotMatch(error, /1\/\/[a-zA-Z0-9_-]+/);
  });
}

test('多个 CPA 文件合并为可导入凭据，混入其他平台时整批拒绝', async () => {
  const file = (value) => ({ text: async () => JSON.stringify(value) });
  const first = { type: 'antigravity', email: 'first@example.com', refresh_token: '1//fake-first' };
  const second = { type: 'antigravity', email: 'second@example.com', refresh_token: '1//fake-second' };
  const merged = await mergeCredentialFiles([file(first), file(second), file(first)]);
  assert.deepEqual(parseRefreshTokenInput(merged).entries.map(({ email, token }) => ({ email, token })), [
    { email: first.email, token: first.refresh_token }, { email: second.email, token: second.refresh_token },
  ]);
  await assert.rejects(mergeCredentialFiles([file(first), file({ type: 'gemini', refresh_token: '1//fake-other' })]), /Antigravity OAuth/);
});

test('歧义续行不返回部分凭据，提示行号和修正方法', async () => {
  const head = '1//synthetic-token-head-';
  for (const tail of ['note', 'ProductionAccountBackup', 'SyntheticTail_'.repeat(8)]) {
    for (const separator of ['\n', '\r\n', '\n   ']) {
      const input = head + separator + tail;
      const { entries, error } = parseRefreshTokenInput(input);
      assert.deepEqual(entries, []);
      assert.match(error, /第 2 行/);
      assert.match(error, /行首加 #/);
      assert.ok(!error.includes(head));
      assert.ok(!error.includes(tail));
      await assert.rejects(mergeCredentialFiles([{ text: async () => input }]), /第 2 行/);
    }
  }
});

test('保留多条凭据原值，显式备注不拼入 Token', () => {
  const first = '1//tokenAAAAAAAAAAAA';
  const second = '1//tokenBBBBBBBBBBBB';
  for (const input of [
    `${first}\n${second}`,
    `${first}\nuser@example.com:${second}`,
    `${first}\n# ProductionAccountBackup\n${second}`,
  ]) {
    const { entries, error } = parseRefreshTokenInput(input);
    assert.equal(error, null);
    assert.deepEqual(entries.map((entry) => entry.token), [first, second]);
  }
  const { entries } = parseRefreshTokenInput(`user@example.com:${first}`);
  assert.equal(entries[0].email, 'user@example.com');
});

test('JSON 备份的多行排版与备注不参与续行判定', () => {
  const token = '1//synthetic-JSON-token';
  const { entries, error } = parseRefreshTokenInput(JSON.stringify({
    accounts: [{ refresh_token: token, note: 'ProductionAccountBackup' }],
  }, null, 2));
  assert.equal(error, null);
  assert.equal(entries.length, 1);
  assert.equal(entries[0].token, token);
  assert.equal(entries[0].customNote, 'ProductionAccountBackup');
});
