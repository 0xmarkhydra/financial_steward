import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { resolve, sep } from 'node:path';

const archive = new URL('../mobile/build/ios/archive/Runner.xcarchive/', import.meta.url);
const app = process.argv[2] ? resolve(process.argv[2]) + sep : fileURLToPath(existsSync(archive)
  ? new URL('Products/Applications/Runner.app/', archive)
  : new URL('../mobile/build/ios/iphoneos/Runner.app/', import.meta.url));

test('release app declares its UserDefaults access', () => {
  const path = app + 'PrivacyInfo.xcprivacy';
  const manifest = JSON.parse(execFileSync('plutil', ['-convert', 'json', '-o', '-', path], { encoding: 'utf8' }));
  assert.ok(manifest.NSPrivacyAccessedAPITypes?.some(item =>
    item.NSPrivacyAccessedAPIType === 'NSPrivacyAccessedAPICategoryUserDefaults' &&
    item.NSPrivacyAccessedAPITypeReasons?.includes('CA92.1')));
});

test('bundled privacy manifests are readable and provide reasons for declared API access', () => {
  const files = readdirSync(app, { recursive: true }).filter(name => name.endsWith('.xcprivacy'));
  assert.ok(files.includes('Frameworks/Flutter.framework/PrivacyInfo.xcprivacy'));
  const disclosures = [];
  for (const file of files) {
    const manifest = JSON.parse(execFileSync('plutil', ['-convert', 'json', '-o', '-', app + file], { encoding: 'utf8' }));
    assert.notEqual(manifest.NSPrivacyTracking, true, file);
    assert.ok(!manifest.NSPrivacyTrackingDomains?.length, file);
    for (const data of manifest.NSPrivacyCollectedDataTypes ?? []) {
      assert.equal(data.NSPrivacyCollectedDataTypeTracking, false, file);
      assert.equal(data.NSPrivacyCollectedDataTypeLinked, true, file);
      assert.equal(file, 'Frameworks/GoogleSignIn.framework/GoogleSignIn.bundle/PrivacyInfo.xcprivacy');
      const type = data.NSPrivacyCollectedDataType.replace(/^NSPrivacyCollectedDataType/, '');
      const purposes = data.NSPrivacyCollectedDataTypePurposes.map(p => p.replace(/^NSPrivacyCollectedDataTypePurpose/, ''));
      disclosures.push(type + ':' + purposes.sort().join(','));
    }
    for (const entry of manifest.NSPrivacyAccessedAPITypes ?? []) {
      assert.ok(entry.NSPrivacyAccessedAPIType && entry.NSPrivacyAccessedAPITypeReasons?.length, file);
    }
  }
  assert.deepEqual(disclosures.sort(), [
    'CoarseLocation:AppFunctionality', 'DeviceID:Analytics', 'EmailAddress:AppFunctionality',
    'Name:AppFunctionality', 'OtherDataTypes:Analytics,AppFunctionality', 'OtherUsageData:Analytics',
    'PhoneNumber:AppFunctionality', 'UserID:Analytics,AppFunctionality',
  ], 'SDK disclosure changed: review App Privacy and the public policy before distribution');
});
