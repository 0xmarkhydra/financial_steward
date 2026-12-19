# ChatGPT OAuth MCP — Quản gia tài chính (staging)

**Lưu ý:** Phần lịch sử bên dưới không chứng minh trạng thái triển khai hiện tại. Mã local hiện có quyền ghi tài chính; không mô tả kết nối MCP là chỉ đọc nếu người dùng đã cấp `finance:write`. Lời nhắc cần quyền riêng `reminders:manage`. Phiên cũ phải cấp lại quyền.

## Đối chiếu công cụ khi ChatGPT thiếu tính năng

Trong Cú mở **Cài đặt → Kết nối ChatGPT → Xem tính năng**. Danh sách lấy từ `catalog` của `GET /api/v1/mcp/status`, nhóm theo quyền cần thêm ngoài quyền đọc. Đây là danh sách máy chủ công bố, không phải quyền của từng phiên hay bằng chứng ChatGPT đã cập nhật.

Đối chiếu URL của ứng dụng trong ChatGPT với địa chỉ Cú hiển thị. Nếu đúng URL nhưng thiếu công cụ, chọn **Manage app → Refresh tools** trong phần quản lý ứng dụng nếu có, rồi thử trong cuộc trò chuyện mới. Nút **Cập nhật trạng thái** trong Cú chỉ đọc lại thông tin máy chủ. Không cần cấp quyền ghi để tính lãi trả góp. Thử “Dư gốc 50 triệu, 30 kỳ tháng bằng nhau, mỗi kỳ 2 triệu, không phí. Tính lãi suất năm, không ghi sổ.” Kết quả dự kiến khoảng 14,63%/năm. Kiểm tra tên công cụ được gọi: `estimate_installment_interest`; chỉ trả lời đúng số chưa chứng minh đã gọi máy chủ.

Thử phí cố định: “Dư gốc 50 triệu, trả 30 kỳ tháng, 2 triệu/kỳ riêng kỳ cuối 1 triệu. Phí 50 nghìn mỗi kỳ kể cả kỳ cuối. Tính thử, không ghi sổ.” Công cụ nhận `periodicFee=50000` thay cho tổng `includedFees`. Chưa rõ phí nằm trong tiền trả hay trả thêm thì bỏ `feeIncluded` để hỏi lại. Đã gồm (`true`): khoảng 11,30%/năm; trả thêm (`false`): khoảng 13,45%/năm. Các trường này chỉ áp dụng khi tính thử. Khi lưu khoản vay có phí cố định theo kỳ, dùng `includedPeriodicFee` thay `includedFees` và nhập số phải trả đã gồm phí cho từng kỳ, kể cả kỳ cuối.

## Tài khoản đăng nhập bằng Apple hoặc Google

Từ trang cấp quyền, mở Cú trên web trong cùng trình duyệt và đăng nhập lại bằng phương thức ban đầu. Trở về trang cấp quyền, chọn **Kiểm tra tài khoản Apple / Google**, kiểm tra email và quyền rồi xác nhận. Không nhập mật khẩu Apple/Google vào Cú. Nếu yêu cầu hết hạn, khởi tạo lại từ ChatGPT.

Trang kiểm tra không cấp quyền. Cả hai lần gửi đều yêu cầu Origin chính xác của máy chủ OAuth và phiên web Apple/Google còn hiệu lực được tạo trong 10 phút gần nhất. Lúc xác nhận, email phải khớp tài khoản đang đăng nhập. Không gia hạn phiên qua biểu mẫu OAuth.

## Nguyên nhân lỗi ở màn hình ChatGPT

Thông báo **“Không thể tự động xác định cài đặt OAuth”** xảy ra khi ChatGPT không thể khám phá được OAuth Protected Resource Metadata (RFC 9728) và Authorization Server Metadata (RFC 8414). Trước nhánh này, `POST /mcp` chỉ yêu cầu một bearer token của ứng dụng, không có OAuth.

Ngoài ra, Railway có thể hiển thị tên miền `api-quan-gia.codelocal.cloud` với cảnh báo DNS `DNS_RECORD_STATUS_REQUIRES_UPDATE` dù chứng chỉ TLS hợp lệ. Cần kiểm tra Cloudflare DNS: CNAME host `api-quan-gia` trỏ tới `9g6da5hd.up.railway.app` (giá trị do Railway hiển thị 12/10/2026; luôn đối chiếu lại ở Railway trước khi sửa).

## Sự cố 403 khi ChatGPT chuyển đến trang đăng nhập (12/10/2026)

Trước khi sửa, `GET /oauth/authorize` mang header `Origin: https://chatgpt.com` bị middleware chặn vì `CORS_ORIGINS` chỉ dành cho website tài chính, dẫn đến thông báo **“Nguồn truy cập không được cho phép.”**. Khi biểu mẫu OAuth gửi POST về origin API, lớp CORS cũng có thể chặn nhầm.

Đã chỉnh **chỉ tại OAuth authorization endpoint**:
- Cho phép `GET /oauth/authorize` khi được mở qua điều hướng từ origin ngoài; **không** trả header `Access-Control-Allow-Origin`, nên trang web khác vẫn không được dùng JavaScript đọc nội dung.
- Cho phép `POST /oauth/authorize` từ đúng `MCP_PUBLIC_ORIGIN` để gửi form cấp quyền.
- Không nới CORS cho `/api/v1/*`, `/mcp`, `/oauth/token` hoặc request POST OAuth từ origin lạ.
- Có regression test tại `backend/cmd/server/oauth_origin_test.go` và staging smoke tái hiện Origin ChatGPT, xác thực HTML consent và chặn CORS không mong muốn.

Đã triển khai lại service Go API tại `https://api-quan-gia.codelocal.cloud` và chạy **20/20 smoke tests**. Vẫn cần xác nhận luồng đầy đủ khi kết nối qua giao diện ChatGPT thật.

## Cơ chế backend đã code

- `GET /.well-known/oauth-protected-resource` và `GET /.well-known/oauth-protected-resource/mcp`: RFC 9728, liên kết issuer và MCP resource.
- `GET /.well-known/oauth-authorization-server`: RFC 8414 authorization, token, dynamic-client-registration, supported scopes và code challenge S256.
- `POST /oauth/register`: Dynamic Client Registration, public clients không có secret, **chỉ cho phép URI callback HTTPS của chatgpt.com trong danh sách**. Không bật OAuth Client ID Metadata Documents (CIMD) để ChatGPT có thể dùng DCR.
- `GET/POST /oauth/authorize`: trang đăng nhập và đồng ý theo scope yêu cầu; nếu chỉ yêu cầu đọc, người dùng có thể chọn thêm quyền ghi. Nếu client yêu cầu ghi, biểu mẫu hiển thị phạm vi đọc và ghi. Không dùng session token ứng dụng trong redirect/callback. Mã ủy quyền được hash, tồn tại 5 phút và sử dụng một lần.
- `POST /oauth/token`: authorization_code + PKCE S256 và refresh_token rotation; access token 15 phút, refresh token 30 ngày khi được cấp `offline_access`. DB chỉ lưu hash token; người dùng có thể thu hồi.
- `GET /api/v1/mcp/status`: endpoint, số phiên còn hiệu lực (`authorizedConnections`) và số phiên trong đó có quyền ghi (`writeConnections`) và số phiên quản lý lời nhắc (`reminderConnections`) của tài khoản đăng nhập. Hai nhóm có thể trùng nhau. `POST /api/v1/mcp/revoke`: thu hồi mọi OAuth grant của tài khoản.
- `POST /mcp`: yêu cầu OAuth token có `finance:read` và audience `MCP_PUBLIC_ORIGIN/mcp`. Bảy tool tổng hợp, `query_spending`, `value_asset` và `estimate_installment_interest` dùng quyền đọc; các tool mở rộng còn lại, kể cả đọc chi tiết, yêu cầu thêm `finance:write`. Quyền này cho phép tạo, sửa hoặc hủy một số bản ghi tài chính. Session bearer cũ được giới hạn phạm vi đọc để tương thích ngược; không gửi token này cho ChatGPT.

Các grant được phân tách theo tài khoản trong PostgreSQL `003_mcp_oauth.sql`; authorization codes, access/refresh tokens là ngẫu nhiên và được hash trước khi lưu. Các tool ghi thay đổi dữ liệu trong ứng dụng, không thực hiện chuyển tiền ngân hàng. Một số thao tác yêu cầu trường xác nhận, không được suy ra rằng mọi thao tác ghi đều có xác nhận độc lập từ người dùng. Chưa xác minh luồng thực tế với ChatGPT.

## Cấu hình bắt buộc

Trên service Go API trong Railway phải cấu hình:

`MCP_PUBLIC_ORIGIN=https://api-quan-gia.codelocal.cloud`

**Chỉ sử dụng tên miền này sau khi DNS hoạt động thực tế**, chứng chỉ HTTPS hợp lệ và toàn bộ metadata trả về thành công. Để chạy thử trên tên miền Railway có thể dùng `MCP_PUBLIC_ORIGIN=https://api-staging-706c3.up.railway.app` và tạo plugin bằng URL `https://api-staging-706c3.up.railway.app/mcp`. Resource, issuer và URL trong ChatGPT phải cùng một origin; không điền tên miền tùy chỉnh khi môi trường đang công bố origin Railway khác.

`MCP_PUBLIC_ORIGIN` không chứa `/mcp`, dấu `/` cuối, port hay query; phải có HTTPS. Nếu không khai báo, discovery trả HTTP 503 và OAuth không được bật.

## Kiểm tra trước khi kết nối

1. `GET https://<origin>/.well-known/oauth-protected-resource/mcp` trả JSON `resource=https://<origin>/mcp` và `authorization_servers=[https://<origin>]`.
2. `GET https://<origin>/.well-known/oauth-authorization-server` trả issuer, endpoint `/oauth/authorize`, `/oauth/token`, `/oauth/register`, `code_challenge_methods_supported=["S256"]`.
3. `POST https://<origin>/mcp` không bearer phải trả 401 với `WWW-Authenticate` chứa `resource_metadata`.
4. ChatGPT → Cài đặt → Plugin/Apps → Tạo → URL server `https://<origin>/mcp`, chọn OAuth, đăng ký/khám phá, đăng nhập và đồng ý, Scan Tools.
5. Dùng tài khoản thử kiểm chứng các tool chỉ đọc, từ chối tool cần quyền ghi với token chỉ đọc, xác nhận phạm vi khi cấp quyền ghi, cách hiển thị xác nhận và khả năng thu hồi. Không dùng dữ liệu tài chính thật.

## Những việc còn phải kiểm chứng

- Cần test **OAuth authorization code + PKCE + refresh token đầu-cuối với ChatGPT thật**. Unit test có kiểm tra metadata, challenge, PKCE, scope, redirect nhưng **không chứng minh OAuth trên ChatGPT kết nối thành công**.
- Hạn chế DCR public clients và bảo vệ đăng ký khỏi lạm dụng trước production; giới hạn/quét dữ liệu trong token và pending tables.
- Hệ thống staging không phù hợp lưu tài chính thật; yêu cầu backup/PITR, phân quyền, đánh giá bảo mật và chính sách xử lý dữ liệu trước production.
- Sau khi DNS được cập nhật, phải thử lại URL domain người dùng muốn dùng và triển khai lại issuer nếu đã đổi sang domain mới.

Tham khảo: https://developers.openai.com/plugins/build/auth và https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization.
