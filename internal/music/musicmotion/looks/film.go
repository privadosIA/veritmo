package looks

// The film of a whole song, drawn scene by scene (add-film-looks D5): the page of a scene holds the kit, that scene and the next one (a join draws
// both) and how the one before ended. Its key in the cache is the page: changing one scene draws again that one and the one before it.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"veritmo/internal/music/musicmotion/fonts"
	"veritmo/internal/video/motion"
)

// Shown is how a scene ends, for the one that follows: its shot, its main piece and the pieces it had.
type Shown struct {
	Shot string   `json:"shot"`
	Main string   `json:"main"`
	Kept []string `json:"kept"`
	// View is where the camera of a scene in a set ends: the next one in the same set goes on from there.
	View *View `json:"view,omitempty"`
}

// View is a view of a set: the point looked at, how many metres the picture is tall and from where.
type View struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Z    float64 `json:"z"`
	H    float64 `json:"H"`
	Yaw  float64 `json:"yaw"`
	Tilt float64 `json:"tilt"`
}

// Downbeats are the beats that start a bar, of four. base is the number in its whole song of the first of the beats: 0 for a whole song; an
// excerpt may begin in the middle of a bar.
func Downbeats(beats []float64, base int) []float64 {
	var out []float64
	for i, b := range beats {
		if (i+base)%4 == 0 {
			out = append(out, b)
		}
	}
	return out
}

// SongOf is the song of the film of a plan: its scenes with their words, and the beats of the song.
func SongOf(plan Plan, duration, bpm float64, beats []float64) Song {
	s := Song{Duration: duration, BPM: bpm, Beats: beats, NoLetter: !plan.Lettered(), Bare: plan.Bare, BareWord: plan.BareWord, Moves: plan.Moves}
	s.Downbeats = Downbeats(beats, 0)
	for _, sc := range plan.Scenes {
		one := Scene{Start: sc.Start, End: sc.End, Metaphor: sc.Metaphor, Lines: sc.Read(), Set: sc.Set, Light: sc.Light}
		if plan.Lettered() {
			one.Type = styleOf(plan.Look, sc.Light, plan.Lettering.over(sc.Lettering))
		}
		if sc.Set != "" && len(sc.Objects) > 0 {
			one.Objects, one.Does, one.Pair, one.Shot, one.Word = sc.Objects, sc.Does, sc.Pair, sc.Shot, sc.Word
		}
		s.Scenes = append(s.Scenes, one)
	}
	if n := len(s.Scenes); n > 0 {
		s.Scenes[n-1].End = duration
	}
	return s
}

type filmSong struct {
	Song
	Offset float64          `json:"offset"`
	Only   []int            `json:"only"`
	Before map[string]Shown `json:"before,omitempty"`
}

// ScenePage is the page of scene i (from 0) of a film, timed from its own start. codes are the code of every scene; history how each ends (see
// History), of which only the one before is carried.
func ScenePage(look string, song Song, codes []string, i int, history []Shown) (motion.Page, error) {
	if i < 0 || i >= len(song.Scenes) {
		return motion.Page{}, fmt.Errorf("there is no scene %d", i+1)
	}
	kit, ok := Kits[look]
	if !ok {
		return motion.Page{}, fmt.Errorf("there is no look %q", look)
	}
	cut := song
	cut.Scenes = slices.Clone(song.Scenes)
	own := make([]string, len(song.Scenes))
	for k := range cut.Scenes {
		cut.Scenes[k].Metaphor = ""
		if k != i && k != i+1 {
			cut.Scenes[k].Lines, cut.Scenes[k].Type = nil, nil
			cut.Scenes[k].Objects, cut.Scenes[k].Does, cut.Scenes[k].Pair, cut.Scenes[k].Shot, cut.Scenes[k].Word = nil, "", false, "", ""
			continue
		}
		if k < len(codes) {
			own[k] = codes[k]
		}
	}
	f := filmSong{Offset: song.Scenes[i].Start, Only: []int{i, i + 1}}
	if i > 0 && i-1 < len(history) {
		f.Before = map[string]Shown{fmt.Sprint(i - 1): history[i-1]}
	}
	p, err := pageWith(look, kit, cut, own, func(s Song) any { f.Song = s; return f })
	if err != nil {
		return motion.Page{}, err
	}
	p.Duration = song.Scenes[i].End - song.Scenes[i].Start
	return p, nil
}

// History runs every scene of a film without drawing it and says how each one ends. It takes a browser and about a second.
func History(ctx context.Context, browser, look string, song Song, codes []string) ([]Shown, error) {
	if _, ok := Kits[look]; !ok {
		return nil, fmt.Errorf("there is no look %q", look)
	}
	data, err := json.Marshal(noNil(song))
	if err != nil {
		return nil, err
	}
	used, alias := drawingsOf(look, strings.Join(codes, "\n"))
	var html strings.Builder
	named, _ := json.Marshal(used)
	aliases, _ := json.Marshal(alias)
	names, _ := json.Marshal(Pieces(look))
	moves, _ := json.Marshal(takesFor(strings.Join(codes, "\n")+doesOf(song), song.Moves))
	w, h, frame := frameOf(song)
	fmt.Fprintf(&html, `<!doctype html><html><head><meta charset="utf-8"></head><body><script>%s</script><script>%s</script><script>%s</script><script>%s Looks.drawings = %s; Looks.alias = %s; Looks.takes = %s;</script><script>%s</script>`, runtime, shots, sets, frame, named, aliases, moves, figureKit)
	for i := range song.Scenes {
		body := ""
		if i < len(codes) {
			body = codes[i]
		}
		fmt.Fprintf(&html, "<script>Looks.scene(%d, function (look, scene) {\n%s\n});</script>", i, body)
	}
	fmt.Fprintf(&html, "<script>var told = Looks.history(%s, %s); window.__seek = function () { window.__history = told; };</script></body></html>", data, names)
	s, err := motion.Open(ctx, browser, motion.Page{HTML: html.String(), Width: w, Height: h, Duration: 1}, motion.Limits{Frame: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	defer s.Close()
	if _, err := s.Frame(ctx, 0); err != nil {
		return nil, err
	}
	var out []Shown
	err = s.EvalJSON(ctx, "JSON.stringify(window.__history)", &out)
	return out, err
}

const lookMark = `<meta name="veritmo-look" content="`

// Extend gives a stored page of a look what it asks for: its letters, three.js and, for the miniature, WebGL on the CPU. Another page is left
// as it is. It is what the render, the frame and the review do with a page read from a file.
func Extend(page *motion.Page) {
	_, rest, ok := strings.Cut(page.HTML, lookMark)
	if !ok {
		return
	}
	name, _, ok := strings.Cut(rest, `"`)
	kit, known := Kits[name]
	if !ok || !known {
		return
	}
	page.GPU = kit.Three
	fill(page)
	before := page.Resource
	page.Resource = func(url string) ([]byte, string, bool) {
		if b, kind, ok := resourceOf(kit, url); ok {
			return b, kind, true
		}
		if before != nil {
			return before(url)
		}
		return nil, "", false
	}
}

// fill makes a page of another size than the frame the kits are laid out in, and of its proportion, be drawn in that frame and captured as many
// times as large: without it the drawing stays in the top left corner of a larger picture.
func fill(page *motion.Page) {
	w, h := Width, Height
	if page.Height > page.Width {
		w, h = h, w
	}
	if page.Width > 0 && page.Width != w && page.Width*h == page.Height*w {
		page.Scale = float64(page.Width) / float64(w)
		page.Width, page.Height = w, h
	}
}

func resourceOf(kit Kit, url string) ([]byte, string, bool) {
	if url == fontsURL+kit.Font.Pack {
		b, err := fonts.ReadFile(kit.Font.Pack, kit.Font.Weight)
		return b, "font/woff2", err == nil
	}
	if face, ok := strings.CutPrefix(url, fontsURL+"face/"); ok { // a typeface a letter is written in
		pack, weight, _ := strings.Cut(face, "/")
		n, _ := strconv.Atoi(weight)
		b, err := fonts.ReadFile(pack, n)
		return b, "font/woff2", err == nil
	}
	if kit.Three && url == threeURL {
		return three, "text/javascript", true
	}
	return nil, "", false
}

var faceAsked = regexp.MustCompile(regexp.QuoteMeta(fontsURL) + `face/[a-z-]+/[0-9]+\)`)

// Standalone is a page of a look with what it asks for written inside it, to be shown where nothing answers its requests (a dashboard's frame,
// whose content policy lets only inline scripts run).
func Standalone(html string) string {
	html = strings.Replace(html, `<script src="`+threeURL+`"></script>`, "<script>"+string(three)+"</script>", 1)
	var asked []string
	for _, kit := range Kits {
		asked = append(asked, fontsURL+kit.Font.Pack+")")
	}
	for _, m := range faceAsked.FindAllString(html, -1) {
		asked = append(asked, m)
	}
	for _, url := range asked {
		url = strings.TrimSuffix(url, ")")
		if !strings.Contains(html, url+")") {
			continue
		}
		for _, kit := range Kits {
			if b, kind, ok := resourceOf(kit, url); ok {
				html = strings.ReplaceAll(html, url+")", "data:"+kind+";base64,"+base64.StdEncoding.EncodeToString(b)+")")
				break
			}
		}
	}
	return html
}

// noNil gives the script lists where the song has none.
func noNil(song Song) Song {
	song.Scenes = slices.Clone(song.Scenes)
	for i := range song.Scenes {
		if song.Scenes[i].Lines == nil {
			song.Scenes[i].Lines = []Line{} // a scene where nobody sings
		}
	}
	if song.Beats == nil {
		song.Beats = []float64{}
	}
	if song.Downbeats == nil {
		song.Downbeats = []float64{}
	}
	return song
}
