# Cú Quản Gia Thu Chi · kế hoạch giao diện

Mục tiêu: nhìn số dư trong một nhịp, thêm một khoản bằng một tay và biết rõ khi nào tiền đã được ghi. Cú đeo kính vàng xuất hiện ở điểm bắt đầu và lúc cần hướng dẫn. Không dùng điểm số hay bảng xếp hạng cho việc chi tiền.

| Đợt | Màn hình | Thiết kế và tiêu chí nghiệm thu |
| --- | --- | --- |
| 1 · Nhận diện | Biểu tượng, đăng nhập, trang chủ | Cú trắng trên nền xanh đêm, tiêu đề tương phản, nút chính vàng. Ẩn được tiền; số dư chưa có chỉ hiện một nút thiết lập. |
| 2 · Dùng hằng ngày | Lịch, Thu chi, chat | Ngày chọn xanh lam, ngày hiện tại viền riêng, thu và chi có dấu, nút và tab phản hồi khi chạm. Chat nền thoáng, mic tạo nháp. Không che ô nhập khi mở bàn phím. |
| 3 · Ảnh và cài đặt | Ảnh trên iPhone, phân loại, biểu mẫu, chế độ tối | Bật theo từng tài khoản. Chỉ quét khi app hoạt động, đọc liên tiếp từng đợt 20 ảnh mới. OCR và phân loại trên máy. Tự ghi khoản chi rõ ràng, có danh mục, không trùng. Ảnh thiếu thông tin hoặc nghi trùng chờ hỏi trong chat; quét lại hôm nay chỉ tạo nháp. Không dùng số dư hay phí làm số tiền giao dịch. Chỉ gửi mã giao dịch do app tạo, ngày, số tiền và danh mục cho khoản tự ghi; lưu sổ và thẻ chat trong cùng giao dịch máy chủ. Ví mặc định chỉ áp dụng cho hôm nay. Có thể dọn ảnh đã ghi trong khi chờ phân loại ảnh khác; đối chiếu lại trước khi hỏi xóa. Dọn ảnh cần xác nhận, bảo vệ ảnh đang chờ. |
| 4 · Kiểm tra trên máy thật | iPhone, iPad và Android | Xác minh quyền Ảnh giới hạn, ảnh mờ, trùng, từ chối xóa, khóa màn hình, đọc bằng VoiceOver, chữ lớn, giảm chuyển động; đo độ mượt khi lịch dày. |
| 5 · Hoàn thiện | Công nợ, cho vay, đáo hạn, phường, ngân sách, nhắc hạn | Thiết kế từng trạng thái rỗng và quá hạn, hiển thị hạn gần nhất trước, thêm lối sửa nhanh. Kiểm tra số liệu trước và sau khi chỉnh sửa, không dùng màu làm tín hiệu duy nhất. |

Màu chính: xanh đêm #112962, xanh lam #2055CE, vàng #FFCF49, nền #F2F5FF. Kiểu chữ Roboto có dấu tiếng Việt. Thẻ bo 22 px, ô nhập 16 px. Chuyển tab 240 ms, nhấn 75 ms; tôn trọng thiết lập giảm chuyển động.

## Chat tự nhiên, ảnh và tin chủ động

- Trong lượt chat, Cú được gọi nhiều công cụ đọc sổ qua nhiều bước rồi tự viết câu trả lời (`ai_agent.go`). Thao tác ghi vẫn qua đề xuất có chữ ký và bước xác nhận.
- App gọi `POST /api/v1/ai/chat?turn=long` để một lượt được tối đa 100 giây. Máy chủ cũ bỏ qua tham số này.
- Khi Cú đang trả lời, người dùng gửi tiếp được chữ và ảnh. Mỗi tin giữ ảnh riêng và được gửi theo thứ tự.
- Mỗi lượt nhận tối đa 8 ảnh, PNG hoặc JPEG, tổng 2,5 MB. App chia đều dung lượng cho từng ảnh. Máy chủ cũ chỉ nhận 4 ảnh PNG, nên phải đưa máy chủ lên trước app.
- Ảnh chuyển khoản đã ghi hiện trong thread và được giữ một bản trên máy. Ảnh không đồng bộ sang thiết bị khác. Quét nền không hiện thanh tiến trình; nút chổi trong chat mở phần dọn ảnh chụp màn hình.
- Máy chủ viết tin chủ động vào chat hôm nay: 8–11 giờ khi có khoản cần trả trong 3 ngày hoặc nhóm chi cần để ý, 19:30–21:30 để tổng kết ngày. Mỗi khung tối đa một tin, nội dung tính từ sổ và không gọi AI. Tắt cho từng người bằng `PUT /api/v1/proactive`, tắt toàn máy chủ bằng `CU_PROACTIVE=0`.
- Tin chủ động chưa tự tạo thông báo đẩy. Thông báo trên máy vẫn là lịch cục bộ, cần người dùng bật.

## Tổng quan tiền và nợ

- “Tiền thực tế” là số dư đã xác nhận cộng các khoản đã ghi. Nếu số này âm thì hiện “Cần đối chiếu”.
- “Tổng nợ” hiện lớn, màu đỏ. “Lãi phải trả” = “Lãi đã trả” + “Lãi còn phải trả”; khoản chưa có lịch trả được báo riêng, không tính là 0.
- Dự báo cuối tháng dưới 0 hiện thành cảnh báo “Thiếu hụt”, không phải số dư âm.
