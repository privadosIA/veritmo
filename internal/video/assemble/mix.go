package assemble

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// MixOptions describes how background music goes under the narration.
type MixOptions struct {
	Volume  float64 // linear gain of the music before ducking
	Fade    float64 // seconds of fade in and out
	Ducking bool    // lower the music while the narration speaks
	// Duration is the length of the video in seconds: where the fade out ends
	// and how far the looped music is cut.
	Duration float64
	// SampleRate is the rate of the mixed audio in Hz; zero is DefaultSampleRate (the one the clips are encoded at). A project whose music is a song gives the
	// song's own rate, so the mix does not resample it down (48 kHz stays 48 kHz).
	SampleRate int
	// SongMaster makes the music the only sound, untouched: no volume, fade, ducking, loudness normalisation or mixing with the audio of the video,
	// which is dropped (unless Under says otherwise). The music is not looped; it is encoded at the rate it has and cut to Duration.
	SongMaster bool
	// Under, in SongMaster, mixes the audio of the video under the song as it is (the scenes that asked to keep the sound of their clip lowered it already).
	Under bool
	// CutFade, in SongMaster, is the seconds of fade out at the end of the video (Duration) for a song that is cut there because it lasts more than the
	// video (the silent end of the song was left out): without it the cut would click. Zero for a song that ends where the video does.
	CutFade float64
	// AudioBitrate is the AAC bitrate ("256k"); empty is MasterAudioBitrate for a song master and DefaultAudioBitrate for any other mix.
	AudioBitrate string
}

// Bitrates of the mixed audio: the song of a videoclip is the master and gets more than the narration with music under it.
const (
	DefaultAudioBitrate = "192k"
	MasterAudioBitrate  = "256k"
)

// bitrate is the AAC bitrate of the mix.
func (o MixOptions) bitrate() string {
	switch {
	case o.AudioBitrate != "":
		return o.AudioBitrate
	case o.SongMaster:
		return MasterAudioBitrate
	}
	return DefaultAudioBitrate
}

// DefaultSampleRate is the rate of the audio of every clip and of a mix that is not told another.
const DefaultSampleRate = 44100

// rate is the sample rate of the mix.
func (o MixOptions) rate() int {
	if o.SampleRate <= 0 {
		return DefaultSampleRate
	}
	return o.SampleRate
}

// SupportedRate says whether the AAC encoder takes the rate: a music file at another rate is mixed at the default one.
func SupportedRate(hz int) bool {
	switch hz {
	case 16000, 22050, 24000, 32000, 44100, 48000, 64000, 88200, 96000:
		return true
	}
	return false
}

// Ducking and loudness constants, kept together because they were set by ear.
const (
	duckThreshold = 0.03 // sidechain level (linear) above which the music is lowered
	duckRatio     = 8
	duckAttackMS  = 20
	duckReleaseMS = 500
	targetLUFS    = -16
	truePeakDB    = -1.5
	loudRange     = 11
)

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// MixFilter returns the filtergraph that turns the video's narration (input
// 0) and the music (input 1) into the single audio stream "a".
func MixFilter(o MixOptions) string {
	if o.SongMaster {
		return masterFilter(o)
	}
	fade := o.Fade
	if fade*2 > o.Duration {
		fade = o.Duration / 2 // a short video cannot fade longer than half of itself
	}
	music := fmt.Sprintf("[1:a]aresample=%d,aformat=channel_layouts=stereo,volume=%s", o.rate(), num(o.Volume))
	if fade > 0 {
		music += fmt.Sprintf(",afade=t=in:st=0:d=%s,afade=t=out:st=%s:d=%s", num(fade), num(o.Duration-fade), num(fade))
	}
	var parts []string
	if o.Ducking {
		parts = append(parts,
			fmt.Sprintf("[0:a]aresample=%d,asplit=2[narr][side]", o.rate()),
			music+"[bg]",
			fmt.Sprintf("[bg][side]sidechaincompress=threshold=%s:ratio=%d:attack=%d:release=%d[duck]", num(duckThreshold), duckRatio, duckAttackMS, duckReleaseMS),
			"[narr][duck]amix=inputs=2:duration=first:normalize=0,"+loudnorm()+"[a]",
		)
	} else {
		parts = append(parts,
			fmt.Sprintf("[0:a]aresample=%d[narr]", o.rate()),
			music+"[bg]",
			"[narr][bg]amix=inputs=2:duration=first:normalize=0,"+loudnorm()+"[a]",
		)
	}
	return strings.Join(parts, ";")
}

// masterFilter is the filtergraph of a song that is the master: the song at its own rate and nothing else. With Under, the audio of the video is
// added below it as it comes (the sum is not normalised: the song keeps its level).
func masterFilter(o MixOptions) string {
	song := fmt.Sprintf("[1:a]aresample=%d", o.rate())
	if o.CutFade > 0 && o.Duration > o.CutFade {
		song += fmt.Sprintf(",afade=t=out:st=%s:d=%s", num(o.Duration-o.CutFade), num(o.CutFade))
	}
	if !o.Under {
		return song + "[a]"
	}
	return song + ",aformat=channel_layouts=stereo[song];" + fmt.Sprintf("[0:a]aresample=%d,aformat=channel_layouts=stereo[under];", o.rate()) +
		"[song][under]amix=inputs=2:duration=first:normalize=0[a]"
}

func loudnorm() string {
	return fmt.Sprintf("loudnorm=I=%d:TP=%s:LRA=%d", targetLUFS, num(truePeakDB), loudRange)
}

// BuildMixArgs returns the ffmpeg arguments that mix music under the
// narration of video into out. The video stream is copied; the audio is
// encoded like every clip (AAC 192k, stereo) at the rate of the options (44100 Hz unless told). The music is looped
// when it is shorter than the video.
func BuildMixArgs(video, music, out string, o MixOptions) []string {
	music1 := []string{"-stream_loop", "-1", "-i", music}
	if o.SongMaster {
		music1 = []string{"-i", music} // a song is not repeated to fill a longer video
	}
	args := append([]string{"-y", "-i", video}, music1...)
	args = append(args,
		"-filter_complex", MixFilter(o),
		"-map", "0:v",
		"-map", "[a]",
		"-c:v", "copy",
		"-c:a", "aac",
		"-b:a", o.bitrate(),
		"-ar", strconv.Itoa(o.rate()),
		"-ac", "2",
		"-movflags", "+faststart",
	)
	// The encoder pads the audio past the video; the file lasts what the video does. For the video of a chopped song nothing of the song is lost: its last piece
	// has the frames that cover the audio, so the video is never shorter than the song and -t only takes off the padding (the audio ends, silent, at the
	// last frame, less than one frame after the song). A video shorter than its music would lose the music's tail.
	if o.Duration > 0 {
		args = append(args, "-t", num(o.Duration))
	}
	return append(args, out)
}

// MixMusic runs the mix.
func MixMusic(ctx context.Context, runner CommandRunner, video, music, out string, o MixOptions) (string, error) {
	_, stderr, err := runner.Run(ctx, BuildMixArgs(video, music, out, o))
	if err != nil {
		return stderr, fmt.Errorf("mix: %w", err)
	}
	return "", nil
}

// ContainerTakesAudio says the MP4 container takes an audio stream of that codec (ffprobe's name) as it is.
func ContainerTakesAudio(codec string) bool {
	switch strings.ToLower(codec) {
	case "aac", "mp3", "opus", "alac", "flac":
		return true
	}
	return false
}

// OriginalSoundBitrate is what a sound that the container does not take is encoded at, once.
const OriginalSoundBitrate = "320k"

// BuildOriginalSoundArgs makes the arguments that lay the first audio stream of source under the picture of video, in place of the sound the video has: the
// picture is copied, the sound is copied too when copySound (the container takes its codec) and encoded once at OriginalSoundBitrate otherwise, and the file
// lasts seconds (the picture's length; 0 leaves the shorter stream to end it).
func BuildOriginalSoundArgs(video, source, out string, seconds float64, copySound bool) []string {
	args := []string{"-y", "-i", video, "-i", source, "-map", "0:v:0", "-map", "1:a:0", "-c:v", "copy"}
	if copySound {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", OriginalSoundBitrate)
	}
	args = append(args, "-movflags", "+faststart")
	if seconds > 0 {
		args = append(args, "-t", num(seconds))
	} else {
		args = append(args, "-shortest")
	}
	return append(args, out)
}

// UseOriginalSound runs BuildOriginalSoundArgs.
func UseOriginalSound(ctx context.Context, runner CommandRunner, video, source, out string, seconds float64, copySound bool) (string, error) {
	_, stderr, err := runner.Run(ctx, BuildOriginalSoundArgs(video, source, out, seconds, copySound))
	if err != nil {
		return stderr, fmt.Errorf("original sound: %w", err)
	}
	return "", nil
}
