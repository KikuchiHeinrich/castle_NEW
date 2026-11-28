package main

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/BingyanStudio/backend-template-go/internal/config"
)

func TestServeRejectsInvalidMetricsPort(t *testing.T) {
	for _, port := range []int{-1, 65536, 3000} {
		if err := serve(t.Context(), config.AppConfig{Port: 3000, MetricsPort: port}, nil, nil); err == nil {
			t.Errorf("accepted metrics_port %d", port)
		}
	}
	if err := serve(t.Context(), config.AppConfig{Port: 9090}, nil, nil); err == nil {
		t.Error("accepted business port equal to default metrics port")
	}
}

func TestServeStopsBothServers(t *testing.T) {
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	port := listener.Addr().(*net.TCPAddr).Port
	conf := config.AppConfig{Port: 0, MetricsPort: port}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	// A failed metrics bind must stop the business listener rather than leave it running.
	if err := serve(ctx, conf, handler, handler); err == nil || ctx.Err() != nil {
		t.Errorf("metrics bind failure was not propagated promptly: %v", err)
	}
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	listener.Close()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, conf, handler, handler) }()
	client := &http.Client{Timeout: 200 * time.Millisecond}
	defer client.CloseIdleConnections()
	for {
		response, err := client.Get("http://" + address)
		if err == nil {
			response.Body.Close()
			if response.StatusCode != http.StatusNoContent {
				t.Errorf("metrics listener status: %d", response.StatusCode)
			}
			break
		}
		select {
		case err := <-done:
			t.Fatalf("servers exited before startup: %v", err)
		case <-ctx.Done():
			t.Fatal("metrics server did not start")
		case <-time.After(10 * time.Millisecond):
		}
	}
	stop()
	if err := <-done; err != nil {
		t.Fatalf("graceful shutdown: %v", err)
	}
}
