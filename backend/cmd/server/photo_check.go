package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var photoDay = regexp.MustCompile("(?i)(?:^|\\s)ngày\\s+([0-9]{1,2})(?:[/-]([0-9]{1,2})(?:[/-]([0-9]{4}))?)?(?:$|[\\s.,!?])")

var photoDateReply = regexp.MustCompile(`^(?:ngày )?[0-9]{1,2}(?:[/-][0-9]{1,2}(?:[/-][0-9]{4})?)?$`)

func photoDateAnswer(turns []aiMessage) string {
	if len(turns) < 3 {
		return ""
	}
	last := turns[len(turns)-1].Content
	previous := turns[len(turns)-3].Content
	question := spendKey(turns[len(turns)-2].Content)
	q, ok := strings.CutPrefix(normalizedQuestion(last), "[ảnh] ")
	if !ok || strings.ContainsAny(last, "?？") || !photoDateReply.MatchString(q) ||
		!strings.HasPrefix(previous, "[Ảnh] ") || !(importRequest(previous) || photoExpenseCaption(previous)) ||
		!strings.HasPrefix(question, "chưa ghi sổ.") || !strings.Contains(question, "ngày") || !strings.Contains(question, "?") {
		return ""
	}
	return "ngày " + strings.TrimPrefix(q, "ngày ")
}

func matchesPhotoDay(raw string, parts []string) bool {
	date, err := time.Parse(time.DateOnly, raw)
	day, _ := strconv.Atoi(parts[1])
	month, _ := strconv.Atoi(parts[2])
	year, _ := strconv.Atoi(parts[3])
	return err == nil && date.Day() == day && (parts[2] == "" || int(date.Month()) == month) && (parts[3] == "" || date.Year() == year)
}

// Called after statement validation has checked dates, amounts and batch size.
func photoImportProblem(last string, call *aiCall, d finance.Data) string {
	type entry struct {
		Date, Type string
		Amount     int64
	}
	var args struct {
		entry
		Items []entry
	}
	if json.Unmarshal([]byte(call.Arguments), &args) != nil {
		return "Chưa ghi sổ. Bạn kiểm tra lại ngày và số tiền trên ảnh nhé."
	}
	rows := args.Items
	if call.Name == "record_transaction" {
		rows = []entry{args.entry}
	}
	dates := photoDay.FindAllStringSubmatch(last, 2)
	if len(dates) == 1 {
		for _, row := range rows {
			if !matchesPhotoDay(row.Date, dates[0]) {
				return "Chưa ghi sổ. Ngày nhận diện không khớp với lời nhắn. Bạn muốn ghi vào ngày nào (ngày/tháng/năm)?"
			}
		}
	}
	if len(rows) < 2 {
		return ""
	}
	var sum, largest int64
	day := rows[0].Date
	for _, row := range rows {
		sum += row.Amount
		largest = max(largest, row.Amount)
		if row.Date != day || row.Type != "expense" {
			day = ""
		}
	}
	var seen map[movement]int
	if day != "" {
		seen, _ = cashCandidatesWithShares(d, true)
	}
	return expenseTotalProblem(len(rows), sum, largest, day, seen)
}

func expenseTotalProblem(count int, sum, largest int64, day string, seen map[movement]int) string {
	if count >= 3 && largest == sum-largest {
		return "Chưa ghi sổ. Khoản " + vnd(float64(largest)) + " là tổng các khoản còn lại hay một giao dịch riêng?"
	}
	if count > 1 && seen[movement{day, -sum}] > 0 {
		date, _ := time.Parse(time.DateOnly, day)
		return "Ngày " + date.Format("02/01/2006") + " đã có khoản chi " + vnd(float64(sum)) + ", bằng tổng các khoản này. Đây có phải cùng một hóa đơn không? Cú chưa ghi thêm."
	}
	return ""
}

func pendingPhotoWarning(d finance.Data, photo pendingPhoto) string {
	seen, shares := cashCandidatesWithShares(d, true)
	if seen[movement{photo.Date, -photo.Amount}] <= 0 && seen[movement{photo.Date, photo.Amount}] <= 0 {
		return ""
	}
	var labels []string
	count := 0
	for _, t := range d.Transactions {
		if t.Date != photo.Date || int64(t.Amount)+shares[t.ID] != photo.Amount {
			continue
		}
		count++
		if len(labels) >= 3 {
			continue
		}
		kind := "Chi"
		switch {
		case t.RefundOf != "":
			kind = "Hoàn tiền"
		case t.Type == "income":
			kind = "Thu"
		case shares[t.ID] > 0:
			kind = "Chi chung"
		case t.CardID != "":
			kind = "Chi bằng thẻ"
		}
		if t.Category != "" && !secretChat.MatchString(t.Category) && !strings.ContainsAny(t.Category, "[]()*_~#\\\n\r") {
			kind += " · " + t.Category
		}
		labels = append(labels, kind)
	}
	detail := ""
	if count > 0 {
		detail = "Trong thu chi có " + strconv.Itoa(count) + " khoản: " + strings.Join(labels, "; ")
		if count > len(labels) {
			detail += " và " + strconv.Itoa(count-len(labels)) + " khoản khác"
		}
		detail += ". "
	}
	return "Sổ có giao dịch cùng ngày " + photo.Date + " và số tiền " + vnd(float64(photo.Amount)) + ". " + detail + "Chưa thể khẳng định trùng. Cú chưa ghi thêm. Nếu là lần khác, nhắn “Khoản mới,” kèm mục đích, ví dụ “Khoản mới, ăn trưa”, không cần nhập lại số tiền. Nếu trùng, chọn đúng ảnh rồi bỏ qua."
}

var uncertainNewPhoto = regexp.MustCompile(`(?:^|[[:space:][:punct:]])(?:đừng|chớ|(?:không|ko|k|khong|chưa) (?:phải|ghi|lưu|thêm|chắc|biết|cần)|nhầm|trùng|hủy|huỷ|nếu|hình như|có lẽ|phải không|đúng không|à|hả)(?:$|[[:space:][:punct:]])`)

func explicitNewPhoto(text, prefix string) bool {
	purpose, ok := strings.CutPrefix(spendKey(text), spendKey(prefix)+", ")
	if !ok || strings.ContainsAny(text, "?？") || uncertainNewPhoto.MatchString(purpose) {
		return false
	}
	// Restating just the amount is not a purpose.
	switch normalizedQuestion(purpose) {
	case "không", "ko", "k", "khong", "thôi", "chưa":
		return false
	}
	_, amountOnly := chatVND(normalizedQuestion(purpose), true)
	return !amountOnly && strings.Trim(purpose, " .,!;:-") != ""
}

// A device import may already be in the book even in a different chat.
func photoOverlap(old, proposed []finance.Transaction, text string) string {
	if len(old) == 0 || len(proposed) == 0 {
		return ""
	}
	prefix := "Khoản mới"
	if len(proposed) > 1 {
		prefix = "Các khoản mới"
	}
	if explicitNewPhoto(text, prefix) {
		return ""
	}
	type match struct {
		date   string
		amount float64
	}
	type group struct {
		proposed, saved []string
	}
	label := func(row finance.Transaction) string {
		if row.Category == "" || secretChat.MatchString(row.Category) {
			return "Khoản chi"
		}
		return strings.Join(strings.Fields(row.Category), " ")
	}
	groups := map[match]*group{}
	var order []match
	for _, row := range proposed {
		if row.Type != "expense" {
			continue
		}
		key := match{row.Date, row.Amount}
		if groups[key] == nil {
			groups[key] = &group{}
			order = append(order, key)
		}
		groups[key].proposed = append(groups[key].proposed, label(row))
	}
	for _, row := range old {
		if row.Type != "expense" || !strings.HasPrefix(row.ID, "photo-") {
			continue
		}
		if g := groups[match{row.Date, row.Amount}]; g != nil {
			g.saved = append(g.saved, label(row))
		}
	}
	var lines []string
	for _, key := range order {
		g := groups[key]
		if len(g.saved) == 0 {
			continue
		}
		saved := strings.Join(g.saved[:min(3, len(g.saved))], ", ")
		if len(g.saved) > 3 {
			saved += " và " + strconv.Itoa(len(g.saved)-3) + " khoản khác"
		}
		lines = append(lines, "• "+vnd(key.amount)+" · "+key.date+"\nĐã ghi từ ảnh: "+saved+"\nBạn vừa gửi: "+strings.Join(g.proposed, ", "))
	}
	if len(lines) == 0 {
		return ""
	}
	status := "Chưa ghi thêm để tránh trùng."
	if len(proposed) > 1 {
		status = "Chưa ghi khoản nào trong " + strconv.Itoa(len(proposed)) + " khoản vừa gửi để tránh trùng."
	}
	return status + "\n\n" + strings.Join(lines, "\n\n") + "\n\nNếu trùng, bạn không cần ghi lại. Nếu tất cả đều là giao dịch khác, gửi lại với “" + prefix + ", ” ở đầu nhé."
}

// Only explicit, user-typed itemizations. Never turn assistant prose or an OCR total into a write.
var datedExpenses = regexp.MustCompile(`^ghi chi ([0-9]{1,2}/[0-9]{1,2}): (.+)$`)
var datedItem = regexp.MustCompile(`^([\p{L}\p{M} />-]+) ([0-9]+(?:[.,][0-9]{3})* *(?:k|nghìn|ngàn|tr|triệu|đồng|đ|₫|vnd))$`)

func datedExpenseCall(d finance.Data, m []string, now time.Time) (*aiCall, string) {
	now = now.In(spendZone)
	date, err := time.Parse("2/1/2006", m[1]+"/"+strconv.Itoa(now.Year()))
	day := date.Format(time.DateOnly)
	if err != nil || day > now.Format(time.DateOnly) {
		return nil, "Ngày này không hợp lệ hoặc chưa đến trong năm nay. Bạn kiểm tra lại ngày chi nhé."
	}
	parts := strings.Split(m[2], ";")
	if len(parts) > 12 {
		return nil, "Bạn chia thành tối đa 12 khoản mỗi lần nhé. Chưa ghi sổ."
	}
	catalog := chatCatalog(d)
	seen, _ := cashCandidatesWithShares(d, true)
	var items []map[string]any
	var sum, largest int64
	for _, part := range parts {
		match := datedItem.FindStringSubmatch(strings.TrimSpace(part))
		if match == nil {
			return nil, "Chưa ghi sổ. Nhắn từng danh mục và số tiền, cách nhau bằng dấu chấm phẩy, không kèm dòng tổng nhé."
		}
		switch strings.TrimSpace(match[1]) {
		case "tổng", "tổng cộng", "tổng tiền", "tổng chi", "thành tiền":
			return nil, "Chưa ghi sổ. Bạn bỏ dòng tổng để Cú chỉ ghi các khoản chi tiết nhé."
		}
		amount, ok := chatVND(match[2], false)
		if !ok || amount <= 0 {
			return nil, "Chưa ghi sổ. Bạn kiểm tra lại số tiền từng khoản nhé."
		}
		if seen[movement{day, -int64(amount)}] > 0 {
			return nil, "Sổ có khoản chi " + vnd(amount) + " cùng ngày " + m[1] + ". Cú chưa ghi thêm khoản nào để tránh trùng."
		}
		row := map[string]any{"category": match[1], "amount": amount, "date": day, "type": "expense"}
		if issue := resolveChatCategory(catalog, row, "expense"); issue != "" {
			return nil, "Chưa ghi sổ. " + issue
		}
		sum += int64(amount)
		largest = max(largest, int64(amount))
		items = append(items, row)
	}
	if issue := expenseTotalProblem(len(items), sum, largest, day, seen); issue != "" {
		return nil, issue
	}
	name := "record_transactions"
	args := map[string]any{"items": items}
	if len(items) == 1 {
		name = "record_transaction"
		args = items[0]
	}
	raw, _ := json.Marshal(args)
	return &aiCall{Name: name, Arguments: string(raw)}, ""
}

// A category reply can group a pending photo, never an unrelated chat or a receipt.
var photoGroup = regexp.MustCompile(`^(?:(?:ghi|lưu) )?(?:tổng tất cả|gộp tất cả|ghi tổng|gộp lại|tổng hết) (?:là|vào|thành) ([\p{L} >-]+)$`)
var photoSave = regexp.MustCompile(`^(?:(?:đúng rồi|ừ|ok|vậy|thì)[,.]? )?(?:ghi|lưu) vào(?: đi| nhé| nha| luôn)?$`)

func photoGroupCategory(messages []aiMessage) string {
	n := len(messages)
	last := messages[n-1].Content
	if strings.ContainsAny(last, "?？") {
		return ""
	}
	m := photoGroup.FindStringSubmatch(strings.TrimPrefix(normalizedQuestion(last), "[ảnh] "))
	if m == nil {
		return ""
	}
	for i := n - 3; i >= 0 && i >= n-5; i -= 2 {
		q, a := messages[i].Content, messages[i+1].Content
		if strings.HasPrefix(q, "[Ảnh] ") && importRequest(q) && !strings.Contains(strings.ToLower(a), "đã ghi") && !strings.Contains(strings.ToLower(a), "đã lưu") {
			return m[1]
		}
		if a != unconfirmedChat || !strings.HasSuffix(normalizedQuestion(q), "ghi vào") {
			break
		}
	}
	return ""
}

func groupPhotoExpenses(d finance.Data, call *aiCall, category string) string {
	var batch struct{ Items []map[string]any }
	const unclear = "Chưa ghi sổ. Cú chỉ gộp các khoản chi cùng ngày, cùng ví và có số tiền rõ ràng. Bạn muốn gộp những khoản nào?"
	if json.Unmarshal([]byte(call.Arguments), &batch) != nil || len(batch.Items) < 2 || len(batch.Items) > 12 {
		return unclear
	}
	if issue := photoImportProblem("", call, d); issue != "" {
		return issue
	}
	first := batch.Items[0]
	day, _ := first["date"].(string)
	wallet, _ := first["wallet"].(string)
	seen, _ := cashCandidatesWithShares(d, true)
	var sum int64
	for _, item := range batch.Items {
		amount, _ := item["amount"].(float64)
		w, _ := item["wallet"].(string)
		if item["wallet"] != nil && item["wallet"] != w || day == "" || item["date"] != day || item["type"] != "expense" || w != wallet || amount <= 0 || amount > 9e15 || amount != float64(int64(amount)) {
			return unclear
		}
		for k := range item {
			switch k {
			case "amount", "category", "date", "type", "wallet":
			default:
				return unclear
			}
		}
		if seen[movement{day, -int64(amount)}] > 0 {
			return "Sổ đã có khoản chi " + vnd(amount) + " cùng ngày. Cú chưa gộp để tránh ghi trùng."
		}
		sum += int64(amount)
	}
	if sum > 9e15 {
		return unclear
	}
	first["amount"], first["category"] = sum, category
	if issue := resolveChatCategory(chatCatalog(d), first, "expense"); issue != "" {
		return issue
	}
	raw, _ := json.Marshal(first)
	call.Name, call.Arguments = "record_transaction", string(raw)
	return ""
}
