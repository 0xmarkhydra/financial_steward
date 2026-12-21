# Hạng mục và chi tiêu theo ngày

| Người dùng muốn | Cách xử lý | Điều kiện nghiệm thu |
|---|---|---|
| Thêm hạng mục con | Chọn nhóm cha, nhập tên con với Cú. MCP `create_category`: kind, name là đường dẫn đầy đủ. | Không ghi giao dịch; gửi lại cùng requestKey không nhân đôi. |
| Sửa một mục | MCP `edit_category`: kind, name, newName. Đổi tên hoặc chuyển đường dẫn. | Chỉ đổi đường dẫn khớp, không đổi khoản thu cùng tên bên chi. Không gộp ngầm. |
| Đổi cả nhánh | Chọn rõ “Đổi cả nhánh”, includeChildren=true. | Chuyển đường dẫn con đã lưu, giao dịch, tiền hoàn, ngân sách và quy tắc liên quan cùng lần lưu. Nếu xung đột, hủy cả lần đổi. Không đổi cây chuẩn cho mọi tài khoản. |
| Sửa một giao dịch | Mở ngày, chọn khoản rồi chỉnh sửa. | Không đổi tên danh mục, không sửa các giao dịch khác. |
| Xem tháng | Thu chi › Chi theo hạng mục. Mặc định ba nhóm chi ròng cao nhất, mở rộng để xem hết. | Chỉ lấy khoản đã ghi của tháng đang chọn. Không cộng hai lần nhóm cha và con. |
| Xem từ chat | Chạm thanh nhóm hoặc Xem toàn bộ theo ngày. | Giữ khoảng ngày trên báo cáo mới. Dùng dữ liệu hiện có trong sổ, nên số có thể thay đổi sau khi sửa. |
| Xem lịch sử một mục | Chọn hạng mục chi › Xem chi tiêu theo ngày. | Bao gồm nhánh con. Ngày mới nhất trước, tổng từng ngày và tổng kỳ. |

Chi ròng = chi thực tế gồm chi thẻ và phí chuyển tiền, trừ khoản hoàn theo ngày nhận. Không tính số tiền chuyển nội bộ hay thu nhập. Ví dụ hai chuyến 250.000 và 130.000, hoàn 10.000: Đi lại 370.000. Nếu hoàn vượt chi, giữ số âm; tỷ lệ trong tổng quan tháng tính trên các nhóm có chi ròng dương.

Hai công cụ MCP yêu cầu quyền ghi. Gửi confirmed=false và requestKey để xem trước. Khi người dùng đồng ý, gửi lại cùng tham số với confirmed=true, previewRevision và previewToken. Sổ đã đổi thì tạo lại bản xem trước. Chat trong app dùng manage_category chung nghiệp vụ. Gộp, lưu trữ và khôi phục vẫn dùng manage_category.

## Kiểm tra chất lượng ghi sổ · 19/12/2026

Kiểm tra ba lớp độc lập: đối chiếu ý định với đề xuất AI; sau khi ghi, đọc lại giao dịch theo ID, kiểm tra loại, đường dẫn, ví, số tiền và ngày; đối chiếu chi ròng với nhóm báo cáo cùng kỳ. Tên hợp lệ không chứng minh AI đã hiểu đúng mục đích. Không dùng nhãn giao dịch cũ làm danh mục mới.

- Chat AI: ưu tiên hạng mục cá nhân đang dùng, ngân sách và quy tắc của tài khoản. Tên ngắn trùng nhiều nhánh phải hỏi. Sai loại, sai đường dẫn hoặc đã lưu trữ thì không tự ghi. Kiểm tra cả khoản đơn, thẻ, chia tiền, nhóm khoản và khi đổi hạng mục giao dịch. Sửa một khoản không tự tạo quy tắc cho lần sau.
- Ca kiểm thử mô hình thật: 9/9 thao tác và 5/5 ca kiểm tra phân loại đạt trong một đợt với dữ liệu tổng hợp. Không suy ra tỷ lệ chính xác chung. Câu ngắn dùng khoảng 4.500 token đầu vào thay vì khoảng 18.000. Lượt không khớp tiền phải quay về agent đầy đủ trước khi tạo đề xuất.
- API thực, một chuỗi thử trước/sau: taxi 73.000 (13,85 / 11,96 giây), trà sữa 45.000 (3,15 / 1,94 giây), tổng 118.000 (2,26 / 2,13 giây). Thời gian gồm đọc phiên bản sổ và gọi chat từ máy thử, không tính tải giao diện. Lưu riêng 0,13–0,21 giây sau cập nhật.
- Còn thiếu: đo riêng độ trễ lượt đầu và lượt tiếp theo, thời gian chờ nhà cung cấp, phân vị p50/p95 và tỷ lệ phải sửa danh mục sau khi ghi. Chỉ đo số liệu tổng hợp, không ghi nội dung chat hoặc chi tiết giao dịch vào log. Kiểm tra riêng các luồng ngoài chat như nhập tệp và MCP trực tiếp, nhất là tên cũ. Không tự đổi lịch sử khi chưa xem trước tác động.

**Tra danh mục trong chat:** “Cú có những danh mục gì?” hoặc “Xem toàn bộ danh mục thu chi” đọc bộ mặc định dùng chung với MCP, tách nhóm chi, thu và nghiệp vụ nợ. Phần riêng dùng danh mục, ngân sách và quy tắc của tài khoản. Không lấy tên giao dịch hôm nay làm danh mục mới. Danh sách dài có chỉ dẫn mở phần cài đặt. Kiểm tra bằng `categoryCatalogReads` và `TestChatCatalogIsNotTransactionHistory`.
