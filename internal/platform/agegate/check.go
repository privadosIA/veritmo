package agegate

// check.go: what the gate does with a picture, a video and the outputs of an engine.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// judgeSide is the most pixels of the longer side a picture is judged at.
const judgeSide = 1280

var videoExt = map[string]bool{".mp4": true, ".mov": true, ".webm": true, ".mkv": true, ".avi": true, ".gif": true, ".m4v": true}

// Files lets pictures and videos through (a video is told by its name). The first one that does not pass stops it. A folder is the frames of a video.
func (g *Gate) Files(ctx context.Context, files ...string) (Cleared, error) {
	if g.Trusting {
		return Cleared{all: true}, nil
	}
	var out Cleared
	for _, f := range files {
		if f == "" {
			continue
		}
		if err := g.file(ctx, f, &out); err != nil {
			return Cleared{}, err
		}
	}
	return out, nil
}

func (g *Gate) file(ctx context.Context, path string, out *Cleared) error {
	name := NameOf(path) // what the person calls it: every refusal says so
	info, err := os.Stat(path)
	if err != nil {
		return &Unreadable{File: name, Err: err}
	}
	if info.IsDir() {
		return errors.New("a folder cannot be checked")
	}
	sha, err := SumFile(path)
	if err != nil {
		return &Unreadable{File: name, Err: err}
	}
	video := videoExt[strings.ToLower(filepath.Ext(path))]
	key, seconds := sha, 0.0
	if video {
		if seconds, err = g.duration(ctx, path); err != nil {
			return &Unreadable{File: name, Err: err}
		}
		if seconds == 0 || seconds > judgeWindow { // long, or of a length it does not say
			if r, ok := g.get(sha); !ok || (r.Verdict != Own && r.Verdict.passes()) {
				key = Sum([]byte(sha + everySecond))
			}
		}
	}
	if r, ok := g.known(ctx, key); ok {
		if !r.Verdict.passes() {
			return &Refused{File: name, Video: video, Minor: r.Verdict == Minor}
		}
		out.add(path, r.Verdict == Own)
		return nil
	}
	work, err := os.MkdirTemp("", "agegate-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	var frames []string
	if video {
		frames, err = g.videoFrames(ctx, path, work, seconds)
	} else {
		var one string
		one, err = g.shrink(ctx, path, work)
		frames = []string{one}
	}
	if err != nil {
		return &Unreadable{File: name, Err: err}
	}
	r, err := g.look(ctx, name, frames)
	if err != nil {
		return err
	}
	r.SHA256 = sha
	g.put(r)
	if key != sha {
		r.SHA256 = key
		g.put(r)
	}
	if !r.Verdict.passes() {
		return &Refused{File: name, Video: video, Minor: r.Verdict == Minor}
	}
	out.add(path, false)
	return nil
}

// look is the order of the design (D3): the detector, and the judge when it saw somebody or could not say.
func (g *Gate) look(ctx context.Context, name string, frames []string) (Record, error) {
	marked := frames
	var blind error // why the detector did not look
	if g.Detector == nil {
		blind = errors.New("there is none here")
	} else {
		scores, err := g.Detector.People(ctx, frames)
		switch {
		case err != nil:
			blind = err
		case len(scores) != len(frames):
			blind = fmt.Errorf("it answered for %d of %d pictures", len(scores), len(frames))
		default:
			marked = nil
			for i, s := range scores {
				if s >= Threshold {
					marked = append(marked, frames[i])
				}
			}
			if len(marked) == 0 {
				return Record{Verdict: Nobody, Detector: g.nobodyBy()}, nil
			}
		}
	}
	if g.Judge == nil {
		return Record{}, &NoJudge{File: name, Err: errors.New("no model that passed the age test is set up"), Detector: blind}
	}
	id, err := g.Judge.ID(ctx)
	if err != nil {
		return Record{}, &NoJudge{File: name, Err: err, Detector: blind}
	}
	var sets [][][]byte
	for _, group := range windows(frames, marked) {
		var pictures [][]byte
		for _, f := range spread(group, judgeFrames) {
			data, err := os.ReadFile(f)
			if err != nil {
				return Record{}, err
			}
			pictures = append(pictures, data)
		}
		sets = append(sets, pictures)
	}
	v, err := g.Judge.Judge(ctx, sets...)
	if err != nil {
		return Record{}, fmt.Errorf("nothing was made from %q: its age check did not finish: %w", name, err)
	}
	return Record{Verdict: v, Model: id}, nil
}

// windows are the marked frames of each judgeWindow frames of all of them that have any.
func windows(all, marked []string) [][]string {
	at := map[string]int{}
	for i, f := range all {
		at[f] = i
	}
	var out [][]string
	last := -1
	for _, f := range marked {
		if w := at[f] / judgeWindow; w != last {
			out, last = append(out, nil), w
		}
		out[len(out)-1] = append(out[len(out)-1], f)
	}
	return out
}

// spread takes at most n of the list, evenly, the first and the last among them.
func spread(list []string, n int) []string {
	if len(list) <= n {
		return list
	}
	out := make([]string, n)
	for i := range out {
		out[i] = list[i*(len(list)-1)/(n-1)]
	}
	return out
}

func (g *Gate) shrink(ctx context.Context, path, work string) (string, error) {
	out := filepath.Join(work, "picture.png")
	if g.Runner == nil {
		return "", errors.New("there is no ffmpeg to read it with")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	scale := fmt.Sprintf("scale='if(gte(iw,ih),min(%[1]d,iw),-2)':'if(gte(iw,ih),-2,min(%[1]d,ih))'", judgeSide)
	if _, err := g.Runner.Run(ctx, "ffmpeg", []string{"-hide_banner", "-loglevel", "error", "-y", "-i", abs, "-vf", scale, "-frames:v", "1", out}); err != nil {
		return "", err
	}
	return out, nil
}

// duration is how long a video is, in seconds; 0 for one that does not say.
func (g *Gate) duration(ctx context.Context, path string) (float64, error) {
	if g.Runner == nil {
		return 0, errors.New("there is no ffmpeg to read it with")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, err
	}
	out, err := g.Runner.Run(ctx, "ffprobe", []string{"-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", abs})
	if err != nil {
		return 0, err
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || seconds <= 0 {
		return 0, nil
	}
	return seconds, nil
}

// videoFrames writes one frame a second of the whole video (of one that does not say its length, from the start), or detectorFrames spread over a
// longer one.
func (g *Gate) videoFrames(ctx context.Context, path, work string, seconds float64) ([]string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	fps := "1"
	if seconds > detectorFrames {
		fps = strconv.FormatFloat(detectorFrames/seconds, 'f', 6, 64)
	}
	if _, err := g.Runner.Run(ctx, "ffmpeg", []string{"-hide_banner", "-loglevel", "error", "-y", "-i", abs, "-an",
		"-vf", "fps=" + fps + ":round=up,scale='min(768,iw)':-2", "-frames:v", strconv.Itoa(detectorFrames), filepath.Join(work, "v%05d.png")}); err != nil {
		return nil, err
	}
	files, _ := filepath.Glob(filepath.Join(work, "v*.png"))
	sort.Strings(files)
	if len(files) == 0 {
		return nil, errors.New("no frame of the video could be read")
	}
	return files, nil
}

// Bytes lets a picture that is only in memory through.
func (g *Gate) Bytes(ctx context.Context, name string, data []byte) (Cleared, error) {
	if g.Trusting {
		return Cleared{all: true}, nil
	}
	work, err := os.MkdirTemp("", "agegate-in-*")
	if err != nil {
		return Cleared{}, err
	}
	defer os.RemoveAll(work)
	if name = filepath.Base(name); name == "." || name == "/" {
		name = "picture.png"
	}
	path := filepath.Join(work, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return Cleared{}, err
	}
	c, err := g.Files(ctx, path)
	if err != nil {
		return Cleared{}, err
	}
	out := Cleared{}
	out.add(bytesKey(Sum(data)), c.Own(path))
	return out, nil
}

// StrictPerson is the check of a tool that makes a person move: the judge of persons looks at the picture and the frames whatever is kept of them, and
// what passes covers files.
func (g *Gate) StrictPerson(ctx context.Context, picture []byte, frames [][]byte, files ...string) (cut string, ok Cleared, err error) {
	if g.Trusting {
		return "", Cleared{all: true}, nil
	}
	if g.Person == nil {
		return "", Cleared{}, errors.New("nothing was animated: there is nobody to check the age")
	}
	cut, err = g.Person.Check(ctx, picture, frames)
	if err != nil {
		return "", Cleared{}, err
	}
	for _, f := range files {
		if f != "" {
			ok.add(f, false)
		}
	}
	return cut, ok, nil
}

// Produced keeps an output as Veritmo's own when everything it was made from is (nothing: it was drawn from text). Anything else is not kept: it will be
// looked at like any file.
func (g *Gate) Produced(used Cleared, output string, inputs ...string) {
	if !used.Own(inputs...) {
		return
	}
	if sha, err := SumFile(output); err == nil {
		g.put(Record{SHA256: sha, Verdict: Own})
	}
}

// Same says that dst is src fitted, joined or cut by the program, with no engine that draws: what passed of src is kept for dst.
func (g *Gate) Same(src, dst string) {
	if from, err := SumFile(src); err == nil {
		g.Inherit(from, dst)
	}
}

// Inherit keeps for the file what is kept of the content it was before the program rewrote it (the recipe written in a picture changes its bytes).
func (g *Gate) Inherit(before, file string) {
	r, ok := g.get(before)
	if !ok || !r.Verdict.passes() {
		return
	}
	if sha, err := SumFile(file); err == nil && sha != before {
		r.SHA256 = sha
		g.put(r)
	}
}

// Keep records a content as Veritmo's own by its SHA-256: for the pictures drawn before the gate existed.
func (g *Gate) Keep(sha string) { g.put(Record{SHA256: sha, Verdict: Own}) }
