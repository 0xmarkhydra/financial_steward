package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"financialsteward/backend/internal/finance"
	"golang.org/x/text/unicode/norm"
)

var aliasCommand = regexp.MustCompile(`(?i)^(?:nhớ (.+?) thuộc (.+)|quên phân loại (.+))$`)
var reservedAlias = regexp.MustCompile(`^(thu|chi|nợ|vay|trả|hoàn|chuyển|lương|khác)( |$)`)

func aliasCall(text string) *aiCall {
	m := aliasCommand.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil || strings.ContainsAny(text, "?？") {
		return nil
	}
	a := map[string]any{"expenseAlias": m[1], "expenseGroup": m[2]}
	if m[3] != "" {
		a = map[string]any{"expenseAlias": m[3], "forgetAlias": true}
	}
	raw, _ := json.Marshal(a)
	return &aiCall{Name: "update_financial_preferences", Arguments: string(raw)}
}

func changeAlias(d *finance.Data, args map[string]any) (any, error) {
	name, _ := args["expenseAlias"].(string)
	group, _ := args["expenseGroup"].(string)
	key := spendKey(name)
	forget := args["forgetAlias"] == true
	if len(args) != 4 || args["requestKey"] == nil || args["confirmed"] != true || key == "" || forget != (group == "") {
		return nil, fmt.Errorf("alias: Hãy xác nhận một quy tắc mỗi lần, ví dụ: Nhớ Gong Cha thuộc Trà sữa.")
	}
	rules := slices.Clone(d.Preferences.ExpenseAliases)
	i := slices.IndexFunc(rules, func(r finance.ExpenseAlias) bool { return spendKey(r.Name) == key })
	rule := finance.ExpenseAlias{Name: name, Group: group}
	if forget {
		if i < 0 {
			return nil, fmt.Errorf("alias: Chưa có quy tắc này. Bạn muốn bỏ tên nào?")
		}
		rule = rules[i]
		rules = slices.Delete(rules, i, i+1)
	} else {
		parent := false
		for _, p := range spendParents {
			if p == key {
				parent = true
				break
			}
		}
		if reservedAlias.MatchString(key) || categoryKey(key) != key || spendParents[key] != "" || parent {
			return nil, fmt.Errorf("alias: Hãy chọn tên riêng, không dùng tên nhóm có sẵn.")
		}
		if i < 0 {
			rules = append(rules, rule)
		} else {
			rules[i] = rule
		}
	}
	next := *d
	next.Preferences.ExpenseAliases = rules
	if !norm.NFC.IsNormalString(name+group) || next.Validate() != nil {
		return nil, fmt.Errorf("alias: Kiểm tra tên và nhóm, tối đa 50 quy tắc. Ví dụ: Nhớ Gong Cha thuộc Trà sữa.")
	}
	for _, r := range rules {
		path := spendPath(r.Group)
		for _, v := range rules {
			if slices.Contains(path, spendKey(v.Name)) {
				return nil, fmt.Errorf("alias: Tên riêng không thể dùng làm nhóm. Bạn chọn nhóm nào khác?")
			}
		}
	}
	d.Preferences = next.Preferences
	return rule, nil
}

func aliasSummary(args map[string]any) string {
	if args["forgetAlias"] == true {
		return fmt.Sprintf("Bỏ quy tắc cho %s · Giữ nguyên giao dịch cũ", args["expenseAlias"])
	}
	return fmt.Sprintf("%s thuộc %s · Chỉ áp dụng cho khoản chi mới", args["expenseAlias"], args["expenseGroup"])
}
