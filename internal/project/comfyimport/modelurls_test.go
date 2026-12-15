package comfyimport

import (
	"strings"
	"testing"
)

func TestModelURLsReadsTheListsOfAWorkflow(t *testing.T) {
	wf := `{"models":[{"name":"a.safetensors","url":"https://huggingface.co/x/y/resolve/main/a.safetensors","directory":"checkpoints"}],
	"extra":{"models":[{"name":"dir/b.safetensors","url":"https://civitai.com/api/download/models/9"}]},
	"nodes":[{"properties":{"models":[{"name":"c.gguf","url":"https://huggingface.co/x/c.gguf","directory":"unet"},{"name":"bad","url":"ftp://x/y"},{"name":"","url":"https://x"},{"name":"a.safetensors","url":"https://other/a"}]}}]}`
	got := ModelURLs([]byte(wf))
	if len(got) != 3 || got[0].Name != "a.safetensors" || got[1].Name != "b.safetensors" || got[2].Name != "c.gguf" || got[2].Directory != "unet" {
		t.Fatalf("models = %+v", got)
	}
}

func TestModelURLsIsBounded(t *testing.T) {
	if ModelURLs(nil) != nil || ModelURLs([]byte("not json")) != nil || ModelURLs([]byte(strings.Repeat(" ", MaxJSONBytes+1))) != nil {
		t.Error("garbage gave models")
	}
	var b strings.Builder
	b.WriteString(`{"models":[`)
	for i := 0; i < 500; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"name":"m` + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + `.gguf","url":"https://huggingface.co/a/b"}`)
	}
	b.WriteString(`]}`)
	if n := len(ModelURLs([]byte(b.String()))); n > maxModelURLs {
		t.Errorf("%d models over the bound", n)
	}
	long := `{"models":[{"name":"a.gguf","url":"https://x/` + strings.Repeat("a", 3000) + `"}]}`
	if len(ModelURLs([]byte(long))) != 0 {
		t.Error("an address over the bound was kept")
	}
}

func TestModelURLs_ReadsTheModelsOfASubgraph(t *testing.T) {
	wf := `{"nodes": [{"id": 1, "type": "SaveImage", "properties": {}}],
		"definitions": {"subgraphs": [{"nodes": [
			{"id": 2, "type": "UNETLoader", "properties": {"models": [{"name": "unet.safetensors", "url": "https://huggingface.co/a/b/resolve/main/unet.safetensors", "directory": "diffusion_models"}]}},
			{"id": 3, "type": "LoraLoaderModelOnly", "properties": {"models": [{"name": "l.safetensors", "url": "https://huggingface.co/c/d/resolve/main/l.safetensors", "directory": "loras"}]}}]}]}}`
	got := ModelURLs([]byte(wf))
	if len(got) != 2 || got[0].Name != "unet.safetensors" || got[1].Directory != "loras" {
		t.Fatalf("got %+v", got)
	}
}
