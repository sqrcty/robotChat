package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// chatMessage 是发给模型的一条对话消息，只保留 role 与 content。
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type tokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type chatCompletion struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Role             string `json:"role"`
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *tokenUsage `json:"usage"`
}

type completionChunk struct {
	Model   string `json:"model"`
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *tokenUsage `json:"usage"`
}

// upstreamError 表示 DeepSeek 返回了非 200 状态。
type upstreamError struct {
	Status  int
	Message string
	Body    string
}

func (e *upstreamError) Error() string {
	return fmt.Sprintf("deepseek: status=%d message=%s", e.Status, e.Message)
}

type deepSeekClient struct {
	baseURL string
	apiKey  string
	model   string
	http    *http.Client
}

func newDeepSeekClient(cfg Config) *deepSeekClient {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 90 * time.Second
	transport.TLSHandshakeTimeout = 15 * time.Second
	transport.IdleConnTimeout = 90 * time.Second

	return &deepSeekClient{
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		apiKey:  cfg.APIKey,
		model:   cfg.Model,
		// 不设置 Client.Timeout：流式请求的生命周期由 context 控制。
		http: &http.Client{Transport: transport},
	}
}

type upstreamRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

func (c *deepSeekClient) newRequest(ctx context.Context, messages []chatMessage, stream bool) (*http.Request, error) {
	payload, err := json.Marshal(upstreamRequest{
		Model:    c.model,
		Messages: messages,
		Stream:   stream,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	if stream {
		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	return req, nil
}

// complete 发起一次非流式对话。
func (c *deepSeekClient) complete(ctx context.Context, messages []chatMessage) (*chatCompletion, error) {
	req, err := c.newRequest(ctx, messages, false)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("读取模型响应失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, newUpstreamError(resp.StatusCode, raw)
	}

	var out chatCompletion
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("解析模型响应失败: %w", err)
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return nil, errors.New("模型返回了空内容")
	}
	return &out, nil
}

// openStream 发起流式对话，返回尚未读取的上游响应体。
func (c *deepSeekClient) openStream(ctx context.Context, messages []chatMessage) (*http.Response, error) {
	req, err := c.newRequest(ctx, messages, true)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		return nil, newUpstreamError(resp.StatusCode, raw)
	}
	return resp, nil
}

type streamDelta struct {
	Content   string
	Reasoning string
	Usage     *tokenUsage
	Done      bool
}

// relay 解析 DeepSeek 的 SSE 流，把增量交给 emit 处理。
func (c *deepSeekClient) relay(ctx context.Context, body io.Reader, emit func(streamDelta) error) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 2<<20)

	var data strings.Builder
	dispatch := func() error {
		payload := strings.TrimSpace(data.String())
		data.Reset()
		if payload == "" {
			return nil
		}
		if payload == "[DONE]" {
			return emit(streamDelta{Done: true})
		}

		var chunk completionChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			// 个别兼容实现会发送非 JSON 的保活片段，跳过即可。
			return nil
		}
		if chunk.Usage != nil {
			if err := emit(streamDelta{Usage: chunk.Usage}); err != nil {
				return err
			}
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.ReasoningContent != "" {
				if err := emit(streamDelta{Reasoning: choice.Delta.ReasoningContent}); err != nil {
					return err
				}
			}
			if choice.Delta.Content != "" {
				if err := emit(streamDelta{Content: choice.Delta.Content}); err != nil {
					return err
				}
			}
		}
		return nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if err := dispatch(); err != nil {
				return err
			}
		case strings.HasPrefix(line, "data:"):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return dispatch()
}

func newUpstreamError(status int, raw []byte) *upstreamError {
	message := strings.TrimSpace(string(raw))
	var parsed struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err == nil && strings.TrimSpace(parsed.Error.Message) != "" {
		message = parsed.Error.Message
	}
	return &upstreamError{
		Status:  status,
		Message: truncateRunes(message, 300),
		Body:    truncateRunes(strings.TrimSpace(string(raw)), 800),
	}
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit]) + "…"
}
