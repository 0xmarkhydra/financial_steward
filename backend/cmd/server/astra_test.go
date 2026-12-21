package main

import (
	"context"
	"net/http"
	"os"
	"testing"
)

func TestAstra(t *testing.T) {
	if _, err := astraExpense(`{"type":"expense","amount":35000,"category":"Ăn uống"}`, 3500); err == nil {
		t.Fatal("wrong amount")
	}
	if key := os.Getenv("CU_ASTRA_TEST_KEY"); key != "" {
		p, e := aiConversation(context.Background(), http.DefaultClient, astraEndpoint, key, "gpt-6.3-astra", []aiMessage{{"user", "Chi 35k ăn trưa"}}, nil, "", nil, "", "agent")
		if e != nil || p.call == nil || p.call.Name != "record_transaction" {
			t.Fatalf("%v %v", p, e)
		}
		t.Log(p.call.Arguments)
		p, e = aiConversation(context.Background(), http.DefaultClient, astraEndpoint, key, "gpt-6.3-astra", []aiMessage{{"user", "Quỹ dự phòng là gì?"}}, nil, "", nil, "", "agent")
		if e != nil || p.Message == "" {
			t.Fatal(e)
		}
	}
}
