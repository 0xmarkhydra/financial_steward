# BA — Số dư tiền thực tế và công nợ
## Nguyên tắc
Số dư đầu ngày là tổng tiền mặt, ngân hàng, ví do người dùng xác nhận trước các giao dịch trong ngày đó. Không có mốc: hiển thị chưa xác nhận, không tự mặc định 0. Số dư sổ = mốc + thực thu - thực chi + khoản vay mới thực nhận - trả gốc/lãi/phí - cho vay + thu hồi + lĩnh phường - góp/phí phường. Không cộng dự kiến, hạn mức tín dụng, khoản phải thu. Số âm là cảnh báo đối chiếu, không tự sửa thành 0.
## Kịch bản chấp nhận
| ID | Tình huống | Kết quả |
|---|---|---|
| CASH-01 | Chưa nhập mốc | Hiển thị chưa xác nhận |
| CASH-02 | Xác nhận số dư đầu ngày 0 | Hiển thị 0 nếu không có giao dịch |
| DEBT-01 | Nợ cũ, đã tiêu hết | Chỉ cộng nợ gốc |
| DEBT-02 | Nợ cũ còn giữ một phần | Phần tiền còn lại đã bao gồm trong mốc, không cộng lần nữa |
| DEBT-03 | Vay mới 10 triệu, thực nhận 9 triệu | Dư nợ tăng 10 triệu; tiền tăng 9 triệu; thu nhập không đổi |
| DEBT-04 | Trả lãi 1,5 triệu, gốc 0 | Tiền giảm 1,5 triệu, dư nợ không đổi |
| DEBT-05 | Trả cả gốc/lãi/phí | Tiền giảm tổng thanh toán, gốc giảm đúng phần gốc |
| DEBT-06 | Mua chịu, trả góp không nhận tiền | Không tăng tiền |
| CASH-03 | Người khác nợ mình | Phải thu tách riêng khỏi tiền khả dụng |
| CASH-04 | Thay thế mốc đối chiếu | Giữ lịch sử giao dịch; tính lại từ mốc mới |
| CASH-05 | Giao dịch trước mốc hoặc sau hôm nay | Không tính vào số dư hiện tại |
| CASH-06 | Dự kiến thu/chi | Không tính vào số dư cho đến khi ghi nhận thực tế |
| MIG-01 | Dữ liệu nợ cũ thiếu origin | Chưa phân loại, không tự tạo tiền |
## Phạm vi giai đoạn đầu
Số dư tổng hợp do người dùng xác nhận, không kết nối ngân hàng. Mốc đầu ngày, không phải snapshot tức thời giữa ngày. Dữ liệu vay mới nhập qua web hiện dùng ngày hôm nay; MCP nhận ngày giải ngân thực tế. Các khoản vay cũ cần phân loại rõ ràng khi đối chiếu, không tự suy đoán. Dashboard và MCP dùng cùng quy tắc. Các hạn mức thanh toán là tham khảo; lịch tất toán/đảo nợ và dòng tiền theo từng tài khoản cần nghiệp vụ riêng.
