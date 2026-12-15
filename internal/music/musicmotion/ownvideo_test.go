package musicmotion

import (
	"reflect"
	"strings"
	"testing"
)

func TestOwnVideoSizeFollowsTheVideo(t *testing.T) {
	for name, tc := range map[string]struct {
		in         ClipInfo
		w, h, rate int
	}{
		"full hd":             {ClipInfo{Width: 1920, Height: 1080, FPS: 30}, 1920, 1080, 30},
		"a phone, portrait":   {ClipInfo{Width: 1080, Height: 1920, FPS: 30}, 1080, 1920, 30},
		"4:3":                 {ClipInfo{Width: 1440, Height: 1080, FPS: 25}, 1440, 1080, 24},
		"4K is drawn at 1920": {ClipInfo{Width: 3840, Height: 2160, FPS: 60}, 1920, 1080, 60},
		"4K portrait":         {ClipInfo{Width: 2160, Height: 3840, FPS: 30}, 1080, 1920, 30},
		"ntsc":                {ClipInfo{Width: 1280, Height: 720, FPS: 29.97}, 1280, 720, 30},
		"59.94":               {ClipInfo{Width: 1280, Height: 720, FPS: 59.94}, 1280, 720, 60},
		"odd sides are even":  {ClipInfo{Width: 721, Height: 405, FPS: 30}, 720, 404, 30},
		"unknown rate":        {ClipInfo{Width: 640, Height: 360}, 640, 360, 30},
		"more than 60":        {ClipInfo{Width: 1920, Height: 1080, FPS: 120}, 1920, 1080, 60},
		"a tie goes to 24":    {ClipInfo{Width: 640, Height: 360, FPS: 27}, 640, 360, 24},
		"never larger":        {ClipInfo{Width: 320, Height: 180, FPS: 24}, 320, 180, 24},
	} {
		w, h, r := OwnVideoSize(tc.in)
		if w != tc.w || h != tc.h || r != tc.rate {
			t.Errorf("%s: %dx%d@%d, want %dx%d@%d", name, w, h, r, tc.w, tc.h, tc.rate)
		}
	}
}

// A phone stores its video sideways and says so with a rotation: the piece must be portrait. A variable frame rate is told apart.
func TestClipInfoReadsTheRotationAndTheVariableRate(t *testing.T) {
	phone := `{"streams":[{"width":1920,"height":1080,"avg_frame_rate":"30/1","r_frame_rate":"30/1","side_data_list":[{"side_data_type":"Display Matrix","rotation":-90}]}],"format":{"duration":"12.5"}}`
	got, err := parseClipInfo([]byte(phone))
	if err != nil || got.Width != 1080 || got.Height != 1920 || got.VariableRate {
		t.Errorf("a phone video: %+v, %v", got, err)
	}
	old := `{"streams":[{"width":1920,"height":1080,"avg_frame_rate":"30/1","r_frame_rate":"30/1","tags":{"rotate":"90"}}],"format":{"duration":"3"}}`
	if got, _ := parseClipInfo([]byte(old)); got.Width != 1080 || got.Height != 1920 {
		t.Errorf("the rotate tag: %+v", got)
	}
	upsideDown := `{"streams":[{"width":1920,"height":1080,"avg_frame_rate":"30/1","r_frame_rate":"30/1","side_data_list":[{"rotation":180}]}],"format":{"duration":"3"}}`
	if got, _ := parseClipInfo([]byte(upsideDown)); got.Width != 1920 || got.Height != 1080 {
		t.Errorf("a half turn keeps the sides: %+v", got)
	}
	vfr := `{"streams":[{"width":1280,"height":720,"avg_frame_rate":"2997/100","r_frame_rate":"30000/1","tags":{}}],"format":{"duration":"9"}}`
	if got, _ := parseClipInfo([]byte(vfr)); !got.VariableRate {
		t.Errorf("a variable rate: %+v", got)
	}
	cfr := `{"streams":[{"width":1280,"height":720,"avg_frame_rate":"30000/1001","r_frame_rate":"30000/1001"}],"format":{"duration":"9"}}`
	if got, _ := parseClipInfo([]byte(cfr)); got.VariableRate {
		t.Errorf("a constant rate: %+v", got)
	}
}

func lockedScript(end float64) Script {
	item := NewOwnVideoItem("mi-video.mp4", end, 0.15)
	return Script{Video: []VideoItem{item}}
}

func TestCheckLockedKeepsTheItemOnThePicture(t *testing.T) {
	limit := func(VideoItem) float64 { return 20 }
	prev := lockedScript(20)
	change := func(f func(*VideoItem)) Script {
		s := lockedScript(20)
		f(&s.Video[0])
		return s
	}
	f := func(v float64) *float64 { return &v }
	for name, tc := range map[string]struct {
		next Script
		want string // "" is allowed
	}{
		"the same":            {lockedScript(20), ""},
		"shorter":             {change(func(it *VideoItem) { it.End = 12 }), ""},
		"the scrim":           {change(func(it *VideoItem) { it.Scrim = f(0.5) }), ""},
		"a transition":        {change(func(it *VideoItem) { it.TransitionSeconds = f(0.5) }), ""},
		"moved":               {change(func(it *VideoItem) { it.Start = 2 }), "cannot be moved"},
		"trimmed":             {change(func(it *VideoItem) { it.ClipStart = f(1) }), "clip_start cannot change"},
		"clip_end":            {change(func(it *VideoItem) { it.ClipEnd = f(10) }), "clip_end cannot change"},
		"re-speeded":          {change(func(it *VideoItem) { it.ClipSpeed = f(0.5) }), "clip_speed cannot change"},
		"another clip":        {change(func(it *VideoItem) { it.Clip = "otro.mp4" }), "clip cannot change"},
		"unlocked":            {change(func(it *VideoItem) { it.Locked = false }), "cannot be unlocked"},
		"longer than allowed": {change(func(it *VideoItem) { it.End = 25 }), "not lengthened"},
		"removed":             {Script{}, "cannot be removed"},
	} {
		err := CheckLocked(prev, tc.next, limit)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), `"own-video"`)):
			t.Errorf("%s: %v, want it to say %q and name the item", name, err, tc.want)
		}
	}
	// an item cannot be locked by a script: only the route does it
	plain := Script{Video: []VideoItem{{ID: "v1", Clip: "a.mp4", Start: 0, End: 5}}}
	forged := Script{Video: []VideoItem{{ID: "v1", Clip: "a.mp4", Start: 0, End: 5, Locked: true}}}
	if err := CheckLocked(plain, forged, limit); err == nil || !strings.Contains(err.Error(), "only the lyric-video route") {
		t.Errorf("a forged lock: %v", err)
	}
	if err := CheckLocked(plain, plain, limit); err != nil {
		t.Errorf("a script with no locked item is not affected: %v", err)
	}
}

// A new proposal keeps the locked item exactly as it was (still locked, same place and veil) and leaves the pieces over it able to show it.
func TestAProposalKeepsTheLockedItem(t *testing.T) {
	s := testScript() // pieces 0-10 and 10-20
	s.Pieces[0].Part, s.Pieces[0].Params = "sunburst", nil
	item := NewOwnVideoItem("mi-video.mp4", 20, 0.15)
	notes := KeepTrack(&s, []VideoItem{item}, carryCatalog(), LevelSimple)
	if len(s.Video) != 1 || !reflect.DeepEqual(s.Video[0], item) || !s.Video[0].Locked {
		t.Fatalf("the locked item was changed: %+v (notes %v)", s.Video, notes)
	}
	if main, _ := carryCatalog().Get(s.Pieces[0].Part); !main.OverVideo {
		t.Errorf("the part %q over the video does not leave it visible", s.Pieces[0].Part)
	}
	if err := CheckLocked(Script{Video: []VideoItem{item}}, s, func(VideoItem) float64 { return 20 }); err != nil {
		t.Errorf("the script a proposal makes is refused as a change of the item: %v", err)
	}
}
