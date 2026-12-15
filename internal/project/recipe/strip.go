package recipe

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/genmeta"
)

// generationKeys are the text keywords that say how a picture was made, written by Veritmo, stable-diffusion.cpp, A1111 or ComfyUI.
var generationKeys = map[string]bool{
	KeyParameters: true, KeyRecipe: true, KeyDataset: true, "prompt": true, "workflow": true, "Comment": true,
	"invokeai_metadata": true, "invokeai_graph": true, "sd-metadata": true, "Dream": true, "Software": true,
}

// StripPNGFile removes from a PNG what says how it was made: the layers of this program and the text of the tools that wrote their own (A1111's parameters,
// ComfyUI's prompt and workflow). With all, every text chunk goes (the title, the author, the description too). The file is rewritten only when something was
// removed.
func StripPNGFile(path string, all bool) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, n, err := StripPNG(data, all)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if n == 0 {
		return nil
	}
	return replaceFile(path, out)
}

// StripPNG is StripPNGFile on bytes; it returns the number of chunks removed.
func StripPNG(data []byte, all bool) ([]byte, int, error) {
	if len(data) < 8 || string(data[:8]) != pngSignature {
		return nil, 0, errors.New("not a PNG")
	}
	var out bytes.Buffer
	out.Grow(len(data))
	out.WriteString(pngSignature)
	pos, removed := 8, 0
	for pos+8 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		typ := string(data[pos+4 : pos+8])
		end := pos + 8 + n + 4
		if n < 0 || end < pos || end > len(data) {
			return nil, 0, errors.New("the PNG is truncated")
		}
		drop := false
		if typ == "tEXt" || typ == "iTXt" || typ == "zTXt" {
			body := data[pos+8 : pos+8+n]
			if i := bytes.IndexByte(body, 0); i > 0 && (all || generationKeys[string(body[:i])]) {
				drop = true
			}
		}
		if typ == "eXIf" && all {
			drop = true
		}
		if drop {
			removed++
		} else {
			out.Write(data[pos:end])
		}
		pos = end
		if typ == "IEND" {
			break
		}
	}
	return out.Bytes(), removed, nil
}

// StripVideoFile removes from a video the layers of this program and, with all, every tag of the container; without all the comment is taken out too when it is
// a generation text (stable-diffusion.cpp's) or an edit mark of this program. The streams are copied, not re-encoded.
func StripVideoFile(ctx context.Context, r runner.CommandRunner, path string, all bool) error {
	tags, err := genmeta.ReadVideoTags(ctx, r, path)
	if err != nil {
		return err
	}
	keep := map[string]string{}
	changed := false
	for k, v := range tags {
		lk := strings.ToLower(k)
		switch {
		case all, lk == videoKey(KeyRecipe), lk == videoKey(KeyDataset), lk == "parameters":
			changed = true
		case (lk == "comment" || lk == "description") && (strings.Contains(v, "Steps:") || strings.HasPrefix(v, "{") || strings.Contains(v, "mo-extended=")):
			changed = true
		case lk == "encoder" || lk == "major_brand" || lk == "minor_version" || lk == "compatible_brands":
			// the container's own, written again by ffmpeg
		default:
			keep[k] = v
		}
	}
	if !changed {
		return nil
	}
	dir := filepath.Dir(path)
	meta, err := os.CreateTemp(dir, ".strip-meta-*.txt")
	if err != nil {
		return err
	}
	defer os.Remove(meta.Name())
	if _, err := meta.WriteString(ffmetadata(keep)); err != nil {
		meta.Close()
		return err
	}
	meta.Close()
	ext := filepath.Ext(path)
	tmp := strings.TrimSuffix(path, ext) + ".strip" + ext
	defer os.Remove(tmp)
	args := []string{"-y", "-v", "error", "-i", path, "-i", meta.Name(), "-map", "0", "-map_metadata", "1", "-map_chapters", "-1", "-c", "copy"}
	if ext == ".mp4" || ext == ".mov" || ext == ".m4v" {
		args = append(args, "-movflags", "+use_metadata_tags+faststart")
	}
	args = append(args, "-fflags", "+bitexact", "-flags:v", "+bitexact", "-flags:a", "+bitexact", tmp)
	if _, err := r.Run(ctx, "ffmpeg", args); err != nil {
		return fmt.Errorf("%s: ffmpeg could not strip the tags: %w", filepath.Base(path), err)
	}
	if fi, err := os.Stat(tmp); err != nil || fi.Size() == 0 {
		return fmt.Errorf("%s: ffmpeg wrote no file", filepath.Base(path))
	}
	return os.Rename(tmp, path)
}
