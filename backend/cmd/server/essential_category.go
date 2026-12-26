package main

import "financialsteward/backend/internal/finance"

// Keys use the canonical names from spendPath. The most specific known name wins,
// so coffee under dining stays flexible while groceries count as living costs.
var essentialNames = map[string]bool{
	"ăn uống": true, "ăn ngoài": false, "ăn tiệm": false, "ăn vặt": false, "đồ uống": false, "cà phê": false,
	"dịch vụ sinh hoạt": true, "truyền hình": false,
	"đi lại": true, "taxi": false, "taxi/thuê xe": false,
	"nhà ở": true, "mua sắm đồ đạc": false, "sửa chữa nhà cửa": false,
	"sức khỏe": true, "thể thao": false,
	"học phí": true, "sách vở": true, "sữa": true,
}

// Avoid holding living costs again after an unlabelled purchase already paid them.
// This never writes a label. An explicit label always wins. Card purchases have not
// reduced cash yet, so releasing the living reserve for them would overstate it.
func assumedEssential(t finance.Transaction) bool {
	if t.Need != "" || t.CardID != "" {
		return false
	}
	essential, _ := categoryNeed(t.Category)
	return essential
}

func categoryNeed(category string) (essential, known bool) {
	path := spendPath(category)
	for i := len(path) - 1; i >= 0; i-- {
		if essential, known := essentialNames[path[i]]; known {
			return essential, true
		}
	}
	return false, false
}
