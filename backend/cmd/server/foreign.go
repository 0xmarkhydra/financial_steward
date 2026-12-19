package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"financialsteward/backend/internal/finance"
)

const unitCodes = finance.CurrencyCodes + "|" + finance.AssetCodes
const foreignNames = unitCodes + "|đô(?: la)?|euro|yên|tệ|won|baht|bitcoin|ethereum|đô mỹ|nhân dân tệ"

var foreignAmount = regexp.MustCompile(`(?i)(?:[$€£¥₩₹₿] *[0-9]|(?:^|[^\p{L}])(?:` + foreignNames + `) *[0-9]|[0-9] *(?:k|nghìn|ngàn|triệu|tr|tỷ|tỉ)? *(?:[$€£¥₩₹₿]|(?:` + foreignNames + `)(?:$|[^\p{L}])))`)
var foreignEntry = regexp.MustCompile("^(?:(?:tôi|mình|đã|hôm nay|hôm qua) )*(?:ghi chi|ghi thu|chi|mua|ăn sáng|ăn trưa|ăn tối|nhận lương|thanh toán) ")
var conversionOnly = regexp.MustCompile(`(?i)^(?:(?:quy đổi|định giá|tính thử) )?[0-9]+(?:[.,][0-9]+)? *(?:` + unitCodes + `) (?:bằng|là|ra|đổi được|được) bao nhiêu(?: tiền việt| đồng| vnd| ₫)?$`)
var purchaseAsset = regexp.MustCompile(`(?i)(?:^| )(?:mua|bán|đổi|đầu tư) +[0-9.,]+ *(?:` + unitCodes + `)(?:$|[ ,.;])`)
var originalUnits = regexp.MustCompile(`(?i)(?:^|[\s:])([0-9]+(?:[.,][0-9]+)?) *(` + unitCodes + `)(?:$|[ ,;.!])`)
var settlement = regexp.MustCompile(`(?:^|[ ,;])(?:ngân hàng |thẻ |tài khoản )?(?:đã )?(trừ|thực trừ|thực trả|thực nhận|ghi nợ|ghi có|trừ thực tế)(?: là|:)? ([0-9][0-9., ]*(?:k|nghìn|ngàn|tr|triệu|tỷ|tỉ|đ|₫|đồng|vnd)(?: *vnd)?)$`)
var uncertainSettlement = regexp.MustCompile(`[?？]|(?:^| )(?:không|chưa|khoảng|tầm|nếu|giả sử|dự kiến|ước tính|tỷ giá|tỉ giá|tạm giữ|phí|sẽ|định|bao nhiêu|quy đổi)(?: |$)`)

const askSettlement = "Cú chưa ghi sổ. Ngân hàng thực trừ hoặc thực nhận bao nhiêu VND? Ví dụ: “Thực trừ 650.000 ₫”."

func settlementGuard(call *aiCall, messages []aiMessage, document bool, doc string) string {
	last := len(messages) - 1
	text := spendKey(messages[last].Content)
	foreign := foreignAmount.MatchString(text)
	var args map[string]any
	if json.Unmarshal([]byte(call.Arguments), &args) != nil {
		return "Cú chưa đọc được giao dịch."
	}
	if args["originalCurrency"] != nil || args["originalAmount"] != nil {
		return askSettlement
	}
	if rows, ok := args["items"].([]any); ok {
		for _, row := range rows {
			m, _ := row.(map[string]any)
			if m["originalAmount"] != nil || m["originalCurrency"] != nil {
				return askSettlement
			}
		}
	}
	if document && (foreign || foreignAmount.MatchString(doc)) {
		return "Tệp có số tiền ngoài VND. Hãy gửi riêng bảng giao dịch đã thanh toán bằng VND. Chưa ghi sổ."
	}
	if !foreign && last >= 2 && messages[last-1].Content == askSettlement && foreignAmount.MatchString(messages[last-2].Content) {
		if _, ok := chatVND(normalizedQuestion(text), false); ok {
			prior := spendKey(messages[last-2].Content)
			if strings.ContainsAny(text, "?？") || !foreignEntry.MatchString(prior) {
				return askSettlement
			}
			if strings.Contains(prior, "ghi thu ") || strings.Contains(prior, "nhận lương ") {
				text = "thực nhận " + text
			} else {
				text = "thực trừ " + text
			}
		}
		if !settlement.MatchString(strings.TrimRight(text, ".!")) {
			return ""
		}
		text = spendKey(messages[last-2].Content) + ", " + text
		foreign = true
	}
	if !foreign {
		return ""
	}
	if purchaseAsset.MatchString(text) {
		return "Đây là giao dịch đổi tài sản. Cú chưa tính thành thu chi. Bạn muốn tính giá trị theo tỷ giá nào?"
	}
	if call.Name != "record_transaction" && call.Name != "record_card_purchase" || uncertainSettlement.MatchString(text) {
		return askSettlement
	}
	m := originalUnits.FindStringSubmatch(text)
	match := settlement.FindStringSubmatch(strings.TrimRight(text, ".!"))
	if m == nil || match == nil || len(foreignAmount.FindAllString(text, 2)) != 1 {
		return askSettlement
	}
	code, units := strings.ToUpper(m[2]), strings.Replace(m[1], ",", ".", 1)
	if !finance.ValidOriginal(code, units) {
		return askSettlement
	}
	amount, ok := chatVND(match[2], false)
	income := match[1] == "thực nhận" || match[1] == "ghi có"
	if !ok || amount <= 0 || args["amount"] != amount || (args["type"] == "income") != income {
		return askSettlement
	}
	args["originalCurrency"], args["originalAmount"] = code, units
	raw, _ := json.Marshal(args)
	call.Arguments = string(raw)
	return ""
}

func valuationTool() map[string]any {
	str := map[string]any{"type": "string"}
	return map[string]any{"name": "value_asset", "description": "Read-only. Value a positive foreign or crypto quantity using only a user-supplied VND unit price. Uppercase code, decimal strings with dot separator and no grouping. Timestamp is calculation time, not market data. Never posts or changes asset balances.", "annotations": map[string]any{"readOnlyHint": true}, "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"code": str, "quantity": str, "vndPerUnit": str}, "required": []string{"code", "quantity", "vndPerUnit"}, "additionalProperties": false}}
}

func valuation(args map[string]any, now time.Time) (map[string]any, bool) {
	code, _ := args["code"].(string)
	units, _ := args["quantity"].(string)
	price, _ := args["vndPerUnit"].(string)
	n, ok := finance.ValueVND(code, units, price)
	if !ok || len(args) != 3 {
		return map[string]any{"error": "Kiểm tra mã tiền, số lượng và giá VND mỗi đơn vị."}, false
	}
	return map[string]any{"code": code, "quantity": units, "vndPerUnit": price, "estimatedVND": n, "calculatedAt": now.In(spendZone).Format(time.RFC3339), "source": "user", "saved": false}, true
}

var assetQuote = regexp.MustCompile(`(?i)^(?:(?:quy đổi|tính thử|định giá|tính) )?([0-9]+(?:[.,][0-9]+)?) *(` + unitCodes + `)[, ]+(?:theo |với )?(?:tỷ giá|tỉ giá|giá|giá mỗi đơn vị)(?: là|:)? ([0-9][0-9., ]*(?:đ|₫|đồng|vnd|k|nghìn|tr|triệu|tỷ|tỉ))(?: bao nhiêu)?$`)

func valueQuestion(text string, now time.Time) string {
	if conversionOnly.MatchString(normalizedQuestion(text)) {
		return "Bạn muốn dùng tỷ giá nào? Ví dụ: “Tính thử 25 USD tỷ giá 26.000 ₫”. Cú chưa có báo giá trực tiếp."
	}
	m := assetQuote.FindStringSubmatch(normalizedQuestion(text))
	if m == nil {
		return ""
	}
	price, ok := chatVND(m[3], false)
	code, units := strings.ToUpper(m[2]), strings.Replace(m[1], ",", ".", 1)
	if !ok {
		return "Bạn cho Cú giá mỗi đơn vị bằng VND nhé."
	}
	return valuationReply(map[string]any{"code": code, "quantity": units, "vndPerUnit": fmt.Sprintf("%.0f", price)}, now)
}

func valuationReply(args map[string]any, now time.Time) string {
	quote, ok := valuation(args, now)
	if !ok {
		return "Bạn cho Cú số lượng, mã tiền và giá mỗi đơn vị bằng VND nhé."
	}
	units := strings.Replace(args["quantity"].(string), ".", ",", 1)
	price := strings.Replace(args["vndPerUnit"].(string), ".", ",", 1)
	return fmt.Sprintf("%s %s ≈ **%s**\n\nTỷ giá dùng để tính: %s ₫/%s · %s (giờ Việt Nam). Không ghi vào sổ.",
		units, args["code"], vnd(float64(quote["estimatedVND"].(int64))), price, args["code"], now.In(spendZone).Format("15:04 02/01/2006"))
}
