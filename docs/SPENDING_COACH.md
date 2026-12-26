# Cố vấn chi tiêu — Cú, MCP và web

## Đã triển khai
- Khi ghi **khoản chi**, người dùng có thể phân loại `thiết yếu/linh hoạt` và động lực `đã lên kế hoạch / bốc đồng / khuyến mãi / cảm xúc / giao tiếp xã hội`. Hai trường tùy chọn để tương thích giao dịch cũ.
- Trang **Thói quen chi tiêu** trong sidebar và thanh điều hướng điện thoại, liên kết nhanh từ trang Tổng quan.
- Phân tích tiền chi thiết yếu, tiền chi linh hoạt và khoản chưa gắn nhãn (tạm tính vào linh hoạt để không đề xuất quá nhiều), cùng lượng chi do mua bốc đồng/cảm xúc/khuyến mãi.
- Hạn mức ước tính hàng tháng = `max(0, thu nhập khai báo - dự phòng - trả nợ tối thiểu - đóng phường - chi thiết yếu ngoài lịch - hóa đơn chưa trả đến cuối tháng)`. Gồm cả khoản quá hạn. So với tiền mặt đã trừ nghĩa vụ và chọn mức thấp hơn; không trừ hóa đơn lần nữa. Ca `billCapReads` kiểm tra số dư cao hơn thu nhập tháng.
- Khi lập ngân sách, dùng `monthlyDebtAllocation`: gốc, lãi và phí vay thực trả theo ngày trong tháng (kể cả tất toán và trả cho kỳ khác), cộng phần còn phải trả của kỳ này, lãi và phí thẻ đã trả trong tháng (`cardCostsPaidThisMonth`) và phần thẻ chưa trả theo phương án sao kê. Khi chọn đáo thẻ, chỉ phí đáo đã ghi đúng kỳ mới giảm phí dự kiến; không coi phí đó là đã thanh toán tối thiểu cho ngân hàng. Trả gốc thẻ làm giảm tiền mặt, không tính lại thành chi phí. Khoản chỉ trả lãi dùng tiền lãi để đối chiếu kỳ. Không trừ thêm `minimumDebtPayments` hay toàn bộ tiền trả thẻ. Ví dụ kỳ 1 triệu đã trả 400 nghìn: dành tổng 1 triệu; nếu trả 1,2 triệu: tính 1,2 triệu. Trả trước đủ kỳ này từ tháng trước: không trừ lại.
- Tiền chi linh hoạt còn lại = hạn mức trừ chi linh hoạt, khoản chưa phân loại, và phần chi thiết yếu vượt dự kiến. Chia số còn lại cho ngày còn lại **kể cả hôm nay** để có giá trị tham khảo/ngày.
- Theo dõi nhịp chi trong tháng và cảnh báo khi tốc độ chi có thể vượt mức; cảnh báo thiếu thu nhập dự kiến cho các khoản ưu tiên.
- Gợi ý hạn mức theo tỉ lệ danh mục từ tối đa **ba tháng hoàn tất**; nếu chưa có lịch sử dùng số liệu tháng đang chạy và báo rõ ít dữ liệu.
- Nút **Dùng hạn mức** chỉ ghi hạn mức nhóm khi người dùng xác nhận, không tự chuyển khoản hoặc vay.
- Trợ lý trong app có thêm thông điệp về chi tiêu/ngân sách; MCP bổ sung công cụ **read-only** `analyze_spending_behavior`, chỉ xuất báo cáo tổng hợp, không xuất ghi chú hay từng giao dịch.
- Backend Go và frontend đều xác thực giá trị nhãn; dữ liệu version 1 cũ tương thích.

## Luồng tư vấn trong chat

Khi thiếu số liệu để lập ngân sách tháng, Cú đưa mức tham khảo riêng cho từng câu hỏi:

- Thu nhập: lấy tháng thấp nhất nếu cả 3 tháng đã kết thúc đều có thu. Không tính tiền vay, tiền hoàn hoặc gốc cho vay thu về.
- Sinh hoạt: trung bình các tháng có chi thiết yếu ròng trong 3 tháng đã kết thúc, cần ít nhất 2 tháng. Loại hóa đơn đã liên kết; nếu tháng này đã chi nhiều hơn, dùng mức đã chi.
- “Cứ lấy mức đó” dùng con số trên thẻ vừa hiển thị cho bản tính thử. Không lưu thiết lập. Kiểm thử qua API: `--reads incomeReferenceReads livingReferenceReads`.

Với khoản trả góp chỉ có ngày và mức trả hằng tháng, Cú đối chiếu kỳ tháng vừa qua trước khi gợi ý mức chi. Nếu chưa ghi đủ, Cú hỏi phần còn lại thay vì tự trừ tiền. Khoản chuyển muộn có ghi kỳ trả được tính vào đúng kỳ, chỉ từ ngày chuyển. Không suy ngược lịch trước ngày tạo khoản vay. Kiểm thử API: `--reads priorInstallmentReads`.

1. Khi người dùng hỏi “Lương của mình đủ mua máy 8 triệu không?” hoặc “Lập ngân sách sinh hoạt cho tháng này”, gọi `analyze_spending_behavior`. Phân biệt câu hỏi với lệnh đặt ngân sách hoặc ghi giao dịch.
2. Hỏi dữ liệu thiếu, từng câu một. Thu nhập tháng là tiền dự tính, không thay thế số dư hiện tại. Chi thiết yếu là phần ngoài lịch. Không tự gắn nhãn thiết yếu cho giao dịch. Riêng khi tính tiền có thể chi, khoản chưa gắn nhãn, không trả bằng thẻ và thuộc nhóm thiết yếu rõ ràng (đi chợ, xăng xe, thuốc, tiền nhà…) được trừ vào mức sinh hoạt để không giữ tiền hai lần; thẻ trả lời nêu rõ số đã suy ra. Nhãn người dùng chọn luôn được ưu tiên. Danh sách nhóm: `essential_category.go`.
3. `recommendedDailyLimit` là trần chi linh hoạt mỗi ngày, làm tròn xuống, tính cả hôm nay. Giữ sinh hoạt, dự phòng, nghĩa vụ, đủ sao kê và phần cần góp mục tiêu có hạn. Không cộng tiền chưa về. Khi đã xác nhận thu nhập bằng 0, chỉ dựa trên tiền hiện có đến cuối tháng. Nếu chưa biết sinh hoạt (`configuredEssentials=false`), thu nhập hoặc số dư, hoặc cần đối chiếu sao kê, trả null. Không thay bằng dự báo tháng. Kiểm tra `--reads recommendedDailyReads unknownLivingReads`.
4. So sánh tối đa 10 hạn mức. Với `analyze_spending_behavior`, tham số tùy chọn `category` ưu tiên đúng nhóm hoặc đường dẫn được hỏi. Tiếp theo là các nhóm đã vượt hoặc hết, rồi các nhóm dự kiến vượt nhiều nhất, sau đó các nhóm còn ít nhất. Tổng hạn mức vẫn tính toàn sổ. Mỗi tháng dùng lại hạn mức, tính lại chi ròng theo ngày. Không cộng ngân sách cha với con. `categorySuggestions` là gợi ý cho tối đa 6 nhóm, không phải hạn mức đã lưu. Nếu các tháng trước chỉ có chi thiết yếu hoặc đã hoàn hết chi linh hoạt, chỉ gợi ý từ khoản mua tháng này sau hoàn, nói rõ tháng chưa kết thúc. Tiền hoàn cho khoản cũ vẫn giảm chi ròng tháng nhận, không giảm giá trị mua mới khi học thói quen. Mức đề xuất không vượt chi trung bình quan sát được. Trước khi chia hạn mức, giữ lại phần cần góp tháng này cho mục tiêu có hạn. Hóa đơn đã thanh toán theo lịch chỉ tính một lần vào nghĩa vụ, không học thành thói quen mua sắm linh hoạt.
5. Chỉ khi người dùng yêu cầu đặt hạn mức mới dùng `set_budget`. Ví dụ “Đặt ngân sách ăn uống 3 triệu mỗi tháng”. Khi user sửa số tiền, cập nhật hạn mức cùng danh mục. Không thay đổi giao dịch cũ.

## Kiểm tra trước phát hành

- Lương chưa về, có khoản nợ sắp đến hạn: không dùng dự thu để nâng mức chi.
- Chi 150.000đ cà phê, hoàn 20.000đ, hạn mức Ăn uống 100.000đ: vượt 30.000đ. Tháng sau còn 100.000đ nếu chưa chi.
- Không có lịch sử: không bịa tỷ lệ. Một lần mua cà phê không phải cơ sở để phân bổ cả tháng cho cà phê.
- Các mức là ước tính theo sổ. Các khoản chưa khai báo không được tự động biết.

## Nhắc ngay trên biên nhận

Khi chi ròng của nhóm tăng qua 80%, chạm 100% hoặc vượt hạn mức tháng, biên nhận báo số còn lại, mức đã dùng hết hoặc phần vượt. Một lô vượt nhiều mốc chỉ báo mốc cao nhất của từng nhóm. Không nhắc lại khi vẫn ở cùng khoảng. Nếu hoàn tiền kéo nhóm xuống dưới ngưỡng, lần chi vượt lại có thể phát cảnh báo mới. Quy tắc nhắc tháng do người dùng tạo với cùng nhóm và mức được ưu tiên thay thông báo tự động. Đây là phản hồi trong ứng dụng, không gửi thông báo ngoài màn hình khóa.

## Chi linh hoạt khi đang tiết kiệm

Thẻ “Còn chi được bao nhiêu?” hiển thị cả tiền trước khi góp thêm và tiền còn chi nếu giữ tiến độ. Phần cần góp là kế hoạch, chưa trừ vào sổ. Không lấy dự thu để bù cho phần thiếu.

Trong `cashRoom` và `analyze_spending_behavior`, `savingsNeededThroughMonthEnd` cộng phần còn phải góp của các mục tiêu có hạn từ hôm nay. Hạn trong tháng: tính toàn bộ phần thiếu. Hạn xa hơn: phân bổ đều theo ngày đến hạn, làm tròn lên từng mục tiêu cho phần tháng này. Không tính lại phần đã dành. Mục tiêu quá hạn hoặc chưa có hạn được đếm riêng.

`dailyLimitAfterDatedGoals` là mức chi linh hoạt mỗi ngày nếu ưu tiên tiến độ trên. `savingsPlanGap` là phần góp vượt khả năng theo tiền hiện có và kế hoạch. Cả hai để trống nếu thiếu thu nhập, số dư hoặc chưa đối soát nghĩa vụ. Đây là phương án tư vấn, không tự ghi khoản góp hay bảo đảm tiền về đúng hạn.

## Đối chiếu hạn mức với thu nhập

`categoryLimitTotal` tính toàn bộ hạn mức tháng đã lưu, kể cả nhóm ngoài 10 dòng đầu. Nếu có trần cha thì các trần con nằm trong đó. Nhãn trùng nhiều nhánh hoặc hai hạn mức cùng đường dẫn khiến tổng chưa xác định. `categoryLimitsAboveIncome` so tổng trần với thu nhập dự kiến, để trống khi chưa rõ thu nhập hoặc tổng trần. Đây là giả định dùng hết các hạn mức, không phải số đã chi hay tiền có thể tiêu. Không cộng thêm chi thiết yếu vốn có thể nằm trong các nhóm này.

Khi đặt hoặc sửa hạn mức trong chat, Cú đối chiếu kế hoạch ngay trên đề xuất và tính lại trên sổ khi lưu. Nếu tổng vượt thu nhập dự kiến, biên nhận nêu phần vượt giả định và hỏi có cần gợi ý điều chỉnh không. Đổi thu nhập cũng kiểm tra lại. Khi thiếu thu nhập, Cú hỏi thay vì mặc định bằng 0. Không tự sửa nhóm khác.

## Khoảng thiếu tiền trong tháng

`cashRoom.scheduledCashGap` báo ngày đầu có thể thiếu tiền, số thiếu sau tất cả khoản phải trả ngày đó (`firstVND`) và mức thiếu lớn nhất theo lịch (`peakVND`). Hai mức không cộng dồn. Ca `weekGapReads` kiểm tra cả lời nhắc 7 ngày và câu trả lời tiếp theo. Khoản quá hạn chưa trả tính vào hôm nay, dự thu quá hạn không tính, cùng ngày giả định trả trước khi nhận. Không gồm chi ngoài lịch và không cộng với phần thiếu sau dự phòng. Khi chưa biết số dư hoặc còn nghĩa vụ chưa đối soát, không suy ra ngày thiếu.

Khi tạo hoặc hủy lịch, đề xuất và biên nhận so ngày thiếu đầu tiên, ngày thiếu nhiều nhất và số tiền thiếu trước/sau. Cú chỉ nhắc khi các mốc này thay đổi hoặc nguy cơ đã hết. Biên nhận được lưu vào lịch sử chat. Đây là dự báo trong tháng, không phải thông báo đẩy hay giao dịch thật.

## Nhận hoặc trả một phần

Trong chat, nếu số thực tế thấp hơn lịch thì làm rõ đã xong kỳ chưa. Với `settle_cash_plan`, `partial=true` và `remainingDueDate` tách phần thực tế thành một kỳ đã hoàn thành và phần còn lại thành lịch mới cùng chiều. Không tự coi phần chênh lệch là thu chi. Nếu đây là số cuối cùng, dùng `partial=false`. Không dùng cho trả nợ hoặc phường.

## Mức mỗi ngày theo danh mục

`dailyCategoryCap` chia phần hạn mức còn lại cho số ngày đến cuối tháng, tính cả hôm nay, làm tròn xuống và không âm. Lấy mức thấp nhất của nhóm và các nhóm cha trên đường dẫn trước khi chia. Các nhóm con dùng chung phần còn lại của cha, không cộng các mức ngày với nhau. Đây là trần theo ngân sách; khi tư vấn khả năng mua còn phải xét tiền sẵn có, nghĩa vụ và mục tiêu.

## Ước tính cuối tháng theo từng hạn mức

Trong `recurringCategoryBudgets`, `netSpendingDays` đếm ngày có chi ròng dương, không đếm số giao dịch. Từ ngày 7 đến trước ngày cuối tháng, khi có ít nhất 3 ngày chi ròng dương và tổng chi ròng dương, `projectedMonthSpend` bằng chi ròng từ đầu tháng chia số ngày đã qua (tính cả hôm nay) nhân số ngày của tháng, làm tròn tới đồng. `projectedOverBy` là phần dự kiến vượt hạn mức, tối thiểu 0. Ngoài điều kiện này cả hai là null. Không cộng nhóm cha với con. Đây là kịch bản giữ nguyên nhịp chi, không phải khoản nợ, số đã chi hoặc cam kết chi trong tương lai.

## Cân nhắc một khoản mua linh hoạt

Trong từng dòng `recurringCategoryBudgets`, `remainingWithinParents` là số còn chi được theo hạn mức nhóm và các nhóm cha, tối thiểu 0, tính trước khi rút gọn còn 10 dòng. Không nhân mức mỗi ngày với số ngày vì làm tròn xuống có thể làm mất vài đồng.

`oneTimeFlexibleCap` lấy mức thấp hơn giữa trần này và tiền có thể chi sau khi giữ tiến độ các mục tiêu có hạn. Tiền có thể chi bị giới hạn bởi cả tiền thực có sau nghĩa vụ và kế hoạch chi linh hoạt tháng. Thiếu thu nhập, số dư hoặc chưa đủ lịch trả thì giá trị là null. Không áp dụng cho chi bắt buộc, không cộng các trần với nhau. Câu hỏi giả định không tạo giao dịch.

## Thu nhập không đều

`recordedIncomeByMonth` trong `analyze_spending_behavior` tổng hợp ba tháng dương lịch đã kết thúc. Tính giao dịch thu và lãi cho vay đã nhận, loại khoản hoàn, tiền vay, gốc thu hồi và tiền dự kiến. Nếu tháng nào chưa ghi thu, `lowestRecordedMonthlyIncome` là null: hỏi người dùng trước khi coi đó là tháng không thu nhập. Nếu đủ ba tháng, dùng tháng thấp nhất để thử phương án thận trọng, không tự sửa thu nhập dự kiến hay coi đây là số dư.

## Mục tiêu đến hạn đầu tháng tới

Khi nhắc mục tiêu trong 7 ngày qua ranh giới tháng, trừ thêm các khoản phải trả từ đầu tháng sau đến hết ngày của mục tiêu cuối cùng trong nhóm. Không cộng dự thu, không trừ lại khoản thuộc tháng này. Nếu có mốc cần đối soát hoặc thiếu sao kê thẻ đến hạn trong khoảng đó, hỏi trước khi chốt số tiền. Chưa tính sinh hoạt ngoài lịch của tháng tới.

## So sánh cùng kỳ tháng trước

`analyze_spending_behavior.monthComparison` so chi ròng từ ngày 1 đến cùng ngày của hai tháng, theo lịch Việt Nam. Nếu tháng trước ngắn hơn, cả hai kỳ dừng ở ngày cuối của tháng ngắn hơn. Phí chuyển tiền được tính vào chi, khoản hoàn trừ theo ngày nhận. Mức tăng của nhóm cha tính cả các nhóm con; có thể lớn hơn mức tăng chung nếu nhóm khác giảm. Thiếu dữ liệu một kỳ thì hỏi lại. Ví dụ: “Tháng này mình tiêu nhiều hơn tháng trước bao nhiêu?”.

Khi nhiều mục tiêu trong 7 ngày tới cùng cần tiền, Cú báo tổng thiếu và mốc đầu tiên không đủ tiền nếu ưu tiên hạn gần. Các mục tiêu trùng hạn được xét chung, hỏi người dùng chọn thứ tự thay vì tự ưu tiên theo thứ tự nhập. Không tự chuyển tiền.

## Nếu thu nhập dừng hôm nay

`analyze_spending_behavior.noIncomeScenario` giả định dùng được cả dự phòng trong số dư, giữ nguyên tiền đã dành, ngừng góp mới và không có khoản thu nào nữa. Cuối tháng còn số dư trừ tiền đã dành, khoản phải trả và chi thiết yếu ngoài lịch còn lại. Nếu âm, báo thiếu ngay tháng này. Thiếu số dư, chi thiết yếu hoặc lịch trả chưa rõ thì trả null.

Ba tháng tiếp theo dùng chi thiết yếu ngoài lịch cộng nghĩa vụ từng tháng theo lịch đã ghi. Không cộng lại mức trả nợ tháng hiện tại. Báo tháng đầu thiếu và số tiền thiếu tại thời điểm đó, tách khỏi tổng thiếu để đủ ba tháng. Nếu đủ cả ba, `runway` xét tiếp từng tháng tới tối đa 12 tháng sau tháng này. Dừng khi thiếu tiền hoặc thiếu lịch thẻ. `coveredMonths` là số tháng trọn vẹn đã kiểm tra; không suy ra ngày hết tiền. Khi thiếu sau tháng thứ ba, `topUpThroughShortMonth` là mức bù từ đầu mỗi tháng đến hết tháng đầu thiếu, không phải mức bảo đảm cho các tháng sau. Kiểm tra `longRunwayReads` và `TestExtendedRunway`. Khi thiếu sao kê hoặc cần đối soát, chỉ báo phần đã biết trước `incompleteFrom`, hỏi theo `question`.

Với khoản vay xác nhận không lãi, có mức trả mỗi tháng nhưng không có bảng trả góp riêng, lịch dự kiến giảm dần gốc sau mỗi kỳ. Ví dụ còn 2,5 triệu, kỳ tháng này còn trả 1,5 triệu: tháng sau chỉ dự tính 1 triệu, các tháng sau nữa không trừ tiếp. Giả định trả đúng lịch, không ghi thanh toán thật. Không suy diễn miễn lãi khi chưa rõ lãi suất.

Thẻ ngân sách hiển thị số còn dùng được theo cả nhóm cha và con. Khi hạn mức chung thấp hơn, chi tiết vẫn nêu số còn riêng của con. Số âm chỉ phản ánh mức vượt của chính nhóm đó. Hỏi tên ngắn khi không có hạn mức riêng trùng tên sẽ trả các nhánh có tên cuối khớp, không gộp tiền giữa các nhánh.

Nếu chưa đặt hạn mức riêng cho nhóm con, tra các hạn mức áp dụng theo cùng đường dẫn dùng khi ghi chi. Ví dụ Cà phê dùng chung Đồ uống và Ăn uống: còn tối đa số nhỏ hơn giữa hai nhóm, không âm, không cộng dồn. Nếu không có hạn mức áp dụng thì báo chưa đặt, không suy ra từ số dư.

Khi tính thử mua hàng, `trialCash` là tổng tiền hiện có, `trialIncome` là thu nhập tháng và `trialEssentials` là sinh hoạt cả tháng ngoài lịch. Chỉ gửi cùng `purchasePrice` khi người dùng đã nêu giả định. Lặp lại giả định cho cùng món, không tự lưu. `trialIncome: 0` dùng tiền hiện có sau khi giữ các nghĩa vụ, mục tiêu và hạn mức danh mục. Kiểm tra bằng `trialPurchaseReads`. Khi `purchaseAdvice.needsEssentials=true`, mọi mức còn lại chỉ là tạm tính trước sinh hoạt. Hỏi chi phí thiết yếu trước khi khuyên mua. Số 0 chỉ xác nhận đúng trường được cung cấp. Kiểm thử `--reads purchaseLivingReads`.

Truyền thêm `purchasePrice` (số nguyên dương VND) và `category` nếu biết để thử một lần mua mà không ghi sổ. `roomAfterPurchase` là trần chi trừ giá; ưu tiên `roomAfterPurchaseIfStatementsPaid` nếu có. Ví dụ mua 1 triệu: trả tối thiểu còn trần 3 triệu nhưng trả hết sao kê sẽ vượt 500 nghìn. Đây là phần vượt trần, không phải số dư âm. Thiếu trường kết quả thì hỏi thêm, không suy ra bằng 0. Khi chỉ có giá, `categoryUnchecked` báo chưa xét hạn mức nhóm. `overallDailyAfterPurchase` và `overallDailyAfterPurchaseIfStatementsPaid` chia phần linh hoạt chung còn lại cho số ngày kể cả hôm nay, làm tròn xuống, không chia hạn mức của một nhóm.

Khi truyền `category`, `purchaseAdvice` trả trần chi một lần kể cả khi nhóm nằm ngoài 10 dòng đầu. Nếu chỉ có hạn mức chung (`sharedOnly`), lấy trần thấp nhất của các nhóm áp dụng. Không có hạn mức nào (`matchedBudgets=0`) thì chỉ xét tiền và kế hoạch. Nhiều nhánh cùng tên (`ambiguous`) hoặc thiếu dữ liệu thì không chốt mức mua. Không ghi giao dịch.

Với thẻ trả tối thiểu, `cashRoom.extraToPayStatements` tính phần cần thêm để trả hết sao kê sau khi trừ khoản đã trả và mức tối thiểu còn lại. Khi tư vấn chi, số này đã bao gồm `nextMonthStatementExtraIncluded` cho sao kê đầu tháng tới hạn trong 7 ngày tới. Không trừ lại phần đó khi dự báo cuối tháng này. `spendableIfStatementsPaid` chưa trừ đóng góp mới cho mục tiêu. Không dùng dư nợ hiện tại thay số trên sao kê. Nếu hai kỳ có thể trùng dư nợ, hỏi đối soát trước khi chốt phương án trả hết.

Khi còn dư sao kê sau mức tối thiểu và đủ dữ kiện, `purchaseAdvice.capIfStatementsPaid` là mức mua một lần sau trả hết sao kê và giữ tiến độ mục tiêu. Tính phần tiền mặt còn lại trước khi áp trần danh mục, không trừ khoản trả thẻ vào hạn mức mua sắm. `dailyLimitAfterStatementsAndGoals` là mức ngày toàn sổ, chưa áp hạn mức từng nhóm. Null là không có phương án so sánh; 0 là không còn dư để mua.

Lời nhắc tiết kiệm giữ tiền trả các khoản đến cuối tháng và đủ 7 ngày tới, kể cả hóa đơn đầu tháng sau hạn mục tiêu. Không cộng dự thu. Lời nhắc so sánh tiền có thể dành sau mức trả tối thiểu và sau khi trả hết sao kê tháng này. Cảnh báo trễ dùng phương án trả hết. Nếu trước khi góp đã thiếu tiền, tổng thiếu bao gồm cả phần thiếu đó. Không tự đổi phương thức trả thẻ, hạn hay số tiền mục tiêu.

Thói quen 90 ngày và hạn mức gợi ý theo tháng đã kết thúc tính phần giá trị còn giữ của mỗi lần mua, trừ mọi khoản hoàn đã nhận đến hôm nay theo mã giao dịch gốc. Bỏ món đã hoàn hết khi đếm thói quen. Báo cáo chi ròng và mức đã dùng tháng hiện tại vẫn trừ tiền hoàn theo ngày nhận, kể cả khi chi ròng âm. Lượt nhận hoàn không phải một lần mua mới.

Khi học thói quen và đề xuất hạn mức, gộp nhãn theo đường dẫn chuẩn của báo cáo chi. Ưu tiên hiển thị tên có đầy đủ nhánh trong sổ. Ví dụ Cafe, Cà phê và Ăn uống > Cafe cùng một nhóm, nhưng Công tác > Cafe là nhóm khác. Không đổi tên giao dịch đã lưu.

### Hỏi nhanh mức chi mỗi ngày

“Hôm nay còn được tiêu bao nhiêu?” dùng `analyze_spending_behavior` trên sổ hiện tại, chia đều đến cuối tháng gồm hôm nay. Khi có sao kê đang trả tối thiểu, ưu tiên mức sau khi trả hết sao kê và góp mục tiêu đúng hạn. Thiếu số dư, thu nhập hoặc thông tin nghĩa vụ thì hỏi lại. “Hôm nay chi bao nhiêu?” vẫn tra khoản đã chi. Kiểm tra bằng `cardRoomReads` và `cardGoalReads`.

`cashRoom.cashGapAfterStatementsAndGoals` tính phần tiền thiếu từ số dư sau nghĩa vụ (giữ cả số âm), trừ thêm phần sao kê ngoài mức tối thiểu và phần cần góp. Không cộng lại với thiếu hụt khác. Nếu tiền đủ nhưng kế hoạch tháng không đủ, báo riêng là vượt ngân sách. Giá trị null khi thiếu số dư, lịch trả hoặc cần đối chiếu sao kê.

### Hạn mức ngày và tuần

“Đặt ngân sách ăn uống 1,4 triệu mỗi tuần” gọi `set_budget` với `period=week` (`day`, `week`, mặc định `month`). Hạn mức nằm ở `periodBudgets`, tách khỏi `budgets` (chỉ là hạn mức tháng), nên không cộng vào kế hoạch tháng. Bản app cũ không gửi trường này thì máy chủ giữ nguyên; gửi `[]` mới là xóa. Tuần tính từ thứ Hai đến Chủ nhật theo giờ Việt Nam.

Hỏi “Ngân sách ăn uống tuần này còn bao nhiêu?” (hoặc `query_spending` với `view=budgets`, `period=week`) trả về đã chi ròng, còn lại, dự kiến cần và phần có thể dành thêm:

- Dự kiến cần là trung bình các khoản không linh hoạt trong những ngày còn lại của tuần, lấy từ tối đa 4 tuần trước, chỉ tính tuần có ghi chi nhóm đó. Cần ít nhất 2 tuần, nếu không chỉ chia đều phần còn lại, không đoán. Làm tròn lên 10.000 ₫. Hôm nay được tính vào ngày còn lại khi chưa ghi khoản nào.
- Phần dành thêm không vượt hạn mức tháng, hạn mức tuần của nhóm cha và số tiền có thể chi. Chưa có số dư thì chỉ nêu phần dư theo hạn mức, không gợi ý tiêu.
- Khi ghi chi mới, Cú báo lúc dùng 80%, dùng hết và vượt hạn mức ngày hoặc tuần, mỗi mốc một lần.

### Cân đối khi hết ngân sách

Sau lời mời xem khoản nên giảm, trả lời “Có” hoặc hỏi “Nên giảm khoản nào?” để xem tối đa ba nhóm linh hoạt lặp ít nhất hai lần trong 30 ngày, xếp theo tổng chi sau hoàn. `repeatedFlexible30d` loại khoản chưa phân loại, thiết yếu và đã hoàn hết. Trung bình một lần chỉ minh họa chi phí có thể tránh nếu phát sinh lần mua tương tự, không làm tăng số dư và không sửa hạn mức. Kiểm tra: `cutReads`.

### Dòng tiền theo tháng

“Tổng kết thu chi tháng này” hoặc “Dòng tiền tháng trước thế nào?” dùng `get_financial_summary`. Từ `monthIncomeLessSpending`, cộng lại chi thẻ ròng, cộng tiền vay thực nhận, gốc thu hồi và tiền lĩnh phường, trừ tiền trả nợ, cho vay bằng tiền và đóng phường. Kết quả phải khớp `monthNetRecorded` được tính độc lập từ các biến động tiền. Chuyển nội bộ chỉ tính phí. Không coi dòng tiền dương là tiền dư có thể chi. Các ca API: `incomeReads`, `loanProceedsReads`, `cardRoomReads`.

### Ngân sách khi thu nhập thất thường

“Thu nhập thất thường, nên lập ngân sách thế nào?” dùng 3 tháng dương lịch đã kết thúc. Nếu có tháng chưa ghi thu, hỏi lại thay vì coi như thu nhập bằng 0. Khi đã có thu cả 3 tháng, có thiết lập thiết yếu và lịch nợ đủ thông tin, `lowIncomePlanNet` là mức thu thấp nhất trừ thiết yếu, dự phòng, trả nợ theo kế hoạch và đóng phường. Số âm là thiếu hụt theo kịch bản. Đây là mốc lập kế hoạch trước các hóa đơn khác và mục tiêu, không thay đổi thiết lập hay số dư. Kiểm tra `irregular2Reads`, `irregular3Reads`.

`lowIncomeAfterBillsAndGoals` trừ tiếp kế hoạch chi chưa trả đến cuối tháng (gồm quá hạn, bỏ khoản hủy) và phần cần góp cho mục tiêu có hạn. Dùng làm mốc thử tiết kiệm thêm, không phải số dư sẵn có. “Nếu tiết kiệm thêm 60% thì sao?” rồi “Nếu để dành thêm 1 triệu mỗi tháng thì sao?” thay mức cũ, không cộng dồn. Nếu vẫn thiếu khi ngừng tiết kiệm thêm, báo riêng phần thiếu đó. Ca `irregularGoalReads` đối chiếu MCP với chat sau khi mở lại, kiểm tra sổ không đổi.

Sau câu hỏi về tháng trống, trả lời “Tháng đó không có thu nhập” hoặc một số tiền. Cú lần lượt hỏi các tháng thiếu rồi hỏi mức thiết yếu nếu cần. Chỉ dùng các câu đáp liền nhau để tính thử. Không ghi giao dịch, không đổi cấu hình. `trialIncomeReads` kiểm tra mở lại chat giữa từng bước; `irregular2Reads` kiểm tra tháng thu bằng 0 sau khi người dùng nói rõ.

Khi vừa xem kịch bản, có thể sửa riêng mức thiết yếu (“Nhầm, chi thiết yếu là 4 triệu”) hoặc thử “Nếu để dành thêm 20% thì sao?”. Phần trăm tính trên mức thu tham chiếu, ngoài dự phòng. Đổi tỷ lệ thay thế tỷ lệ cũ. Không tự lưu. Câu ghi tiền, số trống ngữ cảnh hoặc nhiều khoản cùng lúc không áp dụng theo cách này.

### Mất thu nhập

“Nếu mất việc, mình trụ được bao lâu?” kiểm tra số dư, lịch trả và chi thiết yếu. Nếu thiếu mức thiết yếu, câu trả lời bằng số tiền chỉ dùng cho phép tính. Hiển thị số dư cuối tháng này, chi phí 3 tháng tiếp theo và thời gian đủ tiền tối đa 12 tháng. Không cộng khoản thiếu đầu tiên vào tổng thiếu. Không khẳng định trụ được bao lâu nếu thiếu sao kê. Ca `stressReads` kiểm tra học phí, bỏ qua lương dự kiến và không ghi thiết lập.

Sau kịch bản mất thu nhập, hỏi “Mỗi tháng phải giảm bao nhiêu để đủ?”. `minimumMonthlyTopUp` là mức bù đều từ đầu mỗi tháng trong 3 tháng sau. Bù riêng phần thiếu tháng này trước. Tại từng mốc, lấy thiếu lũy kế chia số lần bù đã đến, làm tròn lên rồi chọn giá trị lớn nhất. Không cộng phương án bù đều với tổng thiếu. Nếu mức này bằng hoặc vượt chi thiết yếu, không khuyên cắt hết chi sinh hoạt. Khi chưa đủ lịch, không chốt mức bù. Kiểm tra `stressReads` và `frontLoadedReads`.

Trong chuỗi tư vấn mất thu nhập, “Nếu từ tháng sau giảm còn 6 triệu thì sao?” thay mức sinh hoạt của ba tháng tới, giữ nguyên số dư ròng tháng này và các nghĩa vụ. Mức hỏi thử mới nhất được dùng khi hỏi tiếp mức bù. Không thay đổi ngân sách trong sổ. Ca `stressReads` kiểm tra hai lần đổi mức và học phí tháng sau. `TestFutureLivingPreservesCurrentDeficit` kiểm tra khoản thiếu tháng hiện tại vẫn cần bù riêng.

`cashRoom.gapToProtectReserveAndSavings` đo mức bù theo lịch để không dùng dự phòng và tiền đã dành cho mục tiêu, từ hôm nay đến cuối tháng. Giả định chi trước thu cùng ngày. Đã gồm thiếu trả hóa đơn (`scheduledCashGap`), không cộng hai mức. Không gồm sinh hoạt ngoài lịch hoặc góp mới. `TestPaydayReserveMatrix` kiểm 1.152 lịch; `reserveGapReads` kiểm ngày lương trùng hạn thuê nhà.

Khi phát hiện thiếu tiền theo lịch, Cú hỏi có muốn xem khoản cần ưu tiên. Trả lời “Có” hoặc hỏi “Mình nên trả khoản nào trước?” để xem 4 khoản theo hạn sớm nhất, gồm cả dự chi quá hạn từ tháng trước. Tổng gồm toàn bộ khoản đến hạn tới cuối tháng, không cộng dự thu. Đây là thứ tự theo ngày, không phải xếp hạng lãi suất. `plannedReads` kiểm tra khi mở lại hội thoại; `TestPriorityReply` kiểm tra mốc thiếu đầu tiên và ngày hụt nhiều nhất.

Khi mở chat từ 8h đến trước 18h giờ Việt Nam, Cú kiểm tra nguy cơ thiếu tiền từ hôm nay đến hết ngày thứ 7 sau hôm nay, gồm khoản quá hạn và phần lịch của tháng kế tiếp. Ưu tiên hỏi khoản đến hạn hôm nay hoặc ngày mai vào buổi sáng. Không nhắc tuần quá một lần mỗi ngày trên cùng thiết bị. Không có số dư, lịch trả chưa đủ, sổ lệch phiên bản hoặc mất mạng thì giữ luồng nhắc cục bộ. Đây là cảnh báo trong chat, không phải thông báo nền.

Chạy `node scripts/cu-chat.mjs https://api-quan-gia.codelocal.cloud --reads weekReads` để lấy câu cảnh báo từ API bằng tài khoản tạm và trả lời “Có”. Kiểm tra danh sách đến hạn, bỏ khoản đã hủy, không ghi sổ. `TestWeekNoticeAcrossYear` kiểm tra lương trước hạn và cùng ngày trả qua giao năm.

Cuối tháng, các trần mua một lần và mức chi ngày theo tiền thực trong `analyze_spending_behavior` đã giữ `nextMonthDueWithinWeek` cho nghĩa vụ đầu tháng sau trong 7 ngày tới. Không trừ thêm khỏi hạn mức danh mục hoặc cộng lương chưa nhận. Nếu `nextMonthPaymentQuestion` khác rỗng thì hỏi trước khi chốt mức chi. Số dư dự kiến cuối tháng vẫn chỉ tính đến cuối tháng. Kiểm thử `TestCrossMonthPurchase` và `TestEarlyCardUnknown`.

Khi hỏi “Mình còn chi được bao nhiêu?”, thẻ và MCP `suggest_spending_budget` cùng dùng `cashRoom.spendableNow` sau khi giữ khoản đến hạn đầu tháng trong tuần tới. `unpaidThroughMonthEnd` và `monthEndBySchedule` vẫn chỉ tính tháng này. Thiếu sao kê đầu tháng thì hỏi lại trước khi chốt mức chi, vẫn cho xem dự báo cuối tháng nếu lịch tháng này đầy đủ.

Khi đặt hoặc xem tổng quan ngân sách, nếu tổng hạn mức con lớn hơn trần chung, Cú nêu nhóm chênh nhiều nhất. `analyze_spending_behavior.categoryLimitOverlaps` liệt kê từng nhóm cha, hạn mức, tổng hạn mức con và phần chênh. Chỉ cộng vào nhóm cha gần nhất có hạn mức, kể cả khi bỏ qua một tầng không có hạn mức. Không cộng dồn các chênh lệch lồng nhau. Đây là giới hạn kế hoạch, không phải chi thực tế và không tự sửa ngân sách. Kiểm tra `overlapReads` và `TestNestedBudgetOverlap`.

`suggestedRemaining` là phương án chia số còn được chi theo hạn mức, không đổi sổ. Với mỗi nhóm cha, lấy phần còn lại sau chi ròng toàn nhóm, kể cả khoản không thuộc nhóm con có hạn mức. Nếu tổng phần còn lại của các con lớn hơn phần chung, chia theo tỷ lệ hạn mức con chưa dùng, làm tròn xuống từng đồng. Tầng dưới nhận phần đã chia từ tầng trên. Không cộng cha với con. Kiểm tra `splitBudgetReads` và `TestSharedBudgetSplit`.

“Mỗi tháng cần để dành bao nhiêu để kịp các mục tiêu?” dùng `query_savings_goals` với `view: "monthly"`. Kết quả `monthlyPlan` khác số đã dành `allocatedSavings`. Giả định góp lần đầu hôm nay, sau đó vào đầu mỗi tháng. Với từng hạn, cộng số tiền còn thiếu đến hạn đó, chia cho số lần góp tới lúc đó, làm tròn lên từng đồng. Lấy mức cao nhất, ưu tiên hạn gần và ngừng khi đủ. Các mục tiêu trùng hạn được gộp; quá hạn và chưa có hạn được hỏi lại. Chỉ đối chiếu khả năng góp lần đầu theo tiền thực có, không bảo đảm thu nhập các kỳ sau. Không ghi sổ. Kiểm tra `monthlyGoalReads` và `TestGoalContributionSchedule`.

Nếu tiền có thể dành ngay thấp hơn mức góp đều, Cú tính thêm phương án dùng phần khả dụng không âm cho lần đầu. Hỏi tiếp “Nếu tháng này chỉ góp 3 triệu thì sao?” hoặc truyền `{"view":"monthly","firstContribution":3000000}` cho `query_savings_goals`. Mức 0 có nghĩa là bỏ lần đầu. Nếu thiếu cho mục tiêu tháng này, nêu hạn đầu tiên không kịp và phần phải bù trong tháng. Nếu đủ, tính mức góp từ tháng sau theo từng hạn, không lấy tháng trễ nhất làm chuẩn duy nhất. Thẻ giữ mức góp đều ban đầu để so sánh. Đây chỉ là phép thử, không ghi sổ.

Sau câu hỏi mất việc, “Nếu từ tháng sau mình kiếm thêm 3 triệu mỗi tháng thì trụ được bao lâu?” thử nguồn thu vào đầu mỗi tháng trước hóa đơn. MCP `analyze_spending_behavior` nhận riêng `{"monthlySupport":3000000}`. Không cộng dự thu trong sổ, không thay đổi tháng này. Mức mới thay thế mức cũ, 0 bỏ nguồn thu giả định. Khi thu nhập mới cao hơn sinh hoạt, tổng cần bù vẫn phải phủ phần thiếu lớn nhất trước khi hồi phục. Kiểm tra `longRunwayReads` và `TestTrialSupportTiming`.

### Khoản chi cao khác thường

Biên nhận từ chat, MCP và lô ảnh có thể nhắc kiểm tra một khoản vừa ghi hôm nay (giờ Việt Nam). So sánh giá trị từng lần mua trước hoàn tiền trong 90 ngày trước hôm nay, cùng tài khoản và toàn bộ nhánh danh mục đã chuẩn hóa. Cần ít nhất 5 ngày có mua; số tiền mới phải từ 3 lần trung vị và lớn hơn phân vị 90. Nếu có nhiều khoản, chọn khoản chênh nhiều nhất so với trung vị. Không tính thu, hoàn tiền hay chuyển nội bộ. Không gửi thông báo nền, không chặn lưu, không kết luận gian lận. Kiểm tra bằng ca unusualReads trên API và TestMCPPostgresIntegration trên PostgreSQL.

### Hoàn tiền khác tháng

Chi ròng và hạn mức danh mục trừ tiền hoàn theo ngày nhận. Khi lập kế hoạch sinh hoạt, chỉ trừ hoàn cho món mua trong tháng tính tới hôm nay. Ví dụ mua thuốc tháng này 2 triệu, hoàn 500 nghìn và nhận lại 2 triệu cho đơn tháng trước: chi ròng âm 500 nghìn, nhưng đã dùng 1,5 triệu trong kế hoạch thiết yếu 3 triệu. Giữ lại 1,5 triệu cho phần còn lại. Tương tự, hoàn đơn cũ không xóa chi linh hoạt mới. Kiểm tra: essentialRefundReads và refundFallbackReads.

### Tính thử khi chưa có số dư

Khi hỏi mức chi mỗi ngày hoặc khả năng cầm cự nếu mất việc, Cú hỏi tổng tiền hiện có trước. Trả lời bằng số tiền chỉ dùng để tư vấn trong chuỗi hỏi đáp, không đặt số dư đầu kỳ. Số người dùng vừa báo đã bao gồm thu chi hôm nay. Nếu muốn cập nhật sổ, nói rõ “Lưu số dư hiện tại …”. Kiểm tra dailyCashTrialReads và stressCashTrialReads.

Khi Cú hỏi thu nhập hoặc sinh hoạt trong chuỗi tư vấn theo ngày, “0 đồng” là câu trả lời rõ ràng, không phải dữ liệu thiếu. Nếu thu nhập bằng 0, trần tạm thời chỉ dựa trên tiền hiện có sau các nghĩa vụ, sao kê, dự phòng, chi thiết yếu và tiến độ mục tiêu đến hết tháng. Với một nhóm cụ thể vẫn giữ trần của nhóm và các nhóm cha. Không coi trần này là mức chi bền vững. Ca zeroIncomeReads kiểm tra không lưu thiết lập.

Kịch bản mất việc: MCP `analyze_spending_behavior` nhận `jobLossEssentials` (sinh hoạt ngoài lịch gồm cả tháng này), `futureEssentials` (thay từ tháng sau), `monthlySupport` (hỗ trợ đầu tháng từ tháng sau). Đơn vị VND, số nguyên không âm; chỉ truyền 0 nếu đã xác nhận. Không trộn với mua sắm. Khi chi phí sinh hoạt được hỗ trợ toàn bộ vẫn tính lịch trả và nợ. Ca coveredLivingReads đối chiếu thẻ kết quả chat và MCP trên cùng sổ, kiểm tra không phát sinh ghi.

### Quỹ đệm khi thu nhập thất thường

`incomeReplay` chỉ minh họa nếu ba tháng thu vừa qua lặp lại theo đúng thứ tự, tiền về đầu tháng. Trừ cùng mức thiết yếu, dự phòng, nợ theo lịch (debtByMonth) và phường theo lịch từng kỳ (phuongByMonth); trừ thêm `billsAndGoalsByMonth` theo từng tháng từ tháng hiện tại. Hóa đơn quá hạn chưa trả tính vào tháng đầu, hóa đơn tương lai tính đúng tháng đến hạn. Không cộng dự thu. Mục tiêu có hạn từ hôm nay chia theo số ngày, làm tròn lên số góp lũy kế để không vượt phần thiếu. replayCostsByMonth đã gồm tất cả các phần trên trừ thiết yếu. Tháng đầu dùng kế hoạch trả cả tháng; hai tháng sau dùng số còn phải trả từng kỳ, chỉ suy giảm gốc tự động khi xác định không lãi. Khi thiếu sao kê, incomeReplay null, replayQuestion cho biết thông tin cần bổ sung. Không dùng các mảng chưa đủ để suy ra quỹ đệm. Chat nhận số tối thiểu từng tháng để tính thử, không ghi sổ. Ca futureBillsReads kiểm tra tháng đầu dư nhưng tháng sau thiếu. Trong chat, tiết kiệm thêm theo % tính trên thu nhập từng tháng. `minimumOpening` là phần hụt lũy kế lớn nhất, `peakShortfallMonth` đếm từ 1, `netWithoutOpening` là tổng thu trừ kế hoạch chưa cộng quỹ đệm. Không cộng quỹ đệm với phần thiếu của kịch bản tháng thấp nhất. Không đủ dữ liệu thì hỏi trước. Ca incomeReplayReads kiểm tra cả khi mở lại cuộc trò chuyện.

Trong báo cáo thu nhập thất thường, “Nhầm, tháng 11 mình thu 6 triệu” thay tổng thu tháng 11 chỉ trong kịch bản. “Tháng trước” là dòng tháng cuối của báo cáo. Chỉ nhận tháng và năm có trong ba dòng đã hiển thị. Lần sửa sau cùng được ưu tiên, kể cả 0 đồng. Giữ mức thiết yếu và quy tắc tiết kiệm đã chọn; không thay giao dịch hay ngân sách. Ca `correctIncomeReads` mở lại hội thoại, sửa hai lần và thử tháng không có thu nhập.

Trong `incomeReplay`, `cumulativeNetByMonth` là ba số dư lũy kế chưa cộng quỹ ban đầu. Có thể thay quỹ đầu kỳ bằng `minimumMonthlyTopUp` bù đều đầu mỗi tháng trong 3 tháng: lấy mức lớn nhất giữa 0 và số thiếu lũy kế chia cho số tháng đã qua, làm tròn lên đồng. Không cộng hai phương án. Không giả định có thể dùng tiền tháng sau để thanh toán kỳ trước.

`partialBillReads`: ngân sách cả tháng tính phần hóa đơn đã thanh toán theo giao dịch liên kết trong tháng sau hoàn tiền (`cashRoom.paidBillsThisMonth`) cộng phần chưa trả đến cuối tháng. `billsAndGoalsByMonth` đã gồm cả hai. Với số dư hiện tại chỉ giữ thêm phần chưa trả. Chi thiết yếu ngoài lịch không bao gồm các giao dịch thanh toán hóa đơn đã liên kết.

### Lương về trễ

“Nếu lương về trễ 3 ngày thì sao?” hoặc `analyze_spending_behavior({"salaryDelayDays":3})` (1–30 ngày, không kèm tham số khác) thử dời một khoản dự thu có tiêu đề bắt đầu bằng Lương, Tiền lương, Nhận lương hoặc Thu lương trong 7 ngày tới. Không sửa lịch, không thay đổi số dư. Khi không tìm thấy hoặc có nhiều kỳ phù hợp, hỏi lại. Lương về sau cửa sổ 7 ngày không được tính vào khả năng trả trong tuần. Cùng ngày tính chi trước thu. Giữ các khoản thu khác theo lịch, chưa tính sinh hoạt ngoài lịch. Ca `lateSalaryReads`, `noSalaryReads`.

Ca `salaryContextReads` đăng nhập lại giữa ba lượt: hỏi lương trễ, bổ sung “10 triệu ngày mai”, trả lời “Mình còn 2 triệu”. Chỉ dùng số dư này để tính thử, không cộng lại thu nhập trong ngày. Nếu có nhiều kỳ lương, có thể chọn theo ngày hoặc số tiền kèm ngày.

`salaryDateReads` và `salaryAmountReads`: khi người dùng trả lời từng phần, chỉ hỏi phần chưa rõ. Nếu mô hình chọn công cụ mô phỏng, câu hỏi đầu ghi rõ số ngày trễ để người dùng kiểm tra và Cú giữ đúng giả định sau khi mở lại chat.

### Mục tiêu quỹ khẩn cấp

“Quỹ khẩn cấp 6 tháng cần bao nhiêu?” hoặc `analyze_spending_behavior({"emergencyMonths":6})`. Tính 1–12 tháng trọn vẹn từ tháng sau: sinh hoạt thiết yếu ngoài lịch nhân số tháng cộng các khoản phải trả từng tháng. Không trừ số dư, thu nhập hay tiền đã dành; đây là mục tiêu, không phải số thiếu. Chưa có mức sinh hoạt thì hỏi, hoặc truyền `jobLossEssentials` để tính thử. Nếu thiếu sao kê thì hỏi trước khi tính tổng. Ca `emergencyReads` so sánh thẻ chat và MCP sau khi đăng nhập lại.

Sau thẻ quỹ cùng ngày: “Mình đã để riêng 5 triệu” rồi “7 tháng”. Tính trên mục tiêu vừa xem. MCP: thêm `emergencySaved` (chỉ số tiền đã dành cho quỹ) và `contributionMonths` (1–120 tháng tích góp, khác số tháng quỹ đủ dùng). Làm tròn lên theo đồng, không giả định lãi, không ghi sổ hoặc kết luận người dùng có thể góp nổi.

Nếu có thu nhập tháng đã khai, Cú so mức góp với ngân sách từng tháng từ tháng sau (tối đa 12 tháng), không cộng thu dự kiến lần nữa. Giữ mức cao hơn giữa sinh hoạt đã khai và sinh hoạt giả định, dự phòng, các khoản đến hạn, phần góp cho mục tiêu có hạn từ hôm nay theo tỷ lệ ngày. Hiển thị tháng thiếu nhiều nhất hoặc dư ít nhất, không tự chuyển dư giữa tháng. Chưa tính chi linh hoạt, mục tiêu quá hạn hoặc chưa có hạn; không dự báo khả năng thanh toán theo ngày. Kỳ cuối chỉ góp phần còn thiếu.

Khi góp đều gây hụt trong kỳ tối đa 12 tháng, Cú thử giới hạn các tháng hẹp theo số tiền còn lại rồi chia phần chưa đủ cho các tháng khác. Làm tròn lên ở kỳ sớm, tổng không vượt mục tiêu. Nếu tổng khả dụng không đủ thì báo phần còn thiếu; nếu tháng nào âm trước góp thì ưu tiên khoản bắt buộc. Đây là phương án thay thế, không tự tạo giao dịch.

### Xem tiếp khoản cần ưu tiên

Sau khi mở cảnh báo 7 ngày hoặc hỏi “Mình nên trả khoản nào trước?”, nhắn “Xem tiếp” để xem tối đa 4 khoản kế tiếp theo hạn. Tổng luôn tính cho cả kỳ. Giữ phạm vi tuần hoặc tháng khi đăng nhập lại. Sổ đổi phiên bản hoặc sang ngày khác thì bắt đầu lại nếu còn lịch. Không áp dụng cho mô phỏng lương trễ. Ca `weekPagesReads`.

### Chia hóa đơn và cho vay

`sharedCashReads`: chi tiêu chỉ tính phần cá nhân. Tiền ứng hộ bằng tiền mặt và tiền thu lại hiện riêng trên dòng tiền; phần ứng qua thẻ không làm giảm tiền mặt lúc mua. Tiền thu lại không cộng vào thu nhập. MCP `get_financial_summary` giữ các tổng cũ `monthLoanDisbursed` và `monthLoanRepaid` (đã gồm ứng hộ); dùng `monthLentCash`, `monthPrincipalCollected`, `monthSharedAdvancedCash`, `monthSharedReimbursed` để tách bốn dòng, không cộng thêm vào tổng cũ.

“Ai còn nợ mình?” và “Lan còn nợ mình bao nhiêu?” hiển thị khoản chưa tất toán, tách tiền gốc và chia hóa đơn, chỉ trừ tiền đã nhận đến hôm nay. Tối đa 12 dòng, tổng tính cả phần ẩn. Tên không dấu khớp nhiều cách viết thì hỏi lại nếu không có tên khớp chính xác. Ca `borrowerNameReads` và `sharedCashReads`.

**Dư nợ:** “Mình còn nợ ai?” và “Khoản nào lãi cao nhất?” đọc số dư đến hôm nay, tách gốc vay và thẻ. Chỉ so lãi suất năm đã ghi; không xếp lãi ước tính chung với lãi hợp đồng. Chưa biết lãi khác với miễn lãi. Kiểm tra bằng `--reads debtOverviewReads borrowerNameReads`.

**Trả thêm nợ:** “Mình nên trả thêm khoản nào trước?” dùng số dư hiện có, trừ nghĩa vụ đến hết tháng và đầu tháng trong 7 ngày, phần bù sao kê, dự phòng, sinh hoạt còn lại, tiền đã dành và phần cần góp. Không cộng thu nhập chưa nhận. MCP `suggest_spending_budget.extraDebtRoom` là tiền dư trước khi trả thêm, không phải báo giá tất toán. Giá trị null khi thiếu dữ liệu hoặc cần đối soát quá hạn, ngày và số tiền tạm tính. Các khoản tạm tính trong tháng và 7 ngày đầu kỳ kế tiếp đã nằm trong tổng dự kiến, không trừ lần hai. Kiểm tra bằng `--reads estimatedDebtReads`. `debtStrategy` chọn ưu tiên lãi cao hoặc dư nợ nhỏ. Chi tiết từng khoản lấy riêng qua `list_financial_records`. Xếp hạng trả thêm trên dư nợ thẻ ngoài phần đã giữ để trả hết sao kê trong kỳ và đầu tháng trong 7 ngày tới, sau khi trừ khoản đã thanh toán. Với lịch trả góp, chỉ giảm dư nợ dùng để xếp hạng theo phần gốc chưa trả đã giữ trong cùng khoảng thời gian. Lãi và phí chỉ làm giảm tiền khả dụng. Không trừ lần nữa vào tiền dư. Kiểm tra `--reads extraDebtReads reservedCardReads reservedInstallmentReads`.

Nếu thiếu số dư hoặc chi phí thiết yếu, chat hỏi lần lượt để tính thử, không lưu vào sổ. Chỉ nhận câu trả lời số tiền ngay sau câu hỏi tương ứng. `--reads extraDebtTrialReads` kiểm tra cả đăng nhập lại giữa các lượt và trạng thái sổ sau khi tính.

**Khả năng góp quỹ khi chưa biết thu nhập:** Cú tính tháng cần nhiều nhất để góp đều, bao gồm sinh hoạt, dự phòng, nghĩa vụ đến hạn và mục tiêu khác trong tối đa 12 tháng đầu. Sau đó hỏi thu nhập thực nhận. Số trả lời chỉ dùng để tính thử, kể cả 0 đồng. MCP `analyze_spending_behavior` nhận `fundMonthlyIncome` khi có `emergencyMonths`, `emergencySaved` và `contributionMonths`. Ca `fundIncomeReads` so thẻ chat và MCP khi học phí làm hụt một kỳ.

**Thẻ chưa có sao kê khi tính quỹ:** hỏi từng thẻ theo tháng. Các số trả lời chỉ là giả định, kể cả 0 đồng. Không ghi giao dịch, không thay đổi sao kê, không dùng mức kỳ trước cho kỳ sau. Khi kéo dài thời gian góp, dùng lại các kỳ đã trả lời trong chuỗi tính thử. `--reads fundCardReads` kiểm tra quỹ đủ dùng 2 tháng, kéo dài kỳ góp từ 2 thành 4 tháng và đăng nhập lại giữa các lượt.

**Ngân sách tháng trong MCP:** `suggest_spending_budget.discretionaryMonthlyBudget` là trần theo thu nhập cả tháng sau sinh hoạt ngoài lịch, dự phòng, nợ tối thiểu, phường, hóa đơn đã trả ròng sau hoàn tiền, hóa đơn chưa trả kể cả quá hạn và phần cần góp mục tiêu có hạn. Không trừ lại các khoản trên. `minimumPaymentShortfall` là phần thiếu trước khi góp mục tiêu; `monthlyShortfallIncludingGoals` đã bao gồm phần đó, không cộng hai số. Cả hai công cụ dùng `monthlyNetAfterSpendingAndGoals` để đối chiếu với chat: lấy thu nhập trừ kế hoạch gồm phần góp mục tiêu, chi linh hoạt đã phát sinh sau hoàn tiền, phí chuyển khoản và sinh hoạt vượt mức. Số âm là tổng thiếu hụt, không cộng các mức thiếu ở trên. Kiểm tra `--reads monthActualGapReads`. Để ra quyết định chi ngay, dùng `analyze_spending_behavior` để xét cả tiền mặt và chi linh hoạt đã phát sinh. Khi lịch chưa đủ, cần hỏi bổ sung. Kiểm tra API bằng `--reads billCapReads partialBillReads`.

**Lập ngân sách tháng này giúp mình:** chat hỏi lần lượt thu nhập thực nhận dự kiến, sinh hoạt thiết yếu ngoài lịch, dự phòng nếu sổ chưa có mức dương. Có thể trả lời 0 đồng. Trả thẻ kế hoạch tháng trước khi hỏi số dư để tính trần chi từng ngày. Trần tháng là kế hoạch ban đầu. “Còn theo kế hoạch” đã trừ chi linh hoạt sau hoàn tiền và phần sinh hoạt vượt dự tính. Nếu tiền thực có sau khi giữ nghĩa vụ, dự phòng và tiết kiệm thấp hơn, dùng số thấp hơn để chia đều cho các ngày còn lại, kể cả hôm nay. Không cộng hai mức. Ca `remainingPlanReads` kiểm tra cùng giới hạn khi hỏi mua hàng và khi đăng nhập lại. Chỉ tính thử, không ghi thiết lập hay giao dịch. `--reads monthPlanReads` kiểm tra năm lượt, đăng nhập lại giữa các lượt.

AI và MCP có thể gọi `suggest_spending_budget` với các giả định `trialIncome`, `trialEssentials`, `trialReserve`, `trialCash` và `unlistedBills` (tối đa 50 khoản, VND nguyên). Ví dụ tiền nhà 3 triệu và điện nước 500 nghìn còn phải trả: `{"unlistedBills":[3000000,500000]}`. Không đưa cả dòng tổng, khoản đã trả hoặc đã tính vào lịch và sinh hoạt. Không truyền tham số nếu chỉ đọc ngân sách hiện tại. Các giả định chỉ có hiệu lực trong lần tính đó; gửi lại khi tính tiếp qua MCP.

Với sổ mới chưa ghi nợ, lịch hoặc giao dịch, khi người dùng vừa nhập thu nhập và còn dư, Cú hỏi về tiền nhà, hóa đơn và nợ chưa tính. “Không có” cho phép tính tiếp; “Chưa rõ” tạm dừng mức chi ngày. Số tiền trả lời được giữ riêng ngay trong phép tính thử, không tạo lịch hoặc ghi chi. Kiểm tra: `unlistedBillsReads`.

Khi hụt ngân sách tháng, Cú tính thử giảm phần góp mục tiêu tối đa bằng mức thiếu, không tự thay đổi mục tiêu. Nếu biết số dư, thẻ tách riêng ngày có thể thiếu tiền thanh toán và phần cần bù để giữ dự phòng, tiết kiệm. Không cộng các mức thiếu. Kiểm tra chat và MCP bằng `--reads monthGapReads`.

## Chi phí thẻ và khoản vay theo ngày trả

- Chat: “Tháng này tôi mất bao nhiêu tiền vì dùng thẻ?” và “Còn tháng trước thì sao?” hiển thị tổng theo kỳ, xếp thẻ có chi phí cao trước. Kỳ không có khoản đã trả không chứng minh thẻ miễn phí.
- MCP: `list_financial_records` với `{"kind":"card_costs","fromDate":"2026-01-01","toDate":"2026-01-31"}` hoặc `kind=loan_costs`. Có thể thêm `query` theo tên hoặc bên cho vay. Tính cả sản phẩm tất toán, theo ngày thanh toán thực tế, gồm hai đầu mốc, đến tối đa hôm nay theo giờ Việt Nam.
- Chat và `get_financial_summary` tách gốc (`monthPrincipalPaid`) khỏi lãi và phí (`monthFinancingCosts`) theo ngày thực trả từ đầu tháng đến hôm nay, bất kể kỳ sao kê. Số dư hiện tại đã phản ánh các khoản đã trả kể từ mốc số dư; không trừ lại. Số dư null là chưa biết.
- `financingCostPaid = interestPaid + feesPaid`; `rolloverFeesPaid` là phần đã nằm trong phí. Không cộng lại gốc, phí dự kiến hoặc số tiền mua hàng. Nếu một tên khớp nhiều khoản, hỏi rõ trước khi trả lời cho một sản phẩm cụ thể.

**Nhắc đúng lúc:** Khi Cú vừa nhắc mà người dùng chuyển sang hỏi dư nợ, khoản cho vay hoặc phí thẻ theo tháng, tra sổ theo câu hỏi mới. Không lấy kỳ của thẻ cũ cho câu trả lời ngắn sau lời nhắc. Không chen thông báo vào lượt phân loại ảnh, khoản chi đang thiếu số tiền hoặc hàng đợi tin nhắn. Kiểm tra bằng `--reads debtOverviewReads financingSwitchReads borrowerNameReads` và `mobile/test/check_in_test.dart`.

**Biên nhận gần hết hạn mức:** Khi chạm 80%, lấy mức còn lại thấp nhất giữa nhóm con và các trần chung. Ví dụ, hạn mức ăn sáng và tổng ăn uống cùng là 100.000đ, đã ăn trưa 15.000đ rồi ăn sáng 80.000đ, còn tối đa 5.000đ cho ăn sáng. Chia đều phần còn lại đến hết tháng kể cả hôm nay, làm tròn xuống. Không dùng con số này làm số dư ví.

**Theo sát mức tính thử trong ngày:** Từ trưa, khi không có nhắc ưu tiên cao hơn, Cú đối chiếu chi ròng với mức tính thử gần nhất của cuộc trò chuyện hiện tại, cùng ngày Việt Nam. Đổi cuộc trò chuyện hoặc qua ngày không dùng lại. Chi và tiền hoàn tách riêng; tiền hoàn vượt chi không làm tăng mức tính thử. Không tạo quy tắc nhắc định kỳ, không sửa ngân sách hay số dư. Kiểm tra bằng `mobile/test/check_in_test.dart`.

**Trả thêm sau khi đã đủ tối thiểu:** Nếu người dùng đồng ý xem khả năng trả thêm, đối chiếu lại sao kê. Chỉ hỏi số dư và sinh hoạt cả tháng khi thiếu. Dùng số liệu để tính thử trong ngày, dừng nếu sổ thay đổi. Ưu tiên giữ đủ phần còn lại của các thẻ khác. Không ghi thanh toán hoặc đặt lại số dư. Kiểm tra bằng `--reads statementTrialReads statementReviewReads`.

**Mức tự chọn buổi sáng:** trừ chi ròng hôm nay khỏi mức người dùng chọn; tiền hoàn vượt chi không tăng trần. Nếu sổ cùng phiên bản và có recommendedDailyLimit, hiển thị mức thấp hơn giữa phần tự chọn còn lại và trần linh hoạt theo kế hoạch. Không trừ khoản đã chi thêm lần nữa. Khi chưa đủ dữ liệu chỉ nêu phần tự chọn, không xác nhận khả năng chi. Không thay đổi nhắc chi tiêu. Kiểm tra --reads morningPlanReads morningReads.

**Đối chiếu cuối ngày:** Khi có mức thử dương trong chat hôm nay và số dư đầu kỳ, app đọc state?view=daily-check-in kèm owner. Chỉ dùng limit nếu ngày và phiên bản sổ khớp, lấy mức nhỏ hơn giữa trần linh hoạt và phần tự chọn còn lại. Nếu thiếu dữ liệu hoặc ngoại tuyến thì không hứa còn tiền chi thêm. Không gọi mô hình. Kiểm tra --reads recommendedDailyReads unknownLivingReads.


## Khả năng góp thực tế

Mức góp đều để kịp hạn khác số có thể dành ngay. Nếu có số dư nhưng chưa khai sinh hoạt, Cú hỏi tổng sinh hoạt cả tháng ngoài lịch trả. Khi người dùng trả lời, chỉ tính thử và giữ phương án góp vừa nêu. Kiểm tra `goalLivingReads` qua cả lần mở lại trò chuyện. Nếu sổ thay đổi, cần tính lại. Lịch hoàn tất có liên kết giao dịch không tồn tại, sai chiều, trỏ vào khoản hoàn hoặc dùng chung một giao dịch sẽ chặn tư vấn cho đến khi đối chiếu. Sổ cũ chưa có liên kết vẫn đọc được.

Nếu thiếu số dư, Cú hỏi tổng tiền hiện có gồm cả phần đã để riêng, sau đó hỏi sinh hoạt ngoài lịch nếu chưa biết. Khi mở lại chat trong ngày, có thể đổi số góp đầu tiên mà không nhập lại hai khoản trên. MCP `query_savings_goals` với `view=monthly` nhận `trialCash`, `trialEssentials`, `trialReserve`, `trialIncome` và `firstContribution` theo đồng, chỉ để tính thử. Kiểm tra đối chiếu chat và MCP bằng `goalCashReads`. Nếu chưa rõ dự phòng, Cú hỏi riêng trước khi tính mức có thể góp ngay. Trả lời 0 đồng chỉ áp dụng cho khoản đang hỏi. Kiểm tra luồng từ lời nhắc bằng `goalReserveReads`. Khi còn phải góp vào tháng sau, so thu nhập sau thuế (không gồm tiền vay) với mức góp, lịch trả, sinh hoạt và dự phòng. Nếu chưa biết, hỏi thu nhập và giữ câu trả lời `trialIncome` kể cả 0 khi thử đổi mức góp. Khoản thiếu so với thu nhập không phải thiếu tiền mặt.
