# Financial Steward Agent & MCP (prototype)

## Luồng chat và tiêu chí nghiệm thu

| Tình huống | Hành vi mong đợi |
|---|---|
| “Alo”, “cảm ơn” | Không ghi giao dịch. Chế độ trợ lý có thể dùng ngữ cảnh tài chính đã cấp quyền. |
| “Hôm nay chi bao nhiêu?”, tiếp theo “Còn tháng này?” | Với câu hỏi khớp bộ phân tích chi tiêu, máy chủ cộng từ chỉ mục theo ngày Việt Nam, trừ tiền hoàn, tính phí chuyển nội bộ. “Nay tôi tiêu gì rồi?” kèm chi tiết theo danh mục, không kèm ghi chú. Chỉ tính khoản đã ghi đến hôm nay. |
| “Tháng này ăn ngoài bao nhiêu?”, “Còn ăn nhà?”, “Tháng trước thì sao?” | Giữ kỳ hoặc danh mục của câu hỏi liền trước. Tính chi ròng theo nhánh, trả tối đa 5 nhóm con khi chưa đặt hạn mức. Báo số khoản ăn uống chưa rõ nơi dùng, không tự cộng chúng vào ăn ngoài. |
| “Mua sách 150k bằng thẻ tín dụng VCB” | Tra thẻ có sẵn rồi dùng record_card_purchase. Ghi chi và tăng dư nợ, không trừ ví. Thẻ trùng tên: chọn trong chi tiết thẻ. Không tự sửa sao kê đã phát hành. |
| Hoàn 50k về thẻ rồi trả 100k tiền gốc | Hoàn trừ chi và dư nợ; trả gốc chỉ giảm dư nợ và tiền ví. Dư nợ âm cần đối chiếu trước khi ghi. |
| “40k tiền cacao” khi bắt đầu chat | Tự ghi nếu Cú nhận đúng khoản chi rõ ràng, không trùng, không phải câu hỏi hoặc lời sửa. Chỉ hiện biên nhận khi máy chủ báo thành công. |
| “Nếu chi 40k thì có đủ không?” | Trả lời giả định, không ghi sổ. |
| Bàn phím mở, tin nhiều dòng, chạm gợi ý | Giữ ô nhập và nút gửi trong màn hình, không xóa nháp khi chọn gợi ý. |
| Mạng lỗi trước khi có đề xuất | Khôi phục câu vừa gửi nếu chưa có nháp mới. Không tự gửi lại. |
| Đổi phiên hoặc tạo hội thoại mới | Xóa ngữ cảnh cũ. |

## Implemented
- Flutter: sau đăng nhập, Trợ lý dùng chung hàm nghiệp vụ MCP trong Go. Không cần kết nối OAuth ChatGPT riêng. Bản demo dùng quy tắc cục bộ.
- Cấu hình trên backend hoặc trong `.env` ở thư mục gốc khi chạy Docker Compose: `AI_REMINDERS_ENABLED=1`, `OPENAI_MODEL` và `OPENAI_API_KEY`. Khởi động lại API sau khi cấu hình. Mặc định dùng OpenAI Responses. Với API tương thích, đặt `OPENAI_BASE_URL` (HTTPS, gồm /v1) và `OPENAI_API_MODE=chat_completions`. Model cần hỗ trợ function calling và JSON. Không đặt khóa trong Flutter hoặc VITE.
- Flutter gửi tối đa 5 cặp tin gần nhất và tin mới. Khi chat có lịch sử, backend lấy lại toàn bộ luồng đã lưu của chính tài khoản, nối câu mới và thêm trích đoạn tối đa 10 luồng cũ. Câu dài giữ trong phần ngữ cảnh thay vì cắt ngắn. Không dùng số tin app gửi để bỏ qua các lượt trên thiết bị khác. Che tin cũ chứa OTP, mật khẩu và phản hồi tương ứng; đề xuất chưa xác nhận không phải biên nhận. Sang ngày mới theo giờ Việt Nam, bắt đầu luồng mới. File đính kèm dùng luồng ngữ cảnh tài liệu riêng.
- Trong chế độ trợ lý, model có thể nhận tên và điều khoản nợ, mẫu chi 90 ngày và dữ liệu tra cứu theo công cụ, kể cả ID bản ghi dùng cho đề xuất. Không gửi mật khẩu, OTP hoặc thông tin thẻ vào chat. Tự quét ảnh màn hình dùng OCR trên thiết bị; ảnh người dùng chủ động đính kèm chat có thể được gửi để phân tích.
- Với đề xuất ghi, `POST /api/v1/ai/confirm` kiểm tra chữ ký, phiên và hạn 5 phút. Ứng dụng tự xác nhận khoản chi rõ ràng và một số khoản thu xác định; sửa/xóa cần xem lại. Thao tác dùng chung sổ, nhật ký và khóa chống ghi trùng. Không dùng lại khóa cho nội dung mới.
- Chuyển giữa ví của mình: `record_transfer` ghi một sự kiện, `amount` là tiền đến ví nhận, `fee` là phí trả thêm. `accountChanges` ghi thay đổi từng ví, không phải số dư. Tra cứu bằng `list_financial_records` với `kind=transfer`. Không thực hiện chuyển tiền ngân hàng.
- Hoàn tiền: `record_refund` liên kết khoản chi qua `transactionId`. Thu hồi cho vay: `record_loan_repayment` tách `amount` (gốc) và `interest` (thu nhập lãi). Không ghi thêm giao dịch thu cho hai trường hợp này.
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

### Tìm lịch sử giao dịch

`list_financial_records` với quyền mở rộng, `kind=transaction`. Không có tham số khác giữ danh sách 100 giao dịch ghi gần nhất theo thứ tự lưu. Thêm bộ lọc hoặc chỉ `limit` để tìm trên toàn sổ hiện tại theo ngày giao dịch giảm dần, trùng ngày sắp ID giảm dần. Ví dụ:

```json
{"kind":"transaction","fromDate":"2025-09-01","toDate":"2025-09-30","wallet":"tien mat","query":"do uong","direction":"expense","limit":10}
```

- Hai mốc ngày đều tính. query tìm chuỗi con theo nhánh danh mục, tên thẻ hoặc người chia hóa đơn, không phân biệt dấu và chữ hoa. wallet khớp đủ tên ví sau chuẩn hóa. Không tìm ghi chú riêng. amount khớp VND nguyên hoặc tổng hóa đơn chia. direction nhận expense, income hoặc refund; bỏ trống để tính cả ba.
- matchCount và tổng VND dạng chuỗi số nguyên cho tất cả kết quả lọc: expenseVND (chỉ phần cá nhân), incomeVND, refundVND, netExpenseVND = expenseVND trừ refundVND. Không tự tính khoản hoàn nếu bộ lọc đã loại nó. Với từng khoản chi, alreadyRefunded là tổng đã hoàn không giới hạn ngày, mặc định 0. billTotal gồm phần cá nhân và billShares. Đây là giao dịch, không bao gồm phí chuyển ví ghi riêng, trả nợ hay phường.
- Trang mặc định 10, tối đa 25. Lặp lại tham số và truyền nextAfterId thành afterId. Mỗi lượt đọc sổ hiện tại; nếu ID mốc không còn trong kết quả, tra lại từ đầu. Chat chỉ cho phép thao tác trên ID đã trả về trong lượt đó. Không cộng lại tổng giữa các trang.
