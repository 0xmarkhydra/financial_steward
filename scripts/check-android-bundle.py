"""Verify an upload AAB without access to the signing key."""
import hashlib
import json
import ssl
import sys
import tempfile
import xml.etree.ElementTree as ET
from pathlib import Path
from subprocess import DEVNULL, check_output, run
from zipfile import ZipFile

bundle, tool, readelf, build, fingerprint = sys.argv[1:]
android = '{http://schemas.android.com/apk/res/android}'
cli = ['java', '-jar', tool]
run([*cli, 'validate', '--bundle='+bundle], check=True, stdout=DEVNULL)
manifest = ET.fromstring(check_output([*cli, 'dump', 'manifest', '--bundle='+bundle]))
app = manifest.find('application')
if (manifest.get('package') != 'cloud.financialsteward.app' or
        manifest.get(android+'versionCode') != build or
        int(manifest.find('uses-sdk').get(android+'targetSdkVersion')) < 36 or
        app.get(android+'allowBackup') != 'false' or
        app.get(android+'debuggable', 'false') != 'false'):
    sys.exit('Unexpected Android app, build, SDK, backup or debug settings')
config = json.loads(check_output([*cli, 'dump', 'config', '--bundle='+bundle]))
if config['optimizations']['uncompressNativeLibraries']['alignment'] != 'PAGE_ALIGNMENT_16K':
    sys.exit('Native libraries require 16 KB page alignment')

# Trust only the pinned public upload certificate, never the private keystore.
pem = check_output(['keytool', '-printcert', '-rfc', '-jarfile', bundle], text=True)
pem = pem[pem.index('-----BEGIN CERTIFICATE-----'):].strip()
if hashlib.sha256(ssl.PEM_cert_to_DER_cert(pem)).hexdigest() != fingerprint.lower().replace(':', ''):
    sys.exit('Upload certificate SHA-256 mismatch')
with tempfile.TemporaryDirectory() as tmp:
    store = ['-keystore', str(Path(tmp)/'public.p12'), '-storepass', 'public-only']
    run(['keytool', '-importcert', '-noprompt', *store, '-alias', 'upload'], input=pem.encode(), check=True)
    run(['jarsigner', '-verify', '-strict', *store, bundle, 'upload'], check=True)
    with ZipFile(bundle) as archive:
        libs = [n for n in archive.namelist() if n.endswith('.so') and '/lib/' in n and n.split('/')[-2] in ('arm64-v8a', 'x86_64')]
        if 'base/lib/arm64-v8a/libapp.so' not in libs:
            sys.exit('Missing arm64 Flutter app')
        for name in libs:
            lib = Path(tmp)/'lib.so'
            lib.write_bytes(archive.read(name))
            headers = check_output([readelf, '-lW', lib], text=True)
            align = [int(row.split()[-1], 0) for row in headers.splitlines() if row.strip().startswith('LOAD ')]
            if not align or min(align) < 16384:
                sys.exit('Invalid 16 KB ELF alignment: '+name)
print(f'Build {build}: pinned upload signature OK; {len(libs)} 64-bit libraries aligned')
print('Permissions:', ', '.join(p.get(android+'name') for p in manifest.findall('uses-permission')))
