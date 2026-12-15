package transcribe

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"veritmo/internal/platform/runner"
)

// song16k writes a 16 kHz mono wav made of parts: each is a number of seconds and an amplitude (0 is silence).
func song16k(t *testing.T, parts ...[2]float64) string {
	t.Helper()
	var pcm []int16
	for _, p := range parts {
		n := int(p[0] * wavRate)
		for i := 0; i < n; i++ {
			pcm = append(pcm, int16(p[1]*math.Sin(float64(i)*0.05)*32000))
		}
	}
	path := filepath.Join(t.TempDir(), "song.wav")
	if err := os.WriteFile(path, monoWAV(pcm), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// langWhisper answers the detection of each window with the next of `says` (language and probability), and the transcription with sampleJSON. It records
// the loudness of every window it was asked to detect, and the language the transcription was asked in.
type langWhisper struct {
	mu       sync.Mutex
	says     [][2]string
	next     int
	windows  []float64
	langUsed string
	detects  int
}

func (f *langWhisper) handle(inv runner.Invocation) runner.ScriptedResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	arg := func(flag string) string {
		for i, a := range inv.Args {
			if a == flag && i+1 < len(inv.Args) {
				return inv.Args[i+1]
			}
		}
		return ""
	}
	for _, a := range inv.Args {
		if a == "-dl" {
			f.detects++
			pcm, err := readMono16k(arg("-f"))
			if err != nil {
				return runner.ScriptedResult{Err: err}
			}
			var sum float64
			for _, v := range pcm {
				sum += math.Pow(float64(v)/32768, 2)
			}
			f.windows = append(f.windows, math.Sqrt(sum/float64(len(pcm))))
			s := f.says[f.next%len(f.says)]
			f.next++
			return runner.ScriptedResult{Stderr: []byte(fmt.Sprintf("whisper_full_with_state: auto-detected language: %s (p = %s)\n", s[0], s[1]))}
		}
	}
	f.langUsed = arg("-l")
	if err := os.WriteFile(arg("-of")+".json", []byte(sampleJSON), 0o644); err != nil {
		return runner.ScriptedResult{Err: err}
	}
	return runner.ScriptedResult{}
}

func toolWith(f *langWhisper) Tool {
	fr := runner.NewFakeRunner()
	fr.SetHandler(f.handle)
	return Tool{Runner: fr, Binary: "whisper-cli", Model: "ggml-x.bin"}
}

func TestDetectsWhereTheVoiceIsNotInTheIntro(t *testing.T) {
	// 50 s of silence (an intro), then 70 s with sound: every window falls where there is sound
	wav := song16k(t, [2]float64{50, 0}, [2]float64{70, 0.3})
	f := &langWhisper{says: [][2]string{{"es", "0.9"}}}
	res, err := toolWith(f).Run(context.Background(), wav, "")
	if err != nil {
		t.Fatal(err)
	}
	if f.detects < 1 || f.detects > 3 {
		t.Fatalf("%d windows", f.detects)
	}
	for _, rms := range f.windows {
		if rms < silentRMS {
			t.Errorf("a window fell in silence (loudness %.4f)", rms)
		}
	}
	if f.langUsed != "es" || res.Language != "es" || !res.LanguageDetected || res.LanguageConfidence != 0.9 || len(res.LanguageCandidates) != 0 {
		t.Fatalf("language used %q, result %+v", f.langUsed, res)
	}
}

func TestTheWindowsVoteAndDisagreementListsTheCandidates(t *testing.T) {
	wav := song16k(t, [2]float64{150, 0.3}) // room for three windows
	f := &langWhisper{says: [][2]string{{"es", "0.80"}, {"en", "0.55"}, {"es", "0.70"}}}
	res, err := toolWith(f).Run(context.Background(), wav, "")
	if err != nil {
		t.Fatal(err)
	}
	if f.detects != 3 {
		t.Fatalf("%d windows", f.detects)
	}
	if res.Language != "es" || res.LanguageConfidence != 0.75 { // the mean probability of the windows that said es
		t.Fatalf("%+v", res)
	}
	if len(res.LanguageCandidates) != 2 || res.LanguageCandidates[0].Language != "es" || res.LanguageCandidates[1].Language != "en" || res.LanguageCandidates[0].Share <= res.LanguageCandidates[1].Share {
		t.Fatalf("candidates %+v", res.LanguageCandidates)
	}
}

func TestAShortSongIsDetectedOnceWhole(t *testing.T) {
	wav := song16k(t, [2]float64{20, 0.3})
	f := &langWhisper{says: [][2]string{{"fr", "0.95"}}}
	res, err := toolWith(f).Run(context.Background(), wav, "")
	if err != nil || f.detects != 1 || res.Language != "fr" {
		t.Fatalf("%d windows, %v, %+v", f.detects, err, res)
	}
}

func TestTheLanguageGivenRunsNoDetection(t *testing.T) {
	wav := song16k(t, [2]float64{60, 0.3})
	f := &langWhisper{says: [][2]string{{"en", "0.99"}}}
	res, err := toolWith(f).Run(context.Background(), wav, "es")
	if err != nil {
		t.Fatal(err)
	}
	if f.detects != 0 || f.langUsed != "es" || res.LanguageDetected || res.LanguageConfidence != 0 || res.LanguageCandidates != nil {
		t.Fatalf("%d detections, language %q, %+v", f.detects, f.langUsed, res)
	}
}

func TestASilentFileOrAnUnreadableOneFallsBackToWhisperOwnDetection(t *testing.T) {
	for name, wav := range map[string]string{"silent": song16k(t, [2]float64{40, 0}), "not a wav": "nowhere.wav"} {
		f := &langWhisper{says: [][2]string{{"en", "0.99"}}}
		res, err := toolWith(f).Run(context.Background(), wav, "")
		if err != nil {
			t.Fatal(name, err)
		}
		if f.detects != 0 || f.langUsed != "auto" || !res.LanguageDetected || res.LanguageConfidence != 0 {
			t.Errorf("%s: %d detections, language %q, %+v", name, f.detects, f.langUsed, res)
		}
	}
}

func TestTheWordsAreReadInTheDetectedLanguageToo(t *testing.T) {
	wav := song16k(t, [2]float64{100, 0.3})
	f := &langWhisper{says: [][2]string{{"de", "0.9"}}}
	h, err := toolWith(f).RunWords(context.Background(), wav, "")
	if err != nil {
		t.Fatal(err)
	}
	if f.langUsed != "de" || h.Language != "de" || h.LanguageConfidence != 0.9 || f.detects == 0 {
		t.Fatalf("language %q, %+v, %d windows", f.langUsed, h, f.detects)
	}
	f2 := &langWhisper{says: [][2]string{{"de", "0.9"}}}
	if h, err = toolWith(f2).RunWords(context.Background(), wav, "es"); err != nil || f2.detects != 0 || h.Language != "" {
		t.Fatalf("with the language given: %d detections, %+v, %v", f2.detects, h, err)
	}
}

func TestWindowsAreApartAndNeverMoreThanThree(t *testing.T) {
	pcm := make([]int16, 200*wavRate)
	for i := range pcm {
		pcm[i] = int16(0.3 * math.Sin(float64(i)*0.05) * 32000)
	}
	starts := detectionWindows(pcm)
	if len(starts) != 3 {
		t.Fatalf("%v", starts)
	}
	for i := 1; i < len(starts); i++ {
		if float64(starts[i]-starts[i-1])/wavRate < windowSeconds {
			t.Errorf("windows overlap: %v", starts)
		}
	}
}
