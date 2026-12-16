import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

test('release app declares its UserDefaults access', () => {
  const path = fileURLToPath(new URL('../mobile/build/ios/iphoneos/Runner.app/PrivacyInfo.xcprivacy', import.meta.url));
  const manifest = JSON.parse(execFileSync('plutil', ['-convert', 'json', '-o', '-', path], { encoding: 'utf8' }));
  assert.ok(manifest.NSPrivacyAccessedAPITypes?.some(item =>
    item.NSPrivacyAccessedAPIType === 'NSPrivacyAccessedAPICategoryUserDefaults' &&
    item.NSPrivacyAccessedAPITypeReasons?.includes('CA92.1')));
});
