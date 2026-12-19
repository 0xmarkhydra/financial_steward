# Quản gia tài chính — BA/Architecture v1 (18/12/2026)

## 1. Tầm nhìn và phạm vi
AI-native personal finance steward: một màn chat (text/voice, ảnh chứng từ khi cần), agent ghi nhận, truy vấn, giải thích và chủ động nhắc; không bắt người dùng thao tác dashboard, chọn danh mục hay nhập form. Bảng, biểu đồ, danh sách chỉ xuất hiện trong chat khi cần trả lời; thiết lập quyền, bảo mật, xuất dữ liệu vẫn có lối truy cập rõ ràng. Không tự chuyển tiền thật. Số liệu phải lấy từ backend, không phải trí nhớ LLM.

## 2. Audit hiện trạng (đã đọc mã, chưa benchmark)
- backend/cmd/server/migrations/001_init.sql: financial_states có một JSONB/user, revision; main.go:629 và mcp_write.go:989 cập nhật toàn khối; mcp.go:114 đọc toàn khối. Rủi ro write amplification, tranh chấp cùng user, truy vấn phân trang và thống kê khi lịch sử lớn; chưa kết luận chậm thực tế.
- migrations/002_journal.sql: financial_journal lưu event_type, action, record_id, title, amount, revision; index user_id/id. Nhật ký này chưa thể hiện các posting cân bằng của sổ cái.
- internal/finance/validate.go:50: Transaction có amount float64, category string, date, note, need, trigger; Budget cũng dùng category string. Chưa có account/currency/category ID trong struct giao dịch này. Debt, Payment, Rollover, PhuongGroup/Entry đã có mô hình riêng; không làm mất nghiệp vụ cũ.
- ai_tools.go: đã có tool MCP dùng chung, ghi giao dịch, cho vay, ngân sách, kế hoạch tiền, các hành động nợ/phường, batch 2–12 giao dịch, đề xuất ký HMAC theo user/session, hạn dùng, revision và xác nhận server; không xây lại từ đầu. Cần đánh giá độ chính xác, phạm vi tìm kiếm, context dài, chi phí, latency và khả năng xử lý mơ hồ; chưa xác minh các hạn chế này bằng test.
- Video đối thủ được nhắc trong cuộc trao đổi nhưng chưa có file video để xem trong phiên này; không tuyên bố đã đối chiếu từng màn hình.
- Chưa chạy test, chưa sửa logic hoặc deploy.

## 3. Taxonomy nghiệp vụ
Tách loại sự kiện kinh tế (income, expense, transfer, borrow, lend, repay principal, receive principal, interest, fee, refund, adjustment, investment, contribution/payout) khỏi danh mục mục đích, tài khoản, đối tác, tag.
Cây danh mục có ID ổn định, parent_id, owner, loại thu/chi, alias, archived; hỗ trợ nhiều cấp, chống vòng lặp, trùng tên cùng cấp; đổi tên không mất lịch sử; gộp có preview và audit.
- Ăn uống > Ăn ngoài > Đồ uống > Cacao; Ăn uống > Ăn nhà > Thực phẩm; đồ uống chưa rõ nơi dùng thì không tự suy đoán.
- Hiếu hỉ > Cưới / Tang / Quà biếu / Mừng tuổi; Nhà ở > Thuê / Điện nước; Đi lại > Xăng / Taxi; Sức khỏe > Khám / Thuốc; Giáo dục > Học phí; Gia đình; Giải trí; Công nghệ > Phần mềm / AI; Thu nhập > Lương / Thưởng / Freelance; có danh mục tùy chỉnh.
- Các chiều độc lập: người nhận/người trả, merchant, tài khoản, tiền tệ, thời gian, dự án, nhu cầu, nguồn dữ liệu, giao dịch định kỳ. Khoản vay không gán mặc định là thu/chi.

## 4. Kịch bản và tiêu chí nghiệm thu
| User nói | Agent và backend |
|---|---|
| Nay 40k cacao | Nhận ngày theo timezone, 40.000 VND, đồ uống; nếu ví mặc định đã xác lập thì ghi, trả receipt; chưa rõ ăn nhà/ngoài thì để chưa phân loại sâu. |
| 60k trà sữa, 20k ăn vặt | Hai giao dịch riêng, một nhóm request, không ghi trùng khi retry. |
| Nhận lương 20 triệu | Tăng tiền và thu nhập; xác định ví. |
| Chuyển 2 triệu từ bank sang tiền mặt | Hai posting cân bằng, không tính thu/chi. |
| Vay 10 triệu | Tăng tiền và nợ phải trả; thiếu kỳ hạn thì có thể bổ sung sau, không suy đoán lãi. |
| Cho Tú vay 3 triệu | Giảm tiền, tăng phải thu; không tính chi phí; có đối tác. |
| Tú trả 1 triệu gốc và 50k lãi | Giảm phải thu 1 triệu, thu nhập lãi 50k, tăng tiền 1,05 triệu. |
| Trả ngân hàng 2 triệu, gốc 1,7 triệu | Tách gốc và phần còn lại chỉ ghi là lãi/phí nếu xác nhận rõ. |
| Mua bằng thẻ tín dụng, trả sao kê | Chi phí lúc mua; thanh toán giảm nợ, không đếm chi hai lần. |
| Hoàn tiền đơn hôm qua | Liên kết giao dịch gốc, đảo phần hoàn, tránh đếm thu nhập giả. |
| Đóng phường 1 triệu, thêm suất | Xác định nhóm, kỳ, suất; tách kế hoạch và thực tế; bảo toàn quy tắc hiện hữu. |
| Tháng này ăn ngoài bao nhiêu? | Query cây danh mục + ngày + user; tổng bằng DB, drilldown trong chat. |
| Còn bao nhiêu tiền tiêu được? | Chat và MCP `suggest_spending_budget.cashRoom`: số dư theo sổ trừ lịch chi chưa trả đến cuối tháng (gồm kế hoạch chi cũ còn mở), dự phòng và phần thiết yếu ngoài lịch còn lại sau chi ròng. Không cộng dự thu vào tiền được tiêu. Dự báo cuối tháng chỉ cộng dự thu từ hôm nay và trừ lịch chi. Thiếu số dư thì hỏi và tiếp tục tính sau khi lưu; thiếu lịch hoặc cần đối soát thì `spendableNow=null`. |
| Tạo mục tiêu Du lịch 10 triệu, đã dành 2 triệu | Gọi `manage_savings_goal` (create/add/withdraw/edit/delete) theo tên duy nhất, xóa phải xác nhận. `query_savings_goals` hiện tiến độ, số còn thiếu và bình quân mỗi ngày (làm tròn lên, tính cả hôm nay và ngày hạn). Khoản đã dành tách khỏi dự phòng, giảm số có thể chi ngay; không tạo thu chi, không thay đổi số dư, dự báo tiền cuối tháng hoặc tài sản ròng. Đạt mục tiêu vẫn giữ tiền riêng đến khi rút hoặc xóa. |
| Tài sản ròng của tôi là bao nhiêu? | Chat và MCP chỉ đọc `query_net_worth`: tiền theo số dư tổng + gốc cho vay còn phải thu − dư gốc vay − dư nợ thẻ, tính đến hôm nay theo giờ Việt Nam. Có thể âm. Không cộng ví lần nữa, không tính thu chi dự kiến, lãi tương lai, hạn mức hay định giá tài sản ngoài sổ. Thiếu số dư tổng thì `netWorthRecorded=null`; chat hỏi để lưu số dư rồi tính tiếp. |
| Sửa cacao hôm qua thành 45k | Tìm đúng ID, xử lý trùng tên, preview chênh lệch, đảo/sửa có audit. |
| Tháng sau cần trả gì? | Chat và MCP `list_upcoming_payments(period=next_month)` tính trọn tháng kế tiếp theo giờ Việt Nam: nợ, phường, dự chi và thẻ; trừ các kỳ đã trả, không cộng dự thu hoặc mốc đối soát vào chi. Ngân sách không phải hóa đơn. |
| Nhập email/sao kê | Consent theo nguồn; parse như dữ liệu không tin cậy, đối soát và chống trùng, nguồn gốc rõ. |

Bổ sung: nhiều tài khoản, số dư đầu kỳ/đối soát, ngân sách theo cây, tiết kiệm/mục tiêu, tài sản ròng, ngoại tệ và crypto (định giá có timestamp, không cộng số khác đơn vị), trả góp, khoản chia sẻ, tách hóa đơn, lịch lặp, báo cáo xu hướng, export/delete data.

## 5. Kiến trúc đích (đề xuất)
Chat -> intent/context resolver -> policy + typed tools -> domain services -> PostgreSQL -> receipt/aggregate -> chat.
Event ingestion -> dedup/reconciliation -> ledger -> read models -> reminders/notifications.
Giữ Go modular monolith trước; Flutter chat, REST/MCP dùng cùng service. Không cho LLM chạy SQL tùy ý, không đặt dữ liệu kế toán trong vector store làm nguồn sự thật.
Tables: accounts(id,user_id,type,currency), categories(id,user_id,parent_id,kind,name), category_aliases, counterparties, transactions(id,user_id,kind,occurred_at,source,external_id,status), postings(id,user_id,transaction_id,account_id,amount_minor,currency,category_id), obligations, repayment_allocations, schedules, budgets, attachments, action_receipts, outbox, audit_events, chat_messages. Tách mục đích category khỏi tài khoản kế toán. Tenant FK/authorization bắt buộc. Integer minor units hoặc NUMERIC chính xác; FX rate decimal, tiền tệ ISO/asset metadata, không dùng float64 cho tiền mới. Posting cân bằng theo currency (FX qua tài khoản clearing), atomic, idempotent, immutable sau ghi; sửa bằng reversal/replacement, audit có actor/source.
Category tree adjacency list + recursive CTE trước; chống cycle, cache đường dẫn nếu benchmark chứng minh cần. Không bắt model tạo category tùy ý; alias cá nhân, học từ sửa có kiểm soát.
Ví dụ index: transactions(user_id,occurred_at DESC,id DESC), postings(user_id,account_id,transaction_id), categories(user_id,parent_id), obligations(user_id,status,due_at), unique receipts(user_id,request_key). Search normalized Vietnamese (dấu/không dấu) với pg_trgm sau đo; keyset pagination, date range, bounded result. Aggregate SQL theo thời gian và category; summary rollups khi cần, invalidation/outbox; không gửi toàn lịch sử vào model. Partition chỉ sau khi EXPLAIN và tải thực tế cho thấy lợi ích; không tách bảng theo mỗi user; nếu chia theo tháng cần chiến lược unique key/idempotency và retention.
SLO đề xuất để kiểm chứng (không phải số đo): p95 truy vấn lịch sử dưới 200ms, ghi sổ dưới 300ms không gồm LLM; thử dữ liệu 100/10k/100k record/user, nhiều tenant, đọc/ghi đồng thời, EXPLAIN ANALYZE trên staging; đo CPU, I/O, WAL, lock, token và thời gian trả lời.

### 5.1. Đối chiếu sổ hiện tại trước khi chuyển sang bút toán

Nguồn hiện tại: `financial_states`. Đăng ký mật khẩu và mạng xã hội khởi tạo sổ rỗng. Hai đường cập nhật là `putState` (đồng bộ nguyên sổ) và `writeWithTurn` (MCP, xác nhận chat, khôi phục, số dư). Cả hai cập nhật revision, nhật ký và chỉ mục chi trong một giao dịch PostgreSQL. Từ migration 021, cả hai đường ghi thêm cặp Nợ/Có VND nguyên vào `ledger_pairs` trong cùng giao dịch. Mỗi cặp gắn tài khoản người dùng, revision, nguồn, loại, ID, thành phần và ngày. Sửa thì đảo cặp cũ và ghi cặp mới; xóa chỉ đảo. Không chép ghi chú hay chat. `ledger_checkpoint` theo người dùng: lần ghi hoặc đối soát đầu tiên lấy mốc từ bản hiện có, không giả lập lịch sử trước mốc. Nếu quay lại phiên bản cũ rồi nâng cấp, chênh lệch được ghi với nguồn snapshot tại revision bị bỏ qua. Không chuyển nguồn đọc chính sang ledger.

“Đối soát sổ” hoặc MCP `reconcile_ledger` so các cặp sau đảo với sổ hiện tại, sau đó kiểm tra biến động tiền theo ngày/ví, dư gốc và phải thu theo ID. Không tự chỉnh sổ, không xác minh giao dịch bên ngân hàng. Không dùng kết quả này để kết luận hai chứng từ có phải cùng một giao dịch hay không. Không dùng `financial_journal.amount` để cộng tiền: một lần thu nợ có thể tạo cả dòng biên nhận và dòng dư phải thu mới.

| Nguồn thực tế | Ghi Nợ | Ghi Có |
|---|---|---|
| Transaction income / expense không gắn thẻ | Tiền / chi phí | Thu nhập / tiền |
| Transaction expense có cardId | Chi phí | Dư nợ thẻ |
| Refund có cardId / không có cardId | Giảm dư nợ thẻ / tiền | Giảm chi phí gốc |
| Transfer | Ví nhận và chi phí chuyển tiền | Ví nguồn bằng gốc cộng phí |
| Debt new_cash | Tiền thực nhận; phần gốc chưa giải thích chờ đối soát | Nợ gốc ban đầu |
| Debt cũ hoặc phi tiền mặt | Đối ứng đầu kỳ hoặc tài sản chờ xác định | Nợ gốc ban đầu |
| Payment | Giảm nợ theo principal; chi phí interest và fee riêng | Tiền bằng tổng ba phần |
| Receivable | Phải thu theo người vay | Tiền đã cho vay |
| LoanReceipt | Tiền bằng amount + interest | Giảm phải thu theo amount; thu nhập theo interest |
| PhuongEntry contribution / payout | Đối ứng dây phường / tiền thực lĩnh | Tiền / đối ứng dây phường |
| PhuongEntry fee | Chi phí phường | Tiền |

`CashOpening` là mốc đối chiếu đầu ngày, không phải thu nhập. Chưa có mốc thì số dư chưa xác định. Không cộng lại tiền góp đã khấu trừ vào số thực lĩnh. Không ghi tiền từ lịch trả góp, sao kê, đáo hạn, hạn mức hoặc dự kiến; khi hoàn thành CashPlan chỉ lấy Transaction được liên kết. Không cộng thêm thay đổi Balance nếu đã ghi Payment. Thẻ: dư nợ hiện tại = dư đầu kỳ + mua thẻ − hoàn về thẻ − gốc đã trả. WalletOpenings chỉ đối chiếu từng ví, không thay thế CashOpening.

Kiểm tra chuyển đổi: tổng Nợ bằng tổng Có từng sự kiện và tiền tệ; đối chiếu tiền theo ngày với `CashMovement`, dư gốc sau trả và phải thu sau thu. Sửa bằng đảo sự kiện cũ và ghi bản thay thế, xóa đã xác nhận chỉ đảo một lần. Không tự gán ví, phí hoặc lãi cho dữ liệu cũ còn thiếu.

## 6. AI gaps và thiết kế
- Intent taxonomy, entity/date/amount resolution tiếng Việt (k/tr, hôm qua, tháng trước, timezone, tên người), phân biệt câu hỏi/giả định với lệnh ghi.
- Tool contracts typed: search_records, resolve_account/category/person, get_balance/as_of, query_cashflow, query_net_worth, propose/commit/reverse_transaction, manage_obligation/schedule, categorize, reconcile. Tái sử dụng tools hiện có qua adapter; tool receipt là bằng chứng thành công.
- Mức tin cậy: tự ghi khoản đơn giản khi có đủ dữ kiện và user opt-in; preview/xác nhận khoản mơ hồ, bulk, sửa/xóa, kết nối dữ liệu; không tự suy ra ví/lãi/ngày không rõ. Cho undo dễ thấy. Không tự chuyển tiền.
- Context có giới hạn: truy vấn dữ liệu liên quan, tóm tắt hội thoại, preference có nguồn và quyền sửa, không học nhầm từ text chứng từ. Prompt injection trong email/ảnh không được điều khiển tool.
- Chủ động: phát hiện hóa đơn đến hạn, vượt ngân sách, giao dịch bất thường, dự báo thiếu tiền; notification opt-in, quiet hours, dedup, phân biệt dự báo với thực tế.
- Eval dataset ít nhất 100 ca tiếng Việt, kiểm tra intent, amount/currency, category, posting, tenant isolation, duplicate/retry, multi-turn correction, prompt injection, tool failure. Gate: không sai tiền/ghi trùng/xuyên tenant trong golden tests; đo accuracy phân loại, tỷ lệ hỏi lại, p95 latency và cost/chat. Không gọi mô hình để tính số khi SQL làm được.

## 7. Migration và backlog
P0: chốt schema/ledger semantics + category taxonomy, audit đầy đủ routes/tools/UI, baseline tests; feature flags, migrations additive, backfill theo user có checkpoint và idempotency, giữ JSONB cũ; đối soát số dư/thu chi/nợ/phường từng user; không tạo số dư/FX giả khi thiếu dữ liệu. P1: domain service + transactional posting, read APIs/index/search, agent tool contracts; shadow read compare, write cutover có rollback/replay, không dual-write phi atomic. P2: chat-only UX, receipts/undo, report inline, eval và security. P3: nhập sao kê/email, recurring, forecast và proactive; P4: load test, optimize dựa số đo, mở rộng đa tiền tệ/tài sản. Mỗi PR nhỏ có migration test, regression debt/phường, concurrency, auth; không deploy production trước đối soát.
Bước triển khai đầu tiên: lập mapping từ struct và tất cả đường ghi hiện tại sang event/posting, fixtures, sau đó migration additive categories/accounts/ledger; không xóa financial_states.

## 8. Nguồn tham khảo đã kiểm tra
- Actual Budget API: https://actualbudget.org/docs/api/reference/ — nhóm danh mục, transfers liên kết, split, rules/schedules; học mô hình, không sao chép UI.
- ActualQL: https://actualbudget.org/docs/api/actual-ql/ — chống đếm đôi split.
- Firefly III: https://github.com/firefly-iii/firefly-iii — sổ kép, budgets, categories, tags, rules; tham khảo nguyên tắc, chưa audit từng file upstream hoặc giấy phép tích hợp.
- PostgreSQL: https://www.postgresql.org/docs/current/indexes-multicolumn.html ; https://www.postgresql.org/docs/current/pgtrgm.html ; https://www.postgresql.org/docs/current/ddl-partitioning.html — thiết kế index, search, partition theo số đo, đối chiếu phiên bản DB thực tế.

### Đo PostgreSQL cục bộ 19/12/2026

Trong `backend`: `SPENDING_LOAD=1 REMINDER_TEST_LOCAL_POSTGRES=1 go test ./cmd/server -run '^TestSpendingLoad$' -v -count=1`. PostgreSQL tạm, ba tài khoản độc lập, toàn bộ giao dịch trong cùng tháng. Mỗi cỡ sổ kết thúc ở số dòng nêu bên dưới. Sau một lượt lập chỉ mục và ghi mốc sổ, đo 20 cặp đọc tổng nhánh (gồm phân nhóm) và thêm một khoản qua writeMCP, tuần tự. Kiểm tra tổng sau mỗi lần, số nhật ký và đối soát ledger cuối lượt. Đơn vị ms.

| Dòng | Đọc đầu | Ghi đầu | p95 đọc | p95 ghi trước | p95 ghi sau |
|---:|---:|---:|---:|---:|---:|
|100|3,39|2,62|0,31|1,21|0,76|
|10.000|105|85|6,19|58,56|26,39|
|100.000|1.276|1.026|60,94|629,83|263,63|

Chỉ record_transaction và record_transactions cập nhật theo dòng mới. Vẫn khóa sổ, kiểm tra toàn bộ dữ liệu và ghi cùng giao dịch SQL. Mốc thiếu hoặc lệch phải đọc lại lịch sử. JSONB vẫn phải ghi lại bên trong PostgreSQL. Số đo chưa bao gồm HTTP, LLM, tải đồng thời hay môi trường triển khai. Lần đầu ở 100.000 dòng vẫn vượt mục tiêu. Không suy rộng kết quả sang sửa, xóa, các loại ghi khác hoặc tìm kiếm lịch sử.

### Đọc, ghi và gửi lặp đồng thời · 19/12/2026

Cùng lệnh TestSpendingLoad ở trên, nhánh mixed. PostgreSQL tạm, pool tối đa 15 kết nối. Mỗi cỡ có thêm hai tài khoản với số tiền khác nhau, cùng chuỗi requestKey, đã lập chỉ mục. Mỗi tài khoản có một luồng đọc tổng tháng theo nhánh và hai luồng gửi cùng 20 giao dịch. Một trong hai yêu cầu cùng khóa ghi trước; không giả định luồng nào thắng. Kiểm tra tổng không lùi, đúng bước tiền và phạm vi, số revision và biên nhận, tổng cuối theo tài khoản, toàn bộ bút toán. p95 ms trên 40 mẫu/luồng gộp hai tài khoản:

| Dòng/tài khoản | Đọc trước | Đọc sau | Ghi A trước | Ghi A sau | Ghi B trước | Ghi B sau |
|---:|---:|---:|---:|---:|---:|---:|
|100|2,66|0,74|3,80|1,88|2,67|1,93|
|10.000|369,77|6,75|370,67|27,82|370,42|27,82|
|100.000|4.753,18|74,37|4.771,22|322,56|4.772,69|322,49|

Báo cáo chỉ đọc dùng một snapshot REPEATABLE READ khi phiên bản chỉ mục khớp sổ. Nếu thiếu hoặc lệch, khóa sổ rồi đọc lại phiên bản chỉ mục trước khi dựng. Yêu cầu lặp kiểm tra biên nhận sau khi khóa, trước khi tải JSONB. Bản ghi theo lô kiểm tra cả sổ một lần sau khi kiểm từng dòng.

100.000 dòng: p95 ghi tuần tự 261,84 ms, đồng thời vẫn trên 300 ms. Đọc đầu 1.397 ms, ghi đầu 1.090 ms. Đây là số đo cục bộ, không gồm HTTP hay mô hình; chưa chứng minh SLO staging, tìm kiếm lịch sử hoặc tải nhiều người dùng thực.

### Ghi tăng dần trên sổ đã kiểm tra · 19/12/2026

Trong backend: `SPENDING_LOAD=1 REMINDER_TEST_LOCAL_POSTGRES=1 go test ./cmd/server -run '^TestSpendingLoad$/^100000$/^mixed$' -v -count=3`. Cùng kịch bản trên. Ba lần chạy tách biệt với PostgreSQL tạm, mỗi lần gồm cả lượt tuần tự và lượt đồng thời:

| Lần | p95 đọc đồng thời (ms) | p95 ghi A / B (ms) | p95 ghi tuần tự (ms) |
|---:|---:|---:|---:|
|1|67,29|130,59 / 130,66|93,65|
|2|75,28|122,13 / 122,06|89,14|
|3|66,78|125,53 / 125,57|90,23|

Chỉ áp dụng cho record_transaction hoặc record_transactions không chỉ định ví và có ledger_checkpoint cùng phiên bản sổ, spend_index chưa tạo hoặc cùng phiên bản và path_version=1. Sau khi khóa sổ, Go chỉ tải version và preferences, kiểm tra dòng mới. PostgreSQL kiểm giới hạn 100.000 giao dịch và ID trên cả transactions và transfers ngay trong UPDATE. Ghi ví mặc định không tạo tên ví mới. Ví chỉ định, thay đổi có liên kết và mốc lệch vẫn phải đọc đủ sổ. Nếu logic kiểm tra sau này phụ thuộc thêm lịch sử, phải cập nhật điều kiện này hoặc tắt đường ghi tăng dần.

Đã từ chối dòng 100.001, không tạo biên nhận hay bút toán; hai tài khoản đối soát đúng. Đọc lần đầu 1,62–1,79 giây, ghi lần đầu 1,10–1,34 giây vẫn vượt mục tiêu. Chưa đo trên staging. PostgreSQL vẫn ghi lại JSONB.

### Chuẩn bị sổ cũ và lần truy vấn đầu · 19/12/2026

Thay đổi so với phép đo trước: API chạy một lượt nền sau migration. Sổ đã ghi (revision > 0) thiếu mốc bút toán hoặc thiếu/chậm chỉ mục chi sẽ được khóa từng tài khoản với SKIP LOCKED. Đọc lại các bút toán, so với nguồn JSONB và đối soát biến động tiền, nợ, phải thu trước khi commit. Không ghi vào financial_states, không đổi revision, không tạo giao dịch hoặc cảnh báo. Một sổ lỗi rollback riêng. Sổ đang khóa có thể đợi đến lần triển khai sau; truy vấn và ghi vẫn có đường xử lý tại chỗ. Lần ghi đầu vào sổ chưa có chỉ mục tạo chỉ mục trong cùng giao dịch. Ghi tăng dần chỉ dùng khi **cả hai** mốc khớp.

Trong backend: `SPENDING_LOAD=1 REMINDER_TEST_LOCAL_POSTGRES=1 go test ./cmd/server -run '^TestSpendingLoad$/^(100|10000|100000)$/^prepared$' -v -count=1`. Mỗi sổ mô phỏng revision 1, chưa có mốc, số dòng bằng cỡ thử trừ 21. Một mẫu mỗi cỡ, ms, không phải p95. Truy vấn sau khi chuẩn bị xong, không tính HTTP; nếu truy vấn trùng lúc khóa sổ vẫn có thể chờ.

| Cỡ thử | Chuẩn bị nền | Đọc đầu | Ghi đầu |
|---:|---:|---:|---:|
|100|5,71|0,99|1,54|
|10.000|178,29|6,13|9,69|
|100.000|2.560,82|59,15|118,24|

TestBookBackfill kiểm tra bỏ qua sổ đang khóa, rollback khi lỗi chỉ mục, chạy lại sau khi hết lỗi, không ghi trùng, từ chối công bố chỉ mục khi bút toán lệch.

### Tìm lịch sử · 19/12/2026

Trong backend: `SPENDING_LOAD=1 REMINDER_TEST_LOCAL_POSTGRES=1 go test ./cmd/server -run '^TestHistoryLoad$' -v -count=1`. PostgreSQL cục bộ, 20 lượt mỗi cỡ, tìm “an ngoai” khớp nửa sổ, 10 dòng/trang. Tính cả tải sổ và tổng trên mọi dòng khớp, không tính HTTP hay mô hình AI. Chỉ giữ trang cần trả theo ngày và ID giảm dần thay vì sắp xếp toàn bộ kết quả.

| Số giao dịch | p95 trước (ms) | p95 sau (ms) |
|---:|---:|---:|
|100|0,66|0,58|
|10.000|19,78|18,12|
|100.000|192,87|179,46|
