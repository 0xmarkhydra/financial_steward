"""Check the actual TestFlight IPA, including its signed Apple login entitlement."""
import plistlib
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path

with tempfile.TemporaryDirectory() as tmp, zipfile.ZipFile(sys.argv[1]) as ipa:
    app = 'Payload/Runner.app/'
    binary = ipa.extract(app + 'Runner', tmp)
    profile = ipa.extract(app + 'embedded.mobileprovision', tmp)
    info = plistlib.loads(ipa.read(app + 'Info.plist'))
    signed = plistlib.loads(subprocess.check_output(['codesign', '-d', '--entitlements', ':-', binary]))
    allowed = plistlib.loads(subprocess.check_output(['security', 'cms', '-D', '-i', profile]))['Entitlements']
    expected = plistlib.loads((Path(__file__).resolve().parents[1] / 'mobile/ios/Runner/Runner.entitlements').read_bytes())
    expected['application-identifier'] = '5SW8LWW4HW.cloud.financialsteward.app'
    expected['get-task-allow'] = False
    for key, value in expected.items():
        for source, data in [('profile', allowed), ('signature', signed)]:
            if data.get(key) != value:
                sys.exit(f"Build {info['CFBundleVersion']}: invalid {key} in {source}")
    print(f"Build {info['CFBundleVersion']}: Apple login entitlement OK")
