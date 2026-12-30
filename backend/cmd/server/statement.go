package main

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"financialsteward/backend/internal/finance"
)

type movement struct {
	day   string
	delta int64
}

const bankEmailHeader = "Ngày\tLoại\tSố tiền\tNội dung\tMã giao dịch\tNguồn\n"

var statementRequest = regexp.MustCompile(`^(\[tài liệu\] )?(cú ơi |cú |hãy |giúp tôi )?(đối chiếu|đối soát|so khớp|so sánh|kiểm tra trùng)( (sao kê|tệp|file|bảng)( này)?)?( với sổ( thu chi)?)?( giúp (tôi|mình))?$`)
var statementHeader = regexp.MustCompile(`(?im)(?:ngày|date).*(?:ghi nợ|ghi có|tiền vào|tiền ra|số tiền|phát sinh|debit|credit|amount)|(?:^|[,;\t]) *"?(?:ngày(?: giao dịch| gd)?|(?:transaction )?date)"? *(?:[,;\t]|\r?$)`)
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
	currency *bookCurrency
	refs     []string
	fields   [][]string
	linked   map[string]string
	tagged   map[string]bool
	rows     []movement
	lines    []int
	invalid  []int
	special  map[int]string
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
	split := debit != "" || credit != ""
	if split {
		out, ok := statementAmount(debit)
		in, valid := statementAmount(credit)
		if (!ok && debit != "" && debit != "-") || (!valid && credit != "" && credit != "-") || out < 0 || in < 0 || (out > 0) == (in > 0) {
			return movement{}, false
		}
		delta = in - out
	} else {
		var ok bool
		delta, ok = statementAmount(amount)
		if !ok || delta == 0 {
			return movement{}, false
		}
	}
	switch spendKey(kind) {
	case "chi", "tiền ra", "ghi nợ", "nợ", "debit", "expense", "out":
		if split && delta > 0 || strings.HasPrefix(amount, "+") {
			return movement{}, false
		}
		if delta > 0 {
			delta = -delta
		}
	case "thu", "tiền vào", "ghi có", "có", "credit", "income", "in":
		if delta < 0 {
			return movement{}, false
		}
	case "":
		if !split && delta > 0 && !strings.HasPrefix(amount, "+") {
			return movement{}, false
		}
	default:
		// Banks also use Type for the operation (e.g. POS), not its direction.
		if !split {
			return movement{}, false
		}
	}
	return movement{date.Format(time.DateOnly), delta}, true
}

var referencePattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9./_-]{5,99}$`)
var cellRef = regexp.MustCompile(`^([A-Z]{1,3})([0-9]+): (.*)$`)
var sheetName = regexp.MustCompile(`^sheet[0-9]+$`)

// A bank movement is not always income or an expense. Keep these rows for
// reconciliation, but never send them to the ordinary transaction writer.
const unconfirmedMovement = "chưa xác nhận thành công"

var statementExceptions = []struct {
	pattern *regexp.Regexp
	reason  string
}{
	{regexp.MustCompile(`\b(?:pending|processing|failed|declined|rejected|reversed|unsuccessful|cancelled|canceled|incomplete|not (?:completed|paid|successful)|cho (?:xu ly|duyet|xac nhan|thanh toan)|dang (?:xu ly|cho)|(?:chua|khong) (?:thanh cong|hoan tat|hoan thanh|thanh toan|duoc xu ly)|that bai|tu choi|tam giu|da huy|bi huy|du kien)\b`), unconfirmedMovement},
	{regexp.MustCompile(`^(?:tong cong|tong thu|tong chi|tong phat sinh|so du dau ky|so du cuoi ky|opening balance|closing balance|total|subtotal)$`), "tổng hoặc số dư"},
	{regexp.MustCompile(`\b(?:hoan tien|hoan tra giao dich|dao giao dich|refund|reversal|chargeback)\b`), "hoàn tiền, cần khoản gốc"},
	{regexp.MustCompile(`\b(?:tra sao ke|tra no the|tra the tin dung|thanh toan sao ke|thanh toan (?:du no |sao ke )?the tin dung|thanh toan du no the|credit card payment)\b`), "trả thẻ, cần tên thẻ"},
	{regexp.MustCompile(`\b(?:tra no|thu no|tra goc|giai ngan|cho vay|tra khoan vay|loan (?:repayment|disbursement))\b`), "vay hoặc trả nợ, cần tách gốc và lãi"},
	{regexp.MustCompile(`\b(?:chuyen (?:khoan )?noi bo|chuyen giua (?:hai |cac )?(?:vi|tai khoan)|rut tien (?:mat|atm)|rut tien tai atm|nap vi|internal transfer|atm withdrawal)\b`), "chuyển tiền, cần xác định ví"},
}

func parseStatement(doc string, in ...*bookCurrency) (statement, bool) {
	var currency *bookCurrency
	if len(in) > 0 {
		currency = in[0]
	}
	code := "VND"
	if currency != nil {
		code = currency.code
	}
	result := statement{special: map[int]string{}, currency: currency}
	doc = strings.Trim(strings.TrimPrefix(doc, "\ufeff"), " \r\n")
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
		// In TSV a tab is a separator, even when the reference cell is empty.
		r.TrimLeadingSpace = r.Comma != '\t'
		for {
			fields, err := r.Read()
			if err == io.EOF {
				break
			}
			// Mobile clients trim trailing whitespace, including the last empty TSV cells.
			if r.Comma == '\t' && errors.Is(err, csv.ErrFieldCount) && r.InputOffset() == int64(len(doc)) && len(fields) >= 2 && len(fields) < r.FieldsPerRecord {
				fields = append(fields, make([]string, r.FieldsPerRecord-len(fields))...)
				err = nil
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
	if len(table) < 2 || len(table[0]) > 128 {
		return result, false
	}
	cols := map[string]string{}
	for i, h := range table[0] {
		var key string
		switch strings.TrimSuffix(spendKey(h), " ("+strings.ToLower(code)+")") {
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
		case "mã giao dịch", "mã gd", "mã tham chiếu", "số tham chiếu", "transaction id", "reference number", "reference no", "reference", "ref no":
			key = "ref"
		case "trạng thái", "trạng thái giao dịch", "trạng thái gd", "tình trạng", "tình trạng giao dịch", "status", "transaction status":
			key = "status"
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
	refCol := cols["ref"]
	var columns []string
	for key := range table[0] {
		if key != refCol {
			columns = append(columns, key)
		}
	}
	slices.Sort(columns)
	for _, r := range table {
		fields := make([]string, len(columns))
		for i, k := range columns {
			fields[i] = r[k]
		}
		result.fields = append(result.fields, fields)
	}
	movementFor := func(row map[string]string) (movement, bool) {
		m, ok := parseMovement(row[cols["date"]], currency.cell(row[cols["out"]]), currency.cell(row[cols["in"]]), currency.cell(row[cols["amount"]]), row[cols["kind"]])
		return m, ok && (cols["currency"] == "" || strings.EqualFold(row[cols["currency"]], code))
	}
	invalidRefs := map[string]bool{}
	if refCol != "" {
		for _, row := range table[1:] {
			if _, ok := movementFor(row); !ok {
				invalidRefs[strings.ToUpper(row[refCol])] = true
			}
		}
	}
	for i, row := range table[1:] {
		ref := strings.ToUpper(row[refCol])
		m, ok := movementFor(row)
		if !ok || (invalidRefs[ref] && referencePattern.MatchString(ref)) {
			result.invalid = append(result.invalid, i+1)
			continue
		}
		if col := cols["status"]; col != "" {
			switch searchText(row[col]) {
			case "thanh cong", "giao dich thanh cong", "hoan tat", "da hoan tat", "hoan thanh", "da hoan thanh", "da thanh toan", "da hach toan", "success", "successful", "completed", "posted", "paid", "settled":
			default:
				result.special[i+1] = unconfirmedMovement
			}
		}
		for _, field := range result.fields[i+1] {
			if result.special[i+1] != "" {
				break
			}
			text := searchText(field)
			for _, rule := range statementExceptions {
				if rule.pattern.MatchString(text) {
					result.special[i+1] = rule.reason
					break
				}
			}
		}
		result.rows = append(result.rows, m)
		result.lines = append(result.lines, i+1)
		if refCol != "" {
			if !referencePattern.MatchString(ref) {
				ref = ""
			}
			result.refs = append(result.refs, ref)
		}
	}
	return result, true
}

func (s statement) document() string {
	var buf strings.Builder
	w := csv.NewWriter(&buf)
	// Only send classification fields. Keep account numbers, balances and
	// bank-specific metadata out of the model even when there is no ref column.
	var details []int
	for i, header := range s.fields[0] {
		switch searchText(header) {
		case "noi dung", "noi dung giao dich", "dien giai", "mo ta", "ghi chu", "danh muc", "don vi chap nhan the", "description", "details", "memo", "note", "category", "merchant", "transaction description":
			details = append(details, i)
		}
	}
	code := "VND"
	if s.currency != nil {
		code = s.currency.code
	}
	w.Write([]string{"Dòng nguồn", "Ngày", "Loại", "Số tiền " + code, "Nội dung"})
	for i, line := range s.lines {
		kind, amount := "Thu", s.rows[i].delta
		if amount < 0 {
			kind, amount = "Chi", -amount
		}
		var parts []string
		for _, col := range details {
			if value := s.fields[line][col]; value != "" {
				parts = append(parts, value)
			}
		}
		units := strconv.FormatInt(amount, 10)
		if s.currency != nil {
			units, _ = majorNumber(units)
		}
		w.Write([]string{strconv.Itoa(i + 1), s.rows[i].day, kind, units, strings.Join(parts, " · ")})
	}
	w.Flush()
	return buf.String()
}

func cashCandidates(d finance.Data, includeCards bool) map[movement]int {
	counts, _ := cashCandidatesWithShares(d, includeCards)
	return counts
}

func cashCandidatesWithShares(d finance.Data, includeCards bool) (map[movement]int, map[string]int64) {
	counts := map[movement]int{}
	d.ForEachCashFlow(func(day, _ string, delta int64, _ bool) { counts[movement{day, delta}]++ })
	// One bank debit covers the personal expense and every advance. Repayments
	// remain separate credits, even when the entire bill has been reimbursed.
	advances := map[string]int64{}
	for _, l := range d.Receivables {
		if l.BillID == "" {
			continue
		}
		advances[l.BillID] += int64(l.Amount)
		if l.CardID == "" {
			counts[movement{l.Date, -int64(l.Amount)}]--
		}
	}
	if includeCards || len(advances) > 0 {
		for _, t := range d.Transactions {
			share := advances[t.ID]
			if t.CardID != "" && !includeCards || t.CardID == "" && share == 0 {
				continue
			}
			m := transactionMovement(t)
			if t.CardID == "" {
				counts[m]--
			}
			m.delta -= share
			counts[m]++
		}
	}
	return counts, advances
}

// Keep the association after edits and deletions so uploading an old
// statement cannot silently resurrect or overwrite a transaction.
func (a *server) linkStatement(ctx context.Context, owner string, d finance.Data, s *statement) error {
	if len(s.refs) == 0 {
		return nil
	}
	wanted := map[movement]bool{}
	for i, ref := range s.refs {
		if ref != "" {
			s.refs[i] = fmt.Sprintf("%x", sha256.Sum256([]byte(owner+"\x00"+ref)))
		}
		wanted[s.rows[i]] = true
	}
	ids := []string{}
	for _, t := range d.Transactions {
		if wanted[transactionMovement(t)] {
			ids = append(ids, t.ID)
		}
	}
	rows, err := a.db.QueryContext(ctx, "SELECT ref_hash,transaction_id FROM statement_refs WHERE user_id=$1 AND (ref_hash=ANY($2::text[]) OR transaction_id=ANY($3::text[]))", owner, s.refs, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	s.linked = map[string]string{}
	s.tagged = map[string]bool{}
	for rows.Next() {
		var hash, id string
		if err := rows.Scan(&hash, &id); err != nil {
			return err
		}
		s.linked[hash] = id
		s.tagged[id] = true
	}
	return rows.Err()
}

func transactionMovement(t finance.Transaction) movement {
	n := int64(t.Amount)
	if t.Type == "expense" {
		n = -n
	}
	return movement{t.Date, n}
}

func (s statement) ref(i int) string {
	if len(s.refs) == 0 {
		return ""
	}
	return s.refs[i]
}

// An entry without a reference remains a possible collision for every bank.
func (s statement) candidates(d finance.Data, includeCards bool) map[movement]int {
	seen := cashCandidates(d, includeCards)
	for _, t := range d.Transactions {
		if t.CardID == "" && s.tagged[t.ID] {
			seen[transactionMovement(t)]--
		}
	}
	return seen
}

func (s statement) compare(d finance.Data) string {
	if len(s.rows)+len(s.invalid) == 0 {
		return "Chưa đối chiếu được. Gửi một bảng VND có dòng đầu là Ngày giao dịch, Ghi nợ, Ghi có hoặc Ngày, Loại, Số tiền. Cú chưa ghi sổ."
	}
	existing := cashCandidates(d, false)
	unknown := s.candidates(d, false)
	current := map[string]movement{}
	for _, t := range d.Transactions {
		if s.tagged[t.ID] {
			current[t.ID] = transactionMovement(t)
		}
	}
	counts := map[movement]int{}
	refs := map[string]int{}
	untagged := map[movement]bool{}
	for i, m := range s.rows {
		counts[m]++
		refs[s.ref(i)]++
		if s.ref(i) == "" {
			untagged[m] = true
		}
	}
	var candidate, ambiguous, missing, exact, conflict, unconfirmed int
	var details []string
	issues := 0
	for i, m := range s.rows {
		ref := s.ref(i)
		id, found := s.linked[ref]
		reason := "Chưa thấy trong sổ"
		n := existing[m]
		if ref != "" {
			n = unknown[m]
		}
		switch {
		case ref != "" && refs[ref] > 1:
			ambiguous++
			reason = "Mã lặp trong tệp"
		case s.special[s.lines[i]] == unconfirmedMovement:
			unconfirmed++
			reason = "Chưa xác nhận thành công, kiểm tra trạng thái tại ngân hàng"
		case found && current[id] == m:
			exact++
			continue
		case found:
			conflict++
			if other, ok := current[id]; ok {
				reason = "Cùng mã, sổ ghi " + other.day + " · " + vnd(float64(other.delta))
			} else {
				reason = "Đã xóa khỏi sổ, không tự khôi phục"
			}
		case counts[m] > 1 && (untagged[m] || n > 0) || n > 1:
			ambiguous++
			reason = fmt.Sprintf("Cần phân biệt: %d dòng tệp, %d dòng sổ", counts[m], existing[m])
		case n == 1:
			candidate++
			continue
		default:
			missing++
		}
		issues++
		if len(details) < 8 {
			details = append(details, fmt.Sprintf("- Dòng %d · %s · %s · %s", s.lines[i], m.day, vnd(float64(m.delta)), reason))
		}
	}
	var totals []string
	for _, item := range []struct {
		count int
		label string
	}{
		{exact, "khớp mã và dòng tiền"}, {conflict, "mã cần kiểm tra lại"}, {candidate, "có thể khớp"}, {missing, "chưa thấy"}, {ambiguous, "cần phân biệt"}, {unconfirmed, unconfirmedMovement}, {len(s.invalid), "chưa đọc được"},
	} {
		if item.count > 0 {
			totals = append(totals, fmt.Sprintf("%d %s", item.count, item.label))
		}
	}
	text := fmt.Sprintf("**Đối chiếu %d dòng · Không thay đổi sổ**\n\n%s.", len(s.rows)+len(s.invalid), strings.Join(totals, " · "))
	if len(details) > 0 {
		text += "\n\n" + strings.Join(details, "\n")
	}
	if issues > len(details) {
		text += fmt.Sprintf("\n… và %d dòng khác.", issues-len(details))
	}
	if len(s.invalid) > 0 {
		text += fmt.Sprintf("\n\nKiểm tra ngày, chiều thu/chi và số tiền VND ở dòng dữ liệu %v (đếm sau tiêu đề).", s.invalid[:min(8, len(s.invalid))])
	}
	text += "\n\nSo với sổ trên tất cả ví, chưa xác minh với ngân hàng. Số âm là tiền ra."
	if ambiguous > 0 {
		text += " Bạn kiểm tra lại mã giao dịch và số tiền của các dòng cần phân biệt nhé."
	}
	return text
}

func (s statement) preflight(doc string, d finance.Data) string {
	if len(s.rows) == 0 || len(s.invalid) > 0 {
		if len(s.invalid) > 0 || sheetName.MatchString(strings.TrimSpace(strings.SplitN(doc, "\n", 2)[0])) || statementHeader.MatchString(doc) {
			return s.compare(d)
		}
		return ""
	}
	for _, line := range s.lines {
		if reason := s.special[line]; reason != "" {
			return fmt.Sprintf("Chưa ghi sổ. Dòng %d có thể là %s. Chọn “Ghi mới” để bỏ qua dòng cần kiểm tra.", line, reason)
		}
	}
	if len(s.rows) > 12 {
		return "Chưa ghi sổ. Chọn “Ghi mới” để xử lý từng nhóm tối đa 12 giao dịch, không cần chia tệp."
	}
	seen := s.candidates(d, true)
	all := cashCandidates(d, false)
	used := map[string]bool{}
	prior := map[movement]string{}
	for i, m := range s.rows {
		ref := s.ref(i)
		if ref != "" {
			if _, ok := s.linked[ref]; ok {
				return "Mã giao dịch trùng với lần nhập trước. " + s.compare(d)
			}
			if used[ref] {
				return "Mã giao dịch bị trùng trong tệp. Chưa ghi sổ."
			}
			used[ref] = true
		}
		first, repeated := prior[m]
		if seen[m] > 0 || (ref == "" && all[m] > 0) || (repeated && (first == "" || ref == "")) {
			return duplicateMovement(m)
		}
		prior[m] = ref
	}
	return ""
}

// Match AI output to source data before signing. Equal amounts on the same
// day require a specific source row, never trust the order of a model reply.
func (s statement) validateCall(call *aiCall, d finance.Data) ([]string, string) {
	const invalid = "Chưa ghi sổ. Cần ngày, chiều thu chi và số tiền VND cho từng dòng, tối đa 12 giao dịch mỗi lần."
	const mismatch = "Chưa ghi sổ. Chưa ghép được từng giao dịch với đúng dòng trong bảng. Bạn kiểm tra ngày, chiều và số tiền nhé."
	var args map[string]any
	if json.Unmarshal([]byte(call.Arguments), &args) != nil {
		return nil, invalid
	}
	rows := []any{args}
	if call.Name == "record_transactions" {
		rows, _ = args["items"].([]any)
		if len(rows) < 2 || len(rows) > 12 {
			return nil, invalid
		}
	} else if call.Name != "record_transaction" {
		return nil, invalid
	}
	if len(s.rows) > 0 && len(rows) != len(s.rows) {
		return nil, mismatch
	}
	seen := map[movement]int{}
	if len(s.rows) == 0 {
		seen = s.candidates(d, true)
	}
	var refs []string
	used := map[int]bool{}
	for _, v := range rows {
		row, _ := v.(map[string]any)
		day, _ := row["date"].(string)
		amount, _ := row["amount"].(float64)
		if _, err := time.Parse(time.DateOnly, day); err != nil || amount <= 0 || amount > 9e15 || float64(int64(amount)) != amount {
			return nil, invalid
		}
		m := movement{day, int64(amount)}
		switch row["type"] {
		case "expense":
			m.delta = -m.delta
		case "income":
		default:
			return nil, invalid
		}
		number, provided := row["sourceRow"]
		delete(row, "sourceRow")
		if len(s.rows) == 0 {
			if seen[m] != 0 {
				return nil, duplicateMovement(m)
			}
			seen[m]++
			continue
		}
		idx := -1
		for i, src := range s.rows {
			if m == src && (!provided || number == float64(i+1)) {
				if idx != -1 {
					return nil, mismatch
				}
				idx = i
			}
		}
		if idx < 0 || used[idx] {
			return nil, mismatch
		}
		used[idx] = true
		if len(s.refs) > 0 {
			refs = append(refs, s.ref(idx))
		}
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, invalid
	}
	call.Arguments = string(raw)
	return refs, ""
}
func duplicateMovement(m movement) string {
	return fmt.Sprintf("Chưa ghi dòng nào. Khoản %s ngày %s có thể trùng trong tệp hoặc trong sổ. Bạn kiểm tra lại rồi chỉ gửi các dòng mới nhé.", vnd(float64(m.delta)), m.day)
}

// Only an explicit request may import a subset. Omit both sides of an
// ambiguous match, even when one is listed later in the document.
var newRowsRequest = regexp.MustCompile(`^\[tài liệu\] (cú ơi |cú |hãy )?(chỉ )?(ghi|ghi sổ|lưu|nhập|thêm) (các |những )?(dòng|khoản|giao dịch) (mới|chưa có trong sổ)( trong (tệp|file|bảng|sao kê)( này)?)?$`)

func (s statement) newRows(d finance.Data, today string) (statement, string) {
	next := statement{fields: s.fields, linked: s.linked, tagged: s.tagged}
	current := map[string]movement{}
	for _, t := range d.Transactions {
		if s.tagged[t.ID] {
			current[t.ID] = transactionMovement(t)
		}
	}
	unknown := s.candidates(d, true)
	all := cashCandidates(d, false)
	refs := map[string]int{}
	counts := map[movement]int{}
	untagged := map[movement]bool{}
	for i, m := range s.rows {
		refs[s.ref(i)]++
		counts[m]++
		if s.ref(i) == "" {
			untagged[m] = true
		}
	}
	review := slices.Clone(s.invalid)
	reasons := map[int]string{}
	for _, line := range review {
		reasons[line] = "kiểm tra ngày, số tiền, loại tiền và mã"
	}
	matched, remaining := 0, 0
	for i, m := range s.rows {
		ref := s.ref(i)
		id, known := s.linked[ref]
		line := s.lines[i]
		switch {
		case ref != "" && refs[ref] > 1:
			reasons[line] = "mã lặp trong tệp"
		case s.special[line] != "":
			reasons[line] = s.special[line]
		case known && current[id] == m:
			matched++
			continue
		case known:
			reasons[line] = "mã cũ, ngày hoặc số tiền đã đổi"
			if _, ok := current[id]; !ok {
				reasons[line] = "đã xóa khỏi sổ"
			}
		case m.day > today:
			reasons[line] = "ngày trong tương lai"
		case unknown[m] > 0, ref == "" && all[m] > 0:
			reasons[line] = "có thể trùng sổ"
		case counts[m] > 1 && untagged[m]:
			reasons[line] = "cùng ngày và số tiền, thiếu mã"
		default:
			if len(next.rows) == 12 {
				remaining++
				continue
			}
			next.rows = append(next.rows, m)
			next.lines = append(next.lines, s.lines[i])
			if len(s.refs) > 0 {
				next.refs = append(next.refs, ref)
			}
			continue
		}
		review = append(review, s.lines[i])
	}
	var parts []string
	if matched > 0 {
		parts = append(parts, fmt.Sprintf("%d dòng đã có", matched))
	}
	if len(review) > 0 {
		slices.Sort(review)
		numbers := []string{}
		groups := map[string][]string{}
		var order []string
		for _, line := range review[:min(12, len(review))] {
			reason := reasons[line]
			if groups[reason] == nil {
				order = append(order, reason)
			}
			groups[reason] = append(groups[reason], strconv.Itoa(line))
		}
		for _, reason := range order {
			numbers = append(numbers, strings.Join(groups[reason], ", ")+" ("+reason+")")
		}
		if len(review) > 12 {
			numbers = append(numbers, "…")
		}
		parts = append(parts, fmt.Sprintf("%d dòng cần kiểm tra: %s", len(review), strings.Join(numbers, "; ")))
	}
	if remaining > 0 {
		parts = append(parts, fmt.Sprintf("Còn %d dòng mới chưa ghi. Gửi lại cùng tệp và chọn “Ghi mới” để tiếp tục.", remaining))
	}
	return next, strings.Join(parts, " · ")
}
