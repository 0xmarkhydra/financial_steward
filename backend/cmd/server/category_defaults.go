package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"regexp"
	"strings"
)

// Shared by the picker, chat and MCP. Debt entries are operations, not cash categories.
type categoryGroup struct {
	Kind  string   `json:"kind"`
	Name  string   `json:"name"`
	Items []string `json:"items"`
}

var defaultGroups = []categoryGroup{
	{"expense", "Ăn uống", []string{"Cafe", "Ăn tiệm", "Đi chợ/siêu thị", "Ăn sáng", "Ăn trưa", "Ăn tối"}},
	{"expense", "Dịch vụ sinh hoạt", []string{"Internet", "Nước", "Điện", "Điện thoại di động", "Gas", "Thuê người giúp việc", "Truyền hình", "Điện thoại cố định"}},
	{"expense", "Đi lại", []string{"Xăng xe", "Bảo hiểm xe", "Gửi xe", "Rửa xe", "Sửa chữa, bảo dưỡng", "Taxi/thuê xe"}},
	{"expense", "Trang phục", []string{"Quần áo", "Giày dép", "Phụ kiện khác"}},
	{"expense", "Hưởng thụ", []string{"Vui chơi giải trí", "Du lịch", "Làm đẹp", "Mỹ phẩm", "Phim ảnh ca nhạc"}},
	{"expense", "Con cái", []string{"Học phí", "Sách vở", "Sữa", "Tiền tiêu vặt", "Đồ chơi"}},
	{"expense", "Hiếu hỉ", []string{"Biếu tặng", "Cưới xin", "Ma chay", "Thăm hỏi"}},
	{"expense", "Ngân hàng", []string{"Phí chuyển khoản", "Thanh toán trả góp"}},
	{"expense", "Nhà cửa", []string{"Mua sắm đồ đạc", "Sửa chữa nhà cửa", "Thuê nhà"}},
	{"expense", "Phát triển bản thân", []string{"Giao lưu, quan hệ", "Học hành"}},
	{"expense", "Sức khỏe", []string{"Khám chữa bệnh", "Thuốc men", "Thể thao"}},
	{"expense", "Tiền ra", nil},
	{"income", "Lương", nil}, {"income", "Lãi tiết kiệm", nil}, {"income", "Thưởng", nil}, {"income", "Tiền lãi", nil}, {"income", "Tiền vào", nil}, {"income", "Được cho/tặng", nil}, {"income", "Khác", nil},
	{"debt", "Cho vay", nil}, {"debt", "Đi vay", nil}, {"debt", "Thu nợ", nil}, {"debt", "Trả nợ", nil},
}

var defaultGroupJSON = func() string {
	raw, _ := json.Marshal(defaultGroups)
	return string(raw)
}()

func personalCategories(d finance.Data) []categoryEntry {
	d.Transactions = nil
	return categoryCatalog(d)
}

// Index canonical names once, not once for each transaction or imported row.
var standardNames = func() map[string]string {
	names := map[string]string{}
	for _, g := range defaultGroups {
		if g.Kind == "debt" {
			continue
		}
		prefix := g.Kind + ":"
		names[prefix+searchText(g.Name)] = g.Name
		for _, item := range g.Items {
			full := g.Name + " > " + item
			names[prefix+searchText(full)] = full
			for _, label := range append(strings.Split(item, "/"), item) {
				names[prefix+searchText(label)] = full
				names[prefix+searchText(g.Name+" > "+label)] = full
			}
		}
	}
	// Keep old spellings readable without adding extra choices to the picker.
	for old, name := range map[string]string{
		"Đồ uống": "Ăn uống", "Ăn uống > Đồ uống": "Ăn uống", "Cà phê": "Ăn uống > Cafe",
		"Giao lưu và quan hệ":   "Phát triển bản thân > Giao lưu, quan hệ",
		"Sửa chữa và bảo dưỡng": "Đi lại > Sửa chữa, bảo dưỡng",
	} {
		names["expense:"+searchText(old)] = name
		if group, _, ok := strings.Cut(name, " > "); ok {
			names["expense:"+searchText(group+" > "+old)] = name
		}
	}
	return names
}()

func chatCatalog(d finance.Data) []categoryEntry {
	rows := personalCategories(d)
	for _, rule := range d.Preferences.ExpenseAliases {
		name := rule.Group + " > " + rule.Name
		rows = append(rows, categoryEntry{Name: name, Kind: "expense", Path: strings.Split(name, " > ")})
	}
	return rows
}

// A catalogue question is about available choices, not recent ledger labels.
var catalogQuestion = regexp.MustCompile(`^(?:tom lai la |cu oi,? )?(?:(?:cho (?:toi|minh) )?(?:xem|liet ke) |danh sach )?(?:(?:tat ca|toan bo|cac) )?(?:cu |app |ung dung )?(?:co (?:nhung )?)?(?:danh|hang) muc(?: thu chi)?(?: (?:cua )?(?:cu|app|ung dung|toi|minh))?(?: (?:hien )?co)?(?: (?:nhung )?(?:cai )?(?:gi|nao))?$`)

func catalogReply(d finance.Data) string {
	lines := []string{"**Danh mục chi**"}
	var income, debt []string
	for _, g := range defaultGroups {
		switch g.Kind {
		case "expense":
			line := "- **" + g.Name + "**"
			if len(g.Items) > 0 {
				line += ": " + strings.Join(g.Items, ", ")
			}
			lines = append(lines, line)
		case "income":
			income = append(income, g.Name)
		case "debt":
			debt = append(debt, g.Name)
		}
	}
	lines = append(lines, "", "**Danh mục thu:** "+strings.Join(income, ", "), "", "**Nghiệp vụ nợ:** "+strings.Join(debt, ", ")+". Tiền gốc không tính vào thu chi.")
	seen := map[string]bool{}
	size := 0
	for _, c := range chatCatalog(d) {
		key := c.Kind + ":" + searchText(c.Name)
		if c.Archived || secretChat.MatchString(c.Name) || seen[key] || strings.EqualFold(standardNames[key], c.Name) {
			continue
		}
		seen[key] = true
		if size == 0 {
			lines = append(lines, "", "**Danh mục riêng**")
		}
		kind := "Chi"
		if c.Kind == "income" {
			kind = "Thu"
		}
		line := "- " + kind + " · " + strings.ReplaceAll(c.Name, ">", "›")
		size += len([]rune(line)) + 1
		if size > 3500 {
			lines = append(lines, "Còn các mục khác trong Cài đặt › Danh mục thu chi.")
			break
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
