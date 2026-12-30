# Checklist phát hành Financial Steward (iOS / Android / Web)

## Đối chiếu ngày 26/12/2026 · nhánh fix/loan-schedule-reconciliation

- API Railway `f28d2791-f8bf-4b4c-80c6-24620b1431f0` hoạt động. MCP trực tiếp trên tài khoản thử trả đủ 12 nhóm qua 2 trang và đúng lịch góp linh hoạt. Chưa xác nhận qua danh sách công cụ đã lưu trong ChatGPT; xem [hướng dẫn làm mới](CHATGPT_MCP_OAUTH.md).
- PostgreSQL tạm: toàn bộ kiểm thử Go đạt, gồm đối soát khoản vay qua OAuth và thử lại cùng khóa. 120 ca đọc với 347 phản hồi không dùng mô hình đã đạt. Đây không phải kết quả chấm khả năng chọn công cụ của mô hình thật. Xem [các ca kiểm thử](CU_TESTING.md).
- Web đang chạy deployment ngày 21/12. Nhánh mới có mã native iOS và Android cho bộ nhớ ảnh chat. Bản không có kênh ảnh phải đăng nhập được nhưng không lưu ảnh vào bộ nhớ chat. Chạy `flutter test test/native_session_test.dart` và thử trên bản nền thực trước phát hành. Không phân phối mã native qua bản vá Dart.
- API trả `emailEnabled: false`. Chưa thể nghiệm thu khôi phục bằng email. Các mục sao lưu Railway và cấu hình gửi thư bên dưới vẫn cần xác minh.

## Rà soát 19/12/2026

### Android · Quét thư mục ảnh (cần bản native sau 34)

- Android 11+, người dùng chọn Screenshots trên bộ nhớ trong. Chỉ đọc các tệp ảnh trực tiếp trong thư mục có tên bắt đầu bằng Screen, Chụp màn hình hoặc Ảnh chụp màn hình. Không đọc thư mục con hay dịch vụ đám mây. Ngày sửa tệp là mốc quét và ngày dự phòng khi biên lai không có ngày. Dùng mô hình Latin ML Kit đóng gói trong ứng dụng; ảnh chỉ tạo nháp, cần người dùng nêu mục đích trong chat. Đánh giá lại Data safety của SDK và kiểm tra trên máy thật trước khi phát hành.
- Kiểm thử trên máy ảo Android 15 ARM64 dùng riêng ở chế độ máy bay: đặt `Screenshot_Cu.png` có chữ “Payment successful”, “250,000 VND” và “15/12/2026” trong Pictures/Screenshots. Thêm 22 bản sao Screenshot_Cu_0.png đến Screenshot_Cu_21.png (20 ảnh cùng mốc) và Unrelated.png. Trong mobile chạy `flutter run -t test/android_receipts_device.dart`, chọn Screenshots, từ chối chuyển ảnh mẫu vào thùng rác. Ngày 19/12: đọc 21 + 2, không lặp, nhận đúng tiền, thử lại theo ID và xem ảnh thu nhỏ thành công, 24 tệp vẫn còn, sau khi tắt không đọc được nữa (CU_ANDROID_OCR_OK). Không dùng điểm vào kiểm thử khi đóng gói.
- App debug, API staging, tài khoản thử: mở lại vẫn giữ ảnh chờ; trả lời “Chi an trua” ghi đúng một khoản 250.000 ₫ ngày 15/12. Sau khi đồng ý ở app và Android, ảnh mẫu đã chuyển vào thùng rác. Mở lại thấy thẻ giao dịch; tiêu đề và tin nhắn chỉ hiện lời người dùng.
- Không cần quyền bao quát bộ nhớ hoặc ảnh. Manifest debug không có các quyền này. Chạy lại check-android-bundle.py với gói ký mới trước khi tải lên.

### Hạn mức

- Chat: 500 tin/ngày riêng từng tài khoản, tối đa 5.000 ký tự/tin. Đặt lại lúc 00:00 giờ Việt Nam. Lỗi xử lý hoàn lượt.

Ứng dụng chính là Flutter trong `mobile/`. Chạy `flutter pub get` rồi `flutter test` tại đây. Web dùng Dockerfile ở thư mục gốc.

| Ưu tiên | Phát hiện | Điều kiện hoàn tất |
| --- | --- | --- |
| Trước khi mở đăng ký rộng rãi | Đã có luồng xác minh và đặt lại mật khẩu. Chưa bật gửi thư thật. | Cấu hình SMTP, thử nhận thư và đặt lại bằng hộp thư kiểm thử được phép. |
| Trước khi phát hành lên kho | Android dùng cấu hình ký upload khi có `CU_UPLOAD_DIR`. Ngày 19/12, `jarsigner -verify -strict` xác minh được AAB 34 với chứng thư upload khớp Play Console. | Cài thử bản Play ký trên thiết bị thật. |
| Trước khi phát hành giọng nói rộng rãi | Nhận dạng và đọc tiếng Việt phụ thuộc dịch vụ hệ điều hành hoặc trình duyệt, có thể xử lý qua mạng. | Đã mô tả hai chế độ nhập và dịch vụ nhận dạng/đọc trong help.html. Thử mic thật trên iOS, Android, Chrome: từ chối quyền, nói số tiền, dừng, sửa, hủy, mất mạng và chuyển ứng dụng. Chạm để xem lại; chỉ giữ và thả mới gửi ngay. Vuốt lên để hủy. Không tự đọc số dư. |
| Đợt UX kế tiếp | Có phản hồi nhấn, chuyển tab và tùy chọn giảm chuyển động; chưa đo hiệu năng máy thật. | Đo ở chế độ profile với lịch nhiều giao dịch, đổi tab liên tục và chat dài; kiểm tra VoiceOver/TalkBack, cỡ chữ lớn. |

## 1. Trước khi cấp quyền truy cập người dùng thật

- [ ] Migrate/backup PostgreSQL; giám sát, logs không chứa email/password/token/tài chính.
- [x] Ngày 19/12/2026: API HTTPS Railway, `APP_ENV=production`, URL PostgreSQL không tắt SSL tường minh, `CORS_ORIGINS=https://quan-gia.codelocal.cloud`.
- [x] Giới hạn xác thực chung qua PostgreSQL (migration 027): 12 lượt/khóa tài khoản và 1.000 lượt/địa chỉ kết nối trong 15 phút. Chỉ lưu mã băm, số đếm và hạn; dọn tối đa 32 mục hết hạn mỗi lượt được phép. HTTP 429 có Retry-After; lỗi DB trả 503. Kiểm thử hai máy chủ: `REMINDER_TEST_LOCAL_POSTGRES=1 go test ./cmd/server -run TestRateLimitSeparatesAccounts`.
- [x] Đăng nhập Apple/Google: tính hạn mức kết nối trước khi xác minh, chỉ tính hạn mức tài khoản theo nhà cung cấp và định danh đã xác minh sau khi loại mã dùng lại. Không dùng địa chỉ proxy làm định danh người dùng. Xóa tài khoản vẫn giới hạn theo ID tài khoản Cú và kết nối. Kiểm thử: `REMINDER_TEST_LOCAL_POSTGRES=1 go test ./cmd/server -run TestSocialLogin`.
- [ ] Kiểm tra giới hạn tại proxy theo IP thiết bị trước khi tăng tải. API dùng địa chỉ kết nối trực tiếp, không tin tiêu đề chuyển tiếp do máy khách gửi.
- [x] Đổi mật khẩu khi đã đăng nhập: giới hạn chung với xác nhận xóa, thu hồi phiên web, di động và quyền OAuth. Kiểm tra bằng `REMINDER_TEST_LOCAL_POSTGRES=1 go test ./cmd/server -run TestMobileRotation` trong `backend/`.
- [x] Xác thực email, quên mật khẩu, giới hạn gửi và nhập mã: kiểm thử PostgreSQL với hộp thư giả lập (`TestEmailRecovery`). Mã một lần có tiền tố `cu-` để chặn khi dán nhầm vào chat, hết hạn sau 10 phút hoặc 5 lần sai. Gửi lại sau 60 giây. Chỉ email đã xác minh mới có thể đặt lại.
- [ ] Tại dịch vụ API cấu hình bí mật `SMTP_HOST` (chỉ hostname, TLS trực tiếp cổng 465), `SMTP_FROM`, `SMTP_USER`, `SMTP_PASSWORD` (AUTH PLAIN qua TLS). Kiểm tra `GET /api/v1/auth/email-status` trả `emailEnabled: true`, sau đó thử nhận thư thật, kiểm tra mã và đăng nhập lại. Cờ chỉ phản ánh cấu hình, không đảm bảo thư đã tới.
- [x] PostgreSQL tách hai tài khoản: sổ, nhật ký, kiểm tra tiết kiệm và lịch sử chat (`TestBookAccountIsolation`, `TestChatOwnerAndDeletion`). Kiểm tra cả yêu cầu ghi sổ có mã chủ khác phiên.
- [x] Thử PostgreSQL cục bộ: ghi khoản vay, thanh toán, ảnh, chat, lời nhắc, đối chiếu sổ và thử lại yêu cầu đã lưu sau khôi phục. Chạy trong `backend/`: `REMINDER_TEST_LOCAL_POSTGRES=1 MCP_TEST_LOCAL_POSTGRES=1 go test ./... -count=1`. Cần `postgres`, `pg_dump` và `pg_restore` cùng phiên bản. `TestBackupRestore` chỉ dùng dữ liệu giả, không kết nối Railway.
- [ ] Thử khôi phục bản sao Railway vào môi trường cô lập, kiểm tra lịch lưu, độ trễ và chứng cứ xóa. Ngày 19/12/2026 kiểm tra thấy một bản ngày 12/12/2026, hết hạn 11/01/2027, không có lịch tự động.
- [x] Xử lý yêu cầu xóa và chặn khôi phục tài khoản đã xóa, mật khẩu cũ: xem bên dưới. Đã thử trên PostgreSQL cô lập, chưa thử với bản sao Railway.
- [x] Chính sách và [hướng dẫn xóa tài khoản](https://quan-gia.codelocal.cloud/help.html#delete) truy cập công khai; [quyền riêng tư](https://quan-gia.codelocal.cloud/help.html#privacy) cùng trang.
- [x] Quy trình ứng phó, đối chiếu và khôi phục bên dưới. Cần diễn tập với người vận hành trước khi mở rộng.
- [ ] Đánh giá pháp lý về bảo vệ dữ liệu cá nhân tại Việt Nam trước khi tiếp nhận dữ liệu thật.

### Xóa tài khoản và xử lý sự cố

1. Xóa trong app yêu cầu phiên hợp lệ và xác thực lại. Nếu nhận yêu cầu qua hỗ trợ, không xóa chỉ dựa trên địa chỉ gửi thư; hướng dẫn đăng nhập và xác nhận trong Cài đặt. Trường hợp mất quyền truy cập chuyển cho người chịu trách nhiệm xác minh. Không nhận mật khẩu, OTP hay chứng từ ngân hàng qua email.
2. Sau khi xóa, kiểm tra mất truy cập phiên và không còn tài khoản, sổ, chat, lời nhắc hoặc liên kết thiết bị theo UUID cũ. Không dùng email để nhận diện tài khoản cần loại khi phục hồi: người dùng có thể đăng ký lại. Ghi thời điểm UTC, người xử lý, số lượng và kết quả trong biên bản hạn chế quyền; không ghi nội dung sổ, thông tin đăng nhập hay dữ liệu liên hệ.
3. Kiểm kê từng bản sao cũ, bản xuất tạm và bản sao phục hồi. Ghi mã bản sao và ngày hết hạn thực tế của nhà cung cấp; cô lập, không đưa lại vào sử dụng trước bước đối chiếu. Xác minh bản cũ đã hết hạn, dọn bản tạm và lưu kết quả. Nếu không xác định được hạn hoặc vẫn còn sau hạn, chuyển người quản trị xử lý, không xác nhận đã xóa khỏi mọi bản sao.
4. Nếu nghi rò rỉ: cô lập đường truy cập, dừng tác vụ phát thông báo, thu hồi các phiên và khóa bị ảnh hưởng; giữ chứng cứ tối thiểu trong kho hạn chế quyền. Xác định phạm vi, thời điểm, loại dữ liệu và số người bị ảnh hưởng. Chuyển người phụ trách pháp lý đánh giá nghĩa vụ và hạn thông báo. Chỉ mở lại sau khi vá nguyên nhân, kiểm thử phân quyền, kiểm tra phiên cũ bị từ chối và đối chiếu dữ liệu. Ghi người chịu trách nhiệm, mốc rà soát tiếp theo và hạn hủy chứng cứ.

### Phục hồi PostgreSQL khi có sự cố

1. Dừng ghi, cô lập bản phục hồi khỏi API công khai, dịch vụ gửi thư và thông báo. Ghi nhận mốc sao lưu UTC, phiên bản PostgreSQL, bản phát hành và các giao dịch phát sinh sau mốc. Không ghi đè nguồn. Với tệp dump định dạng custom, dùng `pg_restore --single-transaction --no-owner --no-privileges` vào DB mới trống. Với bản sao volume, chỉ khôi phục sang volume khác.
2. Chạy migration trên bản cô lập. Dùng `psql -X -v ON_ERROR_STOP=1` từ gốc dự án, thư mục làm việc bảo mật với `umask 077`, không đưa tệp xuất vào Git hay log. Trên **nguồn hiện hành đã dừng ghi**, xuất UUID và dấu đối chiếu (không xuất email hay mật khẩu). Nếu nguồn không còn tin cậy, không lấy danh sách từ chính bản sao cũ; giữ đích cô lập đến khi có chứng cứ độc lập.

   ```sql
   \i backend/cmd/server/restore_accounts.sql
   \copy (SELECT * FROM pg_temp.restored_accounts) TO '/secure/active.csv' CSV
   ```

3. Xác minh riêng các UUID đã bị xóa sau mốc sao lưu, tạo `/secure/deleted.csv` một UUID mỗi dòng, không tiêu đề, tệp rỗng nếu không có. Đối chiếu số dòng với nguồn. Áp dụng lại đăng ký mới và thay đổi đăng nhập đã xác minh bằng quy trình chuyển dữ liệu bảo mật. Trên **đích cô lập**, kiểm tra máy chủ và tên DB độc lập; ví dụ tên `restored`. Không dùng lệnh dưới đây trên nguồn đang hoạt động.

   ```sql
   BEGIN;
   SET LOCAL cu.restore_target = 'restored';
   CREATE TEMP TABLE confirmed_deletions(id uuid PRIMARY KEY) ON COMMIT DROP;
   CREATE TEMP TABLE active_accounts(id uuid PRIMARY KEY, fingerprint text NOT NULL) ON COMMIT DROP;
   \copy pg_temp.active_accounts FROM '/secure/active.csv' CSV
   \copy pg_temp.confirmed_deletions FROM '/secure/deleted.csv' CSV
   \i backend/cmd/server/restore_accounts.sql
   \i backend/cmd/server/restore_cleanup.sql
   COMMIT;
   ```

   Chỉ UUID trong danh sách xóa đã xác minh bị loại. Nếu thiếu/thừa người dùng hoặc lệch mật khẩu, email, trạng thái xác minh hay định danh Apple/Google, giao dịch bị hủy. Khi khớp, script thu hồi phiên, quyền OAuth, mã email, bộ đếm và đăng ký push. Đóng phiên psql, hủy hai tệp tạm sau đối chiếu. Không gửi lại thông báo đã phát.
4. Đối chiếu revision, số dư, gốc/lãi/phí, nhật ký, chat, lịch nhắc và biên nhận chống ghi trùng với nguồn. Chỉ chuyển kết nối khi khớp, đã xử lý giao dịch sau mốc và kiểm tra đăng nhập lại. Ghi thời gian phục hồi, dữ liệu thiếu nếu có và hạn xóa bản tạm; không chép dữ liệu cá nhân vào biên bản.

### Thu hồi phiên từ xa

- Migration 030 cấp UUID cho phiên cũ còn hạn, không đổi token. `GET /api/v1/auth/devices?all=1` liệt kê từng phiên thuộc tài khoản, ngày tạo và hạn hiện tại. Không có tham số này chỉ liệt kê phiên di động có gia hạn. Web trước nâng cấp hiện “Phiên cũ” cho đến lần sử dụng kế tiếp. Phiên OAuth được quản lý riêng trong Kết nối ChatGPT.
- Từ Cài đặt → Thiết bị đăng nhập, hủy xác nhận phải giữ phiên. Khi xác nhận thu hồi phiên web, kiểm tra yêu cầu tiếp theo của đúng trình duyệt trả 401; phiên hiện tại vẫn hoạt động.
- Apple: kiểm tra state và nonce độc lập cho mỗi lần đăng nhập hoặc xác nhận xóa trên cả iOS, Android và web. API vẫn xác thực chữ ký và chặn dùng lại token. Kiểm thử mô phỏng không thay thế kiểm thử Apple ID thật.

### Mất kết nối khi gia hạn phiên di động

- Đã phát hành Shorebird stable 116 cho iOS và Android `1.0.0+34` từ `15ec314`. Mở app có mạng để tải, đóng hẳn rồi mở lại để áp dụng.
- API `5e7b4be`, migration 028 phải hoạt động trước khi vá Flutter. Máy khách cũ vẫn dùng được; máy khách mới gửi thêm `retryKey` trong JSON. Không ghi log nội dung yêu cầu hoặc phản hồi. Không hạ API về bản từ chối trường này khi thiết bị đã cập nhật.
- Mã truy cập 15 phút, app chủ động làm mới sau 14 phút khi cần dùng, hạn phiên di động 90 ngày từ lần cấp hoặc gia hạn gần nhất. Mất phản hồi: thử lại một lần sau 350 ms; gửi cùng cặp khóa trong 45 giây nhận lại cùng phiên, không kéo dài hạn. Đóng mở lại sau khi đã lưu khóa cũng dùng được trong khoảng đó. Nếu mất kết nối quá lâu sau khi máy chủ đã đổi mã thì cần đăng nhập lại.
- Kiểm thử: `REMINDER_TEST_LOCAL_POSTGRES=1 go test ./cmd/server -run TestMobileRotation` tại backend và `flutter test test/mobile_refresh_test.dart` tại mobile. Trên máy thật thử nâng từ bản cũ có Face ID, ngắt mạng khi mở sau 15 phút, kết nối lại và kiểm tra đúng sổ. Đăng xuất từ thiết bị khác phải vô hiệu hóa phiên.

## Code Push cho Cú (từ 1.0.0+33)

- 27/12/2026: stable 146 iOS và Android cho `1.0.0+34` (`0d27bc9` trên `release/34-natural-chat`, main `f276b17`). Quét và dọn ảnh không còn khóa thao tác toàn màn hình; chạy nền, có trạng thái và nút Dừng. 315 kiểm thử đạt trên main và bản 34. iOS dùng lại 31,8% mã Dart. Quét 5 ảnh mỗi đợt có nghỉ và dọn chỉ tìm ảnh chụp màn hình cần bản native sau 34. Chưa thử trên iPhone thật.
- 27/12/2026: stable 145 iOS và Android cho `1.0.0+34` (`87a6fb0` trên `release/34-natural-chat`, main `42f7280`, API `5a9480e3`, web `efd94fc4`, migration 033). Chat nhiều bước, gửi khi Cú đang trả lời, tối đa 8 ảnh, tin chủ động, ngân sách ngày/tuần, tổng quan nợ. Bản 34 không có font Lucide: `icons_34.dart` thay bằng icon Material có sẵn và giữ font Android giống hệt bản nền. 314 kiểm thử đạt trên main và bản 34. iOS chỉ dùng lại 31,8% mã Dart (bản 144 khoảng 50%), cần đo độ mượt trên iPhone thật. Bản 34 chưa có kênh lưu ảnh chat, nên ảnh chuyển khoản không còn trong thread sau khi tải lại; cần bản native mới. Chưa thử với mô hình AI thật.
- 19/12/2026: stable 128 iOS và Android cho `1.0.0+34` (`86bacc7`, main `38b6f2b`, API `805ecca`). Danh mục, chia sẻ đoạn chat và phản hồi, thu hồi link. Web `33e1b70ce2080ffb`. Flutter đạt 200 trên main, 194 trên bản 34. Đã thử API đọc và thu hồi phản hồi, hội thoại ba lượt về nợ cũ không lãi trả linh hoạt. iOS dùng lại 54,1% mã Dart; chưa đo trên máy thật.
- 19/12/2026: stable 127 iOS và Android cho `1.0.0+34` (`b6e86a3`, main `c8587a1`, API `23d7e7a` và `a30d9a9`). AI phân loại câu trả lời cho ảnh chờ và bổ sung khoản thiếu trong nhóm chi. Đã kiểm tra web `479be5f5753cc873`, API thật và chống ghi trùng. Flutter đạt 198 trên main, 192 trên bản 34. iOS dùng lại 54,8% mã Dart; chưa thử máy thật. Quét thư mục Android cần bản native mới.
- 19/12/2026: stable 126 iOS và Android cho `1.0.0+34` (`21da395`, main `4eef42e`, API `447871d` và `d68746a`). Chat dùng AI cho sửa, xóa và khôi phục giao dịch, có xác nhận trước khi ghi. Thử API thật: “Ngày nào ăn uống lố 150k thì hú mình nha” bật đúng nhắc Ăn uống 150.000 ₫/ngày; 25 USD theo giá 26.000 ₫ trả về 650.000 ₫, không đổi sổ. Flutter: 192 kiểm thử bản 34, 198 trên main đạt. iOS dùng lại 54,8% mã Dart, chưa đo trên máy thật.
- 19/12/2026: stable 125 iOS và Android cho `1.0.0+34` (`cba05fb`, main `791a280`). Khi đăng nhập, chat số dư và chi tiêu dùng AI sau khi đồng ý chia sẻ, kể cả câu hỏi tiếp. Bản dùng thử giữ tra cứu ngoại tuyến. Kiểm thử Flutter bản 34: 192 đạt. iOS dùng lại 54,7% mã Dart; chưa đo hiệu năng máy thật. API cần hỗ trợ query_balance, query_spending và set_current_balance.
- 19/12/2026: stable 124 iOS và Android cho `1.0.0+34` (`f127345`, main `91f5f8a`, API `70925d4`, migration 030). Quản lý phiên web và phiên cũ, kiểm tra state và nonce Apple cho từng lượt. Đã thử thu hồi phiên web riêng trên API, giữ phiên di động. 192 kiểm thử bản 34 và 198 trên main đạt; sau khi dùng lại biểu tượng có sẵn trên 34, hai kiểm thử Apple và phiên web đạt. iOS dùng lại 54,8% mã Dart. Cần thử đăng nhập Apple thật và đo hiệu năng trên thiết bị.
- 19/12/2026: stable 123 iOS và Android cho `1.0.0+34` (`de43488`, main `95228ec`). Bỏ thông báo chưa rõ trạng thái, giữ đầy đủ mã giao dịch trong ảnh và email. Kiểm thử quét lại 10 ảnh cùng ngày, cùng số tiền, mã khác nhau: đủ 10 khoản, không lặp. Quét thư mục Android cần bản native sau 34.
- 19/12/2026: stable 122 iOS và Android cho `1.0.0+34` (`2b7f3fd`, main `d5efe4f`). Giữ tiêu đề và nút đối chiếu khi chia bảng; tách trang Excel. 188 kiểm thử bản 34, 194 trên main đạt. Đối chiếu phần 2 CSV, TSV và Excel trên API không đổi revision. iOS dùng lại 54,8% mã Dart như bản 121; cần đo hiệu năng máy thật.
- 19/12/2026: stable 121 iOS và Android cho `1.0.0+34` (`2f13570`, main `d001af7`). Tăng tương phản thanh trạng thái màn đăng nhập, giữ ảnh chờ khi đang gửi và chặn thao tác lặp. 187 kiểm thử Flutter bản 34 và 193 trên main đạt. Chưa bao gồm quét thư mục Android.
- 19/12/2026: iOS stable 120 cho `1.0.0+34` (`dda5422`), main `9f7bfa9`. Hỏi đúng ảnh trong lô, chọn theo số, loại trạng thái chưa hoàn tất và tiền VND dạng tiền tố có phần lẻ khác 0. Android giữ 119 vì không có hàng đợi PhotoKit. 187 kiểm thử Flutter bản 34 đạt; cần kiểm tra tải bản vá, ảnh thật và đăng nhập trên iPhone. Shorebird báo khác biệt nhị phân CwlCatchException và GTMAppAuth, mã native và tài nguyên không đổi so với nền.
- 19/12/2026: iOS và Android stable 119 cho `1.0.0+34` (`5c20e59`), API và web `f3ba44f`. Lưu phí cố định mỗi kỳ, tính và hiển thị %/năm nhất quán cả khi kỳ cuối khác. Kiểm tra sau lưu trên API: 50 triệu, 29 kỳ 2 triệu, kỳ cuối 1 triệu, mỗi kỳ đã gồm 50.000 phí, lãi 7,5 triệu, ≈ 11,30%/năm.

- 19/12/2026: stable 118 cho iOS `1.0.0+34` (`c06dc0b`). Dấu hiệu tiền vào, trả nợ, chuyển nội bộ và định dạng tiền có phần lẻ 00 chỉ tạo nháp. Dọn ảnh loại khỏi danh sách các ảnh mới hơn mốc quét hoặc mốc chờ đọc lại, kiểm tra lại hàng đợi sau xác nhận. 187 kiểm thử bản 34 đạt; cần thử PhotoKit trên máy thật. Android giữ 117 vì không dùng PhotoKit.
- 19/12/2026: stable 117 cho iOS và Android `1.0.0+34` (`4ab4906`), web `91c5a8b`, API `b59c4a2`. Đối chiếu lãi thẻ và khoản vay theo [kịch bản chat](CHAT_MCP_ACCEPTANCE.md). iOS tái sử dụng 58,4% mã Dart; Shorebird báo khác biệt nhị phân CwlCatchException và GTMAppAuth, không có thay đổi mã native so với bản nền. Cần đo hiệu năng và kiểm tra đăng nhập trên thiết bị thật.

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
- [ ] Nếu build Shorebird với `--no-codesign`, chạy `bash scripts/export-ios.sh` từ gốc dự án. Không xuất trực tiếp archive chưa ký: Xcode có thể bỏ quyền đăng nhập Apple. Trước khi tải lên, kiểm tra chính IPA bằng `python3 scripts/check-ios-signature.py đường-dẫn.ipa` trên đúng nhánh nguồn (cần macOS và Node). Kiểm tra chữ ký lồng nhau, entitlement của ứng dụng và profile, khai báo quyền riêng tư, bundle ID, tên cài đặt, GIDClientID và URL scheme đảo ngược cho Google. IPA 34 đạt ngày 19/12/2026 với nguồn iOS tại `c06dc0b`. Khi nhánh có APNs, bản xuất App Store Connect phải có `aps-environment=production` dù mã nguồn đặt development.
- [ ] Điền bundle ID thật và bảo đảm đã đăng ký.
- [ ] `shorebird release ios --dart-define="API_URL=$API_URL"` với API HTTPS thật, cấu hình ATS không cho HTTP.
- [ ] Trong Xcode, thiết lập team, signing, iOS deployment target, app icon, launch image.
- [ ] Test trên iPhone thật: đăng nhập, thao tác thu chi, mất mạng, đăng xuất, xóa tài khoản, cập nhật phiên bản.
- [ ] App Store Connect: screenshots, chính sách quyền riêng tư, thông tin nhà phát triển, hỗ trợ người dùng, khai báo dữ liệu thu thập, TestFlight review.

[TestFlight công khai](https://testflight.apple.com/join/wDuhZQ5M) hiển thị đúng tên Cú và nút View in TestFlight ngày 19/12/2026. Đây không phải xác nhận phát hành App Store.

Trên Mac phát hành (Node 22+), chạy `node scripts/testflight.check.mjs` rồi `python3 scripts/install-testflight.py` một lần hoặc khi đổi Node/script. Đặt duy nhất [Individual API Key](https://developer.apple.com/help/app-store-connect/get-started/app-store-connect-api/) của tài khoản có quyền quản lý TestFlight cho Cú vào `~/Library/Application Support/CuTestFlight/keys/AuthKey_<KEY_ID>.p8`. Không lưu khóa trong repo.

Sau khi upload như thường lệ, LaunchAgent kiểm tra khi thêm khóa và mỗi 5 phút lúc Mac hoạt động, đã đăng nhập. Chỉ xét build iOS mới nhất từ 36, đủ điều kiện bên ngoài. Chỉ gán nhóm công khai hiện có `wDuhZQ5M`, gửi duyệt beta khi cần và bắt đầu thử nghiệm nếu đã duyệt. Không phát hành App Store. Xem `~/Library/Application Support/CuTestFlight/status.txt`; nếu Apple yêu cầu bổ sung, xử lý trong [App Store Connect](https://appstoreconnect.apple.com/apps/6846771279/testflight/ios). Di chuyển khóa ra khỏi thư mục để tạm dừng.

## 3. Build Android

- [x] Máy phát hành 19/12: Android Studio 2025.3, SDK 36, JDK 21 trong Android Studio; terminal mặc định Java 17.
- [ ] `shorebird release android --dart-define="API_URL=$API_URL"` với API HTTPS thật.
- [ ] Kiểm tra icon và splash trên thiết bị. Package `cloud.financialsteward.app`. Build 34 dùng PNG; bản native tiếp theo có icon hai lớp từ API 26, PNG dự phòng API 24–25. Ảnh 512 px trên Play Store là tệp riêng.
- [x] AAB 34 cục bộ: target 36, min 24, tắt backup, xác minh chữ ký với SHA-256 cục bộ và căn chỉnh trang 16 KB cho 8 thư viện 64-bit. Chứng thư khớp `upload_cert.der` của Play Console (19/12/2026). Dùng SHA-256 của **Upload key certificate**, không dùng App signing key, khi chạy lại:

```sh
python3 scripts/check-android-bundle.py mobile/build/app/outputs/bundle/release/app-release.aab "$BUNDLETOOL_JAR" "$LLVM_READELF" 34 "$PLAY_UPLOAD_SHA256"
```

Bằng chứng 19/12/2026 — `cloud.financialsteward.app`:
- SHA-256 AAB 34 cục bộ: `e0bde7f0a949a62bf115f23b268581421df013cffe6b7036c365507435389e44`.
- SHA-256 chứng thư upload trên Play Console: `7a0bd6fe0394cdc7249e9557acca78abee97eb982f126572c2e77648e608daf3`.
- [Phát hành công khai](https://play.google.com/store/apps/details?id=cloud.financialsteward.app): 31. [Thử nghiệm công khai](https://play.google.com/apps/testing/cloud.financialsteward.app): 34, chỉ Việt Nam, không giới hạn số người. Play Console xác nhận kênh đã hoạt động, bản 34 phát hành 12:55 ngày 19/12/2026. Link tham gia hiển thị đúng tên ứng dụng, LYNX AI và nút Become a tester trong Chrome. Chưa xác minh cài đặt trên thiết bị thật.

Google Auth Platform · `cu-quan-gia-20261217`: ngày 19/12 đã lưu [trang giới thiệu](https://quan-gia.codelocal.cloud/about.html) và [chính sách quyền riêng tư](https://quan-gia.codelocal.cloud/help.html#privacy) trong Branding. Audience: External, Testing; nút Publish app đã khả dụng. Chưa xác nhận chuyển sang In production. Không có dòng nào trong nhóm quyền nhạy cảm hoặc hạn chế. Cần thử tài khoản thật trên từng nền tảng.

Đăng nhập Google Android: AAB 34 dùng OAuth Web làm serverClientId, khớp audience của API. Trên Google Auth Platform, kiểm tra từng OAuth Android cho package trên với SHA-1 của chứng thư ký phân phối Play, không dùng khoá upload. Kiểm tra 19/12 ghi nhận chỉ có Android Debug. Hai chứng thư phân phối cần đối chiếu:
- `deployment_cert.der`: `B3:53:48:49:CE:46:3C:AD:CA:43:0B:0B:F4:41:81:A6:80:D9:90:E7`.
- `hybrid_classical_cert.der`: `F6:47:89:A3:12:2E:2A:6F:51:1B:B1:5C:B4:3A:3B:84:96:43:5B:6C`.

AAB 34: đã xác minh tên cài đặt và bộ lọc nhận `signinwithapple://callback` từ trình duyệt. Với phản hồi hủy giả lập, API công khai trả 303 về đúng package, giữ nguyên state và báo không lưu cache. Chưa thử đăng nhập Apple bằng tài khoản thật.

Dùng bundletool 1.18.3, llvm-readelf trong NDK, keytool và jarsigner. Chỉ đọc AAB và tạo kho chứng thư công khai tạm thời.

- [ ] Release keystore an toàn; Android App Bundle AAB ký phát hành.
- [ ] Test máy thật: Internet HTTPS, bàn phím, safe area, nút back, lifecycle.
- [ ] Play Console: Data safety, quyền riêng tư, content rating, tài khoản dùng thử cho reviewer nếu cần, thử nghiệm và điều kiện phát hành theo loại tài khoản.

## 4. Cần tạo thêm để vượt qua store review

- [x] [Chính sách quyền riêng tư](https://quan-gia.codelocal.cloud/help.html#privacy) và [hướng dẫn xóa tài khoản](https://quan-gia.codelocal.cloud/help.html#delete) công khai. Cài đặt → Hỗ trợ và quyền riêng tư. Đối chiếu nhãn trên từng kho riêng.
- [ ] Điều khoản sử dụng, liên hệ hỗ trợ, hiển thị thông báo về kế hoạch trả nợ chỉ mang tính mô phỏng.
- [ ] Thử chuyển phát email xác minh và khôi phục trên môi trường phát hành.
- [x] Kiểm tra nguồn bằng `python3 scripts/check-app-metadata.py`: tên cài đặt, ID ứng dụng, PNG iOS theo catalog (gồm 1024 RGB), Android 48–192 px và lớp trước 432 px, icon web và trang hỗ trợ. Chưa kiểm tra hiển thị sau cài đặt hoặc ảnh tải lên kho.
- [ ] Test crash/performance trên mobile, accessibility và nội dung ở vùng tai thỏ/safe area.
- [ ] CI release kiểm tra build, test, ký app và store metadata. Đã thêm kiểm tra nguồn vào Quality checks. Ngày 19/12/2026, [GitHub Actions](https://github.com/0xmarkhydra/financial_steward/actions/runs/50461761140) không khởi chạy do tài khoản bị khóa thanh toán. Chạy cục bộ, kiểm tra chữ ký IPA/AAB riêng; không đưa khóa ký vào repo.
- [ ] Xác nhận app đủ tính năng, không phải trang web tối giản được đóng gói nguyên trạng; reviewer có thể yêu cầu cải thiện.
