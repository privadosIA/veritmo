package recipe

// file.go: the container-agnostic entry points of the recipe (change embed-generation-recipe, phase 2): what a file is by its content, reading its layers,
// stamping them at a level of privacy and taking them out, whatever the container (PNG, WebP, a video, MP3, WAV, FLAC, Ogg, GLB).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"veritmo/internal/platform/runner"
)

// ErrNotACarrier is the error of a file whose kind cannot carry a recipe.
var ErrNotACarrier = errors.New("this kind of file carries no recipe (PNG, WebP, MP4/MOV/WebM, MP3, WAV, FLAC, Ogg and GLB do)")

// Container is what a file is, read from its content and never from its name.
type Container string

// The containers a recipe can live in.
const (
	ContainerUnknown Container = ""
	ContainerPNG     Container = "png"
	ContainerWebP    Container = "webp"
	ContainerVideo   Container = "video" // MP4, MOV, WebM, MKV: tags written by ffmpeg
	ContainerMP3     Container = "mp3"
	ContainerWAV     Container = "wav"
	ContainerFLAC    Container = "flac"
	ContainerOgg     Container = "ogg"
	ContainerGLB     Container = "glb"
)

// Sniff says what a file is by its first bytes.
func Sniff(path string) (Container, error) {
	f, err := os.Open(path)
	if err != nil {
		return ContainerUnknown, err
	}
	defer f.Close()
	head := make([]byte, 16)
	n, _ := io.ReadFull(f, head)
	return SniffBytes(head[:n]), nil
}

// SniffBytes is Sniff on the first bytes of a file (16 are enough).
func SniffBytes(head []byte) Container {
	switch {
	case bytes.HasPrefix(head, []byte(pngSignature)):
		return ContainerPNG
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return ContainerWebP
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		return ContainerWAV
	case bytes.HasPrefix(head, []byte("glTF")):
		return ContainerGLB
	case bytes.HasPrefix(head, []byte("fLaC")):
		return ContainerFLAC
	case bytes.HasPrefix(head, []byte("OggS")):
		return ContainerOgg
	case bytes.HasPrefix(head, []byte("ID3")):
		return ContainerMP3
	case len(head) >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0 && head[1]&0x06 != 0:
		return ContainerMP3 // an MPEG audio frame with no tag in front
	case len(head) >= 12 && string(head[4:8]) == "ftyp", bytes.HasPrefix(head, []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return ContainerVideo
	}
	return ContainerUnknown
}

// ReadFile reads the layers a file carries, whatever it is. A file of a kind that cannot carry them is an error; one that carries none yields an empty blob.
func ReadFile(ctx context.Context, r runner.CommandRunner, path string) (Blob, error) {
	c, err := Sniff(path)
	if err != nil {
		return Blob{}, err
	}
	switch c {
	case ContainerPNG:
		return ReadPNG(path)
	case ContainerWebP:
		return ReadWebP(path)
	case ContainerVideo:
		return ReadVideo(ctx, r, path)
	case ContainerMP3, ContainerWAV, ContainerFLAC, ContainerOgg:
		return ReadAudio(ctx, r, path)
	case ContainerGLB:
		return ReadGLB(path)
	}
	return Blob{}, ErrNotACarrier
}

// StampFile gives a file its layers at the level of privacy, in the way its container keeps them: `parameters` only where the container has a place for
// it (PNG, WebP, video), the recipe and the dataset everywhere. At the level "none" it takes out what is there.
func StampFile(ctx context.Context, r runner.CommandRunner, path, level string, rec *Recipe, params string, dataset json.RawMessage) error {
	c, err := Sniff(path)
	if err != nil {
		return err
	}
	if c == ContainerUnknown {
		return fmt.Errorf("%s: %w", filepath.Base(path), ErrNotACarrier)
	}
	b, err := Build(level, rec, params, dataset)
	if err != nil {
		return err
	}
	if level == LevelNone {
		return StripFile(ctx, r, path, false)
	}
	texts := b.Texts()
	switch c {
	case ContainerPNG:
		return StampPNG(path, level, rec, params, dataset)
	case ContainerVideo:
		return StampVideo(ctx, r, path, level, rec, params, dataset)
	case ContainerWebP:
		return WriteWebP(path, texts)
	}
	delete(texts, KeyParameters) // audio and GLB have no place for the generation text of other tools
	if len(texts) == 0 {
		return nil
	}
	switch c {
	case ContainerMP3:
		return WriteMP3(path, texts)
	case ContainerWAV:
		return WriteWAV(path, texts)
	case ContainerFLAC, ContainerOgg:
		return WriteVorbis(ctx, r, path, texts)
	}
	return WriteGLB(path, texts)
}

// StripFile takes out of a file what says how it was made (with all, every text of the container too where the container has them), whatever it is.
func StripFile(ctx context.Context, r runner.CommandRunner, path string, all bool) error {
	c, err := Sniff(path)
	if err != nil {
		return err
	}
	switch c {
	case ContainerPNG:
		return StripPNGFile(path, all)
	case ContainerWebP:
		return StripWebP(path, all)
	case ContainerVideo:
		return StripVideoFile(ctx, r, path, all)
	case ContainerMP3, ContainerWAV, ContainerFLAC, ContainerOgg:
		return StripAudio(ctx, r, path)
	case ContainerGLB:
		return StripGLB(path)
	}
	return ErrNotACarrier
}
