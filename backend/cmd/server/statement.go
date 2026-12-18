package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"financialsteward/backend/internal/finance"
)

type movement struct {
	day   string
	delta int64
}

var statementRequest = regexp.MustCompile(`^(\[tài liệu\] )?(cú ơi |cú |hãy |giúp tôi )?(đối chiếu|đối soát|so khớp|so sánh|kiểm tra trùng)( (sao kê|tệp|file|bảng)( này)?)?( với sổ( thu chi)?)?( giúp (tôi|mình))?$`)
var statementHeader = regexp.MustCompile(`(?i)(?:ngày giao dịch|ngày gd|ngày|date).*(?:ghi nợ|ghi có|tiền vào|tiền ra|số tiền|phát sinh|debit|credit|amount)`)
var groupedVND = regexp.MustCompile(`^[+-]?(?:[0-9]+|[0-9]{1,3}(?:\.[0-9]{3})+|[0-9]{1,3}(?:,[0-9]{3})+|[0-9]{1,3}(?: [0-9]{3})+)$`)

func statementAmount(raw string) (int64, bool) {
	s := strings.TrimSpace(strings.ToLower(raw))
	for _, unit := range []string{"vnd", "đ", "₫"} {
		if strings.HasSuffix(s, unit) {
			s = strings.TrimSpace(strings.TrimSuffix(s, unit))
			break
		}
	}
	if strings.HasSuffix(s, ",00") && !strings.Contains(s[:len(s)-3], ",") || strings.HasSuffix(s, ".00") && !strings.Contains(s[:len(s)-3], ".") {
		s = s[:len(s)-3]
	}
	if !groupedVND.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "", " ", "").Replace(s), 10, 64)
	return n, err == nil && n >= -9e15 && n <= 9e15
}

type statement struct {
	rows    []movement
	invalid []int
}

func parseMovement(day, debit, credit, amount, kind string) (movement, bool) {
	var date time.Time
	for _, layout := range []string{time.DateOnly, "2/1/2006", "2-1-2006", "2/1/2006 15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, day); err == nil {
			date = t
			break
		}
	}
	if date.IsZero() {
		return movement{}, false
	}
	var delta int64
	if debit != "" || credit != "" {
		out, ok := statementAmount(debit)
		in, valid := statementAmount(credit)
		if (!ok && debit != "" && debit != "-") || (!valid && credit != "" && credit != "-") || out < 0 || in < 0 || (out > 0) == (in > 0) {
			return movement{}, false
		}
		delta = in - out
	} else {
		n, ok := statementAmount(amount)
		if !ok || n == 0 {
			return movement{}, false
		}
		switch spendKey(kind) {
		case "chi", "tiền ra", "ghi nợ", "nợ", "debit", "expense", "out":
			if strings.HasPrefix(amount, "+") {
				return movement{}, false
			}
			if n > 0 {
				n = -n
			}
		case "thu", "tiền vào", "ghi có", "có", "credit", "income", "in":
			if n < 0 {
				return movement{}, false
			}
		case "":
			if n > 0 && !strings.HasPrefix(amount, "+") {
				return movement{}, false
			}
		default:
			return movement{}, false
		}
		delta = n
	}
	return movement{date.Format(time.DateOnly), delta}, true
}

var cellRef = regexp.MustCompile(`^([A-Z]{1,3})([0-9]+): (.*)$`)
var sheetName = regexp.MustCompile(`^sheet[0-9]+$`)

func parseStatement(doc string) (statement, bool) {
	var result statement
	doc = strings.TrimSpace(strings.TrimPrefix(doc, "\ufeff"))
	first, _, _ := strings.Cut(doc, "\n")
	excel := sheetName.MatchString(strings.TrimSpace(first))
	var table []map[string]string
	if excel {
		for _, line := range strings.Split(doc, "\n")[1:] {
			if strings.TrimSpace(line) == "" {
				continue
			}
			row := map[string]string{}
			rowNum := ""
			for _, cell := range strings.Split(line, " | ") {
				m := cellRef.FindStringSubmatch(cell)
				if m == nil || (rowNum != "" && m[2] != rowNum) || row[m[1]] != "" {
					return result, false
				}
				rowNum = m[2]
				row[m[1]] = strings.TrimSpace(m[3])
			}
			table = append(table, row)
		}
	} else {
		r := csv.NewReader(strings.NewReader(doc))
		if strings.Contains(first, "\t") {
			r.Comma = '\t'
		} else if strings.Contains(first, ";") {
			r.Comma = ';'
		}
		r.TrimLeadingSpace = true
		for {
			fields, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil || len(fields) < 2 || len(fields) > 128 {
				return result, false
			}
			row := map[string]string{}
			for i, s := range fields {
				row[strconv.Itoa(i)] = strings.TrimSpace(s)
			}
			table = append(table, row)
		}
	}
	if len(table) < 2 {
		return result, false
	}
	cols := map[string]string{}
	for i, h := range table[0] {
		var key string
		switch strings.TrimSuffix(spendKey(h), " (vnd)") {
		case "ngày", "ngày giao dịch", "ngày gd", "date", "transaction date":
			key = "date"
		case "ghi nợ", "nợ", "tiền ra", "số tiền ghi nợ", "debit", "chi":
			key = "out"
		case "ghi có", "có", "tiền vào", "số tiền ghi có", "credit", "thu":
			key = "in"
		case "số tiền", "amount", "phát sinh":
			key = "amount"
		case "loại", "loại giao dịch", "type", "thu/chi", "chiều":
			key = "kind"
		case "tiền tệ", "currency", "loại tiền":
			key = "currency"
		default:
			continue
		}
		if cols[key] != "" {
			return result, false
		}
		cols[key] = i
	}
	split := cols["in"] != "" || cols["out"] != ""
	if cols["date"] == "" || split == (cols["amount"] != "") {
		return result, false
	}
	for i, row := range table[1:] {
		m, ok := parseMovement(row[cols["date"]], row[cols["out"]], row[cols["in"]], row[cols["amount"]], row[cols["kind"]])
		if !ok || (cols["currency"] != "" && !strings.EqualFold(row[cols["currency"]], "VND")) {
			result.invalid = append(result.invalid, i+1)
			continue
		}
		result.rows = append(result.rows, m)
	}
	return result, true
}

func cashCandidates(d finance.Data) map[movement]int {
	counts := map[movement]int{}
	d.ForEachCashFlow(func(day, _ string, delta int64, _ bool) { counts[movement{day, delta}]++ })
	return counts
}

func compareStatement(doc string, d finance.Data) string {
	s, ok := parseStatement(doc)
	if !ok {
		return "Chưa đối chiếu được. Gửi một bảng VND có dòng đầu là Ngày giao dịch, Ghi nợ, Ghi có hoặc Ngày, Loại, Số tiền. Cú chưa ghi sổ."
	}
	existing := cashCandidates(d)
	counts := map[movement]int{}
	for _, m := range s.rows {
		counts[m]++
	}
	var candidate, ambiguous, missing int
	var details []string
	groups := 0
	for _, m := range s.rows {
		n := counts[m]
		if n == 0 {
			continue
		}
		counts[m] = 0
		reason := "Chưa thấy trong sổ"
		switch {
		case existing[m] == 1 && n == 1:
			candidate++
			continue
		case n > 1 || existing[m] > 1:
			ambiguous += n
			reason = fmt.Sprintf("Cần phân biệt: %d dòng tệp, %d dòng sổ", n, existing[m])
		default:
			missing++
		}
		groups++
		if len(details) < 8 {
			details = append(details, fmt.Sprintf("- %s · %s · %s", m.day, vnd(float64(m.delta)), reason))
		}
	}
	text := fmt.Sprintf("**Đối chiếu %d dòng · Chưa ghi sổ**\n\n%d có thể khớp · %d chưa thấy · %d cần phân biệt · %d chưa đọc được.", len(s.rows)+len(s.invalid), candidate, missing, ambiguous, len(s.invalid))
	if len(details) > 0 {
		text += "\n\n" + strings.Join(details, "\n")
	}
	if groups > len(details) {
		text += fmt.Sprintf("\n… và %d nhóm khác.", groups-len(details))
	}
	if len(s.invalid) > 0 {
		text += fmt.Sprintf("\n\nKiểm tra ngày, chiều thu/chi và số tiền VND ở dòng dữ liệu %v (đếm sau tiêu đề).", s.invalid[:min(8, len(s.invalid))])
	}
	text += "\n\nSo ngày, chiều và số tiền trên tất cả ví, chưa xác minh mã giao dịch. Số âm là tiền ra."
	if ambiguous > 0 {
		text += " Bạn kiểm tra giúp Cú các khoản cùng số tiền có phải những lần giao dịch khác nhau không?"
	}
	return text
}

func importCheck(call aiCall, d finance.Data, doc string) string {
	const invalid = "Chưa ghi sổ. Cần ngày, chiều thu chi và số tiền VND cho từng dòng, tối đa 12 giao dịch mỗi lần."
	var args map[string]any
	if json.Unmarshal([]byte(call.Arguments), &args) != nil {
		return invalid
	}
	rows := []any{args}
	if call.Name == "record_transactions" {
		rows, _ = args["items"].([]any)
		if len(rows) < 2 || len(rows) > 12 {
			return invalid
		}
	} else if call.Name != "record_transaction" {
		return invalid
	}
	seen := importCandidates(d)
	available, problem := checkTable(doc, d, seen)
	if problem != "" {
		return problem
	}
	for _, v := range rows {
		row, _ := v.(map[string]any)
		day, _ := row["date"].(string)
		amount, _ := row["amount"].(float64)
		if _, err := time.Parse(time.DateOnly, day); err != nil || amount <= 0 || amount > 9e15 || float64(int64(amount)) != amount {
			return invalid
		}
		m := movement{day, int64(amount)}
		switch row["type"] {
		case "expense":
			m.delta = -m.delta
		case "income":
		default:
			return invalid
		}
		if available != nil && available[m] != 1 {
			return "Chưa ghi sổ. Ngày, số tiền hoặc chiều thu chi của đề xuất không khớp với bảng. Bạn kiểm tra lại từng dòng nhé."
		}
		if seen[m] != 0 {
			return duplicateMovement(m)
		}
		seen[m]++
		delete(available, m)
	}
	if len(available) > 0 {
		return "Chưa ghi sổ vì đề xuất chưa bao gồm đủ các dòng. Hãy tách riêng các giao dịch cần ghi."
	}
	return ""
}

func importCandidates(d finance.Data) map[movement]int {
	seen := cashCandidates(d)
	// Card purchases are expenses, but do not change the cash balance.
	for _, t := range d.Transactions {
		if t.CardID != "" {
			seen[movement{t.Date, -int64(t.Spending())}]++
		}
	}
	return seen
}

func duplicateMovement(m movement) string {
	return fmt.Sprintf("Chưa ghi dòng nào. Khoản %s ngày %s có thể trùng trong tệp hoặc trong sổ. Bạn kiểm tra lại rồi chỉ gửi các dòng mới nhé.", vnd(float64(m.delta)), m.day)
}

func checkTable(doc string, d finance.Data, seen map[movement]int) (map[movement]int, string) {
	table, parsed := parseStatement(doc)
	if !parsed {
		if sheetName.MatchString(strings.TrimSpace(strings.SplitN(doc, "\n", 2)[0])) || statementHeader.MatchString(doc) {
			return nil, compareStatement(doc, d)
		}
		return nil, ""
	}
	if len(table.invalid) > 0 {
		return nil, compareStatement(doc, d)
	}
	if len(table.rows) > 12 {
		return nil, "Chưa ghi sổ. Bạn chia bảng thành các phần tối đa 12 giao dịch, mỗi phần giữ dòng tiêu đề nhé."
	}
	available := map[movement]int{}
	for _, m := range table.rows {
		if seen[m] != 0 || available[m] != 0 {
			return nil, duplicateMovement(m)
		}
		available[m]++
	}
	return available, ""
}
