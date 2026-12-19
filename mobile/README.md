# Quản gia · Flutter

Mã Flutter cho Web, Android và iOS trong kho financial_steward. Môi trường kiểm thử Flutter 3.41.2 / Dart 3.11.0. Thư mục này chạy độc lập với ứng dụng React.

## Chạy thử

```sh
flutter pub get
flutter test
flutter run -d chrome
flutter build web --no-web-resources-cdn
```

Chọn **Khám phá bằng dữ liệu mẫu**. Ngày mẫu là 12/12/2026. Dữ liệu mẫu nằm trong bộ nhớ và mất khi tải lại. Chạm tên Quản gia để đổi giao diện. Chọn ngày để xem chi tiết. Vào Thu chi để mở các phân hệ.

## Kiểm tra ảnh thanh toán trên iPhone sau bản 34

Chạy `flutter test test/chat_ui_test.dart` để kiểm tra hàng chờ với kênh ảnh giả lập. Trên iPhone thật, dùng ảnh biên nhận giả, bật nhận diện rồi thử:

1. Chụp 10 ảnh cùng số tiền, mã khác nhau. Kiểm tra số ảnh đã quét, đã ghi và đang chờ. Quét lại không thêm bản sao.
2. Để một ảnh chỉ có trên iCloud, tắt mạng. Cú không tự tải; ảnh chưa đọc được phải bị loại khỏi danh sách dọn. Thu hẹp quyền rồi cấp lại, mở ảnh trong Ảnh và mở lại Cú. Kiểm tra ảnh này xuất hiện một lần. Mỗi lượt mở tự thử lại tối đa 20 ảnh cũ sau khi quét ảnh mới.
3. Khi đang có ảnh chờ, mở đề xuất thêm nợ: thẻ xác nhận phải hiện đủ. Ẩn số tiền hoặc mở lịch sử chat: không hiện ảnh chờ, không gắn câu trả lời vào ảnh ẩn.

## Kết nối máy chủ thử nghiệm

Truyền --dart-define=API_URL=https://your-staging-host khi chạy hoặc build. Thay địa chỉ bằng máy chủ Go của môi trường thử nghiệm, bỏ dấu / cuối và không thêm /api/v1. Mặc định không có địa chỉ máy chủ. Khi đăng nhập, thao tác lưu sẽ ghi vào tài khoản trên máy chủ đã cấu hình. Flutter Web dùng cookie HttpOnly/Secure/SameSite=Strict do API quản lý, tự khôi phục khi mở app. API phải cùng site HTTPS và CORS phải cho phép đúng origin web. Phiên có cửa sổ 30 ngày kể từ lần sử dụng, tối đa 90 ngày kể từ lần đăng nhập. iOS/Android tự lưu phiên vào Keychain/Keystore. Access token có hạn 15 phút; refresh token được thay mới và gia hạn 90 ngày mỗi lần dùng. Khóa ứng dụng bằng Face ID, vân tay hoặc mã thiết bị là tùy chọn riêng khi khởi động lại hoặc sau 5 phút không hoạt động. Phiên cũ vẫn yêu cầu xác thực. Không lưu bí mật vào localStorage trên PWA. Cần kiểm thử thiết bị thật trước phát hành. Khi gặp xung đột phiên bản, tải lại dữ liệu từ menu Quản gia trước khi thử lại.

## Phạm vi nghiệm thu

- Kiểm tra tự động trên dữ liệu mẫu. Cần chạy kiểm thử API Go và PostgreSQL với tài khoản thử trước khi mở cho khách.
- Lịch hiển thị tổng có dấu. Số dự kiến phụ thuộc vào bản ghi đã nhập, lịch nợ và phường tháng đang xem. Cần kiểm thử đối soát nhiều kỳ, trả góp và các trường hợp phường nhiều suất.
- Trợ lý gọi API `ai/chat` và hiển thị phản hồi theo luồng. Lời nhắc được đồng bộ khi mở ứng dụng. iPhone và mã Android sau bản 34 hỗ trợ lịch cục bộ khi người dùng bật. Chưa có dịch vụ gửi APNs từ máy chủ.
- Đối chiếu công cụ chat và các tình huống sửa, xóa, hoàn tác trong [tiêu chí nghiệm thu](../docs/CHAT_MCP_ACCEPTANCE.md). Kiểm tra quyền kết nối ChatGPT theo [hướng dẫn OAuth](../docs/CHATGPT_MCP_OAUTH.md).
- Cần rà soát phân quyền, bảo mật phiên, ký Android và iOS, thử thiết bị thật, xác minh quyền riêng tư và luồng xóa tài khoản trước khi phát hành. Không có khóa ký trong mã nguồn.

## Kiểm tra lịch Android khi vừa đến hạn

Chỉ dùng máy ảo Android 15 trống dành cho kiểm thử: bản thử thay thế ứng dụng debug và lịch cục bộ. Chạy từ thư mục `mobile`, đặt `ANDROID_SERIAL` đúng máy ảo. Không dùng tài khoản thật.

```sh
flutter build apk --debug -t test/android_alarm_probe.dart --dart-define=CU_ALARM_PROBE=true
adb install -r build/app/outputs/flutter-apk/app-debug.apk
adb shell pm grant cloud.financialsteward.app android.permission.POST_NOTIFICATIONS
adb shell am start -n cloud.financialsteward.app/.MainActivity
adb logcat -s flutter
```

Khi thấy `CU_ALARM next=...`, dừng logcat. Chạy trong vòng ba phút:

```sh
adb shell dumpsys notification --noredact | grep -F 'Bạn có 2 lời nhắc đến hạn'
adb shell dumpsys alarm | grep 'origWhen .*cloud.financialsteward.app'
adb reboot
```

Sau khi máy khởi động xong, không mở app. Kiểm tra lại `dumpsys alarm`: đúng một lịch có `origWhen` bằng `next` trước và sau khi khởi động lại. Hai lời nhắc cũ không được phát lại.
