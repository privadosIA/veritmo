package music

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/music/kit"
	"veritmo/internal/platform/licence"
	"veritmo/internal/platform/runner"
)

// kitFake makes the ffmpeg of an upload answer the samples of a synthetic hit: a falling sine that rings for ringSeconds.
func kitFake(s *testServer, ringSeconds float64, err error) {
	n := int(ringSeconds * kit.Rate)
	raw := make([]byte, n*4)
	var phase float64
	for i := 0; i < n; i++ {
		t := float64(i) / kit.Rate
		phase += 2 * math.Pi * (50 + 110*math.Exp(-t*30)) / kit.Rate
		binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(float32(0.9*math.Exp(-t*9)*math.Sin(phase))))
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if inv.Name == "ffmpeg" {
			return runner.ScriptedResult{Stdout: raw, Err: err}
		}
		return runner.ScriptedResult{}
	})
	s.MediaRunner = fr
}

func postKitSound(t *testing.T, s *testServer, kitName string, fields map[string]string, file string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if file != "" {
		fw, _ := mw.CreateFormFile("file", file)
		fw.Write([]byte("not really audio"))
	}
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/music/kits/"+kitName+"/sounds", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestKits_CreateListGetDelete(t *testing.T) {
	s, _ := newProjectsServer(t)
	h := s.Handler()
	if rec := doJSON(t, h, http.MethodGet, "/api/music/kits", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"kits":[]`) {
		t.Fatalf("an empty list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/music/kits", map[string]string{"name": "lofi"}); rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/music/kits", map[string]string{"name": "lofi"}); rec.Code != http.StatusConflict {
		t.Errorf("a second one of the name: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/music/kits", map[string]string{"name": "Not Valid"}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a bad name: %d %s", rec.Code, rec.Body.String())
	}
	rec := doJSON(t, h, http.MethodGet, "/api/music/kits", nil)
	var list KitList
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Kits) != 1 || list.Kits[0].Name != "lofi" {
		t.Fatalf("%s", rec.Body.String())
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/music/kits/lofi", nil); rec.Code != 200 {
		t.Errorf("get: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/music/kits/none", nil); rec.Code != 404 {
		t.Errorf("a kit that is not there: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodDelete, "/api/music/kits/lofi", nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodDelete, "/api/music/kits/lofi", nil); rec.Code != 404 {
		t.Errorf("delete twice: %d", rec.Code)
	}
}

func TestKits_UploadASoundAndListenToIt(t *testing.T) {
	s, _ := newProjectsServer(t)
	h := s.Handler()
	doJSON(t, h, http.MethodPost, "/api/music/kits", map[string]string{"name": "mine"})
	kitFake(s, 2, nil) // a kick that rings for 2 s: the kick is cut to 0.6 s
	rec := postKitSound(t, s, "mine", map[string]string{"name": "boom", "kind": "kick"}, "boom.mp3")
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var snd kit.Sound
	_ = json.Unmarshal(rec.Body.Bytes(), &snd)
	if snd.Name != "boom" || snd.Kind != kit.Kick || snd.Origin != kit.OriginUploaded || snd.Seconds <= 0 || snd.Seconds > 0.6 {
		t.Errorf("%+v", snd)
	}
	if snd.Licence == nil || snd.Licence.Commercial != licence.Yes || snd.Licence.Name != "uploaded by you" {
		t.Errorf("the licence of an uploaded sound: %+v", snd.Licence)
	}
	for _, path := range []string{"/api/music/kits/mine", "/api/music/kits"} {
		if rec := doJSON(t, h, http.MethodGet, path, nil); !strings.Contains(rec.Body.String(), `"uploaded by you"`) {
			t.Errorf("GET %s says no licence: %s", path, rec.Body)
		}
	}
	if k, err := s.mHandler.kitStore().Get("mine"); err != nil || k.Sounds[0].Licence != nil {
		t.Errorf("the licence is for the answer, not for the kit's file: %+v %v", k.Sounds, err)
	}
	audio := doJSON(t, h, http.MethodGet, "/api/music/kits/mine/sounds/boom/audio", nil)
	if audio.Code != 200 || audio.Header().Get("Content-Type") != "audio/wav" || !bytes.HasPrefix(audio.Body.Bytes(), []byte("RIFF")) {
		t.Errorf("audio: %d %s %q", audio.Code, audio.Header().Get("Content-Type"), audio.Body.String()[:8])
	}
	if rec := postKitSound(t, s, "mine", map[string]string{"name": "boom", "kind": "kick"}, "boom.mp3"); rec.Code != http.StatusConflict {
		t.Errorf("a second sound of the name: %d", rec.Code)
	}
	if rec := postKitSound(t, s, "mine", map[string]string{"name": "boom", "kind": "kick", "replace": "true"}, "boom.mp3"); rec.Code != http.StatusOK {
		t.Errorf("replace: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, h, http.MethodDelete, "/api/music/kits/mine/sounds/boom", nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete the sound: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/music/kits/mine/sounds/boom/audio", nil); rec.Code != 404 {
		t.Errorf("a sound that was deleted: %d", rec.Code)
	}
}

func TestKits_UploadRefusals(t *testing.T) {
	s, _ := newProjectsServer(t)
	doJSON(t, s.Handler(), http.MethodPost, "/api/music/kits", map[string]string{"name": "k"})
	kitFake(s, 0.5, nil)
	cases := []struct {
		name   string
		kit    string
		fields map[string]string
		file   string
		want   int
		says   string
	}{
		{"no kit", "ghost", map[string]string{"name": "a"}, "a.wav", 404, "ghost"},
		{"no name", "k", map[string]string{}, "a.wav", 422, "name"},
		{"bad name", "k", map[string]string{"name": "A B"}, "a.wav", 422, "name"},
		{"bad kind", "k", map[string]string{"name": "a", "kind": "cowbell"}, "a.wav", 422, "kind"},
		{"no file", "k", map[string]string{"name": "a"}, "", 400, "file"},
	}
	for _, c := range cases {
		rec := postKitSound(t, s, c.kit, c.fields, c.file)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), c.says) {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body.String())
		}
	}
	// a file longer than 5 s, a file that is not audio and a file with nothing in it
	kitFake(s, 6, nil)
	if rec := postKitSound(t, s, "k", map[string]string{"name": "a"}, "long.wav"); rec.Code != 422 || !strings.Contains(rec.Body.String(), "longer than 5 s") {
		t.Errorf("long: %d %s", rec.Code, rec.Body.String())
	}
	kitFake(s, 0, nil)
	if rec := postKitSound(t, s, "k", map[string]string{"name": "a"}, "empty.wav"); rec.Code != 422 {
		t.Errorf("empty: %d %s", rec.Code, rec.Body.String())
	}
	kitFake(s, 0, errFake)
	if rec := postKitSound(t, s, "k", map[string]string{"name": "a"}, "text.txt"); rec.Code != 422 || !strings.Contains(rec.Body.String(), "cannot be read") {
		t.Errorf("not audio: %d %s", rec.Code, rec.Body.String())
	}
}

var errFake = &fakeErr{}

type fakeErr struct{}

func (*fakeErr) Error() string { return "exit status 1" }

// --- sounds by prompt, a whole kit, and the kit of a song (task 2.2)

func kitSamples(x []float32) []byte {
	raw := make([]byte, len(x)*4)
	for i, v := range x {
		binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(v))
	}
	return raw
}

// synthKick is a falling sine with a decay; synthSnare is noise with a tone: stand-ins for hits, nothing is recorded.
func synthKick(amp, seconds float64) []float32 {
	out := make([]float32, int(seconds*kit.Rate))
	var phase float64
	for i := range out {
		t := float64(i) / kit.Rate
		phase += 2 * math.Pi * (50 + 110*math.Exp(-t*30)) / kit.Rate
		out[i] = float32(amp * math.Exp(-t*9) * math.Sin(phase))
	}
	return out
}

func synthSnare(amp, seconds float64) []float32 {
	out := make([]float32, int(seconds*kit.Rate))
	seed := uint32(12345)
	for i := range out {
		seed = seed*1664525 + 1013904223
		n := float64(seed>>8)/float64(1<<23) - 1
		t := float64(i) / kit.Rate
		out[i] = float32(amp * math.Exp(-t*18) * (0.7*n + 0.5*math.Sin(2*math.Pi*190*t)))
	}
	return out
}

func mixAt(dst []float32, at float64, src []float32) {
	start := int(at * kit.Rate)
	for i, v := range src {
		if start+i < len(dst) {
			dst[start+i] += v
		}
	}
}

func TestKits_GenerateSoundsKeepsOnlyCleanHits(t *testing.T) {
	s, _ := newProjectsServer(t)
	h := s.Handler()
	doJSON(t, h, http.MethodPost, "/api/music/kits", map[string]string{"name": "gen"})
	var prompts []string
	two := make([]float32, 2*kit.Rate) // two kicks: not a single hit
	mixAt(two, 0, synthKick(0.9, 0.3))
	mixAt(two, 0.7, synthKick(0.9, 0.3))
	s.soundSeam = func(_ context.Context, prompt string, seed int64) ([]float32, string, error) {
		prompts = append(prompts, prompt)
		if len(prompts)%2 == 0 {
			return two, "stable-audio-fake", nil
		}
		return synthKick(0.9, 2), "stable-audio-fake", nil
	}
	rec := doJSON(t, h, http.MethodPost, "/api/music/kits/gen/sounds/generate", map[string]any{"prompt": "a dry kick", "kind": "kick", "variants": 4, "seed": 7})
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var got KitGenerated
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Tried != 4 || len(got.Sounds) != 2 || got.Sounds[0].Name != "kick-1" || got.Sounds[1].Name != "kick-2" {
		t.Fatalf("%+v", got)
	}
	if got.Sounds[0].Origin != kit.OriginGenerated || got.Sounds[0].Model != "stable-audio-fake" || got.Sounds[0].Prompt != "a dry kick" || got.Sounds[0].Seconds > 0.6 {
		t.Errorf("%+v", got.Sounds[0])
	}
	if l := got.Sounds[1].Licence; l == nil || l.Name != licence.StabilityCommunityTerms.Name {
		t.Errorf("the licence of the model that made it: %+v", got.Sounds[1])
	}
	if len(prompts) != 4 || prompts[0] != "a dry kick, one shot, single hit, tight, studio" || got.Prompt != prompts[0] {
		t.Errorf("the wording was not added: %q / %q", prompts, got.Prompt)
	}
	// a second request goes on after the names that are taken
	rec = doJSON(t, h, http.MethodPost, "/api/music/kits/gen/sounds/generate", map[string]any{"prompt": "a dry kick", "kind": "kick", "variants": 2})
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusCreated || len(got.Sounds) != 1 || got.Sounds[0].Name != "kick-3" {
		t.Errorf("second round: %d %s", rec.Code, rec.Body)
	}
}

func TestKits_GenerateSoundsRefusals(t *testing.T) {
	s, _ := newProjectsServer(t)
	h := s.Handler()
	doJSON(t, h, http.MethodPost, "/api/music/kits", map[string]string{"name": "gen"})
	s.soundSeam = func(context.Context, string, int64) ([]float32, string, error) {
		two := make([]float32, 2*kit.Rate)
		mixAt(two, 0, synthKick(0.9, 0.3))
		mixAt(two, 0.7, synthKick(0.9, 0.3))
		return two, "m", nil
	}
	post := func(kitName string, body map[string]any) *httptest.ResponseRecorder {
		return doJSON(t, h, http.MethodPost, "/api/music/kits/"+kitName+"/sounds/generate", body)
	}
	cases := []struct {
		name string
		kit  string
		body map[string]any
		want int
		says string
	}{
		{"no kit", "ghost", map[string]any{"prompt": "x"}, 404, "ghost"},
		{"no prompt", "gen", map[string]any{"prompt": "  "}, 422, "prompt"},
		{"a bad kind", "gen", map[string]any{"prompt": "x", "kind": "cowbell"}, 422, "kind"},
		{"too many variants", "gen", map[string]any{"prompt": "x", "variants": 9}, 422, "variants"},
		{"a bad name", "gen", map[string]any{"prompt": "x", "name": "No Good"}, 422, "name"},
		{"no clean hit", "gen", map[string]any{"prompt": "x", "kind": "kick", "variants": 2}, 422, "none of the 2 clips"},
	}
	for _, c := range cases {
		rec := post(c.kit, c.body)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), c.says) {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body)
		}
	}
	k, _ := s.kitStore().Get("gen")
	if len(k.Sounds) != 0 {
		t.Errorf("a refusal left %d sounds", len(k.Sounds))
	}
}

func TestKits_GenerateWithoutTheGeneratorIsUnavailable(t *testing.T) {
	s, _ := newProjectsServer(t)
	doJSON(t, s.Handler(), http.MethodPost, "/api/music/kits", map[string]string{"name": "gen"})
	s.Look = func(string) (string, error) { return "", errors.New("not found") }
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music/kits/gen/sounds/generate", map[string]any{"prompt": "x"})
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "build-audiocpp") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	s.Look = func(n string) (string, error) { return "/usr/bin/" + n, nil } // the program is there but not the weights
	rec = doJSON(t, s.Handler(), http.MethodPost, "/api/music/kits/gen/sounds/generate", map[string]any{"prompt": "x"})
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "Stable Audio 3") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestKits_WholeKitFromOneDescription(t *testing.T) {
	s, _ := newProjectsServer(t)
	h := s.Handler()
	doJSON(t, h, http.MethodPost, "/api/music/kits", map[string]string{"name": "lofi"})
	var asked []string
	s.kitPrompts = func(_ context.Context, style string, kinds []string, _ string) (assist.KitPrompts, error) {
		asked = kinds
		return assist.KitPrompts{"kick": "round dusty kick", "snare": "soft vinyl snare"}, nil // no hat
	}
	var heard []string
	s.soundSeam = func(_ context.Context, prompt string, seed int64) ([]float32, string, error) {
		heard = append(heard, prompt)
		if strings.Contains(prompt, "snare") {
			return synthSnare(0.8, 1), "m", nil
		}
		if strings.Contains(prompt, "hat") { // the hat never comes out as one hit
			two := make([]float32, 2*kit.Rate)
			mixAt(two, 0, synthSnare(0.8, 0.2))
			mixAt(two, 0.8, synthSnare(0.8, 0.2))
			return two, "m", nil
		}
		return synthKick(0.9, 2), "m", nil
	}
	rec := doJSON(t, h, http.MethodPost, "/api/music/kits/lofi/generate", map[string]any{"prompt": "a lo-fi drum kit", "variants": 2})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var got KitGeneratedKit
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if strings.Join(asked, ",") != "kick,snare,hat" || len(got.Kinds) != 3 {
		t.Fatalf("asked %v: %+v", asked, got)
	}
	if got.Kinds[0].Sound == nil || got.Kinds[0].Sound.Name != "kick" || got.Kinds[0].Prompt != "round dusty kick, one shot, single hit, tight, studio" {
		t.Errorf("kick: %+v", got.Kinds[0])
	}
	if got.Kinds[1].Sound == nil || got.Kinds[1].Sound.Name != "snare" {
		t.Errorf("snare: %+v", got.Kinds[1])
	}
	if got.Kinds[2].Sound != nil || !strings.HasPrefix(got.Kinds[2].Prompt, "a lo-fi drum kit hat") {
		t.Errorf("hat: %+v", got.Kinds[2])
	}
	if len(got.Warnings) != 2 || !strings.Contains(got.Warnings[0], "no prompt for the hat") || !strings.Contains(got.Warnings[1], "none of the 2 clips of the hat") {
		t.Errorf("%v", got.Warnings)
	}
	if len(heard) != 4 { // the kick and the snare make one clip each (the first is clean); the hat tries both
		t.Errorf("%d clips: %v", len(heard), heard)
	}
	k, _ := s.kitStore().Get("lofi")
	if len(k.Sounds) != 2 {
		t.Errorf("the kit has %+v", k.Sounds)
	}
	// again: the sounds of a kind are replaced, not piled up
	doJSON(t, h, http.MethodPost, "/api/music/kits/lofi/generate", map[string]any{"prompt": "a lo-fi drum kit", "variants": 1, "kinds": []string{"kick"}})
	if k, _ = s.kitStore().Get("lofi"); len(k.Sounds) != 2 {
		t.Errorf("the second round left %+v", k.Sounds)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/music/kits/lofi/generate", map[string]any{"prompt": ""}); rec.Code != 422 {
		t.Errorf("no description: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/music/kits/lofi/generate", map[string]any{"prompt": "x", "kinds": []string{"cowbell"}}); rec.Code != 422 {
		t.Errorf("a kind that does not exist: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/music/kits/ghost/generate", map[string]any{"prompt": "x"}); rec.Code != 404 {
		t.Errorf("no kit: %d", rec.Code)
	}
}

func TestKits_KitFromTheDrumsOfASong(t *testing.T) {
	s := seededParts(t)
	h := s.Handler()
	// the drums part is a file that ffmpeg decodes: the fake gives the samples of a loop of kicks and snares
	loop := make([]float32, 8*kit.Rate)
	for beat := 0; beat < 16; beat++ {
		if beat%2 == 0 {
			mixAt(loop, float64(beat)*0.5, synthKick(0.9, 0.4))
		} else {
			mixAt(loop, float64(beat)*0.5, synthSnare(0.7, 0.4))
		}
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if inv.Name == "ffmpeg" {
			return runner.ScriptedResult{Stdout: kitSamples(loop)}
		}
		return runner.ScriptedResult{}
	})
	s.MediaRunner = fr
	rec := doJSON(t, h, http.MethodPost, "/api/projects/faro/songs/song/kit", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var k kit.Kit
	_ = json.Unmarshal(rec.Body.Bytes(), &k)
	if k.Name != "faro-song" || len(k.Sounds) < 2 || k.Sounds[0].Name != "kick" || k.Sounds[1].Name != "snare" {
		t.Fatalf("%+v", k)
	}
	for _, snd := range k.Sounds {
		if snd.Origin != kit.OriginSong || snd.Song != "faro/song" {
			t.Errorf("%+v", snd)
		}
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/music/kits/faro-song/sounds/kick/audio", nil); rec.Code != 200 {
		t.Errorf("the audio of the kick: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/projects/faro/songs/song/kit", nil); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "replace") {
		t.Errorf("a second time: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/projects/faro/songs/song/kit", map[string]any{"replace": true, "name": "faro-song"}); rec.Code != http.StatusCreated {
		t.Errorf("replace: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/projects/faro/songs/song/kit", map[string]any{"name": "Not Valid"}); rec.Code != 422 {
		t.Errorf("a bad name: %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/api/projects/faro/songs/ghost/kit", nil); rec.Code != 404 {
		t.Errorf("a song that is not there: %d", rec.Code)
	}
	// silence is not a kit
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		return runner.ScriptedResult{Stdout: kitSamples(make([]float32, 3*kit.Rate))}
	})
	if rec := doJSON(t, h, http.MethodPost, "/api/projects/faro/songs/song/kit", map[string]any{"name": "quiet"}); rec.Code != 422 || !strings.Contains(rec.Body.String(), "no hit") {
		t.Errorf("silence: %d %s", rec.Code, rec.Body)
	}
}

func TestKits_KitFromASongWithoutPartsIsAConflict(t *testing.T) {
	s := partsServer(t, partsSongYAML)
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/faro/songs/song/kit", nil)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "split it into parts first") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}
