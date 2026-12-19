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
    signed = plistlib.loads(subprocess.check_output(['codesign', '-d', '--entitlements', '-', '--xml', app]))
    allowed = plistlib.loads(subprocess.check_output(['security', 'cms', '-D', '-i', profile]))['Entitlements']
    expected = plistlib.loads((Path(__file__).resolve().parents[1] / 'mobile/ios/Runner/Runner.entitlements').read_bytes())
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
