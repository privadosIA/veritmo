package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/separate"
	"veritmo/internal/music/songmap"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/platform/runner"
)

const songUsage = `Usage: veritmo song chop <song> [--map song_map.json] [--by auto|line|section|fixed] [--every seconds] [--keep-edits] [--min 4] [--max 8] [--target seconds] [--out folder] [--size 1280x720] [--fps 25] [--audio aac|pcm] [--vocals voice.wav] [--json]

Cuts a song into logical pieces and writes, in the folder (<song>-pieces next to where you run it by default), for each piece a numbered MP4 with a
black picture and the piece's audio (001.mp4, 002.mp4...), a lossless WAV of the same audio (001.wav...) and a pieces.json with their times,
sections, lines and words. Played one after another they are the whole song: the pieces share their boundary sample, and the WAVs put one after
another are the song's audio to the byte (it checks that, and that each MP4 has the frames its piece says). AAC adds a few milliseconds of encoder delay
at the start of every MP4, so playing the MP4s one after another in a player may click at the joins; the WAVs are exact. preview.mov joins all the
pieces with the song's own audio under the pictures: it has no click. With --audio pcm the pieces are NNN.mov with uncompressed audio (for editing
programs): pasted one after another they play the song to the sample, with no click, in bigger files.

The pieces last between --min and --max seconds (4 and 8 by default) and start where a line is sung, at a pause inside a line longer than a piece, on a
bar where nothing is sung or at a clear change of loudness, on the nearest beat when that moves no word. --map is the song map of a music-motion piece of
the song (the "song_map" of GET /api/music-motion/pieces/{id}) whose words were heard; without it the song is cut on its beats and its loudness and
the report says the words were not heard. Files of an earlier chop in the folder (NNN.wav, NNN.mp4, pieces.json) are replaced; nothing else is touched.
--map also says which written lines were not sung as written (the music model may skip or squeeze lines): their words are guesses, so the cuts there do
not follow them, and the pieces over them are marked doubtful. --vocals is the separated voice of the song (a mono 16-bit WAV, the vocals-16k.wav kept
with a piece): with it the cuts in those stretches follow where the voice starts, and the result says how many cuts fall at a start of the voice.
--by says how the song is cut: auto (the default, between --min and --max), line (one piece per sung line), section (one per section) or fixed (every
--every seconds, on the nearest beat); the last three ignore the limits. Cuts made by hand with "veritmo song edit" are replaced by a new chop unless --keep-edits.
Needs ffmpeg and, to check the durations, ffprobe.

To change the cuts of a chop by hand: veritmo song edit <folder> --song <song> (--split N:SECONDS | --move N:SECONDS | --join N | --delete-cut N) [--no-snap]

Flags:
`

// runSong implements `veritmo song chop` and `veritmo song edit`.
func runSong(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "edit" {
		return runSongEdit(args[1:], stdout, stderr)
	}
	if len(args) == 0 || args[0] != "chop" {
		fmt.Fprint(stderr, songUsage)
		return 2
	}
	fs := flag.NewFlagSet("song chop", flag.ContinueOnError)
	fs.SetOutput(stderr)
	mapFile := fs.String("map", "", "the song map (JSON) of a piece of this song, to cut at the words that were heard")
	minS := fs.Float64("min", 0, "the shortest piece in seconds (4 by default)")
	maxS := fs.Float64("max", 0, "the longest piece in seconds (8 by default)")
	target := fs.Float64("target", 0, "the length the cuts aim at, between the two (their mean by default)")
	out := fs.String("out", "", "the folder to write to (<song>-pieces by default)")
	size := fs.String("size", chop.DefaultSize, "the picture of the MP4s, WIDTHxHEIGHT (both even)")
	fps := fs.Int("fps", chop.DefaultFPS, "the frame rate of the MP4s")
	by := fs.String("by", "auto", "how to cut: auto (between --min and --max), line (one piece per sung line), section (one per section) or fixed (every --every seconds)")
	every := fs.Float64("every", 0, "the length of a piece for --by fixed, in seconds")
	keep := fs.Bool("keep-edits", false, "keep the cuts made by hand with song edit in the earlier chop of the song")
	vocals := fs.String("vocals", "", "the separated voice of the song (a mono 16-bit WAV), to cut where the voice starts when the words were not sung as written")
	tail := fs.String("tail", "trim", "what to do with a silent end of the song (more than 1 s under -50 dBFS): trim leaves it out of the pieces, outro keeps it as the last piece")
	audio := fs.String("audio", "aac", "the audio of the pieces: aac (NNN.mp4) or pcm (NNN.mov, uncompressed, to edit them without clicks at the joins)")
	asJSON := fs.Bool("json", false, "print pieces.json instead of the summary")
	fs.Usage = func() { fmt.Fprint(stderr, songUsage); fs.PrintDefaults() }
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	// The flags may come after the song too (`song chop cancion.mp3 --out piezas`): flag stops at the first argument that is not one.
	if fs.NArg() == 0 {
		fs.Usage()
		return 2
	}
	song := fs.Arg(0)
	if rest := fs.Args()[1:]; len(rest) > 0 {
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		if fs.NArg() != 0 {
			fs.Usage()
			return 2
		}
	}
	if _, err := os.Stat(song); err != nil {
		fmt.Fprintf(stderr, "song chop: %v\n", err)
		return 1
	}
	for _, b := range []string{"ffmpeg"} {
		if _, err := exec.LookPath(b); err != nil {
			fmt.Fprintf(stderr, "song chop: %s is needed and was not found\n", b)
			return 1
		}
	}
	dir := *out
	if dir == "" {
		dir = strings.TrimSuffix(filepath.Base(song), filepath.Ext(song)) + "-pieces"
	}
	opts := chop.Options{Audio: song, Dir: dir, Min: *minS, Max: *maxS, Target: *target, Size: *size, FPS: *fps, AudioCodec: *audio, Way: *by, EverySeconds: *every, Tail: *tail, Run: runner.NewExecRunner()}
	if *keep {
		opts.KeepCuts = chop.HandCuts(dir)
	}
	var notes []string
	if *mapFile != "" {
		tm, note, err := timingOfMap(song, *mapFile)
		if err != nil {
			fmt.Fprintf(stderr, "song chop: %v\n", err)
			return 1
		}
		opts.Timing = tm
		if note != "" {
			notes = append(notes, note)
		}
	}
	if *vocals != "" {
		env, err := separate.EnvelopeFile(*vocals)
		if err != nil {
			fmt.Fprintf(stderr, "song chop: %v\n", err)
			return 1
		}
		if opts.Timing == nil {
			opts.Timing = &videoclip.Timing{}
		}
		opts.Timing.Onsets = env.Onsets()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	m, err := chop.Chop(ctx, opts)
	if err != nil {
		fmt.Fprintf(stderr, "song chop: %v\n", err)
		return 1
	}
	m.Cut.Notes = append(notes, m.Cut.Notes...)
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(m)
		return 0
	}
	fmt.Fprintf(stdout, "%d pieces of %s (%.1f s) written to %s, cut %s between %.4g and %.4g s\n", len(m.Pieces), m.Song, m.Seconds, dir, m.Cut.By, m.Cut.Min, m.Cut.Max)
	for _, p := range m.Pieces {
		fmt.Fprintf(stdout, "  %s  %7.2f-%7.2f  %5.2f s  %-9s %s\n", p.File, p.Start, p.End, p.Seconds, p.Cut, firstLine(p))
	}
	fmt.Fprintf(stdout, "checks: samples %v, WAVs %v, %ss %s, preview %s (%s)\n", m.Checks.Samples, m.Checks.WAVs, strings.ToUpper(m.Container), m.Checks.MP4s, m.Checks.Preview, m.Preview)
	if o := m.Cut.Onsets; o != nil {
		fmt.Fprintf(stdout, "voice: %d of %d cuts fall within %.1f s of a start of the voice\n", o.Near, o.Cuts, o.WithinSeconds)
	}
	for _, n := range m.Cut.Notes {
		fmt.Fprintf(stdout, "note: %s\n", n)
	}
	return 0
}

func firstLine(p chop.Piece) string {
	if len(p.Lines) == 0 {
		return ""
	}
	return p.Lines[0].Text
}

// timingOfMap reads a song map and checks it belongs to the song: the words of a map that was not heard (only spread over the lyrics) are not used.
func timingOfMap(song, file string) (*videoclip.Timing, string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, "", err
	}
	audio, err := os.ReadFile(song)
	if err != nil {
		return nil, "", err
	}
	m, ok := songmap.Decode(raw, songmap.Key(audio))
	if !ok {
		return nil, "", fmt.Errorf("%s is not a song map of this song (another audio, or a map of an older version)", file)
	}
	tm := m.Timing()
	if !m.Heard() {
		tm.Words = nil
		return &tm, "the words of the song map were not heard (they were spread over the lyrics): they are not used for the cuts", nil
	}
	return &tm, "", nil
}

// runSongEdit implements `veritmo song edit <folder> --song <song> --split N:SEC | --move N:SEC | --join N | --delete-cut N`.
func runSongEdit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("song edit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	song := fs.String("song", "", "the song the pieces were cut from (required)")
	mapFile := fs.String("map", "", "the song map (JSON): its beats and words are places a cut snaps to")
	split := fs.String("split", "", "split piece N at a time: N:SECONDS")
	move := fs.String("move", "", "move the cut that starts piece N to a time: N:SECONDS")
	join := fs.Int("join", 0, "join piece N with the one after it")
	del := fs.Int("delete-cut", 0, "delete the cut that starts piece N")
	noSnap := fs.Bool("no-snap", false, "put the cut where you say, on a frame, instead of at the nearest word start or beat")
	fs.Usage = func() { fmt.Fprint(stderr, songUsage); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return 2
	}
	dir := fs.Arg(0)
	if rest := fs.Args()[1:]; len(rest) > 0 {
		if err := fs.Parse(rest); err != nil || fs.NArg() != 0 {
			fs.Usage()
			return 2
		}
	}
	var op chop.EditOp
	chosen := 0
	if *split != "" {
		chosen++
		var err error
		if op.Piece, op.At, err = pieceAndTime(*split); err != nil {
			fmt.Fprintf(stderr, "song edit: --split %v\n", err)
			return 2
		}
		op.Op = chop.OpSplit
	}
	if *move != "" {
		chosen++
		var err error
		if op.Piece, op.At, err = pieceAndTime(*move); err != nil {
			fmt.Fprintf(stderr, "song edit: --move %v\n", err)
			return 2
		}
		op.Op = chop.OpMove
	}
	if *join != 0 {
		chosen++
		op.Op, op.Piece = chop.OpJoin, *join
	}
	if *del != 0 {
		chosen++
		op.Op, op.Piece = chop.OpDeleteCut, *del
	}
	if *song == "" || chosen != 1 {
		fmt.Fprintln(stderr, "song edit: give --song and exactly one of --split, --move, --join and --delete-cut")
		return 2
	}
	op.NoSnap = *noSnap
	for _, b := range []string{"ffmpeg"} {
		if _, err := exec.LookPath(b); err != nil {
			fmt.Fprintf(stderr, "song edit: %s is needed and was not found\n", b)
			return 1
		}
	}
	opts := chop.Options{Audio: *song, Dir: dir, Run: runner.NewExecRunner()}
	if *mapFile != "" {
		tm, _, err := timingOfMap(*song, *mapFile)
		if err != nil {
			fmt.Fprintf(stderr, "song edit: %v\n", err)
			return 1
		}
		opts.Timing = tm
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	m, wrote, err := chop.Edit(ctx, opts, op)
	if err != nil {
		fmt.Fprintf(stderr, "song edit: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "%d pieces now; wrote %s\n", len(m.Pieces), strings.Join(wrote, ", "))
	for _, p := range m.Pieces {
		mark := ""
		if p.Cut == chop.CutHand {
			mark = "  <- by hand"
		}
		fmt.Fprintf(stdout, "  %s  %7.2f-%7.2f  %5.2f s  %-9s%s\n", p.File, p.Start, p.End, p.Seconds, p.Cut, mark)
	}
	fmt.Fprintf(stdout, "checks: samples %v, WAVs %v, %ss %s, preview %s\n", m.Checks.Samples, m.Checks.WAVs, strings.ToUpper(m.Container), m.Checks.MP4s, m.Checks.Preview)
	return 0
}

// pieceAndTime reads "N:SECONDS".
func pieceAndTime(s string) (int, float64, error) {
	a, b, ok := strings.Cut(s, ":")
	if !ok {
		return 0, 0, fmt.Errorf("must be N:SECONDS, the piece and the time (for example 5:1.8)")
	}
	n, err := strconv.Atoi(a)
	if err != nil {
		return 0, 0, fmt.Errorf("the piece %q is not a number", a)
	}
	t, err := strconv.ParseFloat(b, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("the time %q is not a number", b)
	}
	return n, t, nil
}
