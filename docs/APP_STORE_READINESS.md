# Quản Gia Tài Chính — Commercial Ready / TestFlight

## Release scope
Personal financial recordkeeping, debt tracking, plans and reminders. No lending, payment transmission, brokerage or custody. Online chat uses a generative AI provider and financial tools. Automatic iPhone screenshot recognition runs locally; sending an attachment in chat shares it with the online service. Keep the free MVP functional before testing subscription demand. Proposed price 99,000 VND/month is unvalidated; do not activate charges or purchase services without owner approval.

## Release gates
- [x] Flutter web and native shared UI, Go API, PostgreSQL, MCP.
- [x] PWA HttpOnly session and explicit origin protection (prior deployment).
- [x] Native optional secure device-local remembered session, OS authentication and app background privacy UI; mocked tests.
- [ ] Physical iPhone: first login, enable Face ID, relaunch, cancellation, passcode fallback, app switcher, background modal, logout and expired session; verify Keychain data and app reinstall behavior.
- [ ] Android: verify Keystore and biometrics on a physical device. SDK 36 and signed bundle 34 checked against Play upload certificate; see [release evidence](RELEASE.md).
- [ ] Verify financial totals against API for multiple months, debts, loans, phuong and rollover. See [calendar comparison](FINANCE_CALENDAR.md) for the Dec–Feb loan, fee, rollover and phường fixture. Resolve remaining React/Flutter parity gaps; native must not depend on legacy web for advertised features.
- [ ] Native reminders and notification permissions; do not imply background notifications before delivery is tested.
- [x] 2026-12-19, public staging API: disposable email account with chat and payments, DELETE account succeeded; old bearer GET state and fresh password login both returned 401.
- [x] 2026-12-19, Flutter web: disposable email signup, cancel deletion, verify email in confirmation, delete with password, return to login and reject fresh login (401). Build 34 stable patch 106 (iOS and Android): widget tests cover account switching and owner-specific local cleanup, including reminder storage failure.
- [ ] Verify deletion on physical devices, linked provider accounts, backup retention and support workflow.
- [x] 2026-12-19: Google web button returned 400 without Referer and 200 with only the site origin using strict-origin. Both provider pages opened in Chrome. Closing Apple's popup restored the login form without a network error.
- [x] Isolated PostgreSQL with signed test identities: Apple and Google reject mismatched session platforms, wrong identity and reused proof on deletion. Confirmed valid deletion from each of web, Android and iOS independently revokes every session; web deletion expires the cookie. Run from backend: `REMINDER_TEST_LOCAL_POSTGRES=1 go test ./cmd/server -run 'TestSocialLogin|TestAndroidAppleCallback'`.
- [ ] Complete Google and Apple sign-in with real provider accounts and verify the provider callbacks.
- [x] 2026-12-19: unsigned patch archive, build 34: `node scripts/ios-privacy-manifest.check.mjs` passed. 17 manifests parsed, declared API categories have reasons; Runner declares CA92.1 for UserDefaults.
- [x] 2026-12-19: local signed IPA 34 passed deep strict signature verification and Apple login/profile checks against release 34. All 17 privacy manifests parsed; no tracking flags/domains declared. Build 34 has no APNs entitlement; it fails the post-34 production push requirement as expected.
- [x] Inspected signed IPA 34 and GoogleSignIn 9.2.0. GoogleSignIn.bundle declares linked name, email, phone and coarse location for functionality, other data and user ID for functionality and analytics, device ID and other usage for analytics. GIDScopes.m adds basic profile and email. Cú passes the ID token to its API; social.go uses subject and verified email, not phone or location. No extra Google scopes requested by socialProof. This is a source and manifest review, not observation of Google network traffic.
- [x] Signed IPA 34: 23 embedded frameworks, 17 privacy manifests. Only GoogleSignIn declares collected data. Info.plist lists Photos, microphone, speech recognition and Face ID permissions, no location or contacts usage description. GoogleSignIn 9.2.0 source: GIDSignIn.m adds SDK version and environment, GIDEMMSupport.m includes OS name/version, and userinfo may supply basic profile names and picture URL. The app reads the ID token, which can include profile claims; the API extracts subject and verified email. See `mobile/web/help.html#privacy` for the public disclosure.
- [ ] Compare GoogleSignIn.bundle with real sign-in traffic and App Privacy, including phone number, coarse location and usage data. Missing location permission does not rule out approximate location from network metadata. Manifest declarations alone do not establish which data the app collects.
- [ ] Audit SDK coverage and actual API usage against declarations in the final signed archive; review encryption export compliance.
- [ ] Publish accurate privacy policy and support URL, identify legal operator/contact, complete App Privacy and age rating declarations; verify data handling/retention before publishing. Verify the installed client shows the provider and asks before first online send. Widget coverage: decline retains attachments, revocation prompts again, changing accounts cancels sending. Older unpatched clients still use inline disclosure.
- [ ] App Store Connect record, bundle identifier ownership, signing team, distribution certificate/profile, signed archive, screenshots, review instructions/demo account.
- [ ] TestFlight internal testing and review on physical devices; only then external beta/public submission.
- [ ] If premium added later, implement StoreKit purchases, restore, receipt/server entitlement validation, cancellation and subscription disclosure. No payment activation for initial beta.

## Build
Local toolchain checked 2026-12-13: Xcode 26.3 / iOS SDK 26.2, Flutter 3.41.2. Android SDK 36 confirmed on 2026-12-19. iOS target 13.0 or later. Check actual Apple SDK requirements again before uploading; Xcode 27 SDK requirements begin April 2027.
```sh
cd mobile
flutter pub get
flutter test
flutter build ios --release --no-codesign --dart-define=API_URL=https://api-quan-gia.codelocal.cloud
```
Unsigned output is NOT a TestFlight upload. Confirm the intended bundle ID and team before creating a signed IPA. Do not embed signing credentials or real user data in review material.

Apple references:
- https://developer.apple.com/app-store/review/guidelines/
- https://developer.apple.com/support/upcoming-requirements/
- https://developer.apple.com/app-store/submitting/

## Cost control
No new paid services or ads in this phase. Confirm existing Apple Developer membership and signing access before any payment. Test core experience with a small internal group; validate willingness to pay before building subscription infrastructure.
