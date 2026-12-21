package comfyimport

import (
	"strings"
	"testing"
)

func TestClassifyReadsEachKindOfLine(t *testing.T) {
	cases := []struct {
		msg        string
		left       bool
		kind, part string
		effect     string
		ok         bool
	}{
		{"custom node FilmGrain (\"grain\"): not translated, the grain will be missing", true, KindUntranslated, "FilmGrain (\"grain\")", "the grain will be missing", true},
		{"hires fix x2 with 4x: approximated, the picture is made once", true, KindApproximated, "hires fix x2 with 4x", "the picture is made once", true},
		{"image to image: the picture it started from is not in the file, give it as the scene's init_image", false, KindAsked, "image to image", "", true},
		{"clip skip 2 is not applied: Veritmo has no clip skip setting", false, KindUntranslated, "clip skip 2 is not applied", "", true},
		{"VHS_VideoCombine: the clip is saved as video/h264", false, "", "", "", false},
	}
	for _, c := range cases {
		e, ok := Classify(c.msg, c.left)
		if ok != c.ok || e.Kind != c.kind {
			t.Errorf("%q: %+v %v", c.msg, e, ok)
			continue
		}
		if ok && c.effect != "" && e.Effect != c.effect {
			t.Errorf("%q: effect %q", c.msg, e.Effect)
		}
	}
	if e, _ := Classify("custom node FilmGrain: not translated, x", true); e.What != "custom node" || e.Part != "FilmGrain" {
		t.Errorf("what and part: %+v", e)
	}
}

// A KSamplerAdvanced that starts at step 10 is reported as approximated and its entry says the whole run is sampled.
func TestStartAtStepIsApproximated(t *testing.T) {
	graph := `{
	 "1": {"class_type": "CheckpointLoaderSimple", "inputs": {"ckpt_name": "m.safetensors"}},
	 "2": {"class_type": "CLIPTextEncode", "inputs": {"text": "a fox", "clip": ["1", 1]}},
	 "3": {"class_type": "CLIPTextEncode", "inputs": {"text": "blurry", "clip": ["1", 1]}},
	 "4": {"class_type": "EmptyLatentImage", "inputs": {"width": 512, "height": 512, "batch_size": 1}},
	 "5": {"class_type": "KSamplerAdvanced", "inputs": {"model": ["1", 0], "positive": ["2", 0], "negative": ["3", 0], "latent_image": ["4", 0], "add_noise": "enable",
	   "noise_seed": 5, "steps": 30, "cfg": 7, "sampler_name": "euler", "scheduler": "normal", "start_at_step": 10, "end_at_step": 10000, "return_with_leftover_noise": "disable"}},
	 "6": {"class_type": "VAEDecode", "inputs": {"samples": ["5", 0], "vae": ["1", 2]}},
	 "7": {"class_type": "SaveImage", "inputs": {"images": ["6", 0], "filename_prefix": "x"}}}`
	res, err := Translate([]byte(graph))
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range res.Entries {
		if e.Kind == KindApproximated && strings.Contains(e.Effect, "whole run of 30 steps is sampled") && strings.HasPrefix(e.Part, "KSamplerAdvanced") {
			found = true
		}
	}
	if !found || !res.Differs {
		t.Errorf("entries: %+v differs=%v", res.Entries, res.Differs)
	}
}

// An unknown node is counted by class, never by its title, and a name that holds a path is not kept.
func TestUnknownNodesAreCountedByClass(t *testing.T) {
	graph := `{
	 "1": {"class_type": "CheckpointLoaderSimple", "inputs": {"ckpt_name": "m.safetensors"}},
	 "2": {"class_type": "CLIPTextEncode", "inputs": {"text": "my secret prompt", "clip": ["1", 1]}},
	 "4": {"class_type": "EmptyLatentImage", "inputs": {"width": 512, "height": 512, "batch_size": 1}},
	 "5": {"class_type": "KSampler", "inputs": {"model": ["1", 0], "positive": ["2", 0], "negative": ["2", 0], "latent_image": ["4", 0], "seed": 1, "steps": 20, "cfg": 7,
	   "sampler_name": "euler", "scheduler": "normal", "denoise": 1}},
	 "6": {"class_type": "FilmGrainFoo", "_meta": {"title": "my private title"}, "inputs": {"image": ["4", 0]}},
	 "8": {"class_type": "FilmGrainFoo", "inputs": {"image": ["4", 0]}},
	 "7": {"class_type": "SaveImage", "inputs": {"images": ["6", 0], "filename_prefix": "x"}}}`
	res, err := Translate([]byte(graph))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, u := range res.Unknown {
		got[u.Kind+":"+u.Name] = u.Count
	}
	if got["node:FilmGrainFoo"] < 1 {
		t.Errorf("unknown: %+v", res.Unknown)
	}
	for _, u := range res.Unknown {
		if strings.Contains(u.Name, "private") || strings.Contains(u.Name, "secret") {
			t.Errorf("a title or a prompt got into the counts: %+v", u)
		}
	}
	r := &Result{}
	r.CountUnknown(UnknownSetting, "/home/me/pic.png")
	r.CountUnknown(UnknownSetting, strings.Repeat("a", 200))
	r.CountUnknown(UnknownSetting, "Hires fix")
	r.CountUnknown(UnknownSetting, "Hires fix")
	if len(r.Unknown) != 1 || r.Unknown[0].Count != 2 {
		t.Errorf("filtering and counting: %+v", r.Unknown)
	}
}
