# Chat-first & MCP — yêu cầu nghiệm thu
Bổ sung BA V1; ưu tiên hội thoại thay form. Không tự chuyển tiền thật.

## UX
- Ghi/sửa/xóa một giao dịch xác định rõ bằng lời, trong quyền đã cấp; trong ứng dụng luôn xác nhận xóa với tên, số tiền và ngày trước khi ghi thay đổi. Hỏi bằng chat nếu mơ hồ hoặc thao tác hàng loạt/rủi ro; tuân thủ xác nhận bắt buộc của client. Xóa logic có audit, hoàn tác bằng lời.
- Card chỉ hiển thị sau receipt backend thành công; pending/error không được giả thành công. Một số tiền nổi bật, tiêu đề ngắn, danh mục và thời gian phụ; không lặp lại nội dung trong lời chat. Card thu/chi, chuyển khoản, nợ, số dư, báo cáo, lịch đến hạn; biểu đồ chỉ khi hữu ích. Chi tiết theo yêu cầu. Không bắt bấm card.
- Ví dụ: '60k trà sữa' → card Trà sữa / −60.000 ₫ / Ăn uống · Đồ uống / Hôm nay · Đã ghi. 'đổi thành 50k' → sửa đúng ID, card −50.000 ₫. 'xóa khoản vừa rồi' → xác nhận rồi đảo giao dịch, card Đã xóa. Không tự suy đoán ăn ngoài/nhà.
- Mobile: không tràn ngang ở 320px, hỗ trợ text scaling, contrast, dark mode, loading/error; không dùng màu làm tín hiệu duy nhất.

## Ảnh thanh toán tự ghi
- Hàng đợi ảnh: chạy `flutter test test/chat_ui_test.dart --plain-name "10 ảnh cùng số tiền"` trong mobile. Cùng ngày, 5 ảnh không mã và 5 ảnh mã có chung tiền tố ABC123/ nhưng khác hậu tố: đủ 10 ảnh sau hai lần quét, chọn đúng ảnh số 9. Từ chối ảnh và email có trạng thái chờ, hủy hoặc chưa rõ, kể cả khi có dòng thông báo thành công. Không gộp số tiền với ngày ở dòng trước.
- Ảnh và chữ OCR ở trên máy. API chỉ nhận mã do app tạo, ngày, số tiền và danh mục của mỗi khoản cùng tài khoản và phiên bản sổ. Mã có thể khác nhau giữa thiết bị. Nếu trùng ngày và số tiền với dòng tiền trong sổ hoặc trong lô, không tự ghi lô đó. Không gộp hai giao dịch thật: người dùng có thể làm rõ trong chat. Kiểm thử PostgreSQL từ backend: `MCP_TEST_LOCAL_POSTGRES=1 REMINDER_TEST_LOCAL_POSTGRES=1 go test ./cmd/server -run '^TestMCPPostgresIntegration$/^ledger_lifecycle$' -count=1`.
- Từ 34 #127: giữ nguyên câu trả lời thay vì viết lại thành lệnh ghi. Với ảnh chờ, ứng dụng gửi API ngày, số tiền, cờ tiền đi và câu trả lời sau khi được cấp quyền. Không gửi ảnh tự quét, OCR, mã ảnh hoặc khóa đối soát. Trong ngữ cảnh ảnh chờ, nhà cung cấp AI chỉ nhận cờ chiều tiền ngoài ngữ cảnh chat thông thường; máy chủ gắn ngày, số tiền khi AI gọi công cụ ảnh. Mục đích chưa rõ, sai số tiền, sai phiên bản sổ hoặc không tìm thấy ảnh: không tự ghi. Hỏi báo cáo hoặc tính lãi vẫn dùng công cụ thường.
- Nhóm chi thiếu một số tiền: AI chọn complete_expenses khi người dùng nói số tiền hoặc đồng ý với gợi ý. Không nhận xác nhận nếu chưa có gợi ý. Kiểm tra số tiền, danh mục, ví, ngày và số dòng trước khi ghi. Đã thử tài khoản tạm qua API ngày 19/12/2026: cập nhật tiền xe thành 25.000 ₫ trong nhóm 35.000 + 65.000 + 25.000, sau đó ghi ảnh sửa xe 87.500 ₫ trong cùng hội thoại. Gửi mỗi xác nhận hai lần cho 4 giao dịch, tổng 212.500 ₫, sổ tăng 2 phiên bản. Dữ liệu ảnh giả lập; đã xóa tài khoản thử.
- Khi chat hiển thị nhiều ảnh chờ: cuối danh sách có số và ảnh thu nhỏ của khoản đang hỏi. “Ăn trưa” dùng ảnh đầu; “ảnh 2” chọn ảnh; “ảnh 2 ăn trưa” trả lời riêng ảnh thứ hai. Số thứ tự theo danh sách hiện tại, đánh lại sau khi ghi hoặc bỏ qua. Chặn số ngoài danh sách, không gửi số thứ tự làm số tiền. Kiểm thử nhận diện loại “giao dịch chưa hoàn tất” và số VND có phần lẻ khác 0.
- 19/12/2026, API staging `d713be5`, tài khoản tạm đã xóa: 10 khoản khác số tiền, 10 thẻ chi đúng dấu và ID trong phản hồi và khi tải lại chat. Gửi phiên bản cũ, lô có một khoản mới và một khoản nghi trùng với sổ, lô có hai khoản giống nhau đều trả 409. Sổ giữ nguyên 10 dòng, revision 1. Thử từ dữ liệu sau nhận diện, không thay thế kiểm thử PhotoKit.

## Lãi suất khoản vay
- 50 triệu, tối thiểu 2 triệu/tháng, ngày 25: hỏi mức trả cố định, số kỳ và phí; không suy ra 25 kỳ hoặc 0%.
- Khoản vay có gốc ban đầu 50 triệu, lãi dự kiến 500 nghìn/tháng: nếu chưa có hợp đồng hoặc lịch chi tiết, hiển thị ≈ 12%/năm trên gốc ban đầu. Không dùng dư gốc sau khi trả một phần làm mẫu số.
- Cùng dữ liệu nhưng là thẻ tín dụng: hỏi lãi suất và sao kê, không quy đổi từ dư nợ ban đầu. Khi bỏ lãi suất cũ, biên nhận không giữ cảnh báo lãi cao. Đã kiểm tra hai câu trả lời trên API ngày 19/12/2026 bằng tài khoản tạm, không thay đổi revision.
- Nếu trả đều 30 kỳ × 2 triệu, kỳ đầu sau một tháng, không phí: tổng trả 60 triệu, lãi 10 triệu, lãi suất danh nghĩa ≈ 14,63%/năm theo dư nợ giảm dần. Lãi suất hợp đồng đã cập nhật ưu tiên hơn số ước tính.
- Sau khi ghi trả nợ, hỏi “Mấy %/năm?”: lấy tên từ biên nhận, đọc lại sổ và hỏi chọn nếu trùng tên. Nếu hợp đồng là 12,5% nhưng lịch tương đương 14,63%, nêu rõ nguồn từng mức và lãi còn lại theo lịch, không tự đổi kỳ trả. MCP trả `planRateNote` khi hai mức khác nhau đến hai chữ số thập phân và lịch còn đối chiếu được.
- Hỏi lại theo tên trùng: hiển thị danh sách, chọn theo số thứ tự, không ghi sổ. Đã kiểm tra API với 12,5% và 21%/năm trên hai khoản cùng tên.

## Đổi lịch trả góp đã hết kỳ
- Khi còn dư gốc nhưng lịch cũ đã hết tháng cuối, hỏi đã trả hết hay có lịch mới. Không dùng lịch hết kỳ để chốt số tiền có thể chi hay lãi còn lại.
- Chỉ đổi khi người dùng yêu cầu và xác nhận. Giữ ID, gốc ban đầu và lịch sử thanh toán. Kỳ đầu mới phải sau các kỳ đã ghi; đối chiếu theo kỳ trả, chỉ dùng tháng giao dịch nếu không có kỳ riêng. Không tự phân bổ tiền trả trước vào lịch cũ.
- Ví dụ gốc 3 triệu; trả kỳ tháng 11 vào 02/12: gốc 1 triệu, lãi 150 nghìn, phí 50 nghìn. Lịch mới 2 kỳ × 1,1 triệu từ 25/12 không phí: tính trên gốc 2 triệu, lãi còn 200 nghìn, không trừ lại 150 nghìn. Số dư đầu tháng 10 triệu, còn 8,8 triệu tiền mặt và có thể chi 7,7 triệu nếu không có nghĩa vụ khác.
- Sau khi ghi thêm 1 triệu gốc và 100 nghìn lãi cho kỳ đầu mới, còn 1,1 triệu theo kế hoạch. Không sửa các kỳ trước mốc đổi lịch nếu làm sai tổng đã đối chiếu.

## Mất phản hồi ghi sổ
- Từ bản vá 34 #102, khi mất kết nối, hết thời gian chờ, lỗi định dạng phản hồi hoặc HTTP 502/503/504, app gửi lại đúng một lần yêu cầu xác nhận hoặc thao tác trên biên nhận. Không gửi lại câu hỏi cho AI. Không gửi lại khi đã đổi phiên, khóa app hoặc sổ xung đột (409).
- Mô phỏng mất phản hồi sau commit cho các đề xuất đã xác nhận: thêm, sửa, xóa và hoàn tác trong `mobile/test/receipt_cards_test.dart`. Đối chiếu PostgreSQL: `TestChatMCPConfirm` và `TestMCPPostgresIntegration/chat_receipt_lifecycle` kiểm tra một thay đổi sổ và một biên nhận khi gửi lại. Nếu cả hai lần đều không rõ kết quả, kiểm tra sổ trước khi nhập lại.

## Nói tiếp cuộc trò chuyện cũ
- Theo giờ Việt Nam, khi gửi tiếp trong cuộc từ ngày trước, máy chủ tạo cuộc mới. Câu hỏi và trả lời mới chỉ thuộc cuộc hôm nay. Với chat thường, cuộc cũ được chọn chiếm một trong 10 bản tóm tắt, ưu tiên hai lượt gần nhất không chứa thông tin bảo mật. Không dùng lệnh cũ để xác nhận hay tự ghi. Phân tích tệp dùng ngữ cảnh tệp riêng.
- Kiểm thử `TestChatOwnerAndDeletion` dùng PostgreSQL tạm và máy chủ mô hình giả: nguồn ngoài 10 cuộc gần nhất, hỏi tiếp, tách ngày, không chuyển ID nguồn tới mô hình, xóa nguồn rồi hỏi lại. Việc xóa nguồn không xóa câu trả lời đã lưu ở cuộc khác.

## Chia hóa đơn
- “Tôi trả cả bữa tối 600k, chia đều với An và Bình, hai bạn chưa trả”: một lần xác nhận, giảm tiền 600k, ghi chi 200k và hai khoản phải thu 200k. Thu lại gốc không tăng thu nhập.
- Nếu chia không đều, tổng các phần phải khớp từng đồng. Không tự làm tròn, không suy đoán người trả hoặc người còn nợ. Tối đa 12 người khác. Tiền mặt/chuyển khoản giảm ví theo tổng hóa đơn. Với thẻ tín dụng đã định danh, tăng dư nợ theo tổng hóa đơn, không động đến tiền mặt. Thu hồi gốc tăng tiền mặt, không tự giảm nợ thẻ.

- Khi sửa phần cá nhân, giữ nguyên số tiền của từng người, đồng bộ ngày và ví. Chỉ xóa cả hóa đơn sau khi hiện tổng và từng khoản phải thu; từ chối nếu đã thu lại tiền, có hoàn tiền hoặc dư nợ thẻ sẽ âm. Gửi lại cùng yêu cầu không xóa thêm.

## Khoản nợ trong chat
- Bảng từng kỳ: hiện tổng lãi và phí riêng. Ưu tiên lãi suất hợp đồng; nếu chưa có, chỉ ước tính bình quân năm khi lịch khớp ngày đến hạn từng tháng từ tháng kế tiếp (chặn ngày cuối tháng), giả định kỳ đầu một tháng. Công thức: 1.200 × tổng lãi / tổng dư gốc đầu các kỳ. Không ghi đè APR. Lịch bất thường vẫn hiện tổng lãi.
- Khi trả một phần theo bảng, chỉ khấu trừ đúng thành phần gốc/lãi/phí, kỳ sớm trước trong cùng tháng. Ví dụ trả 600.000 đ gốc cho kỳ 500.000 gốc + 80.000 lãi + 20.000 phí vẫn còn 100.000 đ lãi và phí.
- Trước khi lưu: tên bên cho vay không lặp lại tên nợ, tách dư nợ và lịch trả. Không suy ra miễn lãi khi chưa có thông tin. Trả linh hoạt không tự đặt hạn. Chỉ trả lãi không hiện thêm một khoản tối thiểu trùng số tiền.
- Sau khi lưu: biên nhận loại debt giữ dư gốc và điều khoản tại thời điểm ghi. Chạm để xem khoản nợ hiện tại theo ID. Mở lại lịch sử không biến đề xuất chưa xác nhận thành biên nhận.
- Shinhan 50 triệu, tối thiểu 2 triệu ngày 25: không suy ra 25 kỳ hoặc 0%/năm. Hỏi mức cố định, số kỳ còn lại, phí hoặc lãi suất hợp đồng. Nếu người dùng nói “lưu trước”, cho phép lưu và tính bổ sung từ thẻ nợ. Khi có đủ dữ liệu, thẻ xem trước hiện %/năm kể cả khi ẩn tiền. Hủy không ghi; mở lại lịch sử thấy đúng trạng thái.
- Xóa giao dịch: hủy, xác nhận, hoàn tác đúng ID.

## MCP
Flutter, ChatGPT, Claude và client MCP tương thích dùng chung domain service. Remote MCP qua HTTPS, OAuth theo client, scope đọc/ghi tách biệt, tenant từ token, không nhận user ID tùy ý. Tool contracts có schema rõ, record ID, revision, request key, receipt, error code; search trước khi sửa/xóa nếu chưa có ID. Retry không ghi trùng. Card payload có version/type/data; client không hỗ trợ UI dùng text ngắn, không giả định mọi client render card giống nhau.

### MCP Apps — chuẩn giao diện ưu tiên
- Dùng MCP Apps (SEP-1865), khai báo UI resource URI dạng ui:// qua metadata của tool; phục vụ HTML resource theo chuẩn MCP Apps, kết nối host qua SDK/bridge chính thức. Kiểm tra phiên bản spec và SDK trước khi triển khai.
- Dùng chung schema receipt/report và design tokens với Flutter; renderer HTML/CSS/JS riêng, responsive, dark/light theme, không phụ thuộc CSS của host. Card chỉ đọc kết quả, không yêu cầu thao tác nút; mọi CRUD qua hội thoại và domain service.
- Chỉ gửi dữ liệu cần hiển thị; không đưa OAuth token hoặc secret vào iframe; CSP tối thiểu, escape nội dung người dùng, không tự gọi mạng ngoài. Tool result có structuredContent và text fallback; không giả định client hỗ trợ extension.
- Pilot: card giao dịch thêm/sửa/xóa, số dư, tổng chi theo danh mục và khoản đến hạn. Kiểm thử ChatGPT và Claude thực tế, kiểm tra resource discovery, sandbox, theme, mobile, lỗi và fallback. Adapter riêng chỉ khi host yêu cầu; không cam kết pixel-perfect giữa các host.
- Tham chiếu triển khai: https://github.com/modelcontextprotocol/ext-apps ; https://developers.openai.com/apps-sdk/ . Renderer v1 nằm trong backend/cmd/server/finance_card.html và được nhúng trong Go. Cần nghiệm thu riêng trên từng host.

### Phạm vi bản thử đầu tiên
- Từ 34 #126, chat online dùng AI để sửa, xóa và hoàn tác, luôn xem trước và xác nhận. API đối chiếu biên nhận cuối cùng với tài khoản, hội thoại hôm nay, ID và phiên bản sổ. Chỉ cung cấp công cụ hoàn tác ngay sau khi xóa một giao dịch khớp biên nhận. AI không nhận khóa xóa. Gửi lại cùng xác nhận không tạo bản sao. Thiếu ngữ cảnh phải tra sổ hoặc hỏi lại.
- Đã thử API thật bằng tài khoản tạm: chi trà sữa 60.000 ₫, sửa 50.000 ₫, xóa rồi khôi phục đúng ID với 50.000 ₫. Phiên bản sổ chỉ tăng sau mỗi xác nhận. Đã xóa tài khoản thử.
- Khi xóa, giao dịch rời danh sách đang hoạt động. Backend giữ bản gốc trong mcp_write_receipts và nhật ký riêng theo người dùng. Lệnh khôi phục lấy bản gốc từ máy chủ. Các lệnh tiếp nối ghi sổ, lịch sử chat và biên nhận trong cùng một giao dịch PostgreSQL.
- MCP gắn card với record_transaction, record_card_purchase, record_transfer, record_refund, correct_transaction, void_financial_record (giao dịch đơn), get_financial_summary, analyze_spending_behavior và list_upcoming_payments. Client cũ tiếp tục đọc JSON trong content[0]. Flutter đọc tổng chi và số dư từ sổ đã tải về máy. Thẻ lịch chi trực tiếp lấy từ backend. Phân cấp danh mục qua tên và đường dẫn trong giao dịch. MCP có `restore_transaction` cho giao dịch đơn; chưa quản lý ID danh mục tùy chỉnh.
- Qua MCP, `correct_transaction`, `void_financial_record`, `remove_duplicate_debt` và `manage_savings_goal(operation=delete)` yêu cầu xem trước: gửi `confirmed=false`, hiện `preview` và chờ người dùng đồng ý. Gửi lại cùng đối số và requestKey, đổi thành `confirmed=true`, bổ sung `previewRevision` và `previewToken` từ máy chủ. Đổi đích, nội dung hoặc phiên bản sổ phải xem và xác nhận lại. Không áp dụng quy trình MCP này cho nút xác nhận trong app, nơi đề xuất đã được ký.
- Khi sửa qua AI hoặc MCP, so sánh danh mục, ngày, số tiền và ví trước/sau. Hóa đơn chia giữ phần của người khác. Đổi danh mục khoản chi gốc cập nhật cả các lần hoàn liên kết, giữ số tiền từng lần và hiển thị chi ròng. Với giao dịch thẻ, hiện dư nợ sau sửa. Không ghi thay đổi khi mới xem trước.
- Khi người dùng yêu cầu hoàn tác, truyền `transactionId` bằng `recordId` của lần xóa, `deletionKey` bằng `requestKey` của lần xóa, `confirmed=true` và một `requestKey` mới (giữ nguyên khi thử lại). Chỉ khôi phục bản gốc từ biên nhận cùng chủ sổ, đúng phiên bản hiện tại và có quyền ghi. Không tạo lại giao dịch bằng tay nếu không xác định được lần xóa.
- Chạy kiểm tra giao diện với Playwright đã cài bằng `node scripts/finance-card.check.mjs`. Kiểm tra vòng đời dữ liệu với PostgreSQL cô lập bằng `MCP_TEST_LOCAL_POSTGRES=1 go test ./backend/cmd/server` và kiểm thử ứng dụng bằng `flutter test` trong mobile.

## Gate
Test thêm/sửa/xóa/undo bằng tiếng Việt nhiều lượt; hai giao dịch trùng tên; retry; mất mạng; quyền chỉ đọc; xuyên tenant; số dư sau sửa/xóa; lỗi tool; card mobile; kiểm thử thực tế từng MCP client. Chưa xác nhận tương thích hoặc hiệu năng. Triển khai từng PR, không đổi schema phá hủy hay deploy trước regression.
## Trả lời nhắc nợ và khai số dư

- API 19/12/2026, `5a33704`: thử AI thật với Shinhan đến hạn 2 triệu. Trả một phần 800 nghìn không lãi/phí: hỏi ngày chuyển. Không nhớ: gợi ý kiểm tra sao kê. Chưa trả: đề nghị đặt nhắc. Chỉ nói “2tr”: hỏi thực trả hay dự kiến. Chuyển chủ đề hỏi chi hôm nay: tra chi tiêu. Cả năm lượt giữ nguyên phiên bản sổ. Lịch bị xóa hoặc trùng tên, ngày và số tiền phải đối chiếu lại.
- API `b750fae`: thử AI thật sau khi ghi chi trà sữa 60 nghìn. Khai tổng các ví và ngân hàng còn 500 nghìn bằng câu tự do: đề xuất số dư đầu ngày 560 nghìn, chưa ghi. Gửi cùng xác nhận hai lần chỉ tăng một phiên bản. Hỏi lại số dư được 500 nghìn. Đã xóa tài khoản thử.

## Hạn mức chi thực tế

- “Nhắc tôi khi chi ăn uống quá 150k mỗi ngày”, “Xem hạn mức chi tiêu”, “Tắt nhắc ăn uống mỗi ngày”. Tối đa 12 hạn mức mỗi tài khoản. Nhắc trong ứng dụng khi ghi vượt, không gửi push. Đúng bằng hạn mức chưa cảnh báo; sửa giảm rồi vượt lại không nhắc lần hai trong kỳ.
- “Tuần này tôi đã chi bao nhiêu cho ăn uống?” gồm cả cà phê, trà sữa, ăn trưa…; hỏi “cà phê” chỉ tính danh mục đó. Không suy từ ghi chú. Tuần bắt đầu thứ hai, ngày theo giờ Việt Nam. “Tuần trước” tính từ thứ hai đến hết chủ nhật liền trước. Câu hỏi nối tiếp dùng các lượt đã lưu trong ngày, kể cả khi máy chỉ gửi câu mới. Nếu câu trả lời ngắn có thể thay đổi số dư khác nhau giữa máy và lịch sử, hỏi lại số tiền trước khi ghi.
- MCP `query_spending` chỉ đọc, nhận `period` (day, yesterday, week, last_week, month, last_month) và `category` tùy chọn. Thử trên hai tài khoản độc lập bằng `MCP_TEST_LOCAL_POSTGRES=1 go test ./...` từ backend.

## Tính lãi trả góp

- Hỏi thử qua chat hoặc MCP `estimate_installment_interest` không thay đổi sổ. Dư gốc hiện tại khác tiền vay ban đầu; ngày đến hạn không phải số kỳ. Không suy mức trả cố định từ mức tối thiểu.
- 19/12/2026, kiểm thử AI trực tiếp bằng tài khoản tạm: chat gọi công cụ tính lãi ba lượt. Shinhan 50 triệu, 20 kỳ × 2 triệu không phí: báo không khớp. “Nhầm, 30 kỳ”: 14,63%/năm. Kỳ cuối 1 triệu, đã gồm phí 50 nghìn mỗi kỳ: 11,30%/năm, lãi 7,5 triệu, phí 1,5 triệu. Revision không đổi. Đặt và xem lại nhắc Ăn uống 150 nghìn/ngày bằng spending_alert. Đã xóa tài khoản thử.
- Tổng trả còn lại = (số kỳ còn lại − 1) × số tiền cố định + kỳ cuối. Lãi còn lại = tổng trả − dư gốc − tổng phí/bảo hiểm nằm trong các kỳ đó. Không quy đổi thành APR, không ghi lãi thành giao dịch, không tự phân bổ gốc/lãi từng kỳ.
- Gốc 50 triệu, mỗi kỳ 2 triệu, còn 30 kỳ bằng nhau không phí: tổng 60 triệu, lãi 10 triệu. Nếu kỳ cuối 1,5 triệu và tổng phí 500 nghìn thì tổng 59,5 triệu, lãi 9 triệu. Thiếu phí chỉ báo phần chênh và hỏi. Không chấp nhận số kỳ phân số, chênh âm hoặc miễn lãi mâu thuẫn với tổng trả.
- Đề xuất thêm nợ hiển thị ước tính trước khi lưu. “Lưu trước” bỏ phần tính khi thiếu thông tin. Biên nhận là ảnh chụp tại thời điểm ghi, không tự coi số kỳ còn lại là lịch trả nợ chi tiết.
- Giao dịch sổ và biên nhận trong chat cùng commit. Thử từ backend: `REMINDER_TEST_LOCAL_POSTGRES=1 MCP_TEST_LOCAL_POSTGRES=1 go test ./...`. TestChatMCPConfirm chặn cập nhật lịch sử, kiểm tra rollback rồi gửi lại hai lần, chỉ ghi một khoản.

### Tra khoản phải thu

- “Ai còn nợ mình?” liệt kê các khoản còn gốc, gồm cả phần chia hóa đơn chưa hoàn lại. “An còn nợ tôi bao nhiêu?” cộng các khoản cùng tên chính xác, tách theo ngày, hiện gốc đã thu và lãi riêng. Tối đa 12 dòng, tổng tính đủ các khoản. Không dùng tên trùng để tự chọn khoản khi ghi. “Tú trả tôi 1 triệu gốc và 50k lãi” cho chọn tối đa 10 khoản theo ngày, gốc ban đầu, số còn lại, lãi đã thu và loại (cho vay hoặc chia hóa đơn). “Khoản 2” chỉ có hiệu lực với danh sách vừa hiển thị. Không tách khoản thu thành giao dịch thu thứ hai. Nếu trùng thông tin hoặc sổ đã thay đổi, yêu cầu chọn lại trong Cho vay.
- `list_financial_records(kind=receivable)`: `principalRemaining`, `principalReceived`, `interestReceived` tính đến `asOf`. Tổng quan tháng tính từ ngày 1 đến hôm nay theo giờ Việt Nam, không cộng giao dịch trong tương lai. Ngày hẹn không phải ngày thu tiền.

### Kiểm tra lần trả nợ

- Chat và MCP `record_debt_payment`: truyền `totalPaid` khi biết tổng. “Đã trả 2 triệu, lãi 550 nghìn, phí 50 nghìn” giảm gốc 1,4 triệu. Với dư gốc 50 triệu, lãi hợp đồng 12,5%/năm, bản xem trước phải hiện 48,6 triệu và 12,5%/năm. Không dùng lãi ước tính để phân bổ số đã trả, không thêm giao dịch chi.
- Tổng chưa tách thì hỏi phần lãi và phí; không biết không có nghĩa là 0. Khoản cá nhân linh hoạt đã xác nhận không tính lãi thì trừ gốc sau phí được nêu. Nếu nhập đủ ba phần, tổng phải khớp. Xác nhận lại cùng đề xuất không ghi thêm lần hai.

- Ngày thực trả từ ngày bắt đầu khoản vay đến hôm nay (giờ Việt Nam). Kỳ trả có thể khác tháng giao dịch. Khoản miễn lãi vẫn cho phép trả gốc và phí riêng.
- Đồng bộ thay đổi trái quy tắc phải trả HTTP 400, không đổi revision, dư gốc hay lịch sử. Giữ được giao dịch cũ khi sửa ghi chú hoặc đổi điều khoản hiện tại.

### Lãi suất năm

- Ưu tiên lãi suất hợp đồng do người dùng cung cấp. “Lãi suất khoản Shinhan theo hợp đồng là 12,5%/năm” cập nhật đúng ID sau xác nhận, không tạo nợ mới. Trùng tên: chọn từ danh sách sửa lãi suất, xem mức cũ và mới trước khi xác nhận. Sau khi nhập sai số thứ tự có thể chọn lại. Lựa chọn xem, trả nợ và sửa lãi không thay thế nhau. Miễn lãi và chưa biết lãi suất là hai trạng thái khác nhau. Nếu lịch trả cố định còn lãi, đổi thành 0% bị chặn cả trên app và MCP, giữ nguyên lịch để đối chiếu.
- Với trả góp cố định theo tháng, ước tính lãi suất danh nghĩa năm bằng 12 lần lãi suất tháng sao cho giá trị hiện tại của các kỳ trả bằng dư gốc lúc lập kế hoạch. Giả định kỳ đầu sau một tháng và phí phân bổ theo số tiền từng kỳ. Không phải lãi suất hiệu dụng năm. 50 triệu, 30 kỳ 2 triệu, không phí: ≈ 14,63%/năm. Nếu chưa rõ phí, chỉ hiển thị tỷ lệ chi phí gồm lãi và phí, hỏi tiếp trước khi ghi. Mức tối thiểu và ngày trả không đủ suy ra lãi suất.
- Hỏi lãi suất khoản trả góp chỉ có dư gốc và mức tối thiểu. Trả lời lần lượt “30 kỳ”, “2 triệu/tháng”, “không phí”. Với dư gốc 50 triệu, Cú hỏi số tiền cố định sau tin đầu, báo chi phí gồm lãi và phí sau tin thứ hai, rồi báo lãi 10 triệu và ≈ 14,63%/năm. Không ghi sổ. Chỉ nối các câu trả lời liên tiếp khi đối chiếu được đúng câu hỏi và dư gốc trong sổ. Nếu bổ sung “kỳ cuối trả 1 triệu”, sau đó trả lời “1 triệu” khi Cú hỏi tổng phí, tổng trả là 59 triệu, lãi 8 triệu, ≈ 12,02%/năm. Không dùng phí mỗi tháng làm tổng phí. Kiểm thử: `go test ./cmd/server -run TestQuoteFollowUp`.
- Khi Cú hỏi tổng phí, “không có” nghĩa là không phí. “50k/tháng” cần hỏi đã gồm hay trả thêm. Ví dụ dư gốc 50 triệu, 29 kỳ 2 triệu và kỳ cuối 1 triệu, phí 50.000 mỗi kỳ kể cả kỳ cuối: đã gồm thì tổng trả 59 triệu, lãi 7,5 triệu (≈ 11,30%/năm); trả thêm thì tổng trả 60,5 triệu, lãi 9 triệu (≈ 13,45%/năm). Chỉ tính thử, không ghi sổ.
- Khi được yêu cầu lưu qua record_debt hoặc update_debt: dùng includedPeriodicFee cho phí cố định từng kỳ, thay cho includedFees. Tiền kỳ thường và kỳ cuối lưu theo tổng phải trả gồm phí. Ví dụ trả thêm 50.000 thì lưu 2.050.000 và 1.050.000. Kiểm tra %/năm trước lưu, khi đọc lại và sau khôi phục. Lịch cũ chỉ có tổng phí tiếp tục phân bổ theo tỷ lệ.
- Lưu số tháng, số tiền kỳ cuối và tổng phí trong fixedPlan. Tính lại tỷ lệ từ điều kiện gốc khi tải. Khoản đã lưu thiếu dữ kiện không suy lãi suất từ mức tối thiểu. Lãi theo kế hoạch còn lại trừ đúng lãi đã trả, không trừ gốc/phí; đối chiếu lại khi tổng lãi hoặc phí vượt kế hoạch.

- “Shinhan còn bao nhiêu tiền lãi?”: hiện %/năm, dư gốc, lãi và phí đã trả, còn lại và tổng theo lịch, không phải giá tất toán sớm. Ví dụ trên đã trả 1,4 triệu gốc và 600 nghìn lãi: còn 48,6 triệu gốc + 9,4 triệu lãi = 58 triệu, vẫn ≈ 14,63%/năm. Trùng tên: liệt kê ngày bắt đầu, gốc ban đầu, dư gốc và %/năm. Nhắn “khoản 2” để xem, không ghi sổ. Khi trả nợ, chỉ chọn trong danh sách khoản còn dư vừa hiển thị; nếu không phân biệt được, mở lịch sử trong mục Nợ. Nếu thiếu lãi/phí, giữ tên và số thứ tự trên ô chat, gửi tiếp đúng ID và phiên bản sổ lúc chọn. Hủy thì bỏ lựa chọn; sổ thay đổi thì yêu cầu kiểm tra lại.
- `list_financial_records(kind=debt)`: `annualRateLabel`, `interestPaid`, `feesPaid`, `plannedInterestRemaining`, `plannedFeesRemaining`, `plannedTotalRemaining`. Thiếu trường kế hoạch không có nghĩa là bằng 0.

### Đối chiếu bảng giao dịch VND

- Chọn một CSV, TSV hoặc XLSX một trang, tiêu đề trên dòng đầu. Bấm **Đối chiếu** hoặc hỏi “Đối chiếu sao kê với sổ”. Máy chủ so trực tiếp phần chữ đã chọn, không gọi mô hình, không ghi giao dịch. Lịch sử chỉ lưu câu hỏi và kết quả, không chép mô tả từng dòng.
- Excel nhiều trang tính hoặc bảng dài: chọn một phần, kiểm tra tên trang, dòng đầu và tiêu đề. Không tách ô CSV nhiều dòng. Khi chọn phần 2, hai nút “Đối chiếu” và “Ghi mới” vẫn hoạt động; chỉ gửi tiêu đề và dữ liệu phần được chọn. Thử file sai dấu ngoặc kép, dòng vượt giới hạn, tên tệp riêng tư.
- Dùng Ngày + Ghi nợ/Ghi có hoặc Ngày + Loại (thu/chi) + Số tiền. Ngày ISO hoặc ngày/tháng/năm. Excel đọc ô ngày theo hệ 1900 hoặc 1904. Không coi số dương không dấu, không có chiều là tiền vào.
- Nếu Loại là thu/chi nhưng ngược với Ghi nợ/Ghi có, yêu cầu kiểm tra dòng. Khi nhập bảng nhận dạng được, dữ liệu bảng chuyển cho mô hình chỉ gồm số dòng, ngày ISO, thu/chi, số nguyên VND và nội dung từ các cột mô tả, danh mục hoặc đơn vị bán hàng đã nhận biết. Bỏ cột tài khoản, số dư và mã tham chiếu ngay cả khi không có mã giao dịch. Thông tin gõ trong mô tả vẫn có thể được gửi. Không áp dụng cho yêu cầu phân tích tài liệu tự do.
- Khớp sơ bộ theo ngày, chiều, số tiền trên tất cả ví. Nhiều dòng cùng khóa ở một bên thì cần phân biệt. Không kết luận khớp ngân hàng, không trừ tiền hai lần cho gốc/lãi/phí của cùng lần trả. Không dùng sao kê thẻ tín dụng như sao kê tiền mặt.
- **Ghi mới**: máy chủ nhận bảng, chỉ gửi dòng mới đủ rõ cho AI. Bỏ qua dòng đã có, liệt kê số dòng cần kiểm tra (mã trùng, đã sửa/xóa, có thể trùng, sai dữ liệu hoặc ngày tương lai). Đánh số sau tiêu đề. Gửi lại cùng bảng không ghi trùng.
- Khi yêu cầu ghi toàn bộ bảng đã đọc được, đề xuất phải khớp đủ ngày, chiều và số tiền, không được bỏ dòng hay ghi trùng. Thử sai chiều, sai số tiền, lặp một dòng và trùng giao dịch đã ghi: không tạo đề xuất. Giới hạn ghi 12 dòng/lần. Với “Ghi mới”, kiểm tra mã trùng và dòng mơ hồ trên toàn bảng trước khi chọn 12 dòng đủ rõ đầu tiên. Nếu còn dòng mới, báo số lượng để gửi lại cùng tệp và chọn “Ghi mới”; không cần chia tệp thủ công. Không tự ghi một phần khi người dùng yêu cầu ghi toàn bộ. Đối chiếu chỉ xét các dòng tệp đã gửi, không suy ra các dòng sổ ngoài phạm vi tệp.

- Giữ dòng chuyển nội bộ, hoàn tiền, trả thẻ, khoản vay, dòng tổng và giao dịch chưa thành công để đối chiếu. Khi nhận diện được qua nội dung, không ghi thành thu/chi thông thường: yêu cầu ghi cả bảng thì dừng, “Ghi mới” thì liệt kê dòng và lý do cần kiểm tra. Không suy đoán hai giao dịch cùng số tiền là chuyển nội bộ.

#### Mã tham chiếu sao kê (migration 022)

- Nếu có cột Trạng thái giao dịch / Status, chỉ nhập khi xác định đã hoàn tất. Trạng thái trống, chờ duyệt, bị hủy hoặc chưa nhận diện: báo kiểm tra ngân hàng. Khi chọn “Ghi mới”, gom số dòng theo lý do, đếm từ 1 sau tiêu đề trong phần đang chọn. Không đưa mã giao dịch vào lời nhắc.
- Khi nhập bảng, nhận cột Mã giao dịch, Mã GD, Mã tham chiếu, Số tham chiếu, Transaction ID hoặc Reference. Chuẩn hóa chữ hoa, giữ số 0 đầu, hỗ trợ 6–100 ký tự chữ/số ASCII và dấu chấm, gạch ngang, gạch dưới, gạch chéo. Mã trống hoặc không hợp lệ dùng kiểm tra sơ bộ. Nên định dạng mã Excel là văn bản.
- Cột mã hợp lệ được thay bằng số dòng trước khi gửi phân loại. Không gửi mã gốc trong action; dấu băm gắn với chủ sổ và ID giao dịch, lưu cùng giao dịch PostgreSQL. Khi trùng ngày, chiều và tiền, chỉ tách các dòng có mã khác nhau và xác định được dòng nguồn. Nếu đã có dòng sổ chưa gắn mã có thể khớp thì dừng.
- Mã duy nhất trong phạm vi một chủ sổ. Nếu hai ngân hàng dùng cùng mã, Cú yêu cầu kiểm tra thay vì ghi lần nữa. Không xác thực với hệ thống ngân hàng. Đổi ngày, số tiền hoặc xóa bản ghi không giải phóng mã; không tự phục hồi khoản đã xóa. Xóa tài khoản xóa liên kết. Các khoản trước migration không tự được gắn mã.

- Thẻ nợ miễn lãi hiển thị 0%/năm. Biên nhận cũ thiếu tỷ lệ có thể bổ sung lãi suất hiện tại từ đúng ID khoản vay, giữ nguyên nội dung lịch sử.
- Từ 12h đến trước 22h giờ Việt Nam, nhắc tiết kiệm tối đa một lần/ngày trong hạn mức 3 lần hỏi. So tổng còn thiếu trong 7 ngày tới với số có thể chi hiện tại; không tính dự thu. Chỉ hiện khi đúng tài khoản, phiên bản sổ và ngày, không chen vào bản nháp hoặc tự góp tiền.

- Tên đơn “Đồ uống” gộp mọi nơi. “Ăn ngoài > Đồ uống” lọc đúng nhánh, kể cả “Ăn ngoài > Ca cao”, không cộng đồ uống ở nhà hoặc thiếu nơi dùng. Dùng cùng cách lọc cho ngân sách, nhắc vượt hạn mức, chat và MCP query_spending. “Tháng này ca cao ở quán bao nhiêu?” rồi “Còn ở nhà?” giữ món và kỳ, chỉ đổi nơi. Không áp dụng câu hỏi tiếp cho lệnh thay đổi hạn mức.

### Tiền viết tắt và ngữ cảnh số dư

- `go test ./cmd/server -run TestVietnameseChat -v` trong backend kiểm tra 104 câu/đoạn hội thoại ở lớp quy tắc xác định. `ignore` nghĩa là không nhận lệnh ở lớp này, không phải dự đoán mô hình. Không dùng tỷ lệ qua kiểm thử làm chỉ số độ chính xác LLM.
- “Số dư 500k”, “Tôi còn 8tr05”, “Cập nhật số dư 1,25 tỷ” lưu tổng hiện tại, không thêm thu nhập. Chỉ dùng câu trả lời rút gọn cho đúng lời hỏi số dư. Mốc cũ kiểm tra revision. Khi thay đổi số dư đầu ngày, trừ biến động thực tế trong ngày.
- “Sửa thành 1,5 triệu”, “đổi thành 50.000 ₫” chỉ tác động biên nhận gần nhất trong đúng cuộc trò chuyện, đúng revision. Từ chối số có hai cách hiểu như 1,000tr. Ngoại tệ được nhận diện trong tin nhắn hay tệp nhập sẽ chặn đề xuất ghi trực tiếp bằng VND. Chưa quy đổi tự động.

- Mô hình thật, tài khoản thử và PostgreSQL tạm: trong backend có cấu hình AI, chạy `REMINDER_TEST_LOCAL_POSTGRES=1 STEWARD_LIVE_AI=1 go test ./cmd/server -run '^TestLiveSteward$' -v -count=1`. Ca ảnh cần STEWARD_TEST_RECEIPT là đường dẫn ảnh mẫu 87.600 ₫. expectedAction chỉ so tên thao tác (rỗng khi không ghi); asked đếm câu có dấu hỏi; category so nhánh chuẩn hóa trên ba ca có nhãn; p95 từ lúc bắt đầu xử lý tới khi kết thúc phản hồi, không tính bước xác nhận. Bài thử yêu cầu thêm usage ở cuối stream Chat Completions và đo cả thời gian nhận phần này. calls gồm mọi lần gọi (cả khi tra cứu rồi hỏi tiếp), measured là số lần có usage hợp lệ. input đã gồm cached; output gồm token đầu ra do nhà cung cấp báo. Nếu có đơn giá, đặt STEWARD_USD_PER_MILLION theo thứ tự USD/triệu token đầu vào không cache,đầu vào cache,đầu ra (ba số cách nhau bằng dấu phẩy, dấu chấm thập phân). Chi phí ước tính mỗi lượt = ((input − cached) × giá đầu vào + cached × giá cache + output × giá đầu ra) / 1.000.000 / số lượt. Thiếu đơn giá hoặc thiếu usage một lần gọi thì không công bố chi phí. Không gồm các loại phí khác. Khi lọc ca, giữ cả chuỗi tạo dữ liệu trước ca phụ thuộc.

### Đo AI trên dữ liệu thử · 19/12/2026

19/12/2026 · API staging `dd365df`: gửi riêng từng tin cùng conversationId, không gửi lại lịch sử: “Vay 50tr 30 tháng mỗi tháng 2tr lãi bao nhiêu?” → “Kỳ cuối trả 1 triệu” → “phí 50k/tháng” → “đã gồm”. Kết quả: 59 triệu tổng trả, 1,5 triệu phí, 7,5 triệu lãi, 11,30%/năm trên dư nợ giảm dần. Không có thao tác ghi, revision không đổi. Đã xóa tài khoản mẫu, token trả 401.

Chạy TestLiveSteward với bộ lọc `-run '^TestLiveSteward$/(minimum|installment|batch)$'`. Ba lượt: hỏi lại khi thiếu kỳ trả góp, đề xuất Shinhan 30 kỳ, ghi ba khoản cùng lúc. Cả ba đúng loại thao tác, một câu hỏi lại, p95 9,86 giây (chỉ 3 mẫu, chính là giá trị lớn nhất). 3/3 lần gọi có usage: 42.962 token vào, trong đó 17.664 cache, 199 token ra. Chưa có đơn giá của dịch vụ đang dùng. Không suy rộng thành độ chính xác hay chi phí của toàn bộ chat.

### Tra giao dịch lịch sử

TestFullTransactionSearch: tài khoản có hai khoản đồ uống cùng ngày đứng trước 110 dòng taxi và một lần hoàn sau đó. Kiểm tra lọc không dấu, ví, ngày, số tiền, phân trang không lặp, tổng chi ròng và tiền đã hoàn ngoài khoảng, bí mật ghi chú và ID chưa xem. TestMCPPostgresIntegration: tìm hóa đơn bằng tổng sau sửa phần cá nhân, kiểm tra tài khoản khác không thấy và quyền đọc cơ bản không truy cập được. Truy vấn chạy trên snapshot JSONB đã tải, chưa phải chỉ mục tìm kiếm riêng.

## Nhập thông báo ngân hàng

- Chat › Thêm vào trò chuyện › Dán email ngân hàng: dán một thông báo VND có ngày, số tiền có dấu hoặc ghi nợ/ghi có. Không truy cập hộp thư. Mục đích do người dùng nhập, không lấy lệnh hoặc nội dung chuyển khoản từ thư.
- Chọn tệp › .eml (tối đa 1 MB) mở cùng màn xem trước. Chỉ đọc một phần văn bản UTF-8, hỗ trợ Base64, quoted-printable và thư nhiều phần. Không kết nối hộp thư, tải tài nguyên HTML, gửi thư gốc, tên tệp hoặc tệp đính kèm. Nếu chỉ có HTML, dán phần chữ của thông báo.
- Kiểm tra ngày, chiều tiền, số tiền, mã đối chiếu nếu có trước khi gửi. Không gửi thư gốc, số dư hoặc trường tài khoản. Máy chủ loại mã khỏi dữ liệu đưa cho AI, đối chiếu theo tài khoản như CSV/Excel. Biên nhận ghi nguồn email.
- Nhập lại qua sao kê phải bỏ qua mã đã ghi. Thiếu mã thì chặn khoản có khả năng trùng theo ngày và dòng tiền. Với hóa đơn chia, so tổng đã thanh toán, giữ tiền hoàn trả thành khoản riêng. Không hỗ trợ nhập hàng loạt bằng email.

## Ngân sách theo nhóm

- Chat “Xem ngân sách tháng này”, “Ngân sách ăn uống còn bao nhiêu?” hoặc MCP `query_spending(period=month, view=budgets, category=...)`. Bỏ category để xem tối đa 10 nhóm có số còn lại thấp nhất. Xem mọi ngân sách trong app.
- Mỗi dòng là hạn mức trừ chi ròng từ đầu tháng đến hôm nay (giờ Việt Nam), âm là vượt. Không cộng dồn các nhóm chồng lấn. Ngân sách độc lập với nhắc chi tiêu và số tiền thực có thể dùng.
- `set_budget` dùng lại tên tương đương, giữ tên gốc. Nếu sổ cũ có nhiều tên tương đương, sửa từng nhóm trên app. Xóa hạn mức cần xác nhận, không xóa giao dịch.

## Danh mục thu chi

- Trong cài đặt chọn Danh mục thu chi hoặc nhắn “Đổi tên danh mục chi Quà thành Quà tặng”, “Gộp danh mục thu Thưởng vào Lương”, “Lưu trữ danh mục chi Hoa”, “Khôi phục danh mục chi Hoa”. Phạm vi: đúng loại thu/chi và nhãn tương đương hoặc đường dẫn đầy đủ; không đổi đệ quy nhóm con. Hoàn tiền theo nhóm chi gốc.
- Chat ký đề xuất theo phiên và revision. MCP `manage_category` cần quyền ghi: gọi confirmed=false, hiển thị preview, sau khi người dùng xác nhận mới gửi lại với cùng requestKey, previewRevision, previewToken và confirmed=true. Sổ đã thay đổi thì xem trước lại. Không ghi khi xung đột hạn mức hoặc còn nhắc riêng cho nhóm nguồn cần đổi.
- Mã nhóm trong preferences.categories cấp khi bắt đầu quản lý, giữ khi đổi tên; nhóm đã gộp lưu mergedInto. Giao dịch giữ ID, ngày, số tiền; lưu trữ chặn ghi mới nhưng vẫn cho hoàn khoản cũ. Nhật ký category_change và chỉ mục chi đồng bộ trong cùng giao dịch.

## Ngoại tệ và giá tham khảo

- “Ghi chi ăn trưa 25 USD”, “Thực trừ 650k”: giữ 25 USD dưới dạng chuỗi thập phân và mã gốc. Chỉ 650.000 VND đi vào số dư, ngân sách và báo cáo. MCP record_transaction và record_card_purchase nhận originalAmount, originalCurrency cùng amount thực tế bằng VND. Tỷ lệ thực tế suy ra từ số đã thanh toán, không phải giá niêm yết.
- “Tính thử 0,0005 BTC giá 2 tỷ” hoặc MCP value_asset(code, quantity, vndPerUnit) với chuỗi thập phân dấu chấm: giá do người dùng nhập, thời điểm tính theo giờ Việt Nam. Không dùng giá ước tính để ghi sổ. Chưa theo dõi vị thế hoặc lấy giá thị trường tự động.
- Chứng từ tự quét có dấu hiệu lẫn đơn vị không dùng số dư VND thay cho giao dịch. Xác nhận riêng từng khoản bằng chat.

## Đối chiếu ảnh đã nhập với tin nhắn

Chạy `node scripts/cu-chat.mjs https://api-quan-gia.codelocal.cloud photo` với tài khoản tạm. Sau khi nhập 10 khoản từ dữ liệu giả, kiểm tra đủ 10 thẻ. Khi một khoản chi cùng ngày và số tiền với giao dịch có mã photo- được đề xuất trong chat, Cú hỏi lại, chưa ghi cả lô. Nếu đây là lần mua khác, người dùng nhắn lại bắt đầu bằng “Khoản mới, ” hoặc “Các khoản mới, ” cho cả lô. Việc gửi lại cùng xác nhận không tạo thêm dòng.

## Ghi nhiều khoản qua MCP

`record_transactions` cần OAuth finance:write. Chỉ dùng cho 2–12 khoản thu chi VND thực tế đã rõ nội dung. Mỗi phần tử items cần type, amount, category, date (YYYY-MM-DD); wallet và note tùy chọn. Với chi tiêu, chỉ gắn need (essential/flexible) hoặc trigger (planned/impulse/promotion/emotion/social) khi người dùng nói rõ cho từng khoản. Chat không nhận note từ mô hình; tệp không được tự gắn nhãn. Ca explicitLabels kiểm tra trực tiếp sổ và số liệu tư vấn sau ghi. Giữ nguyên đường dẫn nhóm và từng giao dịch, kể cả cùng số tiền. Không dùng cho chuyển nội bộ, hoàn tiền, mua bằng thẻ tín dụng hay dự chi. Mỗi lô một requestKey. Một dòng sai thì không ghi lô; gửi lại đúng khóa và nội dung trả biên nhận cũ. Tài khoản đăng nhập thường chỉ đọc MCP: ledgerReads kiểm tra công bố công cụ, kiểm thử PostgreSQL dùng OAuth riêng để ghi và đối soát.

Đối chiếu ảnh đang chờ: `duplicatePhotoReads` kiểm tra thu và chi trùng ngày, số tiền. Cú nêu số giao dịch thu chi khớp và tối đa ba ví dụ theo loại, danh mục, không đưa ghi chú. Chi chung tính cả phần ứng hộ. Các biến động khác như chuyển ví vẫn cảnh báo, không tính hai dòng chuyển ví thành hai giao dịch thu chi. Chỉ đối chiếu, không tự kết luận trùng.

`TestPhotoGrossAndParts`: đối chiếu tiền VND trong câu trả lời với ảnh đang chờ. Chuyển ví: phí thêm phải xuất hiện trong lời nhắn và khớp đề xuất; nếu đã gồm phí thì hỏi lại. Chi chung: kiểm tra tổng và số tiền từng phần, không coi số người là tiền. Không dùng số tiền ảnh VND để ghi lời nhắn có ngoại tệ.

### Xem trước số dư khi sửa và xóa

Chat và MCP dùng cùng phép tính với sổ. Sửa chi tiền mặt 85.000đ thành 65.000đ làm số dư tăng 20.000đ. Dời khoản đó về trước ngày chốt số dư làm số dư tăng 85.000đ. Xóa tiền hoàn trong kỳ làm số dư giảm. Không suy ra số dư khi thiếu mốc đầu kỳ; giao dịch thẻ đối chiếu dư nợ thẻ riêng. Kiểm tra `TestTransactionCashPreview`. Chỉ xem trước, vẫn cần xác nhận.

Ngày 21/12/2026, PostgreSQL cục bộ và API thử nghiệm: 87/87 hội thoại tra sổ, 254 lượt, 113 lần mở lại, đã xóa 87 tài khoản tạm. Không gọi mô hình hay kiểm tra giao diện host MCP trong phép đo này.

### Giao dịch khó phân biệt trong chat

Khi AI tự chọn một giao dịch để sửa, xóa hoặc ghi hoàn tiền nhưng có nhiều dòng cùng loại, ngày, số tiền và danh mục (không phân biệt hoa thường), API trả `transaction_choice`, không cấp đề xuất ghi. Không gộp dòng hoàn vào giao dịch gốc. Biên nhận cuối đã xác minh và lời yêu cầu rõ về khoản vừa ghi, hoặc giao dịch tự chọn trên máy, vẫn dùng đúng ID. App lấy danh sách từ sổ cùng phiên bản, hiển thị nguồn tiền và ghi chú tại máy, khóa lựa chọn cũ. Bấm chọn chưa ghi dữ liệu; xóa vẫn yêu cầu xác nhận. Kiểm tra `TestFullTransactionSearch` và `mobile/test/chat_ui_test.dart`.

Trong cùng hội thoại, có thể trả lời “2” hoặc “khoản thứ hai” cho danh sách vừa hỏi. Văn bản liệt kê tối đa 10 nguồn tiền theo thứ tự sổ, không đưa ghi chú hay ID vào tin. Đối chiếu phiên bản sổ trước khi chọn. Sai số thứ tự thì hiện lại lựa chọn. Chọn một khoản để xóa chỉ trả bản xem trước, không phải đồng ý xóa. Sửa và hoàn tiền khóa vào ID đã chọn; số thứ tự không dùng làm số tiền. Kiểm tra `TestChatMCPConfirm/select_duplicate`.
