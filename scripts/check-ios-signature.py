"""Check a distribution IPA against the entitlements of its source branch."""
import plistlib
import subprocess
import sys
import tempfile
from pathlib import Path

with tempfile.TemporaryDirectory() as tmp:
    subprocess.run(['ditto', '-x', '-k', sys.argv[1], tmp], check=True)
    app = Path(tmp) / 'Payload/Runner.app'
    subprocess.run(['codesign', '--verify', '--deep', '--strict', app], check=True)
    profile = app / 'embedded.mobileprovision'
    info = plistlib.loads((app / 'Info.plist').read_bytes())
    runner = Path(__file__).resolve().parents[1] / 'mobile/ios/Runner'
    source = plistlib.loads((runner / 'Info.plist').read_bytes())
    scheme = '.'.join(reversed(source['GIDClientID'].split('.')))
    if (info.get('CFBundleIdentifier') != 'cloud.financialsteward.app' or
            info.get('CFBundleDisplayName') != source['CFBundleDisplayName'] or
            info.get('GIDClientID') != source['GIDClientID'] or
            not any(scheme in item.get('CFBundleURLSchemes', []) for item in info.get('CFBundleURLTypes', []))):
        sys.exit('IPA app identity or Google sign-in callback mismatch')
    signed = plistlib.loads(subprocess.check_output(['codesign', '-d', '--entitlements', '-', '--xml', app]))
    allowed = plistlib.loads(subprocess.check_output(['security', 'cms', '-D', '-i', profile]))['Entitlements']
    expected = plistlib.loads((runner / 'Runner.entitlements').read_bytes())
    expected['application-identifier'] = '5SW8LWW4HW.cloud.financialsteward.app'
    expected['get-task-allow'] = False
    # Xcode replaces the development entitlement when exporting for App Store Connect.
    if 'aps-environment' in expected:
        expected['aps-environment'] = 'production'
    for key, value in expected.items():
        for source, data in [('profile', allowed), ('signature', signed)]:
            if data.get(key) != value:
                sys.exit(f"Build {info['CFBundleVersion']}: invalid {key} in {source}")
    subprocess.run(['node', Path(__file__).with_name('ios-privacy-manifest.check.mjs'), app], check=True)
    print(f"Build {info['CFBundleVersion']}: distribution signature and entitlements OK")
