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

## Kết nối máy chủ thử nghiệm

Truyền --dart-define=API_URL=https://your-staging-host khi chạy hoặc build. Thay địa chỉ bằng máy chủ Go của môi trường thử nghiệm, bỏ dấu / cuối và không thêm /api/v1. Mặc định không có địa chỉ máy chủ. Khi đăng nhập, thao tác lưu sẽ ghi vào tài khoản trên máy chủ đã cấu hình. Flutter Web dùng cookie HttpOnly/Secure/SameSite=Strict do API quản lý, tự khôi phục khi mở app. API phải cùng site HTTPS và CORS phải cho phép đúng origin web. Phiên có cửa sổ 30 ngày kể từ lần sử dụng, tối đa 90 ngày kể từ lần đăng nhập. iOS/Android tự lưu phiên vào Keychain/Keystore. Access token có hạn 15 phút; refresh token được thay mới và gia hạn 90 ngày mỗi lần dùng. Khóa ứng dụng bằng Face ID, vân tay hoặc mã thiết bị là tùy chọn riêng khi khởi động lại hoặc sau 5 phút không hoạt động. Phiên cũ vẫn yêu cầu xác thực. Không lưu bí mật vào localStorage trên PWA. Cần kiểm thử thiết bị thật trước phát hành. Khi gặp xung đột phiên bản, tải lại dữ liệu từ menu Quản gia trước khi thử lại.

## Phạm vi nghiệm thu

- Kiểm tra tự động trên dữ liệu mẫu. Cần chạy kiểm thử API Go và PostgreSQL với tài khoản thử trước khi mở cho khách.
- Lịch hiển thị tổng có dấu. Số dự kiến phụ thuộc vào bản ghi đã nhập, lịch nợ và phường tháng đang xem. Cần kiểm thử đối soát nhiều kỳ, trả góp và các trường hợp phường nhiều suất.
- Trợ lý dùng quy tắc cục bộ, chưa kết nối mô hình AI. Nhắc hạn hiển thị trong ứng dụng. Chưa có push nền hoặc đồng bộ ngoại tuyến.
- Chưa thay thế hết tính năng cũ như kế hoạch trả nợ nâng cao, MCP, huấn luyện chi tiêu, nhập xuất, hoàn tác và quản trị phường nâng cao. Giữ nguyên ứng dụng cũ khi thử.
- Cần rà soát phân quyền, bảo mật phiên, ký Android và iOS, thử thiết bị thật, xác minh quyền riêng tư và luồng xóa tài khoản trước khi phát hành. Không có khóa ký trong mã nguồn.