package gestures

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// The engine of this machine, when asked for: VERITMO_KIMODO_BIN is the folder of the three programs, VERITMO_KIMODO_MODELS that of the two GGUF files
// and the tokenizer, VERITMO_KIMODO_CARD the card as Vulkan counts it and VERITMO_KIMODO_FREE_MB the free memory to pretend it has.
func TestEngineReal(t *testing.T) {
	bin, models := os.Getenv("VERITMO_KIMODO_BIN"), os.Getenv("VERITMO_KIMODO_MODELS")
	if bin == "" || models == "" {
		t.Skip("set VERITMO_KIMODO_BIN and VERITMO_KIMODO_MODELS to run the real engine")
	}
	free, _ := strconv.Atoi(os.Getenv("VERITMO_KIMODO_FREE_MB"))
	e := Engine{
		Generate: filepath.Join(bin, "kmd-generate"), Encode: filepath.Join(bin, "kmd-encode"), Embedded: filepath.Join(bin, "kimodo-embedded"),
		MotionModel: filepath.Join(models, "kimodo-soma-rp-v1.1-f32.gguf"), TextModel: filepath.Join(models, "Llama-3-Kimodo-Q8_0.gguf"),
		Card: func(context.Context) Card {
			return Card{Use: true, Index: os.Getenv("VERITMO_KIMODO_CARD"), FreeMB: free}
		},
	}
	began := time.Now()
	at, err := e.Make(t.Context(), Request{Sentence: "a person waves their right hand above the shoulder", Frames: 150, Seeds: []uint64{11, 4242, 90210}, Dir: t.TempDir(),
		Placed: func(p Place) { t.Logf("running: %s", p) },
		Made: func(i int, m Motion) {
			_, measures, err := Fit(m)
			t.Logf("attempt %d after %s: %+v", i+1, time.Since(began).Round(100*time.Millisecond), measures)
			if err != nil {
				t.Error(err)
			}
		}})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("done at %s in %s", at, time.Since(began).Round(100*time.Millisecond))
}
