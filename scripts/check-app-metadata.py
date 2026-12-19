"""Check source assets and installed names without a signing key or mobile SDK."""
import json
import plistlib
import struct
import xml.etree.ElementTree as ET
from pathlib import Path

root = Path(__file__).resolve().parents[1]
mobile = root / 'mobile'
ios = mobile / 'ios'
android = mobile / 'android/app'
res = android / 'src/main/res'
short = 'Cú Quản Gia'
title = short + ' Thu Chi'
package = 'cloud.financialsteward.app'


def png(path, size, opaque=False):
    with path.open('rb') as file:
        header = file.read(26)
    assert header.startswith(b'\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR'), path
    assert struct.unpack('>II', header[16:24]) == (size, size), path
    if opaque:
        assert header[25] == 2, f'Expected RGB without alpha: {path}'


info = plistlib.loads((ios / 'Runner/Info.plist').read_bytes())
assert info['CFBundleDisplayName'] == short
assert f'PRODUCT_BUNDLE_IDENTIFIER = {package};' in (ios / 'Runner.xcodeproj/project.pbxproj').read_text()
catalog = ios / 'Runner/Assets.xcassets/AppIcon.appiconset'
icons = json.loads((catalog / 'Contents.json').read_text())['images']
assert any(i['idiom'] == 'ios-marketing' and i['size'] == '1024x1024' and i['scale'] == '1x' for i in icons)
for icon in icons:
    px = float(icon['size'].split('x')[0]) * int(icon['scale'][0])
    png(catalog / icon['filename'], px, icon['idiom'] == 'ios-marketing')

attr = '{http://schemas.android.com/apk/res/android}'
app = ET.parse(android / 'src/main/AndroidManifest.xml').find('application')
assert app.get(attr+'label') == short and app.get(attr+'icon') == '@mipmap/cu_launcher'
assert f'applicationId = "{package}"' in (android / 'build.gradle.kts').read_text()
assert ET.parse(res / 'values/icons.xml').findtext("item[@name='cu_launcher']") == '@mipmap/ic_launcher'
for density, size in zip(('m', 'h', 'xh', 'xxh', 'xxxh'), (48, 72, 96, 144, 192)):
    png(res / f'mipmap-{density}dpi/ic_launcher.png', size)
adaptive = ET.parse(res / 'mipmap-anydpi-v26/cu_launcher.xml')
assert adaptive.find('foreground').get(attr+'drawable') == '@drawable/cu_foreground'
assert adaptive.find('background').get(attr+'drawable') == '@drawable/cu_background'
ET.parse(res / 'drawable/cu_background.xml')
png(res / 'drawable-xxxhdpi/cu_foreground.png', 432)

for path in (mobile / 'web/manifest.json', root / 'public/manifest.webmanifest'):
    manifest = json.loads(path.read_text())
    assert manifest['name'] == title and manifest['short_name'] == short, path
    assert {'192x192', '512x512'} <= {i['sizes'] for i in manifest['icons']}, path
    for icon in manifest['icons']:
        png(path.parent / icon['src'].lstrip('/'), int(icon['sizes'].split('x')[0]))
png(root / 'public/apple-touch-icon.png', 180)
about = (mobile / 'web/about.html').read_text()
for required in (title, 'href="/help.html#privacy"', 'href="/help.html#delete"', 'href="/"'):
    assert required in about, required
help_page = (mobile / 'web/help.html').read_text()
for required in (title, 'mailto:support@codelocal.cloud', 'id="privacy"', 'id="delete"', 'id="usage"'):
    assert required in help_page, required
print('iOS, Android and web: names, IDs, icon dimensions and help links OK')
