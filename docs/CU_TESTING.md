# Agent kiểm thử Cú qua API thật

Kiểm tra MCP không gọi mô hình: `REMINDER_TEST_LOCAL_POSTGRES=1 go -C backend test ./cmd/server -run '^TestMCPHouseholdAndStatementOAuth$' -count=1`. Máy chủ và PostgreSQL tạm kiểm tra OAuth, đổi ngày trả góp, đối soát hai lần cùng khóa, lịch kỳ tới và phương án tiết kiệm khi mất lương.

Trên máy chủ triển khai, `node scripts/cu-mcp-check.mjs "$API"` tạo tài khoản thử, nạp khoản vay giả qua REST, kiểm tra danh sách công cụ và ngân sách qua MCP, rồi xóa tài khoản. Mặc định không gọi công cụ ghi MCP. Để kiểm tra thêm đối soát, cung cấp `SMOKE_OAUTH_CLIENT_ID` của client QA trên máy chủ này. Chỉ khi được phép đăng ký client tồn tại lâu dài mới đặt `SMOKE_ALLOW_OAUTH_CLIENT=1`; giữ lại mã client công khai để dùng lại. Không dùng tài khoản thật.

Trong `--interactive`, gõ từng lệnh trên dòng riêng:

- `/book`: đọc sổ tài khoản tạm trực tiếp từ API. So sánh trước/sau để kiểm tra số tiền, danh mục, giao dịch trùng và lời báo đã lưu.
- `/reopen`: sau một lượt đã lưu, đăng nhập lại, kiểm tra sổ và lịch sử không đổi, bỏ tin nhắn trong bộ nhớ máy. Chờ `reopened:true` rồi hỏi tiếp bằng câu ngắn để kiểm tra trí nhớ phía máy chủ.
- `/exit`: kết thúc và kiểm tra `cleanup:true`.

Hai lệnh kiểm tra không gửi tin nhắn, không tính lượt AI. Chỉ tính câu trả lời có `modelUsed:true` khi đánh giá mô hình.

Node 22.13+. Không cần khóa nhà cung cấp AI hay tài khoản cá nhân. Không truyền URL thì chỉ kiểm tra và liệt kê bộ ca. Có URL thì tạo tài khoản tạm, gọi AI thật (tốn hạn mức), xoá tài khoản trong finally. Chỉ dùng dữ liệu giả. Chỉ chạy mô hình trên máy chủ thử nghiệm có cơ sở dữ liệu và ngân sách riêng. Máy chủ người dùng chỉ cho kiểm thử không gọi mô hình: `--reads` hoặc `--interactive --no-model`.

```sh
node scripts/cu-chat.mjs --list
API=http://localhost:8080
# Agent tương tác từng lượt, nhận công cụ và nội dung ngay khi có
node scripts/cu-chat.mjs "$API" --interactive
# Kiểm thử hội thoại thích ứng trên API, không gọi mô hình
node scripts/cu-dialog-check.mjs "$API"
# Agent hỏi tự do, mỗi đối số là một lượt trong cùng cuộc trò chuyện
node scripts/cu-chat.mjs "$API" --ask 'Ghi chi 25 USD mua phần mềm' 'Tháng này mình đã tiêu bao nhiêu?'
# Tra cứu trực tiếp, không gọi mô hình
node scripts/cu-chat.mjs "$API" --reads
# Chỉ chạy các ca đã chọn, vẫn cấm gọi mô hình
node scripts/cu-chat.mjs "$API" --reads stressReads stressCardReads
# Đối chiếu trần chi khi thay dự phòng, không đánh giá khả năng hiểu câu hỏi
node scripts/cu-chat.mjs "$API" --reads trialPurchaseReads
# Chỉ trên máy thử riêng có mô hình: kiểm tra Agent giữ ngữ cảnh qua nhiều lượt
node scripts/cu-chat.mjs "$API" purchaseDialogue billDialogue agentGoal salaryModel jobLossDialogue fundMinimumModel
# TestAgentSuggestionCLI dùng mô hình giả để kiểm tra đường truyền và số liệu.
# Đánh giá qua mô hình
node scripts/cu-chat.mjs "$API" expense missing flex
# Tư vấn nhiều lượt: sửa kỳ trả nợ, để dành toàn bộ, mất việc tháng cuối
node scripts/cu-chat.mjs "$API" jobLossGoal
# Vay mới: thiếu thực nhận, thiếu lãi, lưu trước khi chưa rõ lãi
node scripts/cu-chat.mjs "$API" borrow loanGap loanLater
node scripts/cu-chat.mjs "$API" --all > /tmp/cu-results.jsonl
```

Với `--interactive`, giữ tiến trình mở, chờ `ready:true`, gửi từng dòng văn bản hoặc JSON như `{"q":"Tổng chi?","document":"Taxi 55k\nCơm 32k"}`. Chỉ dùng dữ liệu giả. Đọc từng dòng JSON: `toolEvent` là công cụ vừa gọi, `delta` là đoạn văn bản, `id:"dialog"` là kết quả cuối lượt. Dựa vào kết quả đó để hỏi tiếp trong cùng hội thoại. Không gửi xác nhận đề xuất. Kết thúc bằng `/exit` hoặc EOF, kiểm tra `cleanup:true`. Tự kết thúc sau 5 phút chờ nhập. Thêm `--no-model` để cấm gọi mô hình (câu cần mô hình sẽ báo lỗi). Chế độ này không bảo đảm chỉ đọc, chỉ thao tác trong tài khoản tạm.

Với `--ask`, đọc JSON từng dòng: `message` là câu trả lời, `tools` là các công cụ đã báo qua luồng, `tool/args` là đề xuất, `report` là thẻ kết quả. So sánh `revisionBefore` và `revisionAfter` để phát hiện thay đổi sổ. Agent không gửi xác nhận đề xuất. Mỗi lần chạy dùng tài khoản mới; kiểm tra `cleanup:true`. Không nhập dữ liệu thật vì câu hỏi nằm trong lịch sử lệnh. `graded:false` nghĩa là agent phải tự đánh giá: đúng số tiền, nhớ điều chỉnh, hỏi khi thiếu, không nhận đã lưu khi sổ chưa đổi. Chuyển lỗi tái hiện được thành ca `--stdin` có đáp án. HTTP 429 là hết hạn mức, không chấm sai AI.

Ưu tiên khi ít lượt: `--mixed` xen kẽ 16 nhóm chấm kết luận, bỏ 1.152 câu chấm lỏng. 48 câu đầu gồm 3 câu/nhóm, có đủ phương án trả thẳng, góp, hoãn; có vay 0% kèm phí và hụt quỹ trước ngày lương. 6.912 câu này là tập con của bộ bên dưới. Lặp nguyên lệnh để tiếp tục theo cùng thứ tự, dùng nhật ký mới cho chế độ này.

```sh
node scripts/cu-matrix.mjs --mixed 0 6912 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-mixed.jsonl 48 --wait
```

Kiểm tra số học: 8.064 biến thể. 2.304 câu đầu từ 12 mẫu (tiết kiệm Việt/Anh/Trung/Nga, lãi đơn, tiền có thể chi, chi phí sống, sao kê, hoàn tiền, quỹ định kỳ, ngân sách chung và thu nhập thất thường). Từ vị trí 1152 đến 2303, chấm dòng kết luận bằng đồng và kiểm tra dấu âm khi thiếu tiền. Đáp án tính độc lập. Hai tham số là vị trí bắt đầu từ 0 và số câu. Chạy theo đợt, đổi vị trí để tránh lặp. Không tính các biến thể là nghiệp vụ riêng.

```sh
node scripts/cu-matrix.mjs 90 6 | node scripts/cu-chat.mjs "$API" --stdin
node scripts/cu-matrix.mjs 1254 6 | node scripts/cu-chat.mjs "$API" --stdin
```

Các câu 0–1151 chỉ kiểm tra sự xuất hiện của số và đơn vị, có thể chấm nhầm nếu AI lặp dữ kiện. Dùng 3456–4607 để kiểm tra lại cùng bài toán bằng dòng kết luận bắt buộc, tách rõ mức được chi và số tiền thiếu. 4608–5759 kiểm tra vay có phí trừ khi giải ngân, gồm lãi 0 đồng. Chấm riêng tiền nhận, tiền trả sau giải ngân và tổng phí cộng lãi. Đây là chi phí tuyệt đối, không phải lãi suất hiệu dụng.

```sh
node scripts/cu-matrix.mjs 3456 1152 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-exact.jsonl 12
node scripts/cu-matrix.mjs 4608 1152 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-loanfee.jsonl 12
```

Từ vị trí 2304 có 1.152 câu dòng tiền ba tháng. Chấm dòng cuối theo nhãn T1, T2, T3 và Bù (triệu đồng). Bù là khoản tối thiểu để không âm cuối bất kỳ tháng nào, kể cả khi cuối quý đã dương. Sai định dạng cũng bị đánh trượt; đọc phản hồi để phân biệt lỗi trình bày với sai số. Kiểm tra bộ chấm ngoại tuyến, sau đó chạy API với nhật ký riêng:

```sh
node scripts/cu-matrix-check.mjs
node scripts/cu-matrix.mjs 2304 1152 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-timeline.jsonl 12
```

Từ 5760 đến 6911: quyết định trả thẳng, trả góp 0% hoặc hoãn, giữ quỹ dự phòng và kiểm tra khả năng trả từng kỳ. Từ 6912 đến 8063: lương về trước, giữa hoặc sau hai hóa đơn. 294 ca đủ tiền cuối tháng nhưng cần bù sớm hơn để giữ quỹ. Kiểm thử ngoại tuyến mô phỏng theo ngày và so sánh các phương án. Chấm dòng kết luận, không chấm chất lượng lập luận phía trước. Thử từng nhóm bằng nhật ký riêng:

```sh
node scripts/cu-matrix.mjs 5760 1152 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-choice.jsonl 12
node scripts/cu-matrix.mjs 6912 1152 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-payday.jsonl 12
```

Chạy tiếp bộ 2.304 câu sau khi ngắt kết nối: lặp đúng lệnh dưới đây, mỗi lần tối đa 12 câu mới. Dùng một tệp riêng cho mỗi đợt đánh giá phiên bản, không chạy đồng thời trên cùng tệp, không chuyển hướng stdout vào tệp này.

```sh
node scripts/cu-matrix.mjs 0 2304 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-eval.jsonl 12
```

Trên môi trường thử nghiệm, CLI gửi `X-Cu-Evaluation: 1` để phân biệt kết quả từ mô hình và xử lý trực tiếp. Mỗi tài khoản thử có 500 tin/ngày riêng. Khi gặp HTTP 429, dừng đợt và kiểm tra `retryAt` (UTC) trong nhật ký. Nếu máy chủ trả `Retry-After`, không tiếp tục cùng nhật ký trước giờ đó. Lượt gián đoạn nằm trong phần chưa chấm. Lỗi chuẩn bị tài khoản ghi ở `stage:account`, không tính là AI trả lời sai. Nếu xóa tài khoản lỗi, đợt chạy dừng trước khi tạo tài khoản tiếp theo.

Để agent tự chạy **một đợt** sau thời điểm `waitingUntil` do API trả về, thêm `--wait` sau số câu. Ví dụ:

```sh
node scripts/cu-matrix.mjs 0 2304 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-eval.jsonl 60 --wait
```

Giữ tiến trình chạy; không chạy song song trên cùng nhật ký. Chờ tối đa 24 giờ, không tạo tài khoản trong lúc chờ. Nếu nhật ký đổi trong lúc chờ, lệnh dừng để tránh lặp. Khi không có giờ chờ, chạy ngay. Nếu gặp 429 mới, dừng và lưu mốc mới nếu có. Báo cáo `cleaned` và `cleanupFailures` đếm kết quả xóa tài khoản được ghi nhận; tiến trình bị tắt đột ngột có thể thiếu kết quả.

Với `--stdin`, ca một lượt chỉ có `q`, `match` và tùy chọn `conclusion` bỏ hẳn `conversationId` để không nhận tóm tắt từ câu trước, không lưu hội thoại và không chấp nhận đề xuất ghi. Các ca vẫn dùng chung tài khoản thử. Báo cáo `isolated` đếm số câu đã chấm theo chế độ này. Nhật ký cũ không có cờ, không tính là đã cô lập. Dùng nhiều lượt hoặc `fresh:true` để kiểm tra trí nhớ của chat trong app.

Dùng `--resume` cho câu độc lập gồm `q` và `match` hoặc hội thoại có `fresh:true` ở lượt đầu và tất cả các lượt có câu hỏi, đáp án `match` hoặc `askFor` và `noWrite:true` (có thể thêm `dontAsk`, `requireModel:true`, `reopen:true`). Không thay URL hay bộ câu hỏi giữa các lần. `completed` tính câu đã chấm kể cả sai; `failedIds` liệt kê lỗi tích lũy. Lỗi kết nối được đánh dấu `interrupted`, lần sau thử lại. Khi `remaining` bằng 0 không tạo thêm tài khoản. Mã thoát khác 0 nếu có lỗi, kể cả lỗi chấm từ đợt trước.

Báo cáo `scores` chấm theo **hội thoại đã kết thúc**, mỗi hội thoại tính một lần. `model`: tất cả lượt được chấm đều xác nhận gọi mô hình; `direct`: toàn bộ xử lý trực tiếp; `mixed`: có cả hai; `unknown`: thiếu dấu xác nhận hoặc thiếu phản hồi ở lượt lỗi. `passRate` từ 0 đến 1, null nếu chưa có mẫu. Hội thoại ngắt vì hạn mức không tính điểm. Khi so hai nhật ký, `changedRoutes` chỉ ra thay đổi cách xử lý ở các lượt có mặt trong cả hai lần chạy, kể cả khi điểm không đổi. Không coi tỷ lệ đạt của cả ứng dụng là điểm riêng của mô hình.

Với `X-Cu-Evaluation: 1`, API trả `modelUsed` trong kết quả cuối. Báo cáo `routes` đếm phản hồi thuộc các ca đã chấm: `model` có gọi mô hình, `direct` xử lý trực tiếp, `unknown` thiếu dấu hiệu (nhật ký cũ). `received` đếm mọi phản hồi cuối có ghi trong nhật ký, kể cả lượt trước khi hội thoại bị ngắt hoặc phải chạy lại. `interrupted[].responses` là số phản hồi đã nhận trong lần chạy bị ngắt. Ví dụ nhận hai phản hồi rồi gặp 429 ở lượt ba, chạy lại đủ bốn lượt: `received` có 6, `routes` có 4, chỉ chấm một hội thoại. Đây là số lượt chat, không phải số lần gọi nhà cung cấp: một lượt có thể thử lại hoặc gọi tiếp sau khi đọc sổ. Có gọi mô hình không có nghĩa mọi câu chữ đều do mô hình viết. Không suy ra từ stream, tên công cụ hoặc `noModel:false`. Với `--reads`, thiếu xác nhận `modelUsed:false` là lỗi.

Đọc tiến độ và các lỗi theo nhóm từ nhật ký, không gọi API. `p95ms` tính trên các lượt đã chấm, `firstTextP95ms` chỉ tính lượt có chữ qua stream. Câu sai có nguyên văn câu hỏi và phản hồi để kiểm tra cách viết số. Dùng `--failed` khi có lỗi để xuất lại riêng các câu sai; chạy lại trên một tài khoản tạm mới, không ghi đè kết quả cũ.

```sh
node scripts/cu-report.mjs /tmp/cu-eval.jsonl
node scripts/cu-report.mjs /tmp/cu-eval.jsonl --failed | node scripts/cu-chat.mjs "$API" --stdin
```

Dòng cuối ghi ID lỗi, số phản hồi, trung vị và phân vị 95 thời gian nhận trọn phản hồi chat (ms), không gồm xác nhận và đọc sổ. Kiểm tra cả cleanup và mã thoát. Khi sai, đọc câu trả lời để phân biệt lỗi tính toán và khác cách viết đơn vị.

Agent tự đặt tình huống, không cần sửa code:

```sh
node scripts/cu-chat.mjs "$API" --stdin <<'JSON'
{"coffee":[{"q":"Ghi ly cà phê sáng nay 28k","rows":[["expense",28000]],"retry":true}]}
JSON
```

Mỗi ID mở hội thoại mới. Các lượt của một ID nối tiếp nhau bằng lịch sử và conversationId. Mặc định mỗi ca dùng tài khoản riêng, không chia sẻ sổ hoặc trí nhớ. Ngoại lệ là câu tính độc lập qua --stdin không lưu hội thoại. Giữ `"fresh":true` ở lượt đầu khi cần seed, mở lại hoặc resume hội thoại, ví dụ `life` (lập ngân sách, đổi lương, sửa hạn mức, bù thiếu hụt) và `unclearHome` (hỏi phạm vi danh mục trước khi lưu). Kiểm tra cleanup cho từng tài khoản. Chuyển lỗi đã ẩn danh thành ca cố định trong scripts/cu-cases.json.

- checkIn: câu hỏi chủ động của app ngay trước tin nhắn ngắn của người dùng. Kiểm tra phản hồi đúng nhóm, đúng số và không tự ghi khi chỉ trả lời có/không.
- photos: mỗi dòng là [số tiền, danh mục, ngày YYYY-MM-DD tùy chọn]; mặc định hôm nay theo giờ Việt Nam. Dữ liệu giả sau nhận diện trên máy. Dùng API nhập ảnh của ứng dụng, kiểm tra từng khoản và từng thẻ trong lịch sử trước khi thử nhắn lại. Không gửi ảnh, chữ OCR hoặc thông tin thiết bị.
- `askFor`: chủ đề phải xuất hiện ngay trong câu hỏi kết thúc bằng ? hoặc ？. `dontAsk`: chủ đề không được hỏi lại. Chỉ áp dụng khi `noWrite:true`. Báo cáo ghi lỗi `clarification`. Đây là kiểm tra mẫu câu, cần đọc phản hồi nếu có cách diễn đạt khác. Các ca missingEn, missingZh, missingRu mở lại chat trước khi trả lời số tiền.
- `notMatch`: các biểu thức chính quy không được xuất hiện trong câu trả lời; chỉ dùng với `noWrite:true`. Đây là kiểm tra câu chữ hạn chế, không phát hiện mọi cách khẳng định sai hoặc số sai trong thẻ.
- match: tất cả biểu thức chính quy phải khớp câu trả lời; mặc định cấm đề xuất ghi và cấm thay đổi sổ.
- tool + args: đối chiếu tên thao tác và các trường cần kiểm tra, không thực thi đề xuất.
- `confirmTransaction` cho ca `undo` trên sổ thử có một giao dịch: `true` xác nhận sửa số tiền, xóa hoặc hoàn tác; `false` gửi từ chối và kiểm tra API không thay đổi sổ. Bỏ trường này để chỉ xem đề xuất. Kiểm tra mã giao dịch, toàn bộ sổ trước và sau, gửi lại cùng yêu cầu khi có `retry`.
- `tool: "record_refund"` với `refund: [150000,40000]`: tìm duy nhất khoản chi gốc 150.000 đồng, xác nhận hoàn 40.000 đồng, đối chiếu liên kết và danh mục, chi ròng trên biên nhận và toàn bộ sổ. Ca `refund` gồm hoàn nhiều lần, vượt số còn lại, hạn mức và thu nhập.
- savedRecord: thêm vào tool + args để xác nhận và kiểm tra bản ghi mới trong debts, receivables hoặc transfers; mọi bản ghi khác phải giữ nguyên.
- payDebt / collectLoan: [gốc, lãi] trả nợ hoặc thu hồi khoản cho vay hôm nay trên tài khoản có đúng một khoản tương ứng. Kiểm tra toàn bộ sổ, kể cả dư gốc, phí bằng 0 và không ghi trùng thu chi. Dùng thêm report loại balance để kiểm tra số dư sau đó.
- rows: xác nhận thu/chi, đọc lại loại, tiền và danh mục tuỳ chọn. retry gửi lại cùng đề xuất, kiểm tra số dòng và phiên bản sổ.
- finalPlan: số thực tế thấp hơn dự kiến nhưng đã xong kỳ. Kiểm tra chỉ ghi số thực trả, không phát sinh lịch mới.
- partialPlan: kiểm tra đúng kỳ, số đã nhận/trả, liên kết giao dịch, phần còn lại đến cuối tháng và chống ghi trùng.
- cancelPlan: chỉ xác nhận hủy một lịch thử duy nhất khớp hướng và số tiền. So lại toàn bộ sổ, chỉ trạng thái lịch được đổi.
- plan: kiểm tra hướng thu/chi, số tiền, hạn hôm nay hoặc cuối tháng Việt Nam và trạng thái dự kiến; cấm thay đổi số dư thật.
- goal: tạo mục tiêu hạn cuối tháng theo giờ Việt Nam, kiểm tra số đã dành và bảo đảm không tạo thu chi.
- report: kiểm tra loại thẻ hiển thị, tiền VND, số tổng và từng dòng theo nhãn.
- preferences: xác nhận thiết lập thu nhập, dự phòng hoặc thiết yếu; so toàn bộ sổ để phát hiện thay đổi ngoài yêu cầu.
- warning: kiểm tra cảnh báo trong đề xuất, biên nhận đã xác nhận và lịch sử chat tải lại.
- budgets: ghi 2–12 hạn mức trong một phiên bản sổ, kiểm tra từng dòng xem trước, biên nhận và toàn bộ dữ liệu sau lưu.
- budget: xác nhận rồi kiểm tra danh mục và hạn mức. balance: kiểm tra số dư đầu sổ. document: nội dung chữ giả lập sau trích xuất, không kiểm tra OCR.

Đọc từng dòng JSON: câu hỏi và kỳ vọng, phản hồi, công cụ, thời gian chat (ms), kết quả, cleanup. Exit khác 0 khi sai hoặc lỗi API. Không chạy lại tự động để che lỗi. Nếu mất mạng hoặc bị ngắt, kiểm tra tài khoản tạm chưa xoá. Không chia sẻ log có dữ liệu riêng.

Agent cần đọc cả câu trả lời: kiểm tra phép tính, giả định, câu hỏi làm rõ, lời khuyên khả thi và đúng ngôn ngữ. Khớp từ khoá không chứng minh tư vấn tốt. Báo riêng lỗi nghiệp vụ, lỗi API và ca chưa chạy. Kiểm thử giao diện và OCR bằng Flutter; kiểm thử máy chủ không gọi AI bên ngoài bằng go test ./... trong backend.

Các hội thoại `unlistedDailyNone`, `unlistedDailyUnknown` và `unlistedPurchaseAmount` kiểm tra hỏi về nghĩa vụ chưa ghi, không tự ghi sổ, không hỏi lại sau khi đã rõ và không trừ trùng hóa đơn đã có. Chỉ chạy với tài khoản thử cô lập và dữ liệu giả. Đây là kỳ vọng cần đạt, không phải bằng chứng chức năng hiện đã đúng; cần xem cả thẻ và số tiền vì kiểm tra câu chữ không đủ để chứng minh an toàn.

## Nhận diện ảnh trên Mac

Trong thư mục mobile, chạy `flutter test --no-pub test/receipt_vision_test.dart` trên macOS có Swift và Apple Vision. Test vẽ 20 biên lai giả trong bộ nhớ (nền sáng/tối), dùng Vision đọc chữ rồi chuyển vào transferDraft của app. Kiểm tra tiền, ngày, phí, số dư, trạng thái, ngoại tệ, thu/chi, trả góp, mã tham chiếu và lô 10 ảnh. Không truy cập thư viện ảnh. Không kiểm tra quyền Photos, độ tin cậy trên iPhone, phân loại bằng mô hình trên máy hay thao tác xóa ảnh.

## Đo stream

Mỗi lượt có `ms` (đến khi nhận đủ), `tools` và `toolMs` (tên và thời điểm nhận sự kiện tương ứng, không phải thời gian thực thi công cụ), `firstTextMs` (chữ đầu, null nếu chỉ trả thẻ hoặc JSON), `deltas` (số đoạn chữ). Đo từ lúc gửi yêu cầu chat. Agent so chữ ghép từ stream với nội dung cuối và báo lỗi nếu thiếu kết quả cuối. P50/P95 chữ đầu chỉ tính các lượt có chữ qua stream. Các số đo này không bao gồm thời gian vẽ giao diện.

Dùng `"stream":true` khi cần kiểm tra có phát chữ, `"stream":false` cho thao tác chỉ trả đề xuất. Ca riêng có thể đặt `"maxFirstTextMs":5000` để báo lỗi khi thiếu chữ hoặc chờ quá 5 giây. Không áp ngưỡng tốc độ cho mọi ca nghiệp vụ.

Ca `irregular` kiểm tra tháng thiếu dữ liệu, bổ sung giao dịch quá khứ và tư vấn theo thu nhập thấp nhất. Trong câu hỏi và ngày ở phần tử thứ tư của mỗi hàng `rows`, dùng `{month-1}` tới `{month-3}` cho ba tháng trước theo giờ Việt Nam (YYYY-MM). Ví dụ `["income",8000000,null,"{month-2}-05"]` kiểm tra cả ngày ghi sổ.

`ledgerReads` kiểm tra các câu tra cứu sổ độc lập khi đã hết lượt mô hình: số dư, mức còn chi, nghĩa vụ tháng và mục tiêu tiết kiệm. Công cụ đọc vẫn kiểm tra chủ tài khoản và lấy dữ liệu từ sổ hiện tại. Không áp dụng cho câu hỏi ghép, tệp hoặc yêu cầu ghi. Sau lời nhắc, câu hỏi đọc sổ độc lập vẫn đi trực tiếp.

`purchaseReads` đối chiếu thẻ MCP với kết quả tính thử mua hàng: giá dự kiến, chênh lệch hạn mức, ưu tiên trả hết sao kê. Thẻ không thay thế nội dung JSON của công cụ.

`monthlyCashReads` kiểm tra khi chưa có số dư: hỏi sau khi báo lịch trả, giữ số dư thử qua câu hỏi chi phí sinh hoạt, không tự lưu, không mang số thử sang lượt hỏi mới. Số dư 0 vẫn phải báo thiếu tiền.

`monthlyLivingReads` kiểm tra lịch trả tháng với số dư đã lưu. Sau khi mở lại chat, trả lời mức sinh hoạt bằng “2 triệu” hoặc “0 đồng” chỉ tính thử, không thay đổi sổ hay thiết lập.

`spendItemsReads` kiểm tra câu nói vấp, hai giao dịch cùng nhóm, chuyển kỳ sau khi mở lại chat, ngày từng khoản, hoàn tiền và tránh lẫn hóa đơn hôm nay vào tháng trước.

`spendingReads` ghi dữ liệu ảnh giả, kiểm tra tổng chi, thay nhóm và đổi kỳ qua câu hỏi tiếp nối. `report.category` đối chiếu bộ lọc trên thẻ, kể cả khi số tiền bằng 0.

Trong ca đọc sổ, `"pendingPhoto":87500` mô phỏng ảnh chuyển đi hôm nay đang chờ phân loại. Agent kiểm tra ảnh chưa được xử lý, tổng chi chỉ gồm khoản đã lưu và sổ không đổi.

`shockWithBill` tạo lịch chi tháng sau. `{month+1}` đến `{month+3}` dùng tháng tương lai theo giờ Việt Nam, cả trong câu hỏi lẫn ngày kỳ vọng của `plan`.

## Kiểm tra chat với sổ có sẵn

```sh
node scripts/cu-chat.mjs https://api-quan-gia.codelocal.cloud plannedReads payoffReads goalReads
```

Ba ca dùng công cụ đọc trực tiếp, không đo suy luận mô hình. `seed` chỉ dùng ở lượt đầu có `fresh:true`, trên tài khoản tạm revision 0. Agent ghi dữ liệu giả qua API state, đọc lại và so các trường trước khi gọi chat. `{today}` là ngày Việt Nam, `{month-0}` là tháng hiện tại. `tools` đối chiếu tên và thứ tự các công cụ trong luồng trả lời. Kiểm tra thêm báo cáo và toàn bộ sổ sau câu hỏi. Tài khoản được xoá trong finally. CI chỉ chạy kiểm tra ngoại tuyến.

`purchaseReads` gọi trực tiếp `/mcp` với công cụ đọc `analyze_spending_behavior` trước khi hỏi ngân sách qua chat trên cùng tài khoản. `purchaseCheck.category` là đầu vào; các trường khác đối chiếu với `purchaseAdvice`. Hạn mức chung 1 triệu và trần mua một lần 500 nghìn có thể cùng đúng vì phải giữ dự phòng và học phí. Dùng `sharedPurchase` để chấm riêng câu trả lời của mô hình.

`checkInReads` kiểm tra câu đồng ý xem tối đa 5 khoản chi lớn nhất sau cảnh báo ngân sách tháng. Chỉ đọc nhóm có hạn mức trong sổ hiện tại, lấy từng giao dịch còn giá trị sau hoàn tiền trong tháng, không gộp nhóm. `cardGoalReads` gửi lời nhắc tiết kiệm thật kèm câu hỏi tra cứu mục tiêu.

`paceReads` trả lời lời mời cân đối ngân sách. Cảnh báo cũ còn 250.000 ₫, sổ hiện còn 100.000 ₫ theo nhóm, nhưng tổng tiền linh hoạt chỉ còn 55.000 ₫ sau dự phòng. Kiểm tra mức chia đều từ hôm nay và không thay đổi hạn mức.

`--reads` chọn các ca tên kết thúc bằng `Reads` và `compareMonths`. Mỗi ca dùng tài khoản tạm riêng, có thể ghi dữ liệu mẫu trước khi hỏi. Mỗi câu phải khai báo danh sách `tools` và trả đúng thứ tự. Nếu phải dùng mô hình, API trả 422 trước khi trừ lượt. `noModel` chỉ tắt việc gọi mô hình, không phải quyền chỉ đọc. Không dùng tài khoản người thật. Workflow Staging integration smoke test chạy nhóm này khi kích hoạt thủ công.

`noWrite:true` dành cho lượt chưa đủ dữ liệu hoặc chỉ tư vấn. Agent kiểm tra không có đề xuất ghi, không đổi số dư, không tạo lời nhắc và không có câu báo thành công thường gặp. Mẫu câu chỉ là dấu hiệu, cần đọc lại khi bị đánh dấu (ví dụ trích dẫn lời cũ). Không dùng để chấm câu hỏi về giao dịch đã lưu. `tools:[]` yêu cầu máy chủ trả lời mà không gọi công cụ. Hai ca trực tiếp kiểm tra số USD thiếu thực trừ và nội dung tệp giả lập có OTP. Không dùng OTP thật.

`reopenReads` đổi phiên sau từng câu, thu hồi phiên cũ, kiểm tra phiên cũ bị từ chối và đối chiếu lịch sử hôm nay với lịch sử theo ID. `reopen:true` dành cho hội thoại riêng chỉ gồm câu hỏi và thẻ báo cáo, không kèm nhập ảnh. Từng lần tải lại phải khớp toàn bộ tin nhắn và thẻ từ đầu. Câu tiếp theo chỉ gửi ID và câu hỏi mới để kiểm tra bộ nhớ phía máy chủ. Đây là kiểm thử API, không mô phỏng lưu khóa đăng nhập trên điện thoại.

Hai ca `iOSRefreshReads`, `AndroidRefreshReads` đăng nhập một lần bằng tài khoản tạm. Sau mỗi câu, agent gọi `auth/refresh`, thử lại cùng khóa để mô phỏng mất phản hồi, kiểm tra phiên cũ bị từ chối, đúng chủ sổ và tải lại cuộc trò chuyện. Chạy trong `--reads` hoặc gọi riêng với tên ca (ngoài `--reads` có thể dùng mô hình). Không chờ hết 15 phút, không kiểm tra bộ nhớ thiết bị.

`loanProceedsReads` kiểm tra gốc vay tiền mới tháng này, tiền thực nhận, chênh lệch và số dư. Khoản chênh lệch chưa xác định nguyên nhân không được tính thêm vào chi phí. `cutReads` và `paceReads` dùng thẻ spendable để ứng dụng hiển thị lời khuyên, không gắn chữ “Còn” lên các khoản đã chi.

`incomeReads` đối chiếu thu nhập tháng theo ngày Việt Nam. Lương và lãi cho vay đã nhận được tính vào thu nhập. Tiền vay, gốc thu hồi, hoàn mua hàng và tiền lĩnh phường hiển thị riêng nếu có. `loanProceedsReads` hỏi tiếp thu nhập khi sổ mới chỉ có tiền vay, không sử dụng thu nhập dự kiến thay cho số đã ghi.

Sau báo cáo thu nhập hoặc tiền vay, `Còn tháng trước?` lấy toàn bộ tháng trước theo giờ Việt Nam, kể cả ngày cuối. `incomeReads` mở lại cuộc trò chuyện sau từng câu để kiểm tra chuyển kỳ chỉ bằng lịch sử máy chủ. `loanProceedsReads` đổi kỳ rồi đổi chủ đề để kiểm tra không lẫn tiền vay và thu nhập.

`duplicatePhotoReads`: với ảnh chờ sau OCR, hỏi “Ảnh này có trùng không?” để đối chiếu ngày và số tiền với các dòng tiền trên sổ. Có kết quả chỉ là dấu hiệu trùng, không xác định cùng giao dịch. “Trùng rồi” không tạo giao dịch hay xóa ảnh. Với khoản khác, gửi “Khoản mới, ăn trưa” khi ảnh đó đang chờ. Kiểm tra này dùng dữ liệu giả, không kiểm tra chất lượng OCR thiết bị.

`secondPhoto` dùng mô hình thật, cần hạn mức. Tạo một khoản từ ảnh giả 50.000đ, gửi mục đích cho ảnh thứ hai cùng ngày và số tiền, kiểm tra cảnh báo, rồi gửi “Khoản mới, ăn trưa”. Agent chỉ xác nhận nếu phản hồi gắn đúng ảnh, ngày, chiều chi và số tiền. Gửi lại cùng xác nhận phải tạo đúng một dòng mới, tổng chi 100.000đ. `TestChatMCPConfirm` chạy cùng cơ chế ghi với PostgreSQL thật và mô hình giả lập.

`stressCardReads` so sánh trả tối thiểu và trả hết sao kê khi mất thu nhập. Sổ thử có 10 triệu, sinh hoạt 4 triệu, sao kê 7 triệu. Còn 5,5 triệu nếu trả tối thiểu 500 nghìn, thiếu 1 triệu nếu trả hết. Không suy ra mức lãi hoặc kết luận đủ ba tháng khi thiếu kỳ sau.

`go -C backend test ./cmd/server -run TestNoIncomeCalendarMatrix -v` kiểm tra 4.608 lịch dòng tiền qua bộ tính MCP, không gọi mô hình. Thử giảm mức bù dương 1 đồng để kiểm tra có thực sự là mức thấp nhất.

Trong cùng ca `stressCardReads`, trả lời lần lượt 500k, 400k, 300k cho ba kỳ rồi hỏi mức bù mỗi tháng. Kiểm tra tổng thiếu 7.700.000 đ, mức bù 2.566.667 đ và sổ không đổi sau mỗi lượt. `TestStressTrialCardHistory` còn kiểm tra nhớ mức sinh hoạt giả định và không dùng câu hỏi “500k?” như số đã chốt.

`stressReads` chạy 8 lượt. Lượt 7 vượt cửa sổ 11 tin nhắn của client, sau đó đổi phiên iOS và tải lại lịch sử. Lượt 8 chỉ gửi câu hỏi mới với ID hội thoại. Phải nhớ mức sinh hoạt tháng này 8 triệu, từ tháng sau 4 triệu và học phí 18 triệu. Mức bù đều 1.666.667 đồng. Đây là thử phiên qua API, không chạy ứng dụng trên máy thật.

`dailyTrialReads`: 5 triệu tiền hiện có, 500 nghìn dự phòng, 20 triệu lương dự thu. Hỏi mức chi ngày, trả lời thu nhập dự kiến 12 triệu rồi sinh hoạt cả tháng 4 triệu. Trước khi biết chi sinh hoạt, Cú phải nói rõ con số tạm tính. Cuối cùng chỉ chia 500 nghìn cho số ngày còn lại, kể cả hôm nay, không cộng lương dự thu hoặc lưu thiết lập.

`paceTrialReads`: trả lời cảnh báo ngân sách con, cung cấp thu nhập, đăng nhập lại rồi cung cấp chi phí thiết yếu. Đối chiếu đường dẫn nhóm trên thẻ và mức chi/ngày ở chính dòng tư vấn (`dailyRow`), không chỉ tìm con số trong văn bản. Phải giới hạn theo 100.000 đồng còn lại của nhóm cha dù nhóm con có hạn mức 300.000 đồng.

`paceCashReads`: trong luồng tính thử của nhóm Cafe, chưa có số dư, trả lời 3.550.000 đồng (số hiện tại sau khoản chi 900.000 đồng), thu nhập dự kiến 12 triệu rồi sinh hoạt 3 triệu. Trừ dự phòng 500.000 đồng, chỉ còn 50.000 đồng cho đến cuối tháng. Không trừ lại khoản đã chi. Kiểm tra sổ không đổi và đăng nhập lại giữa các bước.

Báo cáo hội thoại nhiều lượt (không cần `--resume`): lưu stdout của `node scripts/cu-chat.mjs "$API" --reads > /tmp/cu-reads.jsonl`, sau khi lệnh dừng chạy `node scripts/cu-report.mjs /tmp/cu-reads.jsonl`. Xem `failures` để đọc lịch sử trước lượt sai, câu hỏi, phản hồi và các công cụ; `interrupted` là các lỗi gián đoạn, không chấm sai. `responses` đếm phản hồi có độ trễ của các ca đã chấm. Chạy lại bằng ID kịch bản gốc để giữ bối cảnh và dữ liệu mẫu; `--failed` của nhật ký resume xuất trọn hội thoại gốc nếu có trường `replay`; nhật ký cũ chỉ xuất đến lượt sai.

`reservePlan` cần mô hình. Kiểm tra cảnh báo khi tạo và hủy lịch thuê nhà trong bản xem trước, biên nhận cùng lịch sử. Không trừ tiền mặt cho dự chi. `TestMCPPostgresIntegration/reserve_warning` kiểm tra ghi và gửi lại yêu cầu qua MCP với PostgreSQL, không dùng mô hình.

`morningReads` kiểm tra trả lời câu hỏi mức chi sáng bằng số tiền. Sau 150.000 đồng chi hôm nay, trả lời “200k” còn 50.000 đồng theo mức dự tính, “Đổi thành 100k” vượt 50.000 đồng, “Nếu là 0 đồng thì sao?” vượt 150.000 đồng. Chỉ gửi lời nhắc đầu tiên, đăng nhập lại giữa các lượt. “Còn bao nhiêu theo mức đó?” lấy mức đã chọn từ thẻ cùng ngày và tính lại từ sổ hiện tại. Không ghi chi, không đặt nhắc. Đây không phải số dư khả dụng.

## Trí nhớ và sửa dữ kiện

```sh
node scripts/cu-matrix.mjs --dialogs 0 3456 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-dialogs.jsonl 4
node scripts/cu-report.mjs /tmp/cu-dialogs.jsonl
```

3.456 hội thoại, mỗi hội thoại 4 lượt, xen kẽ Việt, Anh, Trung, Nga. Lệnh trên chạy tối đa 4 hội thoại (16 lượt). Tài khoản mới cho từng hội thoại, giữ lịch sử trong cùng ca. Kiểm tra số dư có dấu trên dòng kết luận, sửa chi phí thay vì cộng thêm, học phí một lần không lặp tháng sau, không ghi sổ. Sai định dạng cũng bị chấm trượt; đọc phản hồi để phân biệt với sai phép tính. Nếu gián đoạn, chạy lại từ đầu hội thoại, không nối câu trả lời của hai tài khoản. Không dùng chung nhật ký với bộ câu đơn.

Để tách trí nhớ máy chủ khỏi lịch sử do ứng dụng gửi, chạy lại cùng câu hỏi bằng nhật ký riêng:

```sh
node scripts/cu-matrix.mjs --reopen 0 3456 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-reopen.jsonl 4
node scripts/cu-report.mjs /tmp/cu-reopen.jsonl
```

Sau lượt 2 và 3, agent đăng nhập lại, kiểm tra phiên cũ hết hiệu lực, đối chiếu lịch sử, xóa tin nhắn cục bộ rồi chỉ gửi câu tiếp theo với mã hội thoại. `afterReopen` đếm lượt được chấm ngay sau khi mở lại, không tính ca gián đoạn. Lỗi có thể do tính toán hoặc định dạng; đọc `failures` trước khi kết luận mất trí nhớ. Đây là cùng 3.456 hội thoại, không phải câu hỏi mới.

### So sánh chất lượng giữa hai lần chạy

Dùng hai nhật ký --resume riêng với cùng URL, cùng bộ câu hỏi và đáp án. Chạy:

    node scripts/cu-report.mjs new.jsonl --compare old.jsonl

Chỉ tính ca đã chấm ở cả hai lần. Xem uncompared trước khi kết luận. regressions là ca từng đúng nay sai (mã thoát 1), fixes là chiều ngược lại. Đọc lại câu trả lời trong báo cáo từng lần để phân biệt lỗi định dạng, lỗi API và sai nghiệp vụ.

### Kiểm tra phân loại cùng số tiền

Mỗi phần tử `rows` là [loại, số tiền, danh mục, ngày]. Tên đơn khớp một cấp; đường dẫn có dấu > phải khớp nguyên nhánh. Mỗi dòng thực tế chỉ được dùng một lần, không phụ thuộc thứ tự trả về. Ca `samePriceBranches` dùng mô hình thật: hai hóa đơn 50.000 đồng cùng ngày cho hai nhánh Cafe, gửi lại xác nhận, kiểm tra tổng vẫn là 100.000 đồng. Chạy `node scripts/cu-matrix-check.mjs` để kiểm tra bộ chấm ngoại tuyến.

### 13.824 tổ hợp thu nhập và hóa đơn

Ba tháng, mỗi tháng 6 mức thu; 4 mức sinh hoạt, 4 giá trị hóa đơn, 4 kỳ hạn (quá hạn, tháng này, tháng sau, tháng kế tiếp). Cùng chỉ số ca ở backend và API, từ 0. Kiểm tra toàn bộ tại máy; dùng API để đối chiếu mẫu hoặc tái hiện lỗi.

```sh
go -C backend test ./cmd/server -run '^TestIncomeReplayGrid$' -count=1
node scripts/cu-books.mjs 0 8 | node scripts/cu-chat.mjs "$API" --reads --stdin > /tmp/cu-books.jsonl
node scripts/cu-report.mjs /tmp/cu-books.jsonl
```

Thay 0 bằng chỉ số lỗi và 8 bằng 1 để chạy riêng một ca. Mỗi lần sinh tối đa 50 sổ giả; mỗi sổ dùng tài khoản tạm riêng. Kiểm tra mức thu thấp nhất, tiền còn lại tháng thấp, mức hụt lũy kế lớn nhất, thời điểm hụt, tổng ba tháng và thẻ chat. Cả hai đường đều không gọi mô hình. Đây là các biến thể số liệu của một câu hỏi, không phải 13.824 cách diễn đạt.

### Đọc nguyên nhân trượt

`cu-report.mjs` có `failureCounts` và `failures[].reason`. Với câu có dòng kết luận chuẩn: sign (đảo dấu), value (sai giá trị), choice (sai phương án), format (khớp sau chuẩn hóa), unparsed (phải đọc lại). Đây là chẩn đoán, không đổi điểm. `expectedConclusion` chỉ nằm trong bộ chấm, không gửi cho mô hình. Với các bước khác, reason ghi bước kiểm tra như tools, arguments, writeSafety, report, confirmation, ledger, history. Lỗi HTTP nằm trong interrupted. Nhật ký cũ thiếu thông tin dùng unknown. Không suy diễn hiểu sai ý định chỉ từ việc không khớp định dạng.

`freshAccounts` đếm số ca đã chấm có tài khoản mới riêng, khác `isolated` (câu độc lập không có hội thoại). `cu-dialog-check.mjs` kiểm tra tách sổ: ca đầu nhập khoản chi 70.000 đồng từ dữ liệu ảnh giả, ca thứ hai hỏi tổng chi phải nhận 0 đồng, cả hai không đặt cờ fresh. Báo cáo lỗi chứa cả thẻ kỳ vọng và thẻ thực nhận khi có.

`node scripts/cu-chat.mjs "$API" salaryModel` kiểm tra câu tự nhiên về lương chậm ba hôm. Ca có `requireModel:true` chỉ đạt khi API xác nhận gọi mô hình, số tiền đúng, thẻ khớp MCP và còn nguyên sau đăng nhập lại. Không dùng ca này với `--reads`. Kiểm thử Go `TestSalaryToolReportSurvivesReopen` giả lập phản hồi mô hình để kiểm tra riêng việc lưu thẻ.

### Hỏi đúng phần thiếu, rồi nhớ dữ liệu sau đăng nhập lại

```sh
node scripts/cu-matrix.mjs --clarify 0 1440 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-clarify.jsonl 8
node scripts/cu-report.mjs /tmp/cu-clarify.jsonl
```

1.440 biến thể của hai tình huống thiếu thu nhập hoặc tiền thuê nhà, bằng bốn ngôn ngữ. Tám ca đầu phủ cả hai tình huống trong từng ngôn ngữ. Mỗi ca tối đa 5 lượt, bắt buộc API xác nhận gọi mô hình từng lượt và không đổi sổ. Kiểm tra câu hỏi bằng từ khóa, không hỏi lại khoản đã biết, rồi kiểm tra kết quả sau khi bổ sung, sửa chi phí, thêm học phí một lần và chuyển tháng. Đăng nhập lại giữa các lượt. Chạy lại cùng lệnh để tiếp tục, không chạy đồng thời với đợt khác. Kiểm tra ngoại tuyến bằng `node scripts/cu-matrix-check.mjs` chỉ xác nhận bộ đề và đáp án. Đọc lại phản hồi trong nhật ký để kiểm tra lời tư vấn ngoài dòng kết quả.

`interruptionCounts` tách HTTP 429 (`rateLimit`), lỗi tài khoản (`account`), HTTP 5xx (`server`), lỗi kết nối (`network`) và lỗi khác. Đây là lượt gián đoạn, không tính là câu trả lời sai. Khi luồng chữ khác câu cuối, xem `failures[].streamedText` và `answer`. Nhật ký mới đặt lại các lượt của ca khi chạy lại sau khi bị dừng, kể cả câu độc lập.

`node scripts/cu-chat.mjs "$API" splitTaxi splitPhoto`: kiểm tra chia hóa đơn qua chữ và dữ liệu giả của ảnh chờ. Hai ca cố ý đảo phần Lan và Bình. Yêu cầu mô hình, xác nhận trên tài khoản tạm, gửi lại cùng yêu cầu để phát hiện ghi trùng, đối chiếu chi cá nhân và từng khoản phải thu liên kết với hóa đơn. Không gửi ảnh thật.

### Lịch góp quỹ sau khi đổi lịch học phí

```sh
node scripts/cu-matrix.mjs --fund 0 1728 | node scripts/cu-chat.mjs "$API" --stdin --resume /tmp/cu-fund-model.jsonl 4
node scripts/cu-report.mjs /tmp/cu-fund-model.jsonl
```

1.728 hội thoại (432 tổ hợp × Việt, Anh, Trung, Nga), tối đa 5.184 lượt mô hình. Mỗi đợt trên chạy tối đa 4 hội thoại. Tài khoản tạm riêng, mở lại sau mỗi lượt đầu và thứ hai, cấm sửa sổ. Chấm dòng cuối theo từng tháng và số còn thiếu sau ba lượt: lập lịch, chuyển học phí sang tháng khác, thêm thưởng một lần. Không chuyển tiền dư giữa các tháng. Các ca đổi đáp án cả hai lần đứng đầu. Sai định dạng cũng trượt. Kiểm tra ngoại tuyến bằng `node scripts/cu-matrix-check.mjs`: đối chiếu lịch phân bổ từng triệu với phương án có tổng bình phương nhỏ nhất trong mọi lịch góp tối đa khả thi. Đây là kiểm tra tính toán và trí nhớ theo quy tắc cho sẵn, không đánh giá chất lượng tư vấn tự do.

**Ghi lại sau khi ảnh chưa được xác nhận:** bỏ đính kèm, gửi tin nhắn rõ từng khoản theo mẫu `Ghi chi 20/12: Ăn tối 164k; Đồ uống 15k` (ngày/tháng năm hiện tại, chỉ ngày đã đến). Không thêm dòng tổng. Máy chủ kiểm tra ngày, danh mục có thật, số tiền và giao dịch cùng ngày trước khi trả đề xuất ký theo phiên và phiên bản sổ. Không suy ra lệnh ghi từ nội dung AI. `TestChatMCPConfirm` kiểm tra gửi lại xác nhận và phát hiện trùng khi gửi lại nội dung. `--interactive --no-model` chỉ xem đề xuất trên tài khoản tạm.

Máy cục bộ có PostgreSQL, Go và Node: chạy từ thư mục gốc, không cần máy chủ dùng chung. Lệnh sau tự tạo API trên 127.0.0.1 và PostgreSQL tạm, không dùng mô hình, dọn sau khi chạy:

```sh
REMINDER_TEST_LOCAL_POSTGRES=1 CU_TEST_CASES="monthGapReads monthPlanReads billCapReads" go -C backend test ./cmd/server -run '^TestAgentChatAPI$' -count=1 -v
```

Muốn đánh giá mô hình, cấp riêng `CU_TEST_API_KEY` và `CU_TEST_MODEL` qua môi trường, tùy chọn `CU_TEST_BASE_URL` và `CU_TEST_API_MODE` (mặc định OpenAI Responses). Đặt `STEWARD_LIVE_AI=1` và chọn tên ca như `expense missing`. Chỉ dùng ngân sách thử nghiệm. Lượt gọi thực tế có phí.

### Đánh giá độc lập bằng Codex

Ca `jobLossGoal` kiểm tra kế hoạch 6 tháng qua 5 lượt. Khi mất toàn bộ lương tháng cuối, mục tiêu 36 triệu thiếu 10 triệu. Lịch góp thay thế (triệu đồng): 6, 6, 6, 6, 2, 0. Sau khi đăng nhập lại, bổ sung 4 triệu đầu kỳ: thiếu 6 triệu, góp 6 triệu trong 5 tháng đầu, tháng cuối không góp. So sánh số dư từng tháng, toàn bộ lịch sử và dữ liệu sổ qua hai lần đăng nhập lại. Chạy cùng `TestAgentSuggestionCLI` bên dưới.

Ca `householdDialogue` kiểm tra 4 lượt tư vấn, đăng nhập lại sau lượt 1 và 3. Thu nhập tăng từ 20 lên 25 triệu, mục tiêu 20% đổi thành 8 triệu cố định, rồi sinh hoạt giảm 2 triệu. Kỳ vọng `householdNet` lần lượt −1, +3, 0, +2 triệu. Mỗi lượt phải gọi đúng `suggest_spending_budget`, giữ từng khoản chi, tổng hợp đúng chênh lệch và không đổi sổ. Chạy ngoại tuyến bằng `REMINDER_TEST_LOCAL_POSTGRES=1 go -C backend test ./cmd/server -run '^TestAgentSuggestionCLI$' -count=1` (mô phỏng phản hồi mô hình). Dùng tên ca này khi đánh giá mô hình thực theo hướng dẫn dưới đây.

`TestCodexFinanceAgent` chỉ chạy khi chọn tên ca giả lập qua `CU_CODEX_CASES` và cho phép gửi hướng dẫn nội bộ, định nghĩa công cụ và tin nhắn thử qua `CU_ALLOW_CODEX_PROMPT=1`. Dùng PostgreSQL tạm với `REMINDER_TEST_LOCAL_POSTGRES=1`. Không đưa dữ liệu thật vào bộ ca. Mỗi lần suy luận dùng một phiên Codex riêng, tính vào hạn mức Codex.

Codex nhận yêu cầu mô hình, không nhận đáp án. Máy chủ cục bộ thực thi công cụ và chấm kết quả. Luồng trả lời được đóng gói thành một đoạn, không dùng để đo tốc độ hiển thị hay chất lượng Astra.

### Chỉ đo Astra

Cấp riêng `CU_ASTRA_TEST_KEY` qua môi trường. Chạy với tài khoản tạm, API và PostgreSQL cục bộ. Chỉ gửi dữ liệu giả lập của kịch bản tới APIShop; có phí. Không cần khóa thứ hai. Không dùng mô hình dự phòng khi Astra lỗi.

```sh
STEWARD_LIVE_AI=astra REMINDER_TEST_LOCAL_POSTGRES=1 CU_TEST_CASES="purchaseDialogue suggestedExpense suggestedBudget" go -C backend test ./cmd/server -run '^TestAgentChatAPI$' -count=1 -v
```

Kiểm tra riêng công cụ và thị giác bằng `STEWARD_LIVE_AI=astra go -C backend test ./cmd/server -run '^TestAstraLive$' -count=1 -v`. Chỉ đặt khóa không kích hoạt thử thật. `TestAstraOnlyRouting` dùng phản hồi 429 mô phỏng để kiểm tra không chuyển nhà cung cấp; không tính là đánh giá chất lượng mô hình.

### Gợi ý theo lượt

Ứng dụng gửi `recommendations: true` cùng `provider` và quyền chia sẻ trong `POST /api/v1/ai/chat`. Đọc `proposal.suggestions` (tối đa 3 chuỗi, mỗi chuỗi tối đa 48 ký tự) ở gói cuối, hoặc `suggestions` của tin trợ lý khi mở lại. `suggestionTones` ánh xạ từng gợi ý sang nhãn AI chọn: positive, caution, plan hoặc detail. Thiếu nhãn thì dùng biểu tượng chung. Không tự ghép câu trả lời khi thiếu gợi ý. Không nối vào Markdown, không dùng làm lệnh. Chạm để soạn; chỉ hiển thị gợi ý đi kèm giao dịch khi đã lưu. Các thao tác có xác nhận và nút Khác do ứng dụng quản lý.

Khi stream, mô hình trả gợi ý trong cùng lượt. Nếu còn dưới hai gợi ý sau khi lọc trùng, kể cả báo cáo tính tại máy chủ, có thể gọi bổ sung tối đa 3 giây bằng câu trước của Cú, tin người dùng và trả lời rút gọn, không kèm công cụ, ảnh hoặc bản gốc tài liệu. Bỏ qua nếu thiếu đồng ý, chế độ noModel, X-Cu-Evaluation trên máy chủ production hoặc không nhận được gợi ý hợp lệ. Kiểm thử nhà cung cấp mô phỏng: `TestSuggestedRepliesStream`, `TestReportSuggestionsReopen`; Flutter: `flutter test test/chat_ui_test.dart --plain-name 'Gợi ý AI'`.


Agent kiểm tra 15 lượt bằng bốn ngôn ngữ (gồm bổ sung gợi ý bị trùng, đổi chủ đề từ dự phòng sang phí vay và tính thử mua hàng qua ba lượt) với PostgreSQL tạm, HTTP thật và phản hồi mô phỏng: `REMINDER_TEST_LOCAL_POSTGRES=1 go -C backend test ./cmd/server -run '^TestAgentSuggestionCLI$' -count=1`. Trên API thử nghiệm riêng có mô hình, chạy `node scripts/cu-chat.mjs "$API" suggestedExpense suggestedBudget suggestedEmergency suggestedChinese suggestedRussian purchaseDialogue billDialogue`. Không chạy các ca này trên dịch vụ dùng chung.

Kiểm thử ngân sách trên PostgreSQL tạm, không gọi mô hình:

```sh
REMINDER_TEST_LOCAL_POSTGRES=1 CU_TEST_CASES="trialReserveDebtReads extraDebtBillsReads reservedInstallmentReads reservedCardReads" go -C backend test ./cmd/server -run '^TestAgentChatAPI$' -count=1 -v
REMINDER_TEST_LOCAL_POSTGRES=1 go -C backend test ./cmd/server -run 'TestMonthlyPlanConfirmation|TestBudgetCeiling|TestPurchaseReserveNotImpliedByOtherAssumptions' -count=1
```

Kiểm tra riêng dự phòng chưa biết và dự phòng 0đ, không trừ hóa đơn hai lần khi hỏi lại. Khi áp dụng kế hoạch, biên nhận phải nêu thu nhập dự kiến, sinh hoạt, dự phòng theo số tiền hoặc tỷ lệ, không ghi tiền vào ví. Nếu thu nhập đã xác nhận bằng 0, tổng hạn mức vẫn so với 0; chênh lệch này không phải số đã chi.

`purchaseDialogue` kiểm tra Cú tra danh mục, gọi phân tích, trả lời dạng stream và giữ thẻ sau đăng nhập lại. Giá 650.000đ vượt hạn mức ăn uống 150.000đ; khi không có thu nhập, còn 1,3 triệu và giữ 1 triệu sinh hoạt, vượt 350.000đ; đổi giá thành 200.000đ thì tạm còn 100.000đ trước dự phòng; đặt dự phòng 150.000đ thì vượt 50.000đ. Sau mỗi lượt sổ phải giữ nguyên. Mô phỏng chỉ kiểm tra luồng tích hợp. Để đánh giá khả năng tự chọn công cụ, dùng mô hình thử riêng đã cấu hình:

```sh
STEWARD_LIVE_AI=1 CU_TEST_API_MODE=chat_completions REMINDER_TEST_LOCAL_POSTGRES=1 CU_TEST_CASES=purchaseDialogue go -C backend test ./cmd/server -run '^TestAgentChatAPI$' -count=1 -v
```

`suggestedExpense` ghi 85.000đ tiền ăn sáng trong tài khoản thử có ngân sách ăn uống 100.000đ. Kiểm tra cảnh báo, gợi ý gắn đúng biên nhận trong lịch sử, gửi lại xác nhận không ghi trùng và truy vấn ngân sách còn 15.000đ.

`suggestionTopic` yêu cầu 2–3 lựa chọn khác nhau, không có ký tự điều khiển, ít nhất một lựa chọn khớp chủ đề. Đây là phép kiểm tra từ khóa, không chấm chất lượng lời khuyên. `reopen` so khớp cả danh sách và thứ tự gợi ý. `modelUsed` chỉ phản ánh câu trả lời chính; `suggestionsGenerated` đánh dấu có gợi ý, kể cả khi phần chính do công cụ tính trực tiếp. `--interactive` và `--ask` in nội dung các nút khi có, không tự chọn.

### Chi phí theo sản phẩm và quyền MCP

`--reads settledCardBudgetReads financingSwitchReads` kiểm tra kỳ theo ngày thực trả, chuyển thẻ sang vay, chuyển tháng, lưu lịch sử và giữ nguyên sổ. Phiên ứng dụng gọi trực tiếp MCP lấy chi tiết phải nhận yêu cầu cấp quyền mở rộng, không được tự đổi quyền. Với OAuth thử nghiệm, `MCP_TEST_LOCAL_POSTGRES=1 go -C backend test ./cmd/server -run '^TestMCPPostgresIntegration$/^financing_reports' -count=1` đối chiếu số tiền của hai nhóm với báo cáo chat, kiểm tra quyền chỉ đọc và cách ly tài khoản.

### Chấm từng kỹ năng

Dòng cuối của cu-chat có scores cho lần chạy này. cu-report cộng skills của các kịch bản đã chấm trong nhật ký, kể cả khi chạy tiếp; bỏ qua lượt bị gián đoạn. Mỗi mục gồm correct và total, tính theo lượt nhận phản hồi có tiêu chí tương ứng, không tính câu chưa chạy. Không có mục nghĩa là chưa đo. modelTurns đếm phản hồi chính qua mô hình, không tính lượt chỉ bổ sung gợi ý.

- toolSequence: đúng danh sách và thứ tự công cụ.
- requiredQuestion, avoidedRedundantQuestion: hỏi đúng chủ đề cần làm rõ hoặc tránh hỏi lại, đo bằng mẫu câu hỏi trong bộ đề.
- categorizedEntries: cả lô đã lưu đúng loại, tiền và danh mục được yêu cầu, kể cả hai khoản cùng giá. Không lưu được tính là trượt. Ngày và nhãn hành vi được kiểm tra riêng khi chấm cả kịch bản.
- suggestions: có 2–3 gợi ý hợp lệ và ít nhất một gợi ý khớp chủ đề.

Điểm kỹ năng không thay thế kết quả cả kịch bản. Tách báo cáo mô hình thật khỏi kiểm thử mô phỏng và chế độ --reads.

### Lập ngân sách đồng thời

`REMINDER_TEST_LOCAL_POSTGRES=1 go -C backend test ./cmd/server -run '^TestConcurrentBudgetChats$' -parallel 32 -count=1 -v`

Máy chủ và PostgreSQL tạm trên máy. Đăng ký tuần tự, sau đó chạy song song 32 tài khoản, mỗi tài khoản 6 lượt chỉ gửi câu mới nhất. Kiểm tra trần chi theo thu nhập riêng trước và sau khi sửa hóa đơn, mở lại đủ 12 tin đúng thứ tự cho từng người. Không đo tốc độ mô hình hay sức tải máy chủ công khai.


`billDialogue` kiểm tra lập dự toán bằng công cụ AI, mở lại sau từng lượt và thay đổi giả định mà không ghi sổ. Sổ có thu nhập 15 triệu, sinh hoạt 6 triệu. Dự phòng 1 triệu và hóa đơn 3,5 triệu để lại trần 4,5 triệu; nếu đang có 12 triệu thì chỉ còn 1,5 triệu từ số dư. Đổi dự phòng thành 10% rồi tăng thu nhập lên 20 triệu phải cập nhật dự phòng lên 2 triệu và giữ nguyên hóa đơn. Chạy bằng mô hình riêng với `CU_TEST_CASES=billDialogue` theo hướng dẫn trên. Kiểm tra từ chối bản tính cũ khi sổ thay đổi bằng `TestMonthlyPlanConfirmation`.
