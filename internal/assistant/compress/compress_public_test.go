//go:build !private

package compress

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"veritmo/internal/assistant/llm"
)

// The compressor of the public build changes nothing and makes no request, whatever the environment says.
func TestPublicDefaultIsTheNoOp(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	t.Setenv("COMPRESS_URL", srv.URL)
	t.Setenv("CTX"+"PRESS_URL", srv.URL)

	c := Install()
	if _, ok := c.(none); !ok {
		t.Fatalf("Default() is %T, want the no-op", c)
	}
	long := strings.Repeat("a long prose prompt. ", 5000)
	req := llm.Request{User: long, System: "rules"}
	if got := c.Prepare(context.Background(), req); !reflect.DeepEqual(got, req) {
		t.Error("Prepare changed the request")
	}
	if got := c.CompressHTML(context.Background(), "<p>"+long+"</p>", "html"); got != "<p>"+long+"</p>" {
		t.Error("CompressHTML changed the text")
	}
	if hits.Load() != 0 {
		t.Errorf("%d request(s) left for a service", hits.Load())
	}
}
