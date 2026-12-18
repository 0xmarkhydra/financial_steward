#!/bin/bash
# Export an unsigned Shorebird archive without losing Sign in with Apple.
set -euo pipefail
cd "$(dirname "$0")/.."
archive=mobile/build/ios/archive/Runner.xcarchive
out=mobile/build/ios/ipa
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
ditto "$archive" "$tmp/Runner.xcarchive"
codesign --force --sign - --entitlements mobile/ios/Runner/Runner.entitlements \
  "$tmp/Runner.xcarchive/Products/Applications/Runner.app"
cat > "$tmp/options.plist" <<'PLIST'
<plist version="1.0"><dict>
<key>method</key><string>app-store-connect</string>
<key>teamID</key><string>5SW8LWW4HW</string>
<key>manageAppVersionAndBuildNumber</key><false/>
</dict></plist>
PLIST
xcodebuild -exportArchive -archivePath "$tmp/Runner.xcarchive" \
  -exportOptionsPlist "$tmp/options.plist" -exportPath "$tmp/export"
python3 scripts/check-ios-signature.py "$tmp"/export/*.ipa
mkdir -p "$out"
cp "$tmp"/export/*.ipa "$out/"
