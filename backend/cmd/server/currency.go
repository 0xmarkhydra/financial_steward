package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"financialsteward/backend/internal/finance"
)

// A book keeps one currency. Every amount in storage and in this package is a
// whole number of its smallest unit, so 1250 means 1.250 ₫ or $12.50. The code
// writes "₫" and "VND" throughout; only the edges below know the real currency:
// what the person types and reads, what the model reads and calls, and MCP.
// A VND book passes through every edge untouched.
type bookCurrency struct {
	code, symbol string
	suffix       bool
	names        string
}

var bookCurrencies = map[string]*bookCurrency{
	"USD": {code: "USD", symbol: "$", names: `us\$|usd|\$|đô la mỹ|đô mỹ|đô la|đô|dollars?|bucks|долларов|доллара|доллар|美元`},
	"EUR": {code: "EUR", symbol: "€", names: `eur|€|euros?|ơ rô|евро|欧元`},
	"CNY": {code: "CNY", symbol: "¥", names: `cny|rmb|¥|￥|nhân dân tệ|tệ|yuan|юаней|юаня|юань|人民币|元|块`},
	"RUB": {code: "RUB", symbol: "₽", suffix: true, names: `rub|₽|rúp|rubles?|roubles?|рублей|рубля|рубль|руб\.?|卢布`},
}

const amountScale = `k|nghìn|ngàn|triệu|tr|tỷ|tỉ|thousand|million|mln|тыс\.?|млн\.?|千|万`

func (c *bookCurrency) unitPattern() *regexp.Regexp { return currencyUnits[c.code] }

var currencyUnits = func() map[string]*regexp.Regexp {
	out := map[string]*regexp.Regexp{}
	for code, c := range bookCurrencies {
		number := `[0-9]+(?:[., \x{00a0}\x{202f}][0-9]{3})*(?:[.,][0-9]+)?`
		out[code] = regexp.MustCompile(`(?i)(?:(?:` + c.names + `) ?(` + number + `)(?: ?(` + amountScale + `))?|(` + number + `)(?: ?(` + amountScale + `))? ?(?:` + c.names + `))`)
	}
	return out
}()

type bookCurrencyKey struct{}

func currencyOf(ctx context.Context) *bookCurrency {
	c, _ := ctx.Value(bookCurrencyKey{}).(*bookCurrency)
	return c
}

func (a *server) currencyFor(ctx context.Context, owner string) (*bookCurrency, error) {
	if a.db == nil {
		return nil, nil
	}
	var code string
	err := a.db.QueryRowContext(ctx, "SELECT COALESCE(data->'preferences'->>'currency','') FROM financial_states WHERE user_id=$1", owner).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return bookCurrencies[code], err
}

// inCurrency gives a handler the book currency and rewrites the text it returns.
// Numbers stay in smallest units: the app formats those itself.
func (a *server) inCurrency(next func(http.ResponseWriter, *http.Request, session)) func(http.ResponseWriter, *http.Request, session) {
	return func(w http.ResponseWriter, r *http.Request, s session) {
		c, err := a.currencyFor(r.Context(), s.user.ID)
		if err != nil {
			fail(w, 503, "Không thể đọc dữ liệu.")
			return
		}
		if c == nil {
			next(w, r, s)
			return
		}
		next(&currencyWriter{ResponseWriter: w, server: a, session: s, currency: c}, r.WithContext(context.WithValue(r.Context(), bookCurrencyKey{}, c)), s)
	}
}

type currencyWriter struct {
	http.ResponseWriter
	server   *server
	session  session
	currency *bookCurrency
}

func (w *currencyWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Each response and stream event is encoded with a single Write.
func (w *currencyWriter) Write(b []byte) (int, error) {
	value, ok := decodeNumbers(b)
	if !ok {
		return w.ResponseWriter.Write(b)
	}
	raw, err := json.Marshal(w.display(value))
	if err != nil {
		return 0, err
	}
	if _, err = w.ResponseWriter.Write(append(raw, '\n')); err != nil {
		return 0, err
	}
	return len(b), nil
}

func (w *currencyWriter) display(value any) any {
	switch v := value.(type) {
	case string:
		return w.currency.text(v)
	case []any:
		for i := range v {
			v[i] = w.display(v[i])
		}
	case map[string]any:
		signed := w.signedAction(v)
		for key, item := range v {
			// Arguments are sent back unchanged on confirmation.
			if key != "arguments" {
				v[key] = w.display(item)
			}
		}
		if signed {
			// The confirmed action must be exactly what the person saw.
			if act, ok := actionFrom(v); ok {
				v["signature"] = w.server.signAction(w.session, act)
			}
		}
	}
	return value
}

func (w *currencyWriter) signedAction(v map[string]any) bool {
	if v["arguments"] == nil || v["signature"] == nil || v["expires"] == nil {
		return false
	}
	act, ok := actionFrom(v)
	return ok && act.Signature == w.server.signAction(w.session, act)
}

func actionFrom(v map[string]any) (aiAction, bool) {
	var act aiAction
	raw, err := json.Marshal(v)
	return act, err == nil && json.Unmarshal(raw, &act) == nil
}

func decodeNumbers(b []byte) (any, bool) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var value any
	return value, dec.Decode(&value) == nil
}

func (c *bookCurrency) format(units string) string {
	units = strings.TrimLeft(units, "0")
	for len(units) < 3 {
		units = "0" + units
	}
	whole, cents := units[:len(units)-2], units[len(units)-2:]
	var out strings.Builder
	for i, digit := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteRune(digit)
	}
	if cents != "00" {
		out.WriteString("." + cents)
	}
	if c.suffix {
		return out.String() + " " + c.symbol
	}
	return c.symbol + out.String()
}

var storedAmount = regexp.MustCompile(`([0-9]+(?:\.[0-9]{3})*)(?:,[0-9]+)? ?₫`)
var wordVND = regexp.MustCompile(`\bVND\b`)

// text turns the internal "1.250 ₫" into "$12.50".
func (c *bookCurrency) text(s string) string {
	if !strings.Contains(s, "₫") && !strings.Contains(s, "VND") {
		return s
	}
	s = storedAmount.ReplaceAllStringFunc(s, func(m string) string {
		return c.format(strings.ReplaceAll(storedAmount.FindStringSubmatch(m)[1], ".", ""))
	})
	return wordVND.ReplaceAllString(strings.ReplaceAll(s, "₫", c.symbol), c.code)
}

// parseUnits reads one typed number as smallest units. One or two digits after
// the last separator are cents, three are a thousands group.
func parseUnits(number, scale string) (int64, bool) {
	number = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "").Replace(number)
	fraction := ""
	if at := strings.LastIndexAny(number, ".,"); at >= 0 {
		tail := number[at+1:]
		other := strings.ContainsAny(strings.ReplaceAll(number, number[at:at+1], ""), ".,")
		switch {
		case strings.Count(number, number[at:at+1]) == 1 && (len(tail) <= 2 || other):
			number, fraction = number[:at], tail
		case len(tail) != 3 || scale != "":
			return 0, false
		}
	}
	number = strings.NewReplacer(".", "", ",", "").Replace(number)
	if len(fraction) > 2 {
		return 0, false
	}
	n, err := strconv.ParseFloat(number+"."+fraction+"0", 64)
	if err != nil {
		return 0, false
	}
	switch strings.TrimSuffix(strings.ToLower(scale), ".") {
	case "k", "nghìn", "ngàn", "thousand", "тыс", "千":
		n *= 1e3
	case "万":
		n *= 1e4
	case "tr", "triệu", "million", "mln", "млн":
		n *= 1e6
	case "tỷ", "tỉ":
		n *= 1e9
	}
	n = math.Round(n * 100)
	return int64(n), n <= 9e15
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// typed turns amounts named in the book currency into the internal form. With
// guess it also reads plain numbers the way a person writes an expense.
func (c *bookCurrency) typed(s string, guess bool) string {
	// Real đồng must not look like the internal form.
	s = strings.NewReplacer("₫", "đ", "VND", "vnđ").Replace(s)
	var out strings.Builder
	at, named := 0, false
	bare := func(part string) string {
		if !guess {
			return part
		}
		return bareAmounts(part)
	}
	for _, m := range c.unitPattern().FindAllStringSubmatchIndex(s, -1) {
		before, _ := utf8.DecodeLastRuneInString(s[:m[0]])
		after, _ := utf8.DecodeRuneInString(s[m[1]:])
		last, _ := utf8.DecodeLastRuneInString(s[:m[1]])
		first, _ := utf8.DecodeRuneInString(s[m[0]:])
		if wordRune(first) && (wordRune(before) || before == '.' || before == ',') && !(unicode.IsDigit(first) && unicode.Is(unicode.Han, before)) ||
			wordRune(last) && wordRune(after) && !unicode.Is(unicode.Han, last) {
			continue
		}
		group := func(i int) string {
			if m[i*2] < 0 {
				return ""
			}
			return s[m[i*2]:m[i*2+1]]
		}
		n, ok := parseUnits(group(1)+group(3), group(2)+group(4))
		if !ok {
			continue
		}
		out.WriteString(bare(s[at:m[0]]) + vnd(float64(n)))
		at, named = m[1], true
	}
	if !named {
		return smallAmounts(bare(s), guess)
	}
	return out.String() + bare(s[at:])
}

var bareNumber = regexp.MustCompile(`(?i)([0-9]+(?:[.,][0-9]+)*)(?: ?(` + amountScale + `))?`)
var notMoneyAfter = regexp.MustCompile(`(?i)^(?:[/:%]|-[0-9]| ?(?:%|phần trăm|percent|procent|проц|tháng|ngày|năm|tuần|giờ|phút|kỳ|lần|người|kg|gram|g|ml|lít|km|m2|cái|chiếc|suất|ly|cốc|tô|months?|days?|years?|weeks?|hours?|people|times)(?:$|[^\p{L}\p{N}]))`)
var notMoneyBefore = regexp.MustCompile(`(?i)(?:[/:#]|[0-9]-|(?:^|[^\p{L}])(?:ngày|tháng|năm|quý|tuần|kỳ|lúc|khoản|số|thứ|mục|lần|tầng|phòng|trong|mã|dòng|đuôi|year|month|day|in|at|no|number|option|item) ?)$`)

// chat amounts below four digits need a unit in the rest of the code, so larger
// plain numbers would be read as cents unless they are converted here.
func bareAmounts(s string) string {
	var out strings.Builder
	at := 0
	for _, m := range bareNumber.FindAllStringSubmatchIndex(s, -1) {
		before, _ := utf8.DecodeLastRuneInString(s[:m[0]])
		after, _ := utf8.DecodeRuneInString(s[m[1]:])
		if wordRune(before) || before == '_' || before == '@' || wordRune(after) || notMoneyAfter.MatchString(s[m[1]:]) || notMoneyBefore.MatchString(s[:m[0]]) {
			continue
		}
		number, scale := s[m[2]:m[3]], ""
		if m[4] >= 0 {
			scale = s[m[4]:m[5]]
		}
		plain := !strings.ContainsAny(number, ".,")
		if scale == "" && plain && (len(number) < 4 || len(number) > 9 || number[0] == '0') {
			continue
		}
		n, ok := parseUnits(number, scale)
		if !ok {
			continue
		}
		out.WriteString(s[at:m[0]] + vnd(float64(n)))
		at = m[1]
	}
	return out.String() + s[at:]
}

var amountSegment = regexp.MustCompile(`(?i)[^,;\n]+`)
var endingAmount = regexp.MustCompile(`(?i)^(.*\p{L}[^0-9]* )([1-9][0-9]{0,2})((?: (?:hôm nay|hôm qua|nhé|nha|rồi|today|yesterday|сегодня|вчера))?[.! ]*)$`)

// "Ăn trưa 12" is the usual way to write a dollar expense. A number after a
// counting word, in a question, or next to another amount is left to the model.
func smallAmounts(s string, guess bool) string {
	if !guess || strings.ContainsAny(s, "?？₫") {
		return s
	}
	return amountSegment.ReplaceAllStringFunc(s, func(part string) string {
		m := endingAmount.FindStringSubmatch(part)
		if m == nil || notMoneyBefore.MatchString(m[1]) {
			return part
		}
		return m[1] + vnd(mustUnits(m[2])) + m[3]
	})
}

func mustUnits(number string) float64 { n, _ := parseUnits(number, ""); return float64(n) }

var asksAmount = regexp.MustCompile(`(?i)bao nhiêu(?: tiền)?(?:[^\p{L}]|$| (?:cho|trong|vnd|ở|để|mỗi))|số tiền|con số|số dư|how much|amount|сколько|多少`)
var onlyNumber = regexp.MustCompile(`^[1-9][0-9]{0,2}$`)

// typedReply also accepts a lone small number right after Cú asked for an amount.
func (c *bookCurrency) typedReply(s, asked string) string {
	if text := strings.TrimSpace(s); onlyNumber.MatchString(text) && asksAmount.MatchString(asked) {
		return vnd(mustUnits(text))
	}
	return c.typed(s, true)
}

// cell reads a statement amount, for example "$1,250.50" or "-12.5", as the
// whole number the statement code expects.
func (c *bookCurrency) cell(raw string) string {
	if c == nil {
		return raw
	}
	s := strings.TrimSpace(strings.ToLower(raw))
	sign := ""
	if s != "" && strings.ContainsAny(s[:1], "+-") {
		sign, s = s[:1], strings.TrimSpace(s[1:])
	}
	for _, unit := range []string{strings.ToLower(c.code), c.symbol} {
		s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, unit), unit))
	}
	if !plainAmount.MatchString(s) {
		return raw
	}
	n, ok := parseUnits(s, "")
	if !ok {
		return "?"
	}
	return sign + strconv.FormatInt(n, 10)
}

var plainAmount = regexp.MustCompile(`^[0-9][0-9., \x{00a0}\x{202f}]*$`)

// document hides amounts in the book currency from the foreign money check.
func (c *bookCurrency) document(doc string) string {
	if c == nil {
		return doc
	}
	return c.typed(doc, false)
}

var dongAmount = regexp.MustCompile(`(?i)[0-9](?: ?(?:` + amountScale + `))? ?(?:₫|vnđ|vnd|đồng|đ)(?:$|[^\p{L}\p{N}])`)

func (c *bookCurrency) wrongUnit() string {
	return "Sổ này dùng " + c.code + ". Bạn cho Cú số tiền đã tính bằng " + c.code + " nhé, Cú chưa ghi gì."
}

// Numeric fields that are not money. A new one must be added here, which
// TestEveryNumericFieldIsClassified checks against real tool output.
var plainNumber = regexp.MustCompile(`^(?:version|.*[rR]evision|round|rounds|.*Round|.*[cC]ount|count90d|months|.*Months|.*Days|day|.*Day|.*[pP]ercent|apr|.*Rate|.*Periods|shareIndex|more|dueNext|spendNext|sourceRow|page|occurrences|expires|expiresIn|id|quantity|remainingPayments|.*Month|labeledTransactions|expenseTransactions|completeMonthsWithHistory|fullMonthsAfterThisMonth|overdueGoals|undatedGoals|moreBudgets|daysLeft|previewExpires|month|minLength|maxLength|minItems|maxItems|code)$`)

func moneyField(key string, args bool) bool {
	switch key {
	case "limit":
		return !args // A budget limit in results, a page size in arguments.
	case "":
		return false
	case "gapForThreeMoreMonths":
		return true
	}
	if strings.HasSuffix(key, "Month") && key != "fullMonthsAfterThisMonth" {
		return moneyByMonth.MatchString(key)
	}
	return !plainNumber.MatchString(key)
}

// Totals named after a month are money; firstShortMonth and similar are not.
var moneyByMonth = regexp.MustCompile(`(?:ThisMonth|IncomeMonth|ExpenseMonth|PaymentsMonth|ByMonth|incomeLastMonth|topUpThroughShortMonth)$`)

func majorNumber(raw string) (string, bool) {
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return raw, false
	}
	return strconv.FormatFloat(math.Round(n)/100, 'f', -1, 64), true
}

var jsonNumbers = regexp.MustCompile(`"([^"\\]+)":(-?[0-9][0-9.eE+]*|\[-?[0-9][-0-9.,eE+]*\])`)
var rawNumber = regexp.MustCompile(`-?[0-9][0-9.eE+]*`)

// forModel converts text that may carry JSON tool results.
func (c *bookCurrency) forModel(s string, args bool) string {
	s = strings.ReplaceAll(s, "số nguyên VND", "số tiền VND")
	s = jsonNumbers.ReplaceAllStringFunc(s, func(m string) string {
		p := jsonNumbers.FindStringSubmatch(m)
		if !moneyField(p[1], args) {
			return m
		}
		return `"` + p[1] + `":` + rawNumber.ReplaceAllStringFunc(p[2], func(n string) string { n, _ = majorNumber(n); return n })
	})
	return c.text(s)
}

// outside converts a structured value for a reader that expects normal amounts.
func (c *bookCurrency) outside(value any, key string) any {
	switch v := value.(type) {
	case json.Number:
		if moneyField(key, false) {
			n, _ := majorNumber(v.String())
			return json.Number(n)
		}
	case string:
		if key != "url" && !strings.HasPrefix(v, "data:") {
			return c.forModel(v, key == "arguments")
		}
	case []any:
		for i := range v {
			v[i] = c.outside(v[i], key)
		}
	case map[string]any:
		if v["inputSchema"] != nil || v["parameters"] != nil {
			c.schema(v, "")
			return v
		}
		for k, item := range v {
			v[k] = c.outside(item, k)
		}
	}
	return value
}

// schema lets a caller send cents and names the currency in descriptions.
func (c *bookCurrency) schema(value any, key string) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			c.schema(item, key)
		}
	case map[string]any:
		if v["type"] == "integer" && moneyField(key, true) {
			v["type"], v["multipleOf"] = "number", json.Number("0.01")
			for _, limit := range []string{"minimum", "maximum", "exclusiveMinimum"} {
				if n, ok := v[limit].(json.Number); ok {
					major, _ := majorNumber(n.String())
					v[limit] = json.Number(major)
				}
			}
		}
		for k, item := range v {
			if text, ok := item.(string); ok && k == "description" {
				v[k] = c.forModel(strings.ReplaceAll(text, "Whole VND", c.code+" amount, up to 2 decimals"), true)
				continue
			}
			next := key
			if props, ok := item.(map[string]any); ok && k == "properties" {
				for name, prop := range props {
					c.schema(prop, name)
				}
				continue
			}
			c.schema(item, next)
		}
	}
}

func (c *bookCurrency) prompt() string {
	return "\nSổ này dùng " + c.code + " (" + c.symbol + "), không phải tiền Việt. Mọi số tiền trong dữ liệu, kết quả công cụ và lời người dùng đều là " + c.code + " và có thể có 2 số lẻ. " +
		"Khi gọi công cụ, điền số tiền bằng " + c.code + ", ví dụ 12.5 là " + c.format("1250") + ", không nhân 100 và không đổi sang đơn vị khác. " +
		"“k” là nghìn " + c.code + ". Số nhỏ như “ăn trưa 12” là " + c.format("1200") + ". Viết số tiền theo dạng " + c.format("125050") + "; không dùng ký hiệu hay chữ đồng Việt Nam."
}

// modelBody rewrites a whole request just before it is sent.
func (c *bookCurrency) modelBody(body []byte) ([]byte, error) {
	value, ok := decodeNumbers(body)
	payload, isMap := value.(map[string]any)
	if !ok || !isMap {
		return nil, errInvalidCurrencyBody
	}
	for _, key := range []string{"messages", "input", "tools"} {
		if payload[key] != nil {
			payload[key] = c.outside(payload[key], key)
		}
	}
	return json.Marshal(payload)
}

var errInvalidCurrencyBody = errors.New("request is not a JSON object")

// arguments turns the amounts of an outside tool call into smallest units.
func (c *bookCurrency) arguments(value any, key string) any {
	switch v := value.(type) {
	case float64:
		if moneyField(key, true) {
			return math.Round(v * 100)
		}
	case string:
		// The only price sent as text.
		if key == "vndPerUnit" {
			if whole, fraction, _ := strings.Cut(v, "."); finance.ValidOriginal("BTC", v) {
				fraction += "00"
				out := strings.TrimLeft(whole+fraction[:2], "0")
				if out == "" {
					out = "0"
				}
				if rest := strings.TrimRight(fraction[2:], "0"); rest != "" {
					out += "." + rest
				}
				return out
			}
		}
	case []any:
		for i := range v {
			v[i] = c.arguments(v[i], key)
		}
	case map[string]any:
		for k, item := range v {
			v[k] = c.arguments(item, k)
		}
	}
	return value
}

func (c *bookCurrency) call(call *aiCall) {
	if c == nil || call == nil {
		return
	}
	var args map[string]any
	if json.Unmarshal([]byte(call.Arguments), &args) != nil || args == nil {
		return
	}
	if raw, err := json.Marshal(c.arguments(args, "")); err == nil {
		call.Arguments = string(raw)
	}
}
