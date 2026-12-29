// Package openrouter adapts the OpenRouter API to agent.Model, over plain HTTP.
package openrouter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/message"
)

// DefaultURL is OpenRouter's Chat Completions endpoint.
const DefaultURL = "https://openrouter.ai/api/v1/chat/completions"

// maxErrorBody bounds what is read from a failed response.
const maxErrorBody = 64 << 10

type Client struct {
	url, key string
}

var _ agent.Model = (*Client)(nil)

func New(url, key string) *Client { return &Client{url: url, key: key} }

// Stream implements agent.Model.
func (c *Client) Stream(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Completion, error) {
	res, err := c.post(ctx, req)
	if err != nil {
		return agent.Completion{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return agent.Completion{}, readError(res)
	}
	return readStream(res.Body, emit)
}

func (c *Client) post(ctx context.Context, req agent.Request) (*http.Response, error) {
	wire, err := toWireRequest(req)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(wire)
	if err != nil {
		return nil, err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Authorization", "Bearer "+c.key)
	hr.Header.Set("Content-Type", "application/json")
	// No client timeout: an answer may stream for minutes. ctx is the limit.
	return http.DefaultClient.Do(hr)
}

func readStream(r io.Reader, emit func(agent.Event)) (agent.Completion, error) {
	var (
		text   strings.Builder
		finish string
		usage  agent.Usage
	)
	for data, err := range sseData(r) {
		if err != nil {
			return agent.Completion{}, fmt.Errorf("openrouter: read stream: %w", err)
		}
		if data == "[DONE]" {
			return agent.Completion{
				Message: message.NewText(message.Assistant, text.String()),
				Finish:  toFinish(finish),
				Usage:   usage,
			}, nil
		}
		var chunk wireChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return agent.Completion{}, fmt.Errorf("openrouter: decode chunk: %w", err)
		}
		// The 200 status is long gone: a late failure arrives as a chunk.
		if chunk.Error != nil {
			return agent.Completion{}, toError(http.StatusOK, *chunk.Error)
		}
		if chunk.Usage != nil {
			usage = toUsage(*chunk.Usage)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		if choice.FinishReason != "" {
			finish = choice.FinishReason
		}
		if choice.Delta.Content != "" {
			text.WriteString(choice.Delta.Content)
			emit(agent.TextDelta{Text: choice.Delta.Content})
		}
	}
	// The connection closed cleanly but the end marker never came.
	return agent.Completion{}, fmt.Errorf("openrouter: stream ended early: %w", io.ErrUnexpectedEOF)
}

func readError(res *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(res.Body, maxErrorBody))
	var body struct {
		Error *wireError `json:"error"`
	}
	if json.Unmarshal(raw, &body) != nil || body.Error == nil {
		// Not OpenRouter's format: a proxy page, for example.
		return toError(res.StatusCode, wireError{Message: res.Status})
	}
	return toError(res.StatusCode, *body.Error)
}
