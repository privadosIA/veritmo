package gestures

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"veritmo/internal/video/motion"
)

// trialSentences are the twenty of the trial of this engine.
var trialSentences = []string{
	"anda cojeando", "camina de puntillas para no hacer ruido", "está agotado y arrastra los pies", "se tropieza y casi se cae",
	"se estira como si acabara de despertar", "se encoge de hombros", "se tapa los oídos", "aplaude", "se seca el sudor de la frente", "hace una reverencia",
	"boxea contra el aire", "da vueltas con los brazos abiertos", "baila flamenco", "baila breakdance en el suelo", "toca una guitarra imaginaria",
	"dirige una orquesta", "nada en el aire", "lucha contra el viento", "se arrodilla y levanta los brazos", "camina hacia atrás asustado",
}

type writerAsker struct{ w motion.Writer }

func (a writerAsker) Ask(ctx context.Context, system, user string, maxTokens int) (string, error) {
	return a.w.Write(motion.WithContextTokens(ctx, 8192), system, user, maxTokens)
}

// The twenty sentences with real models, one after another, when asked for: VERITMO_UNDERSTAND_MODELS=qwen3.8:27b,qwen3:8b
func TestUnderstandWithRealModels(t *testing.T) {
	models := os.Getenv("VERITMO_UNDERSTAND_MODELS")
	if models == "" {
		t.Skip("set VERITMO_UNDERSTAND_MODELS to run with a real assistant")
	}
	for _, model := range strings.Split(models, ",") {
		t.Run(model, func(t *testing.T) {
			ctx := motion.WithModel(t.Context(), model)
			w, info, err := motion.NewWriter(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for i, say := range trialSentences {
				start := time.Now()
				got, err := Mean(ctx, writerAsker{w}, say, "")
				if err != nil {
					t.Fatal(err)
				}
				var there []string
				for _, m := range got.There {
					there = append(there, m.Name)
				}
				t.Logf("| %s | %2d | %s | %s | %s | %v | %v | %.0f s", info.Model, i+1, say, got.EN, got.You, there, got.Without, time.Since(start).Seconds())
				if got.AsWritten {
					t.Errorf("%q was not understood: %s", say, got.Why)
				}
			}
		})
	}
}

// Corrections as people write them, translated by real models, when asked for: VERITMO_UNDERSTAND_MODELS=qwen3.8:27b,qwen3:8b
func TestCorrectionsWithRealModels(t *testing.T) {
	models := os.Getenv("VERITMO_UNDERSTAND_MODELS")
	if models == "" {
		t.Skip("set VERITMO_UNDERSTAND_MODELS to run with a real assistant")
	}
	for _, model := range strings.Split(models, ",") {
		t.Run(model, func(t *testing.T) {
			ctx := motion.WithModel(t.Context(), model)
			w, info, err := motion.NewWriter(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for _, corrected := range []string{
				"una persona camina despacio y tambaleándose, con los brazos colgando",
				"salta dos veces a la pata coja y luego se agacha a recoger algo del suelo",
				"toca un violín imaginario con la barbilla inclinada a la izquierda",
				"da dos pasos atrás, se lleva las manos a la cabeza y se queda quieto",
				"une personne s'assoit par terre et regarde en l'air",
				"haz una reverencia muy exagerada",
				"a person waves with their left hand, then they claps twice",
			} {
				start := time.Now()
				got, err := Mean(ctx, writerAsker{w}, "algo", corrected)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("| %s | %s | %s | %.0f s", info.Model, got.You, got.EN, time.Since(start).Seconds())
				if got.AsWritten {
					t.Errorf("%q was not translated: %s", corrected, got.Why)
				}
				if strings.HasPrefix(corrected, "a person") && got.EN != corrected {
					t.Errorf("what was in English already was changed: %q into %q", corrected, got.EN)
				}
			}
		})
	}
}
