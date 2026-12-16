package main

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestAIStreamBeforeFinish(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	got := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		_, err := readAIStream(r, func(s string) error { got <- s; return nil }, true)
		done <- err
	}()
	io.WriteString(w, "data: "+`{"choices":[{"delta":{"content":"**Chào**"}}]}`+"\n\n")
	select {
	case s := <-got:
		if s != "**Chào**" {
			t.Fatal(s)
		}
	case <-time.After(time.Second):
		t.Fatal("buffered until EOF")
	}
	w.Close()
	if <-done == nil {
		t.Fatal("accepted truncated stream")
	}
}

func TestAIStreamToolArgumentsStayPrivate(t *testing.T) {
	input := `data: {"choices":[{"delta":{"tool_calls":[{"type":"function","function":{"name":"get_financial_summary","arguments":"{"}}]}}]}
data: {"choices":[{"delta":{"tool_calls":[{"function":{"arguments":"}"}}]},"finish_reason":"tool_calls"}]}
`
	got, err := readAIStream(strings.NewReader(input), func(string) error { t.Fatal("leaked tool data"); return nil }, true)
	if err != nil || got.call == nil || got.call.Arguments != "{}" {
		t.Fatal(got, err)
	}
}
