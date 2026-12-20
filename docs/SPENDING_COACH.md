# Cố vấn chi tiêu — Cú, MCP và web

## Đã triển khai
- Khi ghi **khoản chi**, người dùng có thể phân loại `thiết yếu/linh hoạt` và động lực `đã lên kế hoạch / bốc đồng / khuyến mãi / cảm xúc / giao tiếp xã hội`. Hai trường tùy chọn để tương thích giao dịch cũ.
- Trang **Thói quen chi tiêu** trong sidebar và thanh điều hướng điện thoại, liên kết nhanh từ trang Tổng quan.
- Phân tích tiền chi thiết yếu, tiền chi linh hoạt và khoản chưa gắn nhãn (tạm tính vào linh hoạt để không đề xuất quá nhiều), cùng lượng chi do mua bốc đồng/cảm xúc/khuyến mãi.
- Hạn mức ước tính hàng tháng = `max(0, thu nhập khai báo - dự phòng - trả nợ tối thiểu - chi thiết yếu dự kiến)`.
- Tiền chi linh hoạt còn lại = hạn mức trừ chi linh hoạt, khoản chưa phân loại, và phần chi thiết yếu vượt dự kiến. Chia số còn lại cho ngày còn lại **kể cả hôm nay** để có giá trị tham khảo/ngày.
- Theo dõi nhịp chi trong tháng và cảnh báo khi tốc độ chi có thể vượt mức; cảnh báo thiếu thu nhập dự kiến cho các khoản ưu tiên.
- Gợi ý hạn mức theo tỉ lệ danh mục từ tối đa **ba tháng hoàn tất**; nếu chưa có lịch sử dùng số liệu tháng đang chạy và báo rõ ít dữ liệu.
- Nút **Dùng hạn mức** chỉ ghi hạn mức nhóm khi người dùng xác nhận, không tự chuyển khoản hoặc vay.
- Trợ lý trong app có thêm thông điệp về chi tiêu/ngân sách; MCP bổ sung công cụ **read-only** `analyze_spending_behavior`, chỉ xuất báo cáo tổng hợp, không xuất ghi chú hay từng giao dịch.
- Backend Go và frontend đều xác thực giá trị nhãn; dữ liệu version 1 cũ tương thích.

## Luồng tư vấn trong chat

1. Khi người dùng hỏi “Lương của mình đủ mua máy 8 triệu không?” hoặc “Lập ngân sách sinh hoạt cho tháng này”, gọi `analyze_spending_behavior`. Phân biệt câu hỏi với lệnh đặt ngân sách hoặc ghi giao dịch.
2. Hỏi dữ liệu thiếu, từng câu một. Thu nhập tháng là tiền dự tính, không thay thế số dư hiện tại. Chi thiết yếu là phần ngoài lịch. Không tự coi giao dịch chưa phân loại là chi thiết yếu.
3. `dailyLimitWithinCashAndPlan` là mức tham khảo mỗi ngày: lấy số nhỏ hơn giữa phần linh hoạt còn lại và tiền hiện có sau các nghĩa vụ, dự phòng, mục tiêu, chi thiết yếu. Chia cho số ngày còn lại kể cả hôm nay, làm tròn xuống. Không tính tiền chưa về. Nếu thiếu thu nhập, số dư hoặc lịch trả chưa đủ, trả null thay vì khẳng định còn tiền.
4. So sánh với tối đa 10 hạn mức đang sát ngưỡng hoặc vượt nhiều nhất. Mỗi tháng dùng lại hạn mức, tính lại chi ròng theo ngày. Không cộng ngân sách cha với con. `categorySuggestions` là gợi ý cho tối đa 6 nhóm, không phải hạn mức đã lưu. Nếu chỉ có dữ liệu tháng này, phải nói rõ. Mức đề xuất không vượt chi trung bình quan sát được.
5. Chỉ khi người dùng yêu cầu đặt hạn mức mới dùng `set_budget`. Ví dụ “Đặt ngân sách ăn uống 3 triệu mỗi tháng”. Khi user sửa số tiền, cập nhật hạn mức cùng danh mục. Không thay đổi giao dịch cũ.

## Kiểm tra trước phát hành

- Lương chưa về, có khoản nợ sắp đến hạn: không dùng dự thu để nâng mức chi.
- Chi 150.000đ cà phê, hoàn 20.000đ, hạn mức Ăn uống 100.000đ: vượt 30.000đ. Tháng sau còn 100.000đ nếu chưa chi.
- Không có lịch sử: không bịa tỷ lệ. Một lần mua cà phê không phải cơ sở để phân bổ cả tháng cho cà phê.
- Các mức là ước tính theo sổ. Các khoản chưa khai báo không được tự động biết.

## Nhắc ngay trên biên nhận

Khi chi ròng của nhóm tăng qua 80%, chạm 100% hoặc vượt hạn mức tháng, biên nhận báo số còn lại, mức đã dùng hết hoặc phần vượt. Một lô vượt nhiều mốc chỉ báo mốc cao nhất của từng nhóm. Không nhắc lại khi vẫn ở cùng khoảng. Nếu hoàn tiền kéo nhóm xuống dưới ngưỡng, lần chi vượt lại có thể phát cảnh báo mới. Quy tắc nhắc tháng do người dùng tạo với cùng nhóm và mức được ưu tiên thay thông báo tự động. Đây là phản hồi trong ứng dụng, không gửi thông báo ngoài màn hình khóa.
