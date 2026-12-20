# Lịch tài chính — khoản cần thu/chi và thực chi theo ngày

## Phạm vi

Tab **Lịch tài chính** trong sidebar, thanh điều hướng điện thoại và liên kết nhanh từ màn Tổng quan. Lịch tháng hiển thị theo **ngày lịch tại thiết bị**, bắt đầu từ thứ Hai; khi bấm một ngày, bảng bên phải (hoặc phía dưới trên mobile) hiển thị nghĩa vụ, dự kiến thu và các giao dịch thực tế.

### Lịch và lịch sử trả nợ trên web nâng cao

Lịch, nhắc nợ và dư nợ hôm nay chỉ tính các lần thu, trả đã đến ngày thực hiện. Trả sớm giảm nghĩa vụ của kỳ đã chọn; gốc, lãi và phí tính riêng vào ngày thực trả. Lịch sử vẫn giữ bản ghi tương lai để đối chiếu. Lãi suất hiển thị là mức hiện tại của khoản vay; ≈ là ước tính, không suy ra từ số tiền tối thiểu.

### Đối chiếu theo ngày

Web `f973fdf` và bản vá stable 115 cho iOS/Android 1.0.0+34 (`36a2c92`), 19/12/2026.

- Giao dịch, hoàn tiền, phí chuyển ví, cho vay và trả hộ chỉ tính từ ngày phát sinh. Dư thẻ hôm nay loại cả phần mua, hoàn và trả hộ ghi trước ngày. Bản ghi tương lai vẫn tra được trong Thu chi.
- Tiền giải ngân vào dòng tiền từ ngày nhận, không cộng vào thu nhập. Kỳ trả dự kiến vẫn hiện trước ngày giải ngân.
- Dòng trả nợ trên lịch Flutter hiển thị %/năm hiện tại. Ví dụ: 50 triệu, trả đều 2 triệu trong 30 tháng, không phí, kỳ đầu sau một tháng: tổng lãi 10 triệu, ≈ 14,63%/năm trên dư nợ giảm dần. Nếu chỉ biết tối thiểu 2 triệu ngày 25, cần hỏi mức trả cố định, số kỳ, kỳ cuối và phí.

Biên nhận và bản xem trước sửa, xóa cũng tính theo ngày Việt Nam. Kiểm thử `TestMCPPostgresIntegration/receipt_cutoff`: thẻ dư 100.000 ₫, mua 20.000 ₫ hôm nay, có sẵn 40.000 ₫ ngày mai. Biên nhận hiện 120.000 ₫, sửa thành 30.000 ₫ dự kiến 130.000 ₫, xóa giao dịch hôm nay dự kiến 100.000 ₫. Cho vay 500.000 ₫, thu 50.000 ₫ hôm nay và có 100.000 ₫ ghi trước ngày: còn phải thu 450.000 ₫.

### Số có thể chi trong chat và MCP

- “Còn phải trả bao nhiêu” gồm khoản chi có lịch từ tháng trước vẫn chưa ghi trả. `priorUnpaidCashPlans` đã nằm trong `calendarRemainingPayable`; không cộng lần hai.
- Nếu kỳ trả góp trước còn thiếu, Cú hỏi đúng kỳ và số chưa ghi nhận. Chưa coi đó là nợ quá hạn đã được ngân hàng xác nhận. Đã trả sớm hay muộn cần gán đúng kỳ.
- Nếu thiếu sao kê hoặc cần đối soát thì `incompleteObligations=true`; `cashRoom.spendableNow` và `cashRoom.monthEndBySchedule` bằng null. Báo cáo dùng `missingStatementCount` thay cho danh sách tên thẻ `missingCardStatements`.
- Kiểm tra trong `backend/`: `go test ./cmd/server -run 'TestCashRoom|TestPriorInstallmentNeedsReconciliation|TestNextMonthPayments'`.

### Lần trả nợ và thẻ trên Flutter

- Lịch hiển thị tên nợ, phân biệt trả nợ, trả thẻ và phí đáo thẻ. Mở từng lần từ lịch hoặc mục Nợ. Hiện lãi suất năm của khoản nợ, ngày thực trả, kỳ đã chọn, phần gốc, lãi và phí.
- Khi sửa: dư mới bằng dư hiện tại cộng gốc cũ trừ gốc mới; giữ ID, ví, kỳ, phương thức thẻ và ghi chú. Xóa phải xác nhận và chỉ cộng lại gốc. Phí đáo không trừ gốc hoặc mức tối thiểu. Khoản miễn lãi vẫn có thể có phí.
- Kiểm thử: `flutter test --no-pub test/widget_test.dart`, gồm hai thẻ trùng tên, sửa phí đáo, hủy xóa, xác nhận xóa và tất toán khoản miễn lãi.

### Lần thu khoản cho vay trên Flutter

- Mở từ lịch hoặc mục Cho vay. Lịch sử theo ngày mới nhất, hiện gốc còn lại, gốc đã thu, lãi đã thu và hạn. Chỉ lãi là thu nhập; tiền về ví gồm gốc và lãi.
- Sửa theo ID khoản cho vay và ID lần thu, giữ ví nhận, không cho vượt gốc sau khi trừ các lần thu khác. Ngày thực thu từ ngày cho vay đến hôm nay. Khoản chia hóa đơn không tính lãi.
- Xóa cần xác nhận, hiển thị dư gốc sau xóa và phần giảm thu nhập do lãi. Hủy không ghi. Sổ thay đổi thì phải chọn lại.

### Góp và lĩnh phường

- Mức góp ban đầu bằng số suất nhân tiền mỗi suất. Ví dụ hai suất 100.000 đồng, sau khi lĩnh tăng 50.000 đồng mỗi kỳ thì kỳ sau cần 250.000 đồng. Góp trước 70.000 đồng còn 180.000 đồng.
- Mỗi lần lĩnh gắn với một suất. Tiền thực lĩnh đã trừ khoản giữ lại, không trừ thêm lần nữa khỏi ví. Tiền giữ lại giảm nghĩa vụ góp đúng kỳ. Ngày chuyển tiền quyết định khoản đã ghi có được tính đến hôm nay không.
- Chạm dây phường hoặc một kỳ trên lịch để xem lịch sử, sửa hoặc xóa có xác nhận. Bản ghi cũ ngày tương lai có nhãn “Chưa tính”.

### Dữ liệu xuất hiện trong lịch

- **Cần chi**: trả nợ tối thiểu theo kỳ (trừ các thanh toán đã ghi đúng kỳ), lãi dự kiến có ngày riêng, góp phường ngày/tuần/tháng chưa ghi đủ và lịch phải chi do người dùng đặt.
- **Dự kiến thu**: kỳ lĩnh phường nếu khai báo mức dự kiến; khoản phải thu người dùng tự đặt (tiền hàng, người vay hoàn trả, khách thanh toán...).
- **Mốc tài chính**: ngày đáo thẻ/đáo hạn đang chờ xử lý; số dư đáo hạn chỉ là mốc theo dõi, **không** coi là tiền chi.
- **Đã chi/đã thu**: giao dịch sinh hoạt; tiền trả nợ gốc/lãi/phí theo **ngày thực trả**; tiền góp/lĩnh phường và phí thực tế. Mỗi bản ghi chỉ xuất hiện một lần trong dòng tiền thực tế.

Lịch hiển thị màu phân biệt các nhóm, có bộ lọc **Tất cả / Cần chi / Dự kiến thu / Đã ghi**. Tổng hợp từng ngày gồm chi sinh hoạt, trả nợ, góp phường và dòng tiền thu/chi; dữ liệu dự kiến không làm tăng khoản đã thu/chi.

### Lên lịch và xác nhận

- Tạo khoản `CashPlan`: tên, hướng tiền `in/out`, số tiền, ngày dự kiến, ghi chú tùy chọn.
- Có thể nhập qua nút **Hẹn thu / chi** hoặc hội thoại như *“Ngày 20/10 cần thu 3 triệu tiền hàng”* → bản nháp → **xác nhận**.
- Nếu đánh dấu **Ghi đã thu/chi hôm nay**, ứng dụng hỏi xác nhận và thêm đúng **một** giao dịch thực tế, tạo liên kết `linkedTransactionId` và chuyển kế hoạch sang `completed`.
- Hủy kế hoạch chuyển trạng thái `cancelled`, không làm thay đổi giao dịch đã thực hiện. Nhật ký backend ghi sự kiện thêm/sửa kế hoạch, không ghi note.
- Lưu trong JSONB `financial_states` với trường `cashPlans?` tùy chọn, dữ liệu cũ hợp lệ. Cả TypeScript và Go đều xác thực kế hoạch.

### Quy tắc kế toán và giới hạn

- **Tổng dự kiến cần chi** có tính khoản tối thiểu, nhưng không cộng riêng tiền lãi khi khoản đó có thể nằm trong mức tối thiểu. Mỗi nhắc lãi vẫn hiện riêng và có chú thích; cần đối chiếu hợp đồng và sao kê.
- **Đáo thẻ** không cộng vào tổng chi dự kiến hoặc thực tế. Một kế hoạch đã xác nhận hoàn thành cũng không được cộng vào thực chi nếu không có giao dịch liên kết.
- Tiền lĩnh phường có thể là **dòng tiền vào**, không đồng nghĩa thu nhập/lợi nhuận. Nếu chưa biết số tiền lĩnh, chỉ hiển thị lịch mà không đưa vào số tổng.
- Mức trả nợ tương lai đang ước lượng từ dư nợ và mức tối thiểu hiện nhập, không phải lịch sao kê chính thức. Các khoản nợ theo kỳ được so sánh với bản ghi thanh toán gán cho kỳ, không theo ngày thực chi.
- Chat và MCP: `create_cash_plan` tạo lịch một lần hoặc lặp `frequency=daily|weekly|monthly|yearly` trong `occurrences` 2–120 kỳ, bao gồm ngày đầu. Ví dụ “Lập lịch chi tiền thuê nhà 5 triệu mỗi tháng, bắt đầu 31/01/2027, trong 12 kỳ”. Mỗi kỳ có ID riêng và chung seriesId. Ngày 31 qua tháng ngắn lấy ngày cuối tháng, tháng sau trở lại ngày 31. Không tự ghi tiền khi đến hạn.
- `settle_cash_plan` theo ID từng kỳ, một lần với số thực trả/nhận. Nếu số này thấp hơn lịch, bắt buộc làm rõ: `partial=false` khi kỳ đã xong, `partial=true` kèm `remainingDueDate` nếu giữ phần còn lại trong lịch. `cancel_cash_plan` cần confirmed=true, mặc định chỉ kỳ chọn; following=true hủy các kỳ đang mở cùng chuỗi từ ngày chọn. Ứng dụng cho sửa hoặc xóa riêng kỳ và xác nhận hủy phần còn lại. Không có lịch vô thời hạn hoặc thông báo trước tùy chỉnh.
- Lịch hiện là **trong app khi mở trang**, chưa có push, lịch server-side hay thông báo lúc app đóng.
- Đây là staging dữ liệu giả. Không nên nhập thông tin ngân hàng hoặc tài chính thật cho tới khi hoàn tất backup/PITR, tài khoản và các quy trình bảo vệ dữ liệu.

## Kiểm thử

- `npm run test && npm run build`
- `cd backend && go test ./... && go vet ./...`
- `npm run smoke:staging`: đăng ký tài khoản giả, tạo hai khoản dự kiến, xác minh audit, xác nhận khoản phải thu tạo một giao dịch thực tế và dọn tài khoản sau kiểm thử.

### Đối chiếu lịch Flutter và API · 19/12/2026

- Bộ dữ liệu giả trong `mobile/test/widget_test.dart` (“Mốc đối soát”): số dư đầu 10 triệu, cho vay 300 nghìn, đã thu 100 nghìn gốc và 10 nghìn lãi, đã trả phí đáo 30 nghìn. Số dư 9,78 triệu. Còn 50 nghìn phí đáo và 200 nghìn góp phường tháng 12. Sao kê thay mốc đáo trùng kỳ. Không cộng 500 nghìn đối soát tối thiểu vào chi.
- Cộng 100 nghìn kế hoạch chi cũ chưa trả, dự thu 200 nghìn; bỏ qua 900 nghìn quá hạn chưa thu. Dự báo theo các khoản đã biết là 9,63 triệu. Hiển thị “Cần đối soát” khi chưa rõ nghĩa vụ thực tế thay vì chốt con số đó.
- Tháng 01/2027: mốc 5 triệu ngày 25 không cộng chi. Phường trừ toàn bộ 200 nghìn tại nguồn, chưa rõ số thực lĩnh. Flutter hiển thị mốc chờ cập nhật; API không cộng dự thu. Tháng 02/2027: góp 250 nghìn ngày 28 do tăng 50 nghìn sau kỳ lĩnh dự kiến.
- Đã đối chiếu cùng dữ liệu với hàm lịch Go cho ba tháng, kiểm tra API chat công khai tháng 12 và 01 bằng tài khoản tạm đã xóa. Chưa nghiệm thu các màn này trên thiết bị thật.

## Khoản vay trả góp theo tháng

- Ngày chuyển tiền quyết định đã trả hay chưa; kỳ thanh toán quyết định trừ nghĩa vụ tháng nào. Đã chuyển 30/12 cho kỳ tháng 1 thì giảm ngay nghĩa vụ tháng 1. Bản ghi cũ ghi ngày 20/2 thì đến 19/2 chưa giảm gốc, lãi, phí hoặc số tối thiểu còn thiếu, kể cả khi mở lịch tháng 2. Tương tự, tiền cho vay chưa thu không làm giảm số phải thu. Các bản ghi này vẫn có trong lịch sử để kiểm tra, sửa hoặc xóa có xác nhận.
- Với kế hoạch cố định, kỳ đầu dùng ngày đã xác nhận. Nếu thiếu, đề xuất ngày đến hạn gần nhất từ ngày ghi vào sổ (giờ Việt Nam); khoản cũ chưa có mốc dùng ngày tạo. Ngày 29–31 được giới hạn theo từng tháng, không thay đổi ngày chuẩn tháng sau.
- Trả một phần chỉ giảm nghĩa vụ đúng kỳ một lần. Ví dụ kỳ cuối 1,5 triệu gồm cả lãi, đã trả 500 nghìn: còn 1 triệu, dù dư gốc có thể chỉ còn 800 nghìn. Sau kỳ cuối không tạo thêm nghĩa vụ. Nếu còn gốc, Cú yêu cầu đối chiếu.
- Với khoản không có lịch chi tiết, dư gốc đã trừ thanh toán nên phải cộng lại tiền gốc đã trả trong kỳ trước khi giới hạn mức đầu kỳ. Khoản chỉ trả lãi chỉ trừ số đã trả vào lãi. Không dùng khoản trả gốc để xóa nghĩa vụ lãi.
