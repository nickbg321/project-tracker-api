package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgproto3"

	"github.com/nickbg321/project-tracker-api/internal/config"
)

// stalledPostgres accepts connections but never answers a query until the
// client cancels it. busy receives a value for each query.
func stalledPostgres(t *testing.T) (url string, busy <-chan struct{}) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })

	queries := make(chan struct{}, 10)
	cancelled := make(chan struct{}, 10)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				backend := pgproto3.NewBackend(conn, conn)
				startup, err := backend.ReceiveStartupMessage()
				if err != nil {
					return
				}
				if _, ok := startup.(*pgproto3.CancelRequest); ok {
					cancelled <- struct{}{}
					return
				}
				backend.Send(&pgproto3.AuthenticationOk{})
				backend.Send(&pgproto3.BackendKeyData{ProcessID: 1, SecretKey: []byte{0, 0, 0, 1}})
				backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				if backend.Flush() != nil {
					return
				}
				if _, err := backend.Receive(); err != nil {
					return
				}
				queries <- struct{}{}
				<-cancelled
			}()
		}
	}()
	return fmt.Sprintf("postgres://app@%s/app?sslmode=disable", listener.Addr()), queries
}

func freePort(t *testing.T) uint16 {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return uint16(listener.Addr().(*net.TCPAddr).Port)
}

// A request that outlasts the shutdown limit must not keep the process alive.
func TestShutdownDoesNotWaitForStuckRequests(t *testing.T) {
	url, busy := stalledPostgres(t)
	cfg := config.Config{DatabaseURL: url, Port: freePort(t), RequestTimeout: 8 * time.Second}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	stopped := make(chan error, 1)
	go func() {
		stopped <- Run(ctx, cfg, 100*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()

	go func() {
		for range 50 { // until the server is listening
			resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/projects", cfg.Port))
			if err == nil {
				resp.Body.Close()
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	select {
	case <-busy:
	case <-time.After(5 * time.Second):
		t.Fatal("the request never reached the database")
	}

	stop()
	select {
	case err := <-stopped:
		if err == nil {
			t.Error("want an error, because a request was cut off")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("still running 3s after a 100ms shutdown limit")
	}
}
