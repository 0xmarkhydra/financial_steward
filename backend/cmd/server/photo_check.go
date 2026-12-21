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

// Called after statement validation has checked dates, amounts and batch size.
func photoImportProblem(last string, call *aiCall) string {
	type entry struct {
		Date   string
		Amount int64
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
		day, _ := strconv.Atoi(dates[0][1])
		month, _ := strconv.Atoi(dates[0][2])
		year, _ := strconv.Atoi(dates[0][3])
		for _, row := range rows {
			date, _ := time.Parse(time.DateOnly, row.Date)
			if date.Day() != day || dates[0][2] != "" && int(date.Month()) != month || dates[0][3] != "" && date.Year() != year {
				return "Chưa ghi sổ. Ngày nhận diện không khớp với lời nhắn. Bạn muốn ghi vào ngày nào (ngày/tháng/năm)?"
			}
		}
	}
	if len(rows) >= 3 {
		var sum, largest int64
		for _, row := range rows {
			sum += row.Amount
			largest = max(largest, row.Amount)
		}
		if largest == sum-largest {
			return "Chưa ghi sổ. Khoản " + vnd(float64(largest)) + " là tổng các khoản còn lại hay một giao dịch riêng?"
		}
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
