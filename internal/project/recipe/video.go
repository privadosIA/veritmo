package recipe

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/genmeta"
)

// videoKey is the tag a layer is kept under in a video container (design D2): lower-case with underscores for MP4 and MOV.
func videoKey(key string) string { return strings.ReplaceAll(key, ".", "_") }

// WriteVideo puts the layers in the tags of the MP4 (or MOV, or WebM) at path without re-encoding: ffmpeg copies every stream and reads the tags from a
// metadata file, so a value over the length of a command line is no problem. The tags the file already had are kept (a mark a model wrote, the comment of
// stable-diffusion.cpp), except those being written. The file is replaced only when ffmpeg succeeded.
func WriteVideo(ctx context.Context, r runner.CommandRunner, path string, texts map[string]string) error {
	if len(texts) == 0 {
		return nil
	}
	tags, _ := genmeta.ReadVideoTags(ctx, r, path) // a file that cannot be probed is written without its old tags
	merged := map[string]string{}
	for k, v := range tags {
		merged[k] = v
	}
	for k, v := range texts {
		enc, err := EncodeValue(v)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		if k == KeyParameters {
			if merged["comment"] == "" { // an existing comment (stable-diffusion.cpp's text, a mark of an edit) stays
				merged["comment"] = enc
			}
			continue
		}
		merged[videoKey(k)] = enc
	}
	dir := filepath.Dir(path)
	meta, err := os.CreateTemp(dir, ".recipe-meta-*.txt")
	if err != nil {
		return err
	}
	defer os.Remove(meta.Name())
	if _, err := meta.WriteString(ffmetadata(merged)); err != nil {
		meta.Close()
		return err
	}
	if err := meta.Close(); err != nil {
		return err
	}
	ext := filepath.Ext(path)
	tmp := strings.TrimSuffix(path, ext) + ".recipe" + ext
	defer os.Remove(tmp)
	args := []string{"-y", "-v", "error", "-i", path, "-i", meta.Name(), "-map", "0", "-map_metadata", "1", "-c", "copy"}
	if ext == ".mp4" || ext == ".mov" || ext == ".m4v" {
		args = append(args, "-movflags", "+use_metadata_tags+faststart")
	}
	args = append(args, tmp)
	if _, err := r.Run(ctx, "ffmpeg", args); err != nil {
		return fmt.Errorf("%s: ffmpeg could not write the tags: %w", filepath.Base(path), err)
	}
	if fi, err := os.Stat(tmp); err != nil || fi.Size() == 0 {
		return fmt.Errorf("%s: ffmpeg wrote no file", filepath.Base(path))
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	_ = os.Chmod(tmp, mode)
	return os.Rename(tmp, path)
}

// ffmetadata writes the tags in ffmpeg's metadata file format (";FFMETADATA1", `key=value` lines, `= ; # \` and newlines escaped with a backslash).
func ffmetadata(tags map[string]string) string {
	var b strings.Builder
	b.WriteString(";FFMETADATA1\n")
	esc := strings.NewReplacer(`\`, `\\`, "=", `\=`, ";", `\;`, "#", `\#`, "\n", `\`+"\n")
	for k, v := range tags {
		b.WriteString(esc.Replace(k))
		b.WriteByte('=')
		b.WriteString(esc.Replace(v))
		b.WriteByte('\n')
	}
	return b.String()
}

// ReadVideo reads the layers of a video file through ffprobe; a file with none yields an empty blob.
func ReadVideo(ctx context.Context, r runner.CommandRunner, path string) (Blob, error) {
	tags, err := genmeta.ReadVideoTags(ctx, r, path)
	if err != nil {
		return Blob{}, err
	}
	return BlobFromTags(tags), nil
}

// BlobFromTags reads the layers out of container tags (keys matched without case).
func BlobFromTags(tags map[string]string) Blob {
	var b Blob
	for k, v := range tags {
		switch strings.ToLower(k) {
		case videoKey(KeyRecipe):
			if s, err := DecodeValue(v); err == nil {
				b.Recipe = s
			}
		case videoKey(KeyDataset):
			if s, err := DecodeValue(v); err == nil {
				b.Dataset = s
			}
		case "workflow":
			if strings.HasPrefix(strings.TrimSpace(v), "{") && b.Workflow == "" {
				b.Workflow = v
			}
		case "comment", "description", "parameters", "prompt":
			if strings.HasPrefix(strings.TrimSpace(v), "{") && strings.Contains(v, "class_type") && b.Comfy == "" {
				b.Comfy = v // a graph of ComfyUI (VHS_VideoCombine and SaveVideo keep it in the tags)
				continue
			}
			// the text of stable-diffusion.cpp, when it is a parameters text and not another comment
			if b.Parameters == "" && strings.Contains(v, "Steps:") {
				b.Parameters = v
			}
		}
	}
	return b
}
