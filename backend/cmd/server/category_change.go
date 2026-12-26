package main

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"financialsteward/backend/internal/finance"
)

type categoryEntry struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Path     []string `json:"path"`
	Archived bool     `json:"archived,omitempty"`
}

// Reporting ancestors group the tree; only exact, stored labels are editable.
func categoryCatalog(d finance.Data) []categoryEntry {
	rows := map[string]categoryEntry{}
	add := func(kind, name string, archived bool) {
		key := kind + ":" + budgetKey(name)
		path := strings.Split(name, ">")
		for i := range path {
			path[i] = strings.TrimSpace(path[i])
		}
		if kind == "expense" && len(path) == 1 {
			path = spendPath(name)
			for i := 0; i < len(path)-1; i++ {
				runes := []rune(path[i])
				path[i] = strings.ToUpper(string(runes[0])) + string(runes[1:])
			}
			path[len(path)-1] = name
		}
		rows[key] = categoryEntry{name, kind, path, archived}
	}
	seen := map[string]bool{}
	for _, t := range d.Transactions {
		if t.RefundOf != "" || seen[t.Type+":"+t.Category] {
			continue
		}
		seen[t.Type+":"+t.Category] = true
		add(t.Type, t.Category, false)
	}
	for _, v := range d.Budgets {
		add("expense", v.Category, false)
	}
	for _, v := range d.PeriodBudgets {
		add("expense", v.Category, false)
	}
	for _, c := range d.Preferences.Categories {
		if c.MergedInto != "" {
			delete(rows, c.Kind+":"+budgetKey(c.Name))
			continue
		}
		add(c.Kind, c.Name, c.Archived)
	}
	result := make([]categoryEntry, 0, len(rows))
	for _, row := range rows {
		result = append(result, row)
	}
	slices.SortFunc(result, func(a, b categoryEntry) int { return cmp.Compare(a.Kind+":"+a.Name, b.Kind+":"+b.Name) })
	return result
}

func chatCategories(rows []categoryEntry, text string) []categoryEntry {
	words := func(s string) string {
		return strings.Join(strings.FieldsFunc(searchText(s), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsNumber(r)
		}), " ")
	}
	query := " " + words(text) + " "
	out := rows[:0]
	for _, c := range rows {
		if c.Archived || secretChat.MatchString(c.Name) {
			continue
		}
		if len(rows) > 40 {
			leaf := words(c.Path[len(c.Path)-1])
			if leaf == "" || !strings.Contains(query, " "+leaf+" ") {
				continue
			}
		}
		out = append(out, c)
		if len(out) > 40 {
			return nil
		}
	}
	return out
}

// Resolve a bare leaf only within its own income/expense tree.
func resolveChatCategory(rows []categoryEntry, args map[string]any, kind string) string {
	label, _ := args["category"].(string)
	if label == "" {
		return ""
	}
	parts := strings.Split(label, ">")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	key := searchText(strings.Join(parts, " > "))
	var options []string
	for _, c := range rows {
		if c.Kind != kind || secretChat.MatchString(c.Name) {
			continue
		}
		if searchText(c.Name) == key && (len(parts) > 1 || c.Archived) {
			if c.Archived {
				return "Hạng mục này đã lưu trữ. Bạn muốn dùng hạng mục nào khác?"
			}
			args["category"] = c.Name
			return ""
		}
		if !c.Archived && searchText(c.Path[len(c.Path)-1]) == key && !slices.Contains(options, c.Name) {
			options = append(options, c.Name)
		}
	}
	if len(options) == 0 {
		if standard := standardNames[kind+":"+key]; standard != "" {
			args["category"] = standard
			return ""
		}
		// Older clients sent a concrete item, not its standard parent.
		if kind == "expense" && len(parts) == 1 {
			for parent := spendParents[categoryKey(label)]; parent != ""; parent = spendParents[parent] {
				if standard := standardNames["expense:"+searchText(parent)]; standard != "" {
					args["category"] = standard
					return ""
				}
			}
		}
		return "Mình chưa tìm thấy hạng mục phù hợp trong sổ. Bạn muốn xếp khoản này vào mục nào?"
	}
	if len(options) == 1 {
		args["category"] = options[0]
	}
	if len(options) > 1 {
		return "Có nhiều danh mục “" + label + "”. Bạn chọn nhóm nào?\n• " + strings.Join(options[:min(5, len(options))], "\n• ")
	}
	return ""
}

func categoryKind(t finance.Transaction) string {
	if t.RefundOf != "" {
		return "expense"
	}
	return t.Type
}

func checkArchived(before, after finance.Data) error {
	archived := map[string]bool{}
	for _, c := range after.Preferences.Categories {
		if c.Archived {
			archived[c.Kind+":"+budgetKey(c.Name)] = true
		}
	}
	if len(archived) == 0 {
		return nil
	}
	old := map[string]string{}
	for _, t := range before.Transactions {
		old[t.ID] = categoryKind(t) + ":" + t.Category
	}
	for _, t := range after.Transactions {
		if t.RefundOf != "" || old[t.ID] == t.Type+":"+t.Category {
			continue
		}
		if archived[t.Type+":"+budgetKey(t.Category)] {
			return fmt.Errorf("Danh mục “%s” đã lưu trữ. Hãy chọn nhóm khác hoặc khôi phục trước.", t.Category)
		}
	}
	return nil
}

type categoryQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func checkCategoryRules(ctx context.Context, q categoryQuery, owner string, args map[string]any) error {
	if args["kind"] != "expense" || args["toCategory"] == nil {
		return nil
	}
	rows, err := q.QueryContext(ctx, "SELECT group_key FROM spend_rules WHERE user_id=$1", owner)
	if err != nil {
		return err
	}
	defer rows.Close()
	source := budgetKey(args["fromCategory"].(string))
	for rows.Next() {
		var label string
		if err := rows.Scan(&label); err != nil {
			return err
		}
		if budgetKey(label) == source || args["operation"] == "rename_branch" && strings.HasPrefix(budgetKey(label), source+" > ") {
			return fmt.Errorf("Hãy tắt nhắc chi tiêu riêng cho %s trước khi đổi danh mục.", label)
		}
	}
	return rows.Err()
}

// Only exact category labels change. Child transactions and unrelated income
// are not inferred from a matching word or a reporting ancestor.
func changeCategory(d *finance.Data, args map[string]any, id string) (string, error) {
	op, _ := args["operation"].(string)
	kind, _ := args["kind"].(string)
	from, _ := args["fromCategory"].(string)
	to, _ := args["toCategory"].(string)
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if standard := standardNames[kind+":"+searchText(from)]; standard != "" && searchText(standard) == searchText(from) && op != "restore" && op != "rename_branch" {
		return "", fmt.Errorf("Đây là hạng mục mặc định. Bạn có thể tạo thêm mục con.")
	}
	move := op == "rename" || op == "merge"
	src, ok := spendFilterKey(from)
	dst, valid := spendFilterKey(to)
	if op == "rename_branch" {
		if !ok || !valid || src == dst || strings.HasPrefix(dst, src+" > ") || strings.HasPrefix(src, dst+" > ") {
			return "", fmt.Errorf("Chọn hai đường dẫn riêng biệt.")
		}
		// Only explicit path components are descendants. Never move inferred reporting parents.
		next := *d
		n := 0
		depth := strings.Count(from, ">") + 1
		for _, row := range categoryCatalog(*d) {
			if row.Kind != kind {
				continue
			}
			parts := strings.Split(row.Name, ">")
			if len(parts) < depth || budgetKey(strings.Join(parts[:depth], ">")) != src {
				continue
			}
			target := to
			for _, part := range parts[depth:] {
				target += " > " + strings.TrimSpace(part)
			}
			_, err := changeCategory(&next, map[string]any{"operation": "rename", "kind": kind, "fromCategory": row.Name, "toCategory": target}, fmt.Sprintf("%s-%d", id, n))
			if err != nil {
				return "", err
			}
			n++
		}
		if n == 0 {
			return "", fmt.Errorf("Không tìm thấy nhánh đã lưu.")
		}
		*d = next
		return fmt.Sprintf("Đổi cả nhánh “%s” thành “%s” · %d hạng mục. Cập nhật cả giao dịch, hoàn tiền, ngân sách và quy tắc liên quan. Giữ nguyên tiền và ngày.", from, to, n), nil
	}
	if !ok || len(from) > 100 || move != (to != "") || move && (!valid || len(to) > 100 || src == dst) {
		return "", fmt.Errorf("Cần tên danh mục chính xác. Khi đổi hoặc gộp, hãy nêu hai tên khác nhau.")
	}
	if kind == "expense" && (src == "phí chuyển tiền" || dst == "phí chuyển tiền") {
		return "", fmt.Errorf("Phí chuyển tiền là nhóm tự động, không thể đổi.")
	}
	next := *d
	cats := slices.Clone(d.Preferences.Categories)
	find := func(key string) int {
		return slices.IndexFunc(cats, func(c finance.Category) bool { return c.Kind == kind && budgetKey(c.Name) == key })
	}
	i, j := find(src), find(dst)
	if i >= 0 && cats[i].MergedInto != "" {
		return "", fmt.Errorf("Nhóm này đã gộp, hãy chọn nhóm đích.")
	}
	if (op == "restore") != (i >= 0 && cats[i].Archived) {
		return "", fmt.Errorf("Kiểm tra trạng thái lưu trữ của danh mục.")
	}
	if j >= 0 && cats[j].Archived {
		return "", fmt.Errorf("Nhóm đích đang lưu trữ. Hãy chọn nhóm đang dùng.")
	}
	found := i >= 0
	exists := j >= 0
	count, refunds, limits, rules := 0, 0, 0, 0
	if move {
		next.Transactions = slices.Clone(d.Transactions)
	}
	for _, t := range d.Transactions {
		if categoryKind(t) != kind {
			continue
		}
		key := budgetKey(t.Category)
		if move && key == dst {
			exists = true
			to = t.Category
		}
		if key != src {
			continue
		}
		found = true
		if t.RefundOf != "" {
			refunds++
		} else {
			count++
		}
	}
	if kind == "expense" {
		next.Budgets = slices.Clone(d.Budgets)
		for n, v := range d.Budgets {
			key := budgetKey(v.Category)
			if move && key == dst {
				exists = true
			}
			if key == src {
				found = true
				if move {
					next.Budgets[n].Category = to
					limits++
				}
			}
		}
		next.PeriodBudgets = slices.Clone(d.PeriodBudgets)
		for n, v := range d.PeriodBudgets {
			key := budgetKey(v.Category)
			if move && key == dst {
				exists = true
			}
			if key == src {
				found = true
				if move {
					next.PeriodBudgets[n].Category = to
					limits++
				}
			}
		}
		if duplicateBudget(d.Budgets, next.Budgets) || duplicatePeriodBudget(next.PeriodBudgets) {
			return "", fmt.Errorf("Hai nhóm đều có ngân sách. Hãy chọn hạn mức cần giữ trước khi gộp.")
		}
		next.Preferences.ExpenseAliases = slices.Clone(d.Preferences.ExpenseAliases)
		for n, v := range d.Preferences.ExpenseAliases {
			if budgetKey(v.Group) == src || budgetKey(v.Group+" > "+v.Name) == src {
				if op == "create" || op == "restore" {
					continue
				}
				if move && budgetKey(v.Group) == src {
					next.Preferences.ExpenseAliases[n].Group = to
					rules++
				} else {
					return "", fmt.Errorf("Hãy bỏ quy tắc cho %s trước khi đổi nhóm.", v.Name)
				}
			}
		}
	}
	if op == "create" && found {
		return "", fmt.Errorf("Danh mục “%s” đã có. Cú chưa tạo thêm.", from)
	}
	if !found && op != "create" {
		return "", fmt.Errorf("Chưa tìm thấy danh mục chính xác “%s”. Hãy dùng đủ đường dẫn nếu là nhóm con.", from)
	}
	if move && exists != (op == "merge") {
		if exists {
			return "", fmt.Errorf("Nhóm đích đã tồn tại. Bạn muốn gộp hai nhóm không?")
		}
		return "", fmt.Errorf("Nhóm đích chưa có. Bạn muốn đổi tên thay vì gộp không?")
	}
	if i < 0 {
		i = len(cats)
		cats = append(cats, finance.Category{ID: id, Kind: kind, Name: from})
	}
	title := map[string]string{"create": "Tạo", "rename": "Đổi tên", "merge": "Gộp", "archive": "Lưu trữ", "restore": "Khôi phục"}[op] + " danh mục " + map[string]string{"income": "thu", "expense": "chi"}[kind] + " “" + from + "”"
	if move {
		if op == "merge" {
			if j < 0 {
				j = len(cats)
				cats = append(cats, finance.Category{ID: id + "-target", Kind: kind, Name: to})
			}
			cats[i].Archived, cats[i].MergedInto = true, cats[j].ID
			for k, c := range cats {
				if c.MergedInto == cats[i].ID {
					cats[k].MergedInto = cats[j].ID
				}
			}
			title += " vào "
		} else {
			cats[i].Name = to
			title += " thành "
		}
		title += "“" + to + "”"
		for n, t := range next.Transactions {
			if categoryKind(t) == kind && budgetKey(t.Category) == src {
				next.Transactions[n].Category = to
			}
		}
		title += fmt.Sprintf("\n%d giao dịch · %d khoản hoàn · %d ngân sách · %d quy tắc\nChỉ đổi nhóm khớp chính xác. Giữ nguyên số tiền và ngày.", count, refunds, limits, rules)
	} else if op == "create" {
		title += "\nKhông tạo giao dịch hay thay đổi số dư."
	} else {
		cats[i].Archived = op == "archive"
		title += fmt.Sprintf("\nGiữ nguyên %d giao dịch và %d khoản hoàn. ", count, refunds)
		if cats[i].Archived {
			title += "Ngừng ghi mới vào nhóm này."
		} else {
			title += "Có thể ghi mới vào nhóm này."
		}
	}
	next.Preferences.Categories = cats
	if next.Validate() != nil {
		return "", fmt.Errorf("Danh mục mới xung đột với dữ liệu hiện có. Chưa thay đổi sổ.")
	}
	*d = next
	return title, nil
}
