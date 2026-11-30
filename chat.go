package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type server struct {
	cfg    Config
	client *deepSeekClient
}

func newServer(cfg Config) *server {
	return &server{
		cfg:    cfg,
		client: newDeepSeekClient(cfg),
	}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/chat", s.handleChat)
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, errorPayload{Error: "接口不存在"})
	})
	mux.Handle("/", s.staticHandler())
	return mux
}

func (s *server) staticHandler() http.Handler {
	files := http.FileServer(http.Dir("web"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 开发友好：每次都校验，避免改动前端后浏览器仍用旧文件。
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}

type healthPayload struct {
	Status        string `json:"status"`
	Model         string `json:"model"`
	DisplayName   string `json:"displayName"`
	KeyConfigured bool   `json:"keyConfigured"`
	ServerTime    string `json:"serverTime"`
}

func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload{Error: "只支持 GET 请求"})
		return
	}
	writeJSON(w, http.StatusOK, healthPayload{
		Status:        "ok",
		Model:         s.cfg.Model,
		DisplayName:   s.cfg.DisplayModel,
		KeyConfigured: s.cfg.APIKey != "",
		ServerTime:    time.Now().Format(time.RFC3339),
	})
}

type chatRequest struct {
	Messages []chatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

type chatResult struct {
	Reply string      `json:"reply"`
	Model string      `json:"model"`
	Usage *tokenUsage `json:"usage,omitempty"`
}

type errorPayload struct {
	Error string `json:"error"`
}

func (s *server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, errorPayload{Error: "只支持 POST 请求"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload{Error: "请求体不是合法的 JSON"})
		return
	}

	messages, err := s.buildMessages(req.Messages)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload{Error: err.Error()})
		return
	}

	if s.cfg.APIKey == "" {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload{
			Error: "服务端未配置 DEEPSEEK_API_KEY，请在 .env 中填写后重启服务。",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.RequestTimeout)
	defer cancel()

	if req.Stream {
		s.streamChat(ctx, w, messages)
		return
	}
	s.jsonChat(ctx, w, messages)
}

func (s *server) jsonChat(ctx context.Context, w http.ResponseWriter, messages []chatMessage) {
	completion, err := s.client.complete(ctx, messages)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, chatResult{
		Reply: completion.Choices[0].Message.Content,
		Model: s.cfg.DisplayModel,
		Usage: completion.Usage,
	})
}

func (s *server) streamChat(ctx context.Context, w http.ResponseWriter, messages []chatMessage) {
	upstream, err := s.client.openStream(ctx, messages)
	if err != nil {
		s.writeError(w, err)
		return
	}
	defer upstream.Body.Close()

	flusher, ok := w.(http.Flusher)
	if !ok {
		s.writeError(w, errors.New("当前服务器不支持流式输出"))
		return
	}

	header := w.Header()
	header.Set("Content-Type", "text/event-stream; charset=utf-8")
	header.Set("Cache-Control", "no-cache, no-transform")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	send := func(payload any) error {
		raw, marshalErr := json.Marshal(payload)
		if marshalErr != nil {
			return marshalErr
		}
		if _, writeErr := fmt.Fprintf(w, "data: %s\n\n", raw); writeErr != nil {
			return writeErr
		}
		flusher.Flush()
		return nil
	}

	_ = send(map[string]string{"model": s.cfg.DisplayModel})

	relayErr := s.client.relay(ctx, upstream.Body, func(delta streamDelta) error {
		if delta.Done {
			return nil
		}
		switch {
		case delta.Usage != nil:
			return send(map[string]any{"usage": delta.Usage})
		case delta.Reasoning != "":
			return send(map[string]string{"reasoning": delta.Reasoning})
		case delta.Content != "":
			return send(map[string]string{"delta": delta.Content})
		}
		return nil
	})
	if relayErr != nil {
		_, message := s.errorStatus(relayErr)
		log.Printf("流式对话中断: %v", relayErr)
		_ = send(map[string]string{"error": message})
	}

	_, _ = io.WriteString(w, "data: [DONE]\n\n")
	flusher.Flush()
}

func (s *server) writeError(w http.ResponseWriter, err error) {
	status, message := s.errorStatus(err)

	var upstream *upstreamError
	if errors.As(err, &upstream) {
		log.Printf("DeepSeek 返回错误: status=%d body=%s", upstream.Status, upstream.Body)
	}
	if status != http.StatusRequestTimeout {
		log.Printf("对话失败: %v", err)
	}
	writeJSON(w, status, errorPayload{Error: message})
}

// errorStatus 把内部错误翻译成对用户友好的 HTTP 状态码与提示。
func (s *server) errorStatus(err error) (int, string) {
	if errors.Is(err, context.DeadlineExceeded) {
		return http.StatusGatewayTimeout, "模型响应超时，请稍后重试。"
	}
	if errors.Is(err, context.Canceled) {
		return http.StatusRequestTimeout, "请求已取消。"
	}

	var upstream *upstreamError
	if errors.As(err, &upstream) {
		switch upstream.Status {
		case http.StatusUnauthorized, http.StatusForbidden:
			return http.StatusBadGateway, "DeepSeek 鉴权失败，请检查 .env 中的 DEEPSEEK_API_KEY 是否正确。"
		case http.StatusPaymentRequired:
			return http.StatusPaymentRequired, "DeepSeek 账户余额不足，请充值后重试。"
		case http.StatusTooManyRequests:
			return http.StatusTooManyRequests, "请求过于频繁，请稍后再试。"
		case http.StatusBadRequest:
			return http.StatusBadGateway, "DeepSeek 拒绝了请求：" + upstream.Message
		}
		return http.StatusBadGateway, "DeepSeek 服务暂时不可用，请稍后重试。"
	}

	return http.StatusBadGateway, "调用模型失败，请稍后重试。"
}

// buildMessages 校验并整理历史消息，在最前面注入系统提示词。
func (s *server) buildMessages(input []chatMessage) ([]chatMessage, error) {
	out := make([]chatMessage, 0, len(input)+1)
	out = append(out, chatMessage{Role: "system", Content: s.cfg.SystemPrompt})

	userCount := 0
	for _, message := range input {
		role := strings.ToLower(strings.TrimSpace(message.Role))
		content := strings.TrimSpace(message.Content)

		switch role {
		case "system":
			// 忽略客户端自带的系统提示词，防止覆盖服务端设定。
			continue
		case "user", "assistant":
		default:
			return nil, fmt.Errorf("不支持的消息角色 %q", message.Role)
		}
		if content == "" {
			continue
		}
		if utf8.RuneCountInString(content) > s.cfg.MaxMessageRunes {
			return nil, fmt.Errorf("单条消息不能超过 %d 个字符", s.cfg.MaxMessageRunes)
		}
		if role == "user" {
			userCount++
		}
		out = append(out, chatMessage{Role: role, Content: content})
	}

	if userCount == 0 {
		return nil, errors.New("至少需要一条用户消息")
	}

	// 只保留最近若干条，并从用户消息开始，避免截断后角色顺序错乱。
	if len(out)-1 > s.cfg.MaxMessages {
		history := out[len(out)-s.cfg.MaxMessages:]
		for len(history) > 0 && history[0].Role != "user" {
			history = history[1:]
		}
		out = append([]chatMessage{out[0]}, history...)
	}
	if len(out) < 2 || out[len(out)-1].Role != "user" {
		return nil, errors.New("最后一条消息必须是用户消息")
	}

	return out, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
