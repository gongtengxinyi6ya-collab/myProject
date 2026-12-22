package httpserver

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"
)

// Run 启动 HTTP 服务并在收到 SIGINT/SIGTERM 时优雅停机（等待在途请求完成，最长 10s）
func Run(srv *http.Server, name string) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("%s listening on %s", name, srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("%s listen failed: %v", name, err)
		}
	}()

	<-ctx.Done()
	log.Printf("%s received shutdown signal, draining...", name)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("%s graceful shutdown failed: %v", name, err)
	}
	log.Printf("%s stopped", name)
}
