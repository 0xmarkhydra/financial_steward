# BA — Đầu tư: tiền bỏ ra, tiền về và lãi/lỗ

Góp ý iOS 59b2f562-fa87-4f38-8188-7f52e2301b21 · 28/12/2026

## 1. Nhu cầu người dùng

“Tôi bỏ ra bao nhiêu, lấy về bao nhiêu, còn thiếu bao nhiêu để hoàn vốn, lãi được bao nhiêu và tiền đang ở ví nào?”

Đề xuất theo dõi dòng tiền từng khoản. Người dùng báo “thu hồi Crypto 3 triệu” thì ghi đủ 3 triệu vào ví nhận theo luồng ghi hiện có. Không bắt khai giá vốn, số coin, lô mua hoặc chọn bán hết/một phần. Mặc định tính **thu hồi vốn trước**. Đây là cách theo dõi hoàn vốn bằng tiền, không phải tính lãi giao dịch theo từng lần bán chứng khoán.

## 2. Những việc cần ghi vào sổ

| Người dùng nói | Ví | Sổ đầu tư |
|---|---|---|
| “Đầu tư Crypto 8 triệu” | Trừ 8 triệu | Mở khoản, vốn chưa thu hồi 8 triệu |
| “Bỏ thêm 1,5 triệu vào Crypto” | Trừ 1,5 triệu | Cùng khoản, vốn chưa thu hồi 9,5 triệu |
| “Thu hồi 3 triệu” | Cộng 3 triệu | Hoàn vốn 3 triệu, còn 6,5 triệu. Chưa kết luận lỗ |
| “Rút nốt 6.721.588 đồng” | Cộng 6.721.588 | Hoàn 6,5 triệu vốn, lãi 221.588, đóng khoản |
| “Dùng 500 nghìn mua công cụ AI” | Trừ 500 nghìn | Chi riêng, lãi đầu tư giữ nguyên |

Các tình huống khác:

- **Nhận lãi/cổ tức:** “Nhận lãi 200 nghìn, gốc vẫn còn” thì cộng ví và ghi 200 nghìn lãi, không giảm gốc. Nếu nói rõ tiền về gồm cả gốc và lãi, tách theo số đã cho. Không cộng lãi lần hai.
- **Chốt lỗ:** vốn 10 triệu, nhận 8 triệu thì còn 2 triệu chưa thu hồi. Chỉ khi người dùng nói “bán hết”, “rút nốt” hoặc chọn Kết thúc mới ghi lỗ 2 triệu. Nếu tiền đã về từ trước, kết thúc không cộng tiền lần nữa. Mất trắng: xác nhận kết thúc với 0 đồng nhận thêm.
- **Phí:** dùng số thực nhận sau phí. Nếu nêu số trước phí và phí, trừ đúng một lần. Phí trả riêng từ ví ghi dòng phí đúng ngày và giảm kết quả, không tính vào chi sinh hoạt.
- **Ghi nhầm:** cho sửa hoặc hoàn tác, xem trước thay đổi ví và kết quả. Tính lại từ ngày sửa, giữ lịch sử.
- **Chưa có vốn trên sổ:** vẫn ghi tiền về khi người dùng xác nhận khoản và số nhận. Hiện “Chưa rõ vốn”, để trống lãi/lỗ. Cho liên kết giao dịch cũ hoặc khai vốn có từ trước mốc số dư mà không trừ ví lần nữa.

## 3. Trải nghiệm trong Cú

Mở Đầu tư từ gợi ý hoặc hỏi “Các khoản đầu tư của tôi”. Mỗi khoản có Bỏ thêm, Thu hồi và Lịch sử. Trong Thu hồi chỉ cần nhập tiền thực nhận. Ngày mặc định hôm nay nếu ghi giao dịch hiện tại, ví mặc định theo sổ; hiện cả hai cho sửa. Nếu nói đã rút từ trước nhưng thiếu ngày, hỏi ngày. Hỏi đúng khoản khi trùng tên hoặc chưa rõ ví. Không tự ghi từ câu hỏi, dự định hay ký ức chat.

Ví dụ biên nhận khi vốn 9.500.000 ₫ và người dùng báo thu hồi một lần:

    Crypto · Đã hoàn vốn
    Tiền về ví lần này       +9.721.588 ₫
    Trong đó trả về vốn       9.500.000 ₫
    Lãi lần này                +221.588 ₫
    Vốn chưa thu hồi                  0 ₫
    Lãi lũy kế                 +221.588 ₫ (+2,33%)
    [Lịch sử]  [Hoàn tác]  [Kết thúc]

“Đã hoàn vốn” không có nghĩa là đã bán hết. Giữ khoản mở để nhận thêm tiền. Mỗi lần thu hiện ngày, ví, thực nhận, phần vốn, lãi/lỗ lần này và ghi chú cá nhân. Phân biệt bằng chữ và dấu số. Lịch sử giữ từng lần, tổng quan cho xem cả kỳ và lũy kế.

## 4. Quy tắc tính và báo cáo

- Duyệt theo ngày và thứ tự ghi. Bỏ vốn tăng vốn chưa thu hồi. Với tiền về thông thường, phần hoàn vốn = min(thực nhận, vốn chưa thu hồi trước lần này); phần vượt là lãi. Nếu người dùng nêu rõ phần lãi, tách trước rồi phân bổ phần còn lại. Không áp dụng khi chưa rõ vốn.
- Kết thúc: xử lý tiền về lần cuối nếu có, ghi phần vốn chưa thu hồi còn lại thành lỗ rồi đưa vốn về 0. Kết quả cuối = tổng tiền về ròng gồm cả cổ tức − tổng vốn bỏ ra − phí trả riêng. Tỷ suất đơn giản = kết quả / tổng vốn bỏ ra, chỉ hiện khi biết vốn và mẫu số dương. Không phải tỷ suất năm.
- Ví và tiền có thể tiêu: chỉ phản ánh tiền thực ra/vào đúng một lần, theo mốc số dư hiện có. Đầu tư không phải chi sinh hoạt; tiền gốc về không phải thu nhập. Báo cáo tháng tách dòng tiền đầu tư và lãi/lỗ, không cộng cả hai vào số dư. Tài sản ròng theo sổ cộng phần vốn chưa thu hồi, ghi rõ không phải giá thị trường; báo thiếu dữ liệu nếu chưa rõ vốn.
- Ví dụ qua tháng: tháng 1 bỏ 10 triệu, tháng 2 thu 8 triệu, tháng 3 kết thúc không nhận thêm. Dòng tiền lần lượt −10, +8, 0 triệu; kết quả lần lượt 0, 0, −2 triệu.

## 5. Triển khai và kiểm tra

1. Thêm khoản đầu tư và lịch sử sự kiện vào finance.Data (backend/internal/finance/validate.go). Mỗi dòng có ID, khoản, loại, số tiền nguyên theo đơn vị nhỏ nhất của sổ, ngày, ví nếu có dòng tiền, ghi chú, ID nguồn nếu liên kết. Phần lãi do người dùng chỉ rõ là tùy chọn. Phân biệt vốn chưa biết với vốn đã thu hồi hết. Tính tổng từ lịch sử.
2. Dùng chung quy tắc cho chat, MCP và thẻ Đầu tư. Cập nhật ledger, nhật ký, số dư, báo cáo, sao lưu và khôi phục. Kiểm tra chủ sổ, phiên bản, chống gửi lặp; lưu sự kiện và biến động ví trong cùng giao dịch. Bảo toàn dữ liệu khi ứng dụng cũ đồng bộ.
3. Với dữ liệu cũ, đề nghị liên kết dòng chi/thu đã có, không tự chuyển cả danh mục. Sau xác nhận, phân loại lại đúng một lần, giữ số dư ví, cập nhật báo cáo. Mua AI là chi riêng; không tạo lại nếu đã ghi.
4. Nghiệm thu các ví dụ trên cùng các ca: thu đúng vốn rồi nhận thêm; nhận lãi riêng rồi thu đủ gốc; phí đã khấu trừ; chưa biết vốn rồi bổ sung; sửa ngày; gửi lặp; hai thiết bị đồng thời; hoàn tác; mở lại chat. Đối chiếu ví, lịch sử, thu chi và tài sản ròng sau mỗi ca.
