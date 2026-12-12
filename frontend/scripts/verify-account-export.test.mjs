import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { afterAll, spyOn, test } from 'bun:test';
import { StudioService } from '../src/mygo.ts';
import { StudioApi } from '../src/ipc/bindings.ts';
import { parseRefreshTokenInput } from '../src/screens/Accounts/lib/refreshTokenParser.ts';

const credentials = JSON.stringify([{
  email: 'backup@example.com',
  refresh_token: '1//fake-export-token',
  refreshToken: '1//fake-export-token',
  name: 'Backup Account',
  custom_note: '迁移账号',
}]);
const getAccountToken = spyOn(StudioService, 'getAccountToken').mockResolvedValue('1//fake-export-token');
const exportAccounts = spyOn(StudioService, 'exportAccounts').mockResolvedValue(credentials);
const exportAccountsForFormat = spyOn(StudioService, 'exportAccountsForFormat').mockResolvedValue(credentials);
const exportAccountsToFile = spyOn(StudioService, 'exportAccountsToFile').mockResolvedValue('/tmp/accounts.json');
afterAll(() => {
  for (const method of [getAccountToken, exportAccounts, exportAccountsForFormat, exportAccountsToFile]) method.mockRestore();
});

test('single-account copy reads credentials on demand without relying on redacted list tokens', async () => {
  assert.equal(getAccountToken.mock.calls.length, 0);
  assert.equal(await StudioApi.getAccountToken('backup'), '1//fake-export-token');
  assert.deepEqual(getAccountToken.mock.calls.at(-1), ['backup']);
  const failure = new Error('account has no usable token');
  getAccountToken.mockRejectedValueOnce(failure);
  await assert.rejects(StudioApi.getAccountToken('missing'), (error) => error === failure);
  const actions = readFileSync(new URL('../src/screens/Accounts/hooks/useAccountActions.tsx', import.meta.url), 'utf8');
  const start = actions.indexOf('const handleCopyToken');
  const action = actions.slice(start, actions.indexOf('\n  return {', start));
  assert.match(action, /await StudioApi\.getAccountToken\(acc\.id\)/);
  assert.doesNotMatch(action, /acc\.tokens/);
});

test('exported JSON contains email and renewable credentials recognized by the import dialog', async () => {
  const json = await StudioApi.exportAccounts();
  const { entries, error } = parseRefreshTokenInput(json);
  assert.equal(error, null);
  assert.deepEqual(entries, [{
    email: 'backup@example.com', token: '1//fake-export-token',
    name: 'Backup Account', customNote: '迁移账号',
  }]);
});

test('export errors propagate instead of being replaced by an empty backup', async () => {
  const failure = new Error('export failed');
  exportAccounts.mockRejectedValueOnce(failure);
  await assert.rejects(StudioApi.exportAccounts(), (error) => error === failure);
  exportAccountsForFormat.mockRejectedValueOnce(failure);
  await assert.rejects(StudioApi.exportAccountsForFormat('cpa'), (error) => error === failure);
  exportAccountsToFile.mockRejectedValueOnce(failure);
  await assert.rejects(StudioApi.exportAccountsToFile('studio', 'Save credentials'), (error) => error === failure);
});

test('exports forward the selected format and localized title and preserve cancellation', async () => {
  assert.equal(await StudioApi.exportAccountsForFormat('sub2api'), credentials);
  assert.deepEqual(exportAccountsForFormat.mock.calls.at(-1), ['sub2api']);
  assert.equal(await StudioApi.exportAccountsToFile('cpa', '保存账号凭据'), '/tmp/accounts.json');
  assert.deepEqual(exportAccountsToFile.mock.calls.at(-1), ['cpa', '保存账号凭据']);
  exportAccountsToFile.mockResolvedValueOnce('');
  assert.equal(await StudioApi.exportAccountsToFile('studio', '保存账号凭据'), '');
});

test('account menu selects a format before copying or saving and does not copy email-only lists', () => {
  const screen = readFileSync(new URL('../src/screens/Accounts/AccountsScreen.tsx', import.meta.url), 'utf8');
  assert.match(screen, /onCopyAllAccounts=\{\(\) => setExportMode\('copy'\)\}/);
  assert.match(screen, /onExportAccountsToFile=\{\(\) => setExportMode\('file'\)\}/);
  assert.match(screen, /<AccountExportDialog/);
  assert.match(screen, /exportAccountCount=\{exportAccountCount\}/);
  assert.match(screen, /accountCount=\{exportAccountCount\}/);
  assert.doesNotMatch(screen, /handleCopyAllEmails/);
  const actions = readFileSync(new URL('../src/screens/Accounts/hooks/useAccountActions.tsx', import.meta.url), 'utf8');
  const action = actions.slice(actions.indexOf('const handleAccountExport'), actions.indexOf('const handleCopyToken'));
  assert.match(action, /await StudioApi\.exportAccountsForFormat\(format\)/);
  assert.match(action, /copyTextToClipboard\(content,/);
  assert.match(action, /await StudioApi\.exportAccountsToFile\(format, title\)/);
  assert.match(action, /if \(!path\) return false;\s*notify\.success/);
  const dialog = readFileSync(new URL('../src/screens/Accounts/dialogs/AccountExportDialog.tsx', import.meta.url), 'utf8');
  assert.match(dialog, /copy && format === 'cpa' && accountCount !== 1/);
  assert.match(dialog, /if \(copy\) options.push\(\{ value: 'refresh_tokens'/);
});
