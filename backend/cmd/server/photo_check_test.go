package main

import (
	"strings"
	"testing"
)

func TestPhotoImportProblem(t *testing.T) {
	for _, tc := range []struct {
		text, items string
		block       bool
	}{
		{"thì lưu lại ngày 20 đi", `{"date":"2026-12-21","amount":164000}`, true},
		{"lưu ngày 20/12/2026", `{"date":"2026-11-20","amount":164000}`, true},
		{"lưu ngày 20", `{"date":"2026-12-20","amount":164000}`, false},
		{"lưu ngày 20", `{"items":[{"date":"2026-12-20","amount":164000},{"date":"2026-12-21","amount":15000}]}`, true},
		{"lưu đi", `{"items":[{"date":"2026-12-20","amount":179000},{"date":"2026-12-20","amount":15000},{"date":"2026-12-20","amount":164000}]}`, true},
		{"lưu đi", `{"items":[{"date":"2026-12-20","amount":15000},{"date":"2026-12-20","amount":164000}]}`, false},
	} {
		call := aiCall{Name: "record_transaction", Arguments: tc.items}
		if strings.Contains(tc.items, "items") {
			call.Name = "record_transactions"
		}
		if msg := photoImportProblem("[Ảnh] "+tc.text, &call); (msg != "") != tc.block {
			t.Errorf("%s %s: %q", tc.text, tc.items, msg)
		}
	}
}

func TestPhotoDateAnswer(t *testing.T) {
	turns := []aiMessage{{"user", "[Ảnh] lưu đi"}, {"assistant", "Chưa ghi sổ. Ngày nào?"}, {"user", "[Ảnh] 20/12"}}
	if photoDateAnswer(turns) != "ngày 20/12" {
		t.Fatal("lost pending save")
	}
	turns[0].Content = "[Ảnh] phân tích"
	if photoDateAnswer(turns) != "" {
		t.Fatal("analysis is not consent")
	}
}
