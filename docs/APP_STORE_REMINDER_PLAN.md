# Kế hoạch App Store và nhắc việc qua chat

Không đưa dữ liệu thật, khóa API hay chứng chỉ vào Git.

## Kiểm tra ngày 19/12/2026

- API và web Railway staging đã triển khai. Kiểm tra HTTP với tài khoản tạm trên API công khai: cookie web, chặn nhầm tài khoản, gửi lại không trùng, lịch tháng 31/1 → 28/2 → 31/3, sửa và xóa có kiểm tra phiên bản đều đạt. Tài khoản tạm đã xóa. Chưa chứng minh giao thông báo trên thiết bị.
- Bản 1.0.0+34 có CodePush stable iOS #101 và Android #100. Flutter 172/172; Go với PostgreSQL tạm và go vet đạt. CodePush không thay thế xét duyệt trên cửa hàng.
- ChatGPT: máy chủ công bố 4 công cụ lời nhắc trong 51 công cụ. Quyền riêng `reminders:manage` không tự thêm cho phiên cũ khi làm mới danh sách. Xem [hướng dẫn kiểm tra](CHATGPT_MCP_OAUTH.md). Cần kiểm tra trong phiên ChatGPT mới được cấp quyền và Claude.
- Chưa nghiệm thu thông báo cục bộ trên iPhone thật. Android chưa có thông báo hệ thống. Chưa có tiến trình gửi APNs. Các tiêu chí nghiệm thu cuối tài liệu vẫn áp dụng.

## Lịch sử — 13/12/2026

- App Flutter có danh sách kỳ hạn và giao diện chat. Nhánh thử nghiệm yêu cầu đồng ý trước mỗi lần gửi hội thoại nhắc việc tới API AI, hỗ trợ trả lời câu hỏi bổ sung, chặn gửi đồng thời và thoát phiên khi API trả 401. Đề xuất giờ Việt Nam có thể được xác nhận và lưu qua luồng chống trùng hiện có; thời gian không phù hợp được chuyển sang tạo thủ công. Kiểm thử giả gồm hủy, đổi phiên trước xác nhận và mất phản hồi; khi lưu lỗi, chat hướng dẫn kiểm tra yêu cầu chờ trước khi tạo lại. Chưa thử OpenAI thật hoặc iPhone. Chat khác vẫn dùng quy tắc.
- Backend local có hàm thử gọi OpenAI Responses để nhận đề xuất tạo lời nhắc một lần, kiểm tra cấu trúc và thời gian; có truyền ngữ cảnh nhiều lượt với giới hạn độ dài, chỉ mới thử với HTTP server giả. Endpoint yêu cầu phiên và cờ đồng ý, mặc định tắt; code hỗ trợ cấu hình `AI_REMINDERS_ENABLED=1`, `OPENAI_API_KEY`, `OPENAI_MODEL` trên server. Client chờ AI tối đa 30 giây, dài hơn giới hạn xử lý server 24 giây; các API khác giữ 15 giây. Kiểm thử giả xác minh endpoint dùng bộ đếm trước khi gọi nhà cung cấp. Chưa triển khai hay kiểm thử thật. Không bật với dữ liệu thật ở trạng thái này.
- Đã thử bộ đếm trên PostgreSQL: tối đa 20 yêu cầu trong 24 giờ theo tài khoản, 1.000 yêu cầu tổng trong 24 giờ; thử 30 yêu cầu đồng thời cùng tài khoản và giới hạn tổng qua 51 tài khoản. Chưa kiểm thử đồng thời ở ngưỡng tổng, reset/xóa tài khoản hoặc cơ chế chặn lạm dụng đăng ký nhiều tài khoản. Đây không phải ngân sách chi phí hoàn chỉnh.
- Mã Flutter local có giao diện tạo, xem, sửa, xóa lời nhắc thủ công một lần theo giờ Việt Nam; có bước xác nhận. Khi xác nhận lại yêu cầu đã lưu nhưng quá hạn, app cảnh báo không đặt thông báo và hướng dẫn sửa giờ. Chưa kiểm thử giao diện mới với API staging hay iPhone thật.
- Kết nối ChatGPT qua MCP là luồng riêng bên ngoài app, chưa có công cụ tạo lời nhắc và chưa được xác minh thực tế. Đã sửa hai tài liệu từng mô tả sai rằng MCP chỉ đọc: code local có quyền ghi tài chính khi được cấp `finance:write`. Cần rà soát giao diện, consent, scope, xác nhận từng thao tác và bản triển khai trước phát hành.
- Đang thử nghiệm thông báo cục bộ trên iPhone: người dùng chủ động bật/tắt; nội dung thông báo không chứa dữ liệu tài chính. Có xử lý hiển thị khi app mở nếu delegate thông báo không bị thành phần khác chiếm. Đây chưa phải push từ server, chưa kiểm thử trên iPhone thật; Android chưa có tính năng này.
- Backend local có API lưu lời nhắc một lần theo tài khoản và snapshot tối đa 50 lời nhắc tương lai gần nhất. API từ chối tạo hoặc sửa sang giờ đã qua; yêu cầu đã lưu vẫn có thể được xác nhận lại sau hạn mà không tạo trùng. Đã kiểm thử HTTP và PostgreSQL tạm. GET `/api/v1/reminders` chưa xác thực trên staging trả 404; chưa xác minh endpoint trên staging, nối chat hay gửi thông báo.
- Backend local có bước thử đăng ký và hủy token APNs theo tài khoản và phiên; đăng xuất/xóa phiên xóa liên kết qua khóa ngoại, tài khoản khác không thể chiếm hoặc hủy token đang liên kết. Go tests với PostgreSQL tạm đạt; chưa có app gọi API, xử lý tắt thông báo khi offline, worker gửi push hoặc kiểm thử APNs thật. Phiên hết hạn chưa bị xóa tự động: worker tương lai phải kiểm tra hạn phiên, không gửi chỉ vì còn hàng thiết bị.
- Có hàm gửi APNs thử nghiệm độc lập với payload chung, chọn sandbox/production và không theo chuyển hướng. Client thử nghiệm yêu cầu TLS thương lượng HTTP/2 trước khi gửi, kết nối trực tiếp không qua proxy; kiểm thử với server TLS cục bộ gồm HTTP/2, HTTP/1 và chứng chỉ không tin cậy. Client này chưa nối vào worker, chưa kiểm thử APNs thật. Phản hồi không phải HTTP/2 từ client khác được ghi là không xác định. Có hàm ký JWT ES256 và bộ nhớ token làm mới sau 50 phút, thử bằng khóa sinh tạm và kiểm tra đồng thời; chưa nối cấu hình khóa hay vận hành nhiều tiến trình. Chưa có worker tự chạy; HTTP 200 chỉ xác nhận APNs nhận yêu cầu, không chứng minh thiết bị nhận được.
- Có bảng và hàm thử đưa lời nhắc đến hạn vào hàng đợi theo thiết bị, phiên còn hạn và phiên bản lời nhắc; PostgreSQL tạm kiểm tra thêm và nhận đồng thời, bỏ qua phiên hết hạn và phiên bản cũ. Có thử khôi phục lượt nhận chưa bắt đầu sau 30 giây, chặn lượt nhận cũ bằng thế hệ; lượt đã bắt đầu không tự thử lại vì kết quả gửi có thể không rõ. Luồng nhận, gửi và ghi kết quả đã được nối trong kiểm thử APNs giả, gồm hủy kết nối; chưa được nối với gửi thật. Thử nghiệm hiện kiểm tra lại và giữ khóa phiên, thiết bị, lời nhắc trong khi gửi; kiểm thử PostgreSQL xác nhận đăng xuất phải chờ trong một tình huống. Giữ khóa qua mạng có thể làm chậm thao tác hoặc gây deadlock, cần giới hạn tải và kiểm thử đồng thời trước khi bật. Hủy kết nối, hết hạn tự nhiên, Apple giao muộn và kết thúc tiến trình vẫn cần đánh giá; không thể thu hồi thông báo APNs đã nhận. Nếu tiến trình chết trước khi ghi, lượt bắt đầu vẫn chưa có kết quả. Hiện chỉ xét năm phút gần nhất như giới hạn thử nghiệm. Chưa có tiến trình tự chạy; cần chính sách lỗi và tránh gửi trùng với lịch cục bộ.
- Đã tái hiện và xử lý trong PostgreSQL tạm trường hợp cùng tài khoản đổi phiên: mục chưa bắt đầu được chuyển sang phiên thiết bị hiện tại, lượt nhận cũ bị vô hiệu. Trường hợp đã bắt đầu rồi xóa phiên và đăng ký lại thiết bị từng gây gửi hai lần; mã thử hiện lưu dấu lượt bắt đầu bằng hash token độc lập với phiên để chặn gửi lại, xóa dấu theo lời nhắc/tài khoản. Kết quả APNs giả được ghi vào dấu này khi phiên bị xóa giữa lúc gửi; chưa kiểm thử APNs thật. Đây là dữ liệu liên kết thiết bị, cần rà soát thời hạn lưu và quyền riêng tư. Chưa chứng minh mọi trường hợp đồng thời, chưa giải quyết khoảng hở gửi sau đăng xuất; nếu lời nhắc hoặc tài khoản bị xóa khi đang gửi, dấu và kết quả cũng bị xóa.
- Đã tái hiện với HTTP và PostgreSQL tạm: nếu phiên cũ hết hạn mà chưa bị xóa, tài khoản khác đăng nhập trên cùng thiết bị nhận 409 khi đăng ký cùng token. Cần thiết kế chuyển chủ sở hữu an toàn, xử lý phiên hết hạn và thử đồng thời chuyển tài khoản; không tự chuyển chỉ vì biết token khi chưa giải quyết xác minh thiết bị và rủi ro gửi nhầm.
- Hướng cần kiểm chứng trước khi nối app: gắn đăng ký với danh tính cài đặt và bằng chứng sở hữu được lưu an toàn trên thiết bị; bảo vệ thứ tự thao tác để yêu cầu cũ không giành lại token sau khi đổi tài khoản. Mất/cài lại app, token APNs đổi, xóa app và thiết bị dùng chung cần luồng phục hồi rõ ràng. Bí mật cài đặt tự tạo không tự chứng minh ứng dụng hợp lệ với server; đánh giá thêm xác thực ứng dụng, giới hạn đăng ký và kịch bản chiếm đăng ký ban đầu. Đây là thiết kế, chưa triển khai hay chứng minh an toàn.
- `PUT /state` thay toàn bộ trạng thái; client cũ có thể làm mất trường mới. Không lưu lời nhắc mới vào đó nếu chưa giải quyết tương thích dữ liệu.
- Đã đăng ký App ID `cloud.financialsteward.app` trong Apple Developer của LYNX, bật capability Push Notifications. Hồ sơ App Store Connect `Quản Gia Tài Chính` đã được tạo (Apple ID 6846771279), trạng thái iOS 1.0 Prepare for Submission, chưa có build. Apple báo không lưu được cài đặt quyền truy cập và hiện tất cả người dùng tổ chức có quyền truy cập ứng dụng. Chưa thấy profile ký tương thích trên máy. Capability không chứng minh push đã hoạt động.
- Máy có danh tính ký Apple Distribution hợp lệ cho team LYNX `5SW8LWW4HW`; chưa chứng minh profile tương thích hoặc ký/archive thành công cho bundle mới.
- Kiểm tra lại ngày 14/12: không thấy profile cục bộ cho bundle này; iPhone 15 Pro Max hiện `unavailable`. `flutter build ios --release --no-codesign` thành công với cây mã hiện tại, không cấu hình `API_URL`; đây chỉ là bản biên dịch không ký, không cài được và không chứng minh archive, TestFlight hay kết nối API.
- App dùng `UserDefaults` để lưu trạng thái thông báo; bản release không ký đã có manifest riêng khai báo lý do `CA92.1`, được kiểm tra ngay trong app bundle. Flutter test 93/93 đạt. Cần rà soát toàn bộ API yêu cầu lý do, dữ liệu thu thập, SDK và bản archive cuối; khai báo này không chứng minh hồ sơ riêng tư App Store đã hoàn chỉnh.
- Apple Developer liệt kê ba khóa APNs team-scoped, trong đó hai khóa hỗ trợ sandbox và production. Chưa xác minh có bản private key, chưa dùng lại hay tạo khóa mới; không sửa hoặc thu hồi khóa của ứng dụng khác.
- Kiểm thử local gần nhất: Flutter 93/93; web 96/96, TypeScript, Go với PostgreSQL tạm và `go vet` đạt trước các thay đổi phiên gần nhất. Trước các thay đổi Flutter/backend mới nhất: iOS 17/17 XCTest trên simulator riêng; riêng giao diện lời nhắc đạt 16/16 khi chạy theo múi giờ New York, gồm trường hợp chuyển giờ mùa hè. Kiểm thử smoke dùng server giả 7/7; browser với API giả đạt 4 tình huống web và 6 tình huống mô phỏng native trước các thay đổi mới nhất. Vẫn cần kiểm tra API thật, Keychain và thông báo trên iPhone thật.
- Đã build iOS release 0.3.0 (3) không ký trên bản sao tạm, dùng API giả, trước các thay đổi mới nhất. Đây không phải IPA TestFlight; cần build lại và rà soát privacy manifest trong archive phát hành cuối.
- Simulator iPhone 16 Pro/iOS 18.1: bản debug trước các thay đổi mới nhất, dùng API giả, mở được dữ liệu mẫu, lịch, chat theo quy tắc và danh sách kỳ hạn cũ. Chưa kiểm thử màn lời nhắc cá nhân mới, API thật, thông báo nền hay thiết bị thật.
- API staging đã được thử bằng tài khoản ngẫu nhiên: đăng ký, đọc/ghi state, xóa tài khoản và kiểm tra phiên cũ bị từ chối. Chưa xác minh bản sao lưu hoặc kết nối từ iPhone.
- Chưa chạy `smoke:staging` đầy đủ: script đăng ký OAuth client tồn tại độc lập với tài khoản thử và chưa có bước xóa client. Script hiện yêu cầu chọn tham gia rõ ràng trước khi gửi request và báo lỗi nếu không xác nhận được xóa tài khoản; kiểm thử an toàn `node --test scripts/staging-smoke.check.mjs` đạt 7/7 với server giả cục bộ. Client OAuth vẫn tồn dư nếu chọn chạy thật.
- Xóa tài khoản đã có luồng xác nhận; phiên và bản nháp trên RAM được dọn cả khi Keychain báo lỗi, kèm cảnh báo. Test giả lập bảo vệ một số tình huống xóa Keychain, khôi phục 401 và chuyển phiên trong cùng một `Book`; chưa chứng minh an toàn giữa nhiều instance hoặc trên thiết bị thật. Theo đường mã, xóa bản nháp cũ cũng có thể đụng bản nháp của phiên mới cùng tài khoản; chưa tái hiện qua UI. Cần kiểm thử xóa dữ liệu, phiên và bản sao lưu từ đầu đến cuối trên môi trường thật.
- Chưa an toàn để phát hành: khi đồng bộ thông báo gặp 401, code local thử xóa lịch và phiên lưu trên thiết bị, thoát phiên hiện tại và cảnh báo nếu dọn thất bại; không xóa lịch khi mất mạng. Flutter test giả lập xác minh nhánh thoát phiên và bảo vệ phiên mới, chưa thay thế kiểm thử Keychain và thông báo trên iPhone. Phiên lưu định dạng cũ vẫn thiếu chủ sở hữu khi khôi phục gặp 401; lịch thông báo chung có thể tiếp tục hiện. Cần xử lý và kiểm thử cả chuyển tài khoản, lỗi mạng, xóa Keychain đang chờ và khôi phục phiên trên iPhone thật.
- Cụ thể, Keychain phiên cũ chỉ lưu token; lịch iOS và lease được phân theo ID tài khoản. Với phiên mới lưu trên iOS, mã thử lưu thêm ID và lease, dùng lease đó để dọn lịch khi khôi phục gặp 401; nếu dọn lỗi thì giữ phiên lưu để thử lại. Flutter test giả xác minh dọn lịch, lỗi dọn và lease phiên mới đã thay thế. Chưa xác minh Keychain/notification thật, chuyển phiên đồng thời giữa các instance hoặc mọi thứ tự thao tác. Token định dạng cũ vẫn không có ID/lease; không thể suy ra chủ lịch khi 401. Không xóa toàn bộ lịch vì có thể xóa lịch phiên khác. Cần xử lý chuyển đổi an toàn trước phát hành.
- Phiên token cũ còn hiệu lực được chuyển sang định dạng có owner/lease khi khôi phục. Tuy nhiên lease mới chưa gắn với lịch iOS cho tới thao tác thông báo tiếp theo: nếu phiên hết hạn trước đó, kiểm thử giả xác nhận dọn lịch thất bại và giữ lại phiên lưu. Đây vẫn là rủi ro cần xử lý, không coi chuyển đổi là giải pháp hoàn chỉnh; chưa thử trên iPhone.
- Đã tái hiện phản hồi 401 khôi phục của `Book` cũ xóa phiên đã ghi bởi `Book` mới; một phản hồi thành công đến muộn cũng có thể mở lại phiên cũ. Code thử nay so sánh giá trị lưu, tuần tự hóa xóa/ghi trong cùng Dart isolate và kiểm tra lại sau khi tải dữ liệu; Flutter test giả cho hai tình huống này đạt. Chưa chứng minh mọi thứ tự thao tác, an toàn giữa isolate/tiến trình hoặc trên thiết bị thật.
- `dart analyze` chạy được với một thông tin lint; `flutter analyze --no-pub` vẫn lỗi do SDK chính thiếu snapshot analyzer. SDK Shorebird cùng phiên bản từng chạy analyzer trên bản sao tạm và báo một lint info, nhưng không chứng minh SDK chính đã sửa.
- Cây làm việc có thay đổi chưa commit. Giữ nguyên, rà soát trước khi chọn nội dung phát hành.
- Web local đã chặn nhập backup khi dữ liệu hiện tại có trường không được phiên bản ứng dụng nhận diện; bổ sung kiểm tra nợ, thanh toán và kích thước trước khi gửi. Chưa kiểm thử khôi phục qua UI/server thật.
- Kiểm thử browser với API/SecureStorage giả gồm chuyển tài khoản và lỗi xóa token; không thay thế kiểm thử Keychain trên máy thật. Token đã bị server từ chối có thể còn trong kho thiết bị tới lần đăng nhập mới; thao tác xóa kho bị treo có thể giữ màn hình chờ.

## Phạm vi đề xuất

1. Mỗi người dùng đã đăng nhập có thể chat trực tiếp trong ứng dụng với AI thật để tạo, xem, sửa và hủy lời nhắc của chính mình, kể cả lời nhắc tự đặt. Không yêu cầu tài khoản ChatGPT riêng. Trợ lý hỏi lại khi thiếu ngày, giờ hoặc nội dung; trình bày bản tóm tắt và chỉ thay đổi sau khi người dùng xác nhận.
2. Có thể nhắc các kỳ hạn tài chính đã có như khoản nợ, khoản phải thu, thu/chi dự kiến và phường. Loại kỳ hạn, thời điểm và chu kỳ cần xác nhận với chủ sản phẩm.
3. Người dùng chủ động bật/tắt thông báo; nội dung mặc định trên màn khóa không lộ tên khoản hoặc số tiền. Xử lý trường hợp từ chối quyền và hướng dẫn bật lại.
4. Dùng OpenAI cho trợ lý; chủ sản phẩm tự cấu hình khóa trên server, không đưa vào ứng dụng hoặc Git. Chỉ gửi dữ liệu tối thiểu sau khi người dùng đồng ý. Không cấp quyền ghi tài chính rộng cho AI chỉ để tạo lời nhắc.

## Các giai đoạn

### 1. Chốt phạm vi và tài khoản

- Chủ sản phẩm xác nhận đã có Apple Developer; App Store Connect đăng nhập được và đã tạo hồ sơ mới. Cần xác minh team ký, profile và quyền truy cập thực tế.
- Chủ sản phẩm chọn OpenAI và tự cấu hình khóa; cần hoàn thiện chính sách chia sẻ dữ liệu và chi phí vận hành trước khi dùng thật.
- Chủ sản phẩm yêu cầu thông báo nhiều thiết bị. Bản thử cục bộ hiện tại chưa đáp ứng: thay đổi từ thiết bị khác chưa phản ánh tới lần mở và đồng bộ tiếp theo. Cần push APNs, đăng ký thiết bị và vận hành backend; không coi prototype cục bộ là hoàn thành yêu cầu.

### 2. Xây dựng chat và lời nhắc

- Lưu lời nhắc có cấu trúc theo tài khoản, gồm thời điểm, múi giờ, chu kỳ và trạng thái; thiết kế lưu trữ tương thích với client cũ.
- Web local đã có bản sao tài chính v2 và kiểm tra bản legacy thiếu dữ liệu; cả hai chưa gồm lời nhắc hoặc nhật ký. Trước phát hành cần thiết kế xuất/khôi phục nhất quán những dữ liệu này, để client cũ từ chối định dạng mới thay vì bỏ qua lời nhắc. Chỉ báo khôi phục thành công sau xác nhận của server; kiểm thử cả luồng UI/server thật.
- Luồng xóa dữ liệu tài chính legacy không xóa lời nhắc, nhật ký hoặc biên nhận MCP. Chốt phạm vi xóa và thời hạn lưu backup; không mô tả là đã xóa toàn bộ khi chưa xác minh. Bảo toàn khả năng chống thực hiện lại yêu cầu cũ khi xử lý biên nhận.
- Khôi phục phải kiểm tra dữ liệu và xung đột sau bước xem trước, ghi nguyên tử, bảo toàn revision tăng dần và chống tạo trùng; kiểm thử giao dịch đồng thời, rollback và quyền tài khoản trước khi dùng thật.
- Chốt giới hạn số lượng và thời hạn lưu mã chống gửi trùng. Danh sách hiện phân trang nhưng không phải snapshot: dù mọi trang đều thành công vẫn có thể thiếu hoặc chứa dữ liệu cũ khi có thay đổi đồng thời. Không dùng danh sách đó để hủy hàng loạt lịch chờ trước khi có cơ chế đồng bộ nhất quán.
- Tách quyền thao tác lời nhắc khỏi quyền ghi dữ liệu tài chính; xác thực người dùng, kiểm tra dữ liệu, xác nhận trước mọi thao tác tạo/sửa/hủy.
- Thiết lập, cập nhật và hủy lịch khi dữ liệu đổi, hoàn thành, đăng xuất hoặc xóa tài khoản; tránh gửi trùng.
- Bổ sung mở danh sách lời nhắc gần đến hạn khi người dùng chạm thông báo; hiện nội dung chung không chỉ rõ lời nhắc nào và chưa có liên kết tới lời nhắc.
- Với thử nghiệm lịch trên máy: chỉ xin quyền khi người dùng bật; không xóa lịch cũ khi đồng bộ thất bại hoặc chưa nhất quán; thử hủy cả thông báo chờ và đã hiện khi thoát/xóa tài khoản. Bỏ qua kết quả của yêu cầu thuộc phiên cũ để tránh đặt lại lịch sau đăng xuất. Chỉ đặt tối đa 50 lời nhắc tương lai gần nhất, không tự bổ sung khi app đóng; ngưỡng an toàn hiện tại có thể khiến cập nhật hàng loạt thất bại để tránh mất lịch cũ. Không hứa thay đổi từ máy khác sẽ cập nhật khi app đóng. Khắc phục tình huống phiên hết hạn khi khôi phục và khi đồng bộ nền trước phát hành.
- Push đa thiết bị: đăng ký token APNs theo tài khoản và thiết bị sau khi người dùng cho phép; cập nhật token khi thay đổi, thu hồi liên kết khi đăng xuất/xóa tài khoản hoặc APNs báo token không hợp lệ. Không ghi token vào log công khai.
- Máy chủ lập lịch theo phiên bản lời nhắc, kiểm tra lại trạng thái trước khi gửi và giới hạn thử lại; dùng hàng đợi có khả năng phục hồi sau restart. Phối hợp các worker để hạn chế gửi trùng; định rõ cách xử lý timeout không biết APNs đã nhận hay chưa, vì không thể bảo đảm tuyệt đối không trùng. APNs chấp nhận yêu cầu không chứng minh thiết bị đã nhận.
- Chuyển từ lịch cục bộ sang push theo cách tránh hai nguồn cùng gửi: kiểm thử nâng cấp app, thay đổi/hủy lời nhắc và nhiều thiết bị. Không đưa dữ liệu tài chính vào nội dung thông báo. Không cam kết APNs luôn giao đúng giờ.
- Không quảng cáo parser hiện tại là AI; rà soát nhãn trong app và nội dung App Store. Kết nối OpenAI sau khi hoàn thiện cấu hình và quyền riêng tư.

### 3. Kiểm thử

- Kiểm thử chat: câu thiếu thông tin, ngày mơ hồ, xác nhận/hủy, quyền tài khoản và dữ liệu nhạy cảm.
- Kiểm thử nhắc việc: quyền cho/từ chối, sửa/xóa/hoàn thành, lặp lại, cuối tháng, múi giờ, nhiều thiết bị, đăng xuất và xóa tài khoản.
- Chạy lại toàn bộ test; kiểm tra trên iPhone thật khi app đang mở, ở nền và đã đóng. Test tự động hoặc simulator không thay thế xác nhận nhận thông báo thật.

### 4. Chuẩn bị và phát hành

- Rà soát số liệu tài chính, API thật, bảo mật tài khoản, khôi phục quyền truy cập, xóa tài khoản và thời hạn lưu bản sao lưu. Repo hiện ghi nhận chưa có quên mật khẩu, xác thực email hoặc MFA; đánh giá và khắc phục rủi ro trước khi nhận dữ liệu tài chính thật. Hoàn thiện chính sách riêng tư và URL hỗ trợ; bản trong repo hiện chỉ là mẫu.
- Chuẩn bị thông tin App Store, ảnh chụp, tài khoản demo, khai báo dữ liệu/quyền riêng tư và mã hóa đúng với bản build thực tế.
- Xác nhận team và signing, tạo bản build ký, upload TestFlight; kiểm thử nội bộ trên iPhone trước khi cân nhắc external beta.
- Chỉ gửi App Review/phát hành công khai sau khi chủ sản phẩm xác nhận nội dung và trạng thái sẵn sàng. Không coi upload hay TestFlight là đã phát hành App Store.

## Cần chủ sản phẩm quyết định

- Cần xác nhận chính sách chia sẻ dữ liệu với OpenAI, chi phí vận hành và quyền người dùng trước khi sử dụng thật.
- Kiểm tra team ký, profile và phạm vi truy cập hồ sơ; Apple báo tất cả người dùng tổ chức hiện có quyền truy cập.

## Điều kiện nghiệm thu bản phát hành

- Chat: người dùng yêu cầu nhắc bằng tiếng Việt, AI hỏi lại khi thiếu thông tin, hiển thị nội dung và giờ dự kiến; chỉ lưu sau xác nhận. Kiểm tra thêm sửa, hủy, câu mơ hồ và không truy cập lời nhắc của tài khoản khác. Thử với nhà cung cấp AI đã chọn, không chỉ parser hoặc API giả.
- Thông báo: trên iPhone thật, tạo lời nhắc tương lai và xác nhận nhận được khi app mở, ở nền và đã đóng; kiểm tra sửa, hủy, từ chối quyền, đăng xuất và chuyển tài khoản. Kết quả phải phù hợp phương án một hay nhiều thiết bị đã chốt; không lộ dữ liệu tài chính trên màn khóa.
- An toàn dữ liệu: xác minh khôi phục phiên hết hạn, sao lưu/khôi phục và xóa tài khoản bằng API thật; ghi nhận lỗi, cách xử lý và bằng chứng kiểm thử. Chặn phát hành nếu thông báo có thể thuộc sai phiên hoặc dữ liệu có thể bị mất.
- TestFlight: build ký trỏ tới môi trường dự kiến, cài và thử trên iPhone; kiểm tra phiên bản, privacy manifest và khai báo dữ liệu theo build thực tế. TestFlight thành công không đồng nghĩa Apple đã duyệt App Store.
- App Store: người phụ trách xác nhận chính sách riêng tư, nội dung trang, tài khoản demo và quyết định gửi duyệt. Chỉ coi phát hành hoàn tất khi trạng thái thực tế trên App Store Connect xác nhận.

## Tài liệu Apple

- [TestFlight overview](https://developer.apple.com/help/app-store-connect/test-a-beta-version/testflight-overview/)
- [App Store Review Guidelines](https://developer.apple.com/app-store/review/guidelines/)
- [App privacy](https://developer.apple.com/help/app-store-connect/manage-app-information/manage-app-privacy/)
- [User Notifications](https://developer.apple.com/documentation/usernotifications/)
