import { copyFileSync } from 'node:fs';

for (const name of ['192', '512', 'maskable-512']) {
  copyFileSync(`mobile/web/icons/Icon-${name}.png`, `public/icons/icon-${name}.png`);
}
copyFileSync('mobile/ios/Runner/Assets.xcassets/AppIcon.appiconset/Icon-App-60x60@3x.png', 'public/apple-touch-icon.png');
