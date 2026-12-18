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
| CASH-07 | Chuyển 2 triệu giữa hai ví, phí 3.000 ₫ | Nguồn giảm 2.003.000 ₫, đích tăng 2 triệu. Tổng tiền giảm 3.000 ₫. Thu nhập không đổi, chi tiêu chỉ tính phí. |
| CASH-08 | Mua 100.000 ₫, hoàn 40.000 ₫ rồi 60.000 ₫ | Tiền hoàn tăng số dư và giảm chi vào ngày nhận. Cùng kỳ: chi ròng 0, một lần mua. Không ghi vượt số tiền đã mua. |
| CASH-09 | Thu hồi 1 triệu gốc và 50.000 ₫ lãi | Số dư tăng 1.050.000 ₫, phải thu giảm 1 triệu, thu nhập tăng 50.000 ₫. |
| CASH-10 | “VCB còn 5 triệu” sau khi đã chuyển 2 triệu, phí 3.000 ₫ | Mốc VCB đầu ngày 7.003.000 ₫; hiện tại 5 triệu. Không ghi thu, không sửa mốc tổng. |
| CASH-11 | Chưa khai số dư ví nhận | Hiện chưa có số dư, không lấy tiền chuyển đến làm số dư. Không tự cộng các ví thành tổng. |
| CASH-12 | Chi 40k chưa gán ví, sau đó đổi sang VCB, rồi xóa | Tổng trừ một lần; VCB chỉ giảm sau khi gán. Xóa có xác nhận khôi phục cả hai. |
| MIG-01 | Dữ liệu nợ cũ thiếu origin | Chưa phân loại, không tự tạo tiền |
## Phạm vi giai đoạn đầu
Số dư tổng hợp do người dùng xác nhận, không kết nối ngân hàng. Mốc đầu ngày, không phải snapshot tức thời giữa ngày. Dữ liệu vay mới nhập qua web hiện dùng ngày hôm nay; MCP nhận ngày giải ngân thực tế. Các khoản vay cũ cần phân loại rõ ràng khi đối chiếu, không tự suy đoán. Dashboard và MCP dùng cùng quy tắc. Các hạn mức thanh toán là tham khảo; lịch tất toán/đảo nợ cần nghiệp vụ riêng. Dùng tên ví thay số tài khoản, không phân biệt chữ hoa/thường. Mốc ví bằng số dư hiện tại trừ biến động đã ghi của ngày tại thời điểm cập nhật. Chỉ giao dịch đã gán ví mới tác động đến số dư ví.

### Ví mặc định

- Nhắn “Đặt VCB làm ví mặc định” hoặc “Bỏ ví mặc định”. Trong Ví của tôi, nút bên cạnh tên ví chỉ điền câu vào chat; xem lại rồi xác nhận. Dùng tên ví, không nhập số tài khoản.
- Chat thường (kể cả nhiều khoản) và MCP record_transaction: giao dịch thu/chi hôm nay theo giờ Việt Nam thiếu ví dùng preferences.defaultWallet. Tên ví nói rõ luôn được ưu tiên. Không áp dụng cho dữ liệu cũ, ảnh OCR, tệp nhập, thẻ, hoàn tiền, khoản vay hay chuyển nội bộ. Chưa khai số dư thì hiện chưa biết, không tự tạo mốc 0.
- update_financial_preferences nhận riêng defaultWallet hoặc clearDefaultWallet=true. Đọc bằng list_financial_records kind preferences. Đổi ví không sửa giao dịch hoặc số dư cũ. Gửi lại cùng requestKey trả biên nhận gốc dù sau đó đổi ví.
