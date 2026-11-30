package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("[robotChat] ")

	cfg := loadConfig()
	if cfg.APIKey == "" {
		log.Println("提示：未配置 DEEPSEEK_API_KEY，聊天接口会返回 503。请在 .env 中填写后重启。")
	}

	srv := newServer(cfg)
	httpServer := &http.Server{
		Addr:              listenAddress(cfg),
		Handler:           withMiddleware(srv.routes()),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("服务地址: %s", displayURL(cfg))
		if cfg.Host != "127.0.0.1" && cfg.Host != "localhost" && cfg.Host != "::1" {
			log.Printf("当前监听 %s，局域网可访问；Windows 防火墙可能会询问一次。", cfg.Host)
		}
		log.Printf("模型: %s (API id: %s)", cfg.DisplayModel, cfg.Model)
		log.Printf("上游: %s/chat/completions", cfg.BaseURL)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Fatalf("启动失败: %v", err)
	case <-signals:
		log.Println("收到退出信号，正在关闭…")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("关闭服务失败: %v", err)
	}
	log.Println("已退出")
}

// listenAddress 返回实际的监听地址。默认只监听回环地址，
// 这样本地使用时 Windows 防火墙不会反复询问；需要局域网访问时设置 HOST=0.0.0.0。
func listenAddress(cfg Config) string {
	return net.JoinHostPort(cfg.Host, cfg.Port)
}

// displayURL 用于启动日志，把通配地址显示成 localhost。
func displayURL(cfg Config) string {
	host := cfg.Host
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, cfg.Port)
}

// withMiddleware 统一加上安全响应头，并记录每次请求。
func withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		lw := &loggingResponseWriter{ResponseWriter: w, status: http.StatusOK}

		header := lw.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		header.Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data:; connect-src 'self'; font-src 'self'; "+
				"base-uri 'none'; form-action 'none'; frame-ancestors 'none'")

		next.ServeHTTP(lw, r)

		log.Printf("%s %s %d %s", r.Method, r.URL.Path, lw.status, time.Since(start).Round(time.Millisecond))
	})
}

type loggingResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *loggingResponseWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *loggingResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
