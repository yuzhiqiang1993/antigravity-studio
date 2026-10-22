import assert from 'node:assert/strict';
import test from 'node:test';
import { parseRefreshTokenInput, parseRefreshTokens } from '../src/screens/Accounts/refreshTokenParser.ts';

test('歧义续行不返回部分凭据，提示行号和修正方法', () => {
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
      assert.deepEqual(parseRefreshTokens(input), []);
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
