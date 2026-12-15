package setup

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

// After the removal the helper answers on the address of the stopped server, so the dashboard still open can say it is done; it leaves once it was read.
func TestServeUninstallResultAnswersOnTheOldAddressAndLeavesAfterBeingRead(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // the server that stopped

	done := make(chan struct{})
	go func() {
		ServeUninstallResult(context.Background(), addr, []byte(`{"removed_files":3}`), 50*time.Millisecond, 10*time.Second)
		close(done)
	}()
	var body []byte
	for i := 0; i < 50; i++ {
		resp, err := http.Get("http://" + addr + ResultPath)
		if err == nil {
			body, _ = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if string(body) != `{"removed_files":3}` {
		t.Fatalf("body = %q", body)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the helper did not leave after the result was read")
	}
}
