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
