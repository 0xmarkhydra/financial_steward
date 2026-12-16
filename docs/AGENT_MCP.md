# Financial Steward Agent & MCP (prototype)

## Luồng chat và tiêu chí nghiệm thu

| Tình huống | Hành vi mong đợi |
|---|---|
| “Alo”, “cảm ơn” | Trả lời ngay, không gửi dữ liệu và không liệt kê khoản nợ. |
| “Hôm nay chi bao nhiêu?”, tiếp theo “Còn tháng này?” | Cộng giao dịch chi trên máy theo ngày Việt Nam, không gửi AI. “Nay tôi tiêu gì rồi?” kèm chi tiết theo danh mục, không kèm ghi chú. Chỉ tính khoản đã ghi đến hôm nay. |
| “40k tiền cacao” khi bắt đầu chat | Mở khoản chi 40.000 ₫ để xem lại. Chỉ lưu khi xác nhận. |
| “Nếu chi 40k thì có đủ không?” | Trả lời giả định, không ghi sổ. |
| Bàn phím mở, tin nhiều dòng, chạm gợi ý | Giữ ô nhập và nút gửi trong màn hình, không xóa nháp khi chọn gợi ý. |
| Mạng lỗi trước khi có đề xuất | Khôi phục câu vừa gửi nếu chưa có nháp mới. Không tự gửi lại. |
| Đổi phiên hoặc tạo hội thoại mới | Không dùng lại quyền chia sẻ hay ngữ cảnh cũ. |

## Implemented
- Flutter: sau đăng nhập, Trợ lý dùng chung hàm nghiệp vụ MCP trong Go. Không cần kết nối OAuth ChatGPT riêng. Bản demo và ghi nhanh dạng “chi ăn trưa 85k” dùng quy tắc cục bộ.
- Cấu hình trên backend hoặc trong `.env` ở thư mục gốc khi chạy Docker Compose: `AI_REMINDERS_ENABLED=1`, `OPENAI_MODEL` và `OPENAI_API_KEY`. Khởi động lại API sau khi cấu hình. Mặc định dùng OpenAI Responses. Với API tương thích, đặt `OPENAI_BASE_URL` (HTTPS, gồm /v1) và `OPENAI_API_MODE=chat_completions`. Model cần hỗ trợ function calling và JSON. Không đặt khóa trong Flutter hoặc VITE.
- Chế độ `mcp` cho phép đồng ý một lượt hoặc trong cuộc trò chuyện hiện tại. Đổi phiên, đăng xuất hoặc tạo cuộc trò chuyện mới sẽ xóa lựa chọn. Lời chào đơn giản và cảm ơn được xử lý cục bộ. AI có thể gọi một trong bốn công cụ đọc tổng quan, lịch 30 ngày (tối đa 60 mục, ẩn tên), ngân sách, hành vi. Kết quả đọc được gửi lại để diễn giải, tối đa hai lần gọi model mỗi lượt. Không chia sẻ ghi chú trong sổ, tên từ bản ghi hoặc ID. Tin nhắn do người dùng nhập vẫn được gửi nguyên văn.
- Ghi thu chi, cho vay, kế hoạch thu chi và ngân sách chỉ tạo đề xuất. Sau khi người dùng duyệt, `POST /api/v1/ai/confirm` kiểm tra chữ ký, phiên và hạn 5 phút, dùng chung nhật ký và chống trùng MCP. Các lệnh sửa/xóa và đọc bản ghi chi tiết chưa mở cho chat. Đã thử API giả và PostgreSQL tạm; chưa kiểm chứng nhà cung cấp thật.
- Rollover planner: track due dates, fees, funding sources and status. Completing a rollover does NOT change principal automatically.
- Go JSON-RPC endpoint POST /mcp has four read-only summary tools and additional detailed-read and financial-write tools. Expanded tools require `finance:write`; they can change the authenticated account's records.
- OAuth grants are scoped to an account; the legacy app bearer is limited to read scope. Never expose bearer tokens in prompts, logs or public repositories.

## OAuth MCP integration — staging implementation, chưa xác nhận ChatGPT thật
Mã local có OAuth discovery, DCR (callback ChatGPT được giới hạn), authorization-code+PKCE S256, consent theo tài khoản, opaque hashed tokens có scope/audience, refresh rotation và thu hồi quyền. Quyền `finance:write` cho phép đọc chi tiết và thay đổi một số bản ghi tài chính; không chuyển tiền thật. Một số thao tác có trường xác nhận, không phải mọi lệnh ghi đều có xác nhận độc lập. Chưa có tool MCP tạo lời nhắc cá nhân.

**Chỉ dùng staging để test, chưa đánh dấu ChatGPT đã kết nối thành công.** Phải cấu hình `MCP_PUBLIC_ORIGIN`, xử lý DNS của tên miền tùy chỉnh, chạy end-to-end OAuth flow và thử quét tool từ ChatGPT. Xem `docs/CHATGPT_MCP_OAUTH.md`. Legacy Bearer token từ PWA vẫn được hỗ trợ để không phá client cũ nhưng không được sao chép vào ChatGPT.

## Web guide and developer validation
The Quản gia web sidebar includes **Kết nối ChatGPT** and connection diagnostics. Verify its current scope descriptions against the deployed backend before release.

Run `npm run smoke:staging` to verify all MCP tools with an automatically deleted test account as part of the Railway integration test. **Successful internal tests do not mean ChatGPT can connect.**

Once the compliant remote MCP transport and per-user OAuth are implemented, the user can use ChatGPT web > Settings > Apps > Create (where developer mode and custom apps are supported), enter the public MCP URL, authorize the Quản gia account using OAuth, scan tools, then select the custom app in chat. The exact UI and plan eligibility follow OpenAI's current documentation: https://help.openai.com/en/articles/12584461-developer-mode-and-mcp-apps-in-chatgpt

Never display, export, or copy account bearer tokens in the PWA's connection guide. Do not publish the current bearer-only /mcp endpoint as a ChatGPT-ready connector.

## Notifications
The agent currently calculates warnings on screen only. Server-side scheduled checks, notification delivery, push permissions, deduplication and notification history remain TODO.

## Data safety
MCP can write financial records with expanded consent but cannot perform a bank transfer. The financial numbers are estimates from user-entered records. Never request card PAN, CVV, bank password or OTP.
