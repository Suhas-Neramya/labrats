import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';

const html = readFileSync(new URL('../../../index.html', import.meta.url), 'utf8');
const bootstrap = html.match(/<script>([\s\S]*?)<\/script>/)?.[1];
assert.ok(bootstrap, 'Theme must initialize before the app loads');

function loadTheme(saved: string | null, systemDark: boolean, storageBlocked = false) {
  const dataset: Record<string, string> = {};
  let toolbarColor = '';
  runInNewContext(bootstrap!, {
    localStorage: { getItem() { if (storageBlocked) throw new Error('Storage blocked'); return saved; } },
    matchMedia: () => ({ matches: systemDark }),
    document: { documentElement: { dataset }, querySelector: () => ({ setAttribute: (_name: string, value: string) => { toolbarColor = value; } }) },
  });
  return { theme: dataset.theme, themePreference: dataset.themePreference, toolbarColor };
}

test('saved light and dark preferences override the system before first paint', () => {
  assert.deepEqual(loadTheme('dark', false), { theme: 'dark', themePreference: 'dark', toolbarColor: '#101010' });
  assert.deepEqual(loadTheme('light', true), { theme: 'light', themePreference: 'light', toolbarColor: '#faf9fa' });
});

test('system theme works without a saved preference or access to storage', () => {
  for (const saved of [null, 'system', 'invalid']) {
    assert.equal(loadTheme(saved, true).theme, 'dark');
    assert.equal(loadTheme(saved, false).theme, 'light');
  }
  assert.equal(loadTheme(null, true, true).theme, 'dark');
});
