package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestAstraFallback(t *testing.T) {
	for _, status := range []int{402, 429, 502, 200, 400} {
		count := 0
		a := server{aiEndpoint: "https://9router.codelocal.cloud/v1/chat/completions", aiModel: "cx/gpt-test", aiKey: "old", astraKey: "new"}
		a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
			count++
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if count == 1 {
				if r.URL.String() != astraEndpoint || r.Header.Get("Authorization") != "Bearer new" || payload["model"] != "gpt-6.3-astra" || payload["tools"] == nil || payload["stream"] != true {
					t.Fatal("invalid Astra request")
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n"))}, nil
			}
			if r.URL.String() != a.aiEndpoint || r.Header.Get("Authorization") != "Bearer old" || payload["model"] != a.aiModel {
				t.Fatal("invalid fallback")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("data: {\"choices\":[{\"delta\":{\"content\":\"OK\"},\"finish_reason\":\"stop\"}]}\n"))}, nil
		})}
		ctx := context.WithValue(context.Background(), astraConsentKey{}, true)
		reply, err := a.converse(ctx, []aiMessage{{"user", "hello"}}, func(string) error { return nil }, "", nil, "", "agent")
		if status == 402 || status == 429 || status == 502 {
			if err != nil || reply.Message != "OK" || count != 2 {
				t.Fatal(status, count, err)
			}
		} else if count != 1 || err == nil {
			t.Fatal("unsafe replay", status, count)
		}
	}
}

func TestAstraLive(t *testing.T) {
	key := os.Getenv("CU_ASTRA_TEST_KEY")
	if mode := os.Getenv("STEWARD_LIVE_AI"); key == "" || (mode != "astra" && mode != "1") {
		t.Skip("requires explicit live mode and isolated key")
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	emit := func(string) error { return nil }
	t.Run("tool", func(t *testing.T) {
		p, e := aiConversation(context.Background(), client, astraEndpoint, key, "gpt-6.3-astra", []aiMessage{{"user", "Chi 35k ăn trưa"}}, emit, "", nil, "", "agent")
		if e != nil || p.call == nil || p.call.Name != "record_transaction" {
			t.Fatal(e, p.Message)
		}
		var args map[string]any
		if json.Unmarshal([]byte(p.call.Arguments), &args) != nil || args["amount"] != float64(35000) || args["type"] != "expense" {
			t.Fatal(p.call.Arguments)
		}
	})
	t.Run("image", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(0, 0, 128, 128))
		for y := 0; y < 128; y++ {
			for x := 0; x < 128; x++ {
				img.Set(x, y, color.RGBA{0, 0, 255, 255})
			}
		}
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		p, e := aiConversation(context.Background(), client, astraEndpoint, key, "gpt-6.3-astra", []aiMessage{{"user", "[Ảnh] What color is this? Reply in English."}}, emit, "", [][]byte{b.Bytes()}, "", "document", "Image")
		if e != nil || !strings.Contains(strings.ToLower(p.Message), "blue") {
			t.Fatal(e, p.Message)
		}
	})
}
