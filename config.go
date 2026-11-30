package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultHost         = "127.0.0.1"
	defaultPort         = "8080"
	defaultBaseURL      = "https://api.deepseek.com"
	defaultModelID      = "deepseek-flash"
	defaultDisplayName  = "DeepSeek-V4.1-Flash"
	defaultTimeout      = 120 * time.Second
	defaultMaxMessages  = 40
	defaultMaxMsgRunes  = 12000
	maxRequestBodyBytes = 1 << 20 // 1 MiB
)

const defaultSystemPrompt = `你是 robotChat 的 AI 助手，由 DeepSeek-V4.1-Flash 模型驱动。

请遵循以下要求：
- 默认使用简体中文回答；如果用户使用其他语言，则跟随用户的语言。
- 回答准确、直接、有条理，避免空话和重复。
- 代码使用带语言标注的 Markdown 代码块；需要时说明运行方式。
- 涉及事实但你不确定时，明确说明不确定性，不要编造。
- 保持专业、友善的语气，不谄媚、不夸张。`

// Config 保存服务的全部运行参数。所有值都可以通过环境变量或 .env 覆盖。
type Config struct {
	Host            string // 监听地址，默认仅本机
	Port            string
	APIKey          string
	BaseURL         string
	Model           string        // 上游 API 模型 id
	DisplayModel    string        // 展示给用户的模型名
	SystemPrompt    string        // 系统提示词
	RequestTimeout  time.Duration // 单次对话超时
	MaxMessages     int           // 最多保留的历史消息条数
	MaxMessageRunes int           // 单条消息的最大字符数
}

// loadConfig 读取 .env 与环境变量，并套用默认值。
func loadConfig() Config {
	loadDotEnv(".env")

	model := envOr("DEEPSEEK_MODEL", defaultModelID)
	display := envOr("DEEPSEEK_MODEL_DISPLAY", "")
	if display == "" {
		if model == defaultModelID {
			display = defaultDisplayName
		} else {
			display = model
		}
	}

	timeout := defaultTimeout
	if raw := strings.TrimSpace(os.Getenv("DEEPSEEK_TIMEOUT_SECONDS")); raw != "" {
		if seconds, err := strconv.Atoi(raw); err == nil && seconds >= 10 {
			timeout = time.Duration(seconds) * time.Second
		}
	}

	return Config{
		Host:            envOr("HOST", defaultHost),
		Port:            envOr("PORT", defaultPort),
		APIKey:          strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")),
		BaseURL:         strings.TrimRight(envOr("DEEPSEEK_BASE_URL", defaultBaseURL), "/"),
		Model:           model,
		DisplayModel:    display,
		SystemPrompt:    envOr("SYSTEM_PROMPT", defaultSystemPrompt),
		RequestTimeout:  timeout,
		MaxMessages:     defaultMaxMessages,
		MaxMessageRunes: defaultMaxMsgRunes,
	}
}

// loadDotEnv 解析简单的 KEY=VALUE 文件，不覆盖已存在的环境变量。
// 找不到文件时静默返回，方便只使用环境变量的部署方式。
func loadDotEnv(path string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" {
			continue
		}
		if len(value) >= 2 {
			first, last := value[0], value[len(value)-1]
			if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
