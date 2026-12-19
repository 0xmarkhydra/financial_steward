# Checklist phát hành Financial Steward (iOS / Android / Web)

## Rà soát 17/12/2026

Ứng dụng chính là Flutter trong `mobile/`. Chạy `flutter pub get` rồi `flutter test` tại đây. Web dùng Dockerfile ở thư mục gốc.

| Ưu tiên | Phát hiện | Điều kiện hoàn tất |
| --- | --- | --- |
| Trước khi mở đăng ký rộng rãi | Đã có luồng xác minh và đặt lại mật khẩu. Chưa bật gửi thư thật. | Cấu hình SMTP, thử nhận thư và đặt lại bằng hộp thư kiểm thử được phép. |
| Trước khi phát hành lên kho | Android dùng cấu hình ký upload khi có `CU_UPLOAD_DIR`. Ngày 19/12, `jarsigner -verify` xác minh được AAB cục bộ, chứng thư tự ký. | Đối chiếu SHA-256 với khóa upload trên Play Console và cài thử qua kênh nội bộ. |
| Trước khi phát hành giọng nói rộng rãi | Nhận dạng và đọc tiếng Việt phụ thuộc dịch vụ hệ điều hành hoặc trình duyệt, có thể xử lý qua mạng. | Cập nhật chính sách dữ liệu. Thử mic thật trên iOS, Android, Chrome: từ chối quyền, nói số tiền, dừng, sửa, hủy, mất mạng và chuyển ứng dụng. Không tự gửi, không tự đọc số dư. |
| Đợt UX kế tiếp | Có phản hồi nhấn, chuyển tab và tùy chọn giảm chuyển động; chưa đo hiệu năng máy thật. | Đo ở chế độ profile với lịch nhiều giao dịch, đổi tab liên tục và chat dài; kiểm tra VoiceOver/TalkBack, cỡ chữ lớn. |

## 1. Trước khi cấp quyền truy cập người dùng thật

- [ ] Migrate/backup PostgreSQL; giám sát, logs không chứa email/password/token/tài chính.
- [ ] API HTTPS, cấu hình đúng `APP_ENV=production`, `DATABASE_URL`, `CORS_ORIGINS`.
- [ ] Rate limit đủ mạnh và phân tán khi chạy nhiều instance (Redis hoặc API gateway).
- [x] Đổi mật khẩu khi đã đăng nhập: giới hạn chung với xác nhận xóa, thu hồi phiên web, di động và quyền OAuth. Kiểm tra bằng `REMINDER_TEST_LOCAL_POSTGRES=1 go test ./cmd/server -run TestMobileRotation` trong `backend/`.
- [x] Xác thực email, quên mật khẩu, giới hạn gửi và nhập mã: kiểm thử PostgreSQL với hộp thư giả lập (`TestEmailRecovery`). Mã một lần, hết hạn sau 10 phút hoặc 5 lần sai. Gửi lại sau 60 giây. Chỉ email đã xác minh mới có thể đặt lại.
- [ ] Tại dịch vụ API cấu hình bí mật `SMTP_HOST` (chỉ hostname, TLS trực tiếp cổng 465), `SMTP_FROM`, `SMTP_USER`, `SMTP_PASSWORD` (AUTH PLAIN qua TLS). Kiểm tra `GET /api/v1/auth/email-status` trả `emailEnabled: true`, sau đó thử nhận thư thật, kiểm tra mã và đăng nhập lại. Cờ chỉ phản ánh cấu hình, không đảm bảo thư đã tới.
- [x] PostgreSQL tách hai tài khoản: sổ, nhật ký, kiểm tra tiết kiệm và lịch sử chat (`TestBookAccountIsolation`, `TestChatOwnerAndDeletion`). Kiểm tra cả yêu cầu ghi sổ có mã chủ khác phiên.
- [ ] Kiểm tra nhập dữ liệu, đối chiếu gốc-lãi-phí, xung đột đồng bộ và khôi phục backup.
- [ ] Thiết kế quy trình xóa tài khoản và xóa dữ liệu lưu trong backup theo chính sách lưu trữ.
- [ ] Công bố privacy policy có thể truy cập công khai. Bản nháp ở `docs/PRIVACY_POLICY_TEMPLATE.md` không được công bố khi chưa điền thông tin thật.
- [ ] Quy trình khắc phục sự cố, kiểm toán và ứng phó rò rỉ dữ liệu.
- [ ] Đánh giá pháp lý về bảo vệ dữ liệu cá nhân tại Việt Nam trước khi tiếp nhận dữ liệu thật.

## Code Push cho Cú (từ 1.0.0+33)

Từ `mobile/`, dùng Shorebird để tạo bản nền cho từng nền tảng. Chỉ phân phối đúng gói do Shorebird tạo. Bản 32 trở về trước không nhận được bản vá. Giữ nguyên Flutter trong `shorebird.yaml`, lockfile và API của bản nền khi vá.

```sh
API_URL=https://api-quan-gia.codelocal.cloud
shorebird releases info --release-version=1.0.0+33
flutter test
shorebird patch ios --release-version=1.0.0+33 --dart-define="API_URL=$API_URL"
```

Chỉ chạy lệnh vá sau khi xác minh đúng app Cú, nền tảng và phiên bản đang phân phối. Với Android thay `ios` bằng `android`. Kiểm tra trên bản release: mở online để tải, đóng hẳn rồi mở lại để áp dụng. Nếu thay mã native, quyền hệ thống, plugin native hoặc asset không hỗ trợ, phát hành bản nền mới; không bỏ qua cảnh báo khác biệt.

## 2. Build iOS

- [ ] macOS, Xcode 26.0+ (máy hiện có Xcode 26.3), Apple Developer Program hợp lệ.
- [ ] Nếu build Shorebird với `--no-codesign`, chạy `bash scripts/export-ios.sh` từ gốc dự án. Không xuất trực tiếp archive chưa ký: Xcode có thể bỏ quyền đăng nhập Apple. Trước khi tải lên, kiểm tra chính IPA bằng `python3 scripts/check-ios-signature.py đường-dẫn.ipa` trên đúng nhánh nguồn (cần macOS và Node). Kiểm tra chữ ký lồng nhau, entitlement của ứng dụng và profile, khai báo quyền riêng tư. Khi nhánh có APNs, bản xuất App Store Connect phải có `aps-environment=production` dù mã nguồn đặt development.
- [ ] Điền bundle ID thật và bảo đảm đã đăng ký.
- [ ] `shorebird release ios --dart-define="API_URL=$API_URL"` với API HTTPS thật, cấu hình ATS không cho HTTP.
- [ ] Trong Xcode, thiết lập team, signing, iOS deployment target, app icon, launch image.
- [ ] Test trên iPhone thật: đăng nhập, thao tác thu chi, mất mạng, đăng xuất, xóa tài khoản, cập nhật phiên bản.
- [ ] App Store Connect: screenshots, chính sách quyền riêng tư, thông tin nhà phát triển, hỗ trợ người dùng, khai báo dữ liệu thu thập, TestFlight review.

## 3. Build Android

- [ ] Android Studio 2025.2.1+ và Android SDK 36; dùng JDK 21 do Android Studio cung cấp (máy hiện đang có Java 17 ngoài terminal).
- [ ] `shorebird release android --dart-define="API_URL=$API_URL"` với API HTTPS thật.
- [ ] Cấu hình namespace/package ID không trùng, icon adaptive 512 px, splash.
- [ ] Release keystore an toàn; Android App Bundle AAB ký phát hành.
- [ ] Test máy thật: Internet HTTPS, bàn phím, safe area, nút back, lifecycle.
- [ ] Play Console: Data safety, quyền riêng tư, content rating, tài khoản dùng thử cho reviewer nếu cần, thử nghiệm và điều kiện phát hành theo loại tài khoản.

## 4. Cần tạo thêm để vượt qua store review

- [ ] Chính sách quyền riêng tư công khai và liên kết truy cập bên trong ứng dụng.
- [ ] Điều khoản sử dụng, liên hệ hỗ trợ, hiển thị thông báo về kế hoạch trả nợ chỉ mang tính mô phỏng.
- [ ] Thử chuyển phát email xác minh và khôi phục trên môi trường phát hành.
- [ ] App icon PNG / adaptive icon đủ kích thước theo Apple/Google.
- [ ] Test crash/performance trên mobile, accessibility và nội dung ở vùng tai thỏ/safe area.
- [ ] CI release kiểm tra build, test, ký app và store metadata.
- [ ] Xác nhận app đủ tính năng, không phải trang web tối giản được đóng gói nguyên trạng; reviewer có thể yêu cầu cải thiện.
