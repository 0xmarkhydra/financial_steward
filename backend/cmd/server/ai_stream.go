package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

var errAIContextTooLong = errors.New("AI context too long")

func contextLengthError(data []byte) bool {
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	return json.Unmarshal(data, &envelope) == nil && envelope.Error.Code == "context_length_exceeded"
}

func readAIStream(body io.Reader, emit func(string) error, tools bool) (aiProposal, error) {
	invalid := errors.New("invalid AI stream")
	scanner := bufio.NewScanner(io.LimitReader(body, 2<<20))
	var message strings.Builder
	var call aiCall
	var kind string
	for scanner.Scan() {
		line, ok := strings.CutPrefix(scanner.Text(), "data:")
		if !ok {
			continue
		}
		if contextLengthError([]byte(line)) {
			return aiProposal{}, errAIContextTooLong
		}
		var chunk struct {
			Error   json.RawMessage
			Choices []struct {
				Finish string `json:"finish_reason"`
				Delta  struct {
					Content, Refusal string
					Calls            []struct {
						Index    int
						Type     string
						Function aiCall
					} `json:"tool_calls"`
				}
			}
		}
		if json.Unmarshal([]byte(line), &chunk) != nil || chunk.Error != nil || len(chunk.Choices) > 1 {
			break
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		c := chunk.Choices[0]
		d := c.Delta
		if d.Refusal != "" || len(d.Calls) > 1 {
			break
		}
		if len(d.Calls) == 1 {
			f := d.Calls[0]
			if !tools || f.Index != 0 || message.Len() != 0 || d.Content != "" {
				break
			}
			kind += f.Type
			call.Name += f.Function.Name
			call.Arguments += f.Function.Arguments
			if len(kind)+len(call.Name)+len(call.Arguments) > 65536 {
				break
			}
		}
		if d.Content != "" {
			if kind != "" || call.Name != "" || call.Arguments != "" || message.Len()+len(d.Content) > 32768 {
				break
			}
			message.WriteString(d.Content)
			if err := emit(d.Content); err != nil {
				return aiProposal{}, err
			}
		}
		switch c.Finish {
		case "":
			continue
		case "stop":
			if strings.TrimSpace(message.String()) != "" {
				return aiProposal{Message: message.String()}, nil
			}
		case "tool_calls":
			if kind == "function" && call.Name != "" && json.Valid([]byte(call.Arguments)) {
				return aiProposal{call: &call}, nil
			}
		}
		break
	}
	return aiProposal{}, invalid
}
