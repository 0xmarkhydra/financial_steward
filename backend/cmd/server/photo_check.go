package main

import (
	"encoding/json"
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
