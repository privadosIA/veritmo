package recipe

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/genmeta"
)

// FLAC and Ogg (Vorbis, Opus): the layers are Vorbis comments `VERITMO_RECIPE` and `VERITMO_DATASET` (design D2). They are read here in pure Go with the
// bounds of an untrusted file and written through ffmpeg with a stream copy, the way WriteVideo does. ReadAudio and StripAudio choose the container of a
// file by its content.

const (
	oggHeaderBound  = 1 << 20 // the pages of an Ogg stream looked at for its comment header
	flacMaxBlocks   = 1024
	vorbisMaxFields = 1 << 16
)

// vorbisComments reads the layers out of a Vorbis comment block (vendor string, then `KEY=value` fields, without the framing bit of Vorbis).
func vorbisComments(b []byte) Blob {
	if len(b) < 4 {
		return Blob{}
	}
	vlen := int64(binary.LittleEndian.Uint32(b[:4]))
	if vlen > int64(len(b)-4) {
		return Blob{}
	}
	pos := 4 + int(vlen)
	if pos+4 > len(b) {
		return Blob{}
	}
	n := int64(binary.LittleEndian.Uint32(b[pos : pos+4]))
	pos += 4
	found := map[string]string{}
	for i := int64(0); i < n && i < vorbisMaxFields && pos+4 <= len(b); i++ {
		l := int64(binary.LittleEndian.Uint32(b[pos : pos+4]))
		pos += 4
		if l > int64(len(b)-pos) {
			break
		}
		field := b[pos : pos+int(l)]
		pos += int(l)
		if k, v, ok := bytes.Cut(field, []byte("=")); ok && layerKey(string(k)) != "" {
			found[string(k)] = strings.ToValidUTF8(string(v), "")
		}
	}
	return blobFromLayers(found)
}

// ReadFLAC reads the layers of a FLAC file from its VORBIS_COMMENT block, walking the metadata blocks by their headers (a block over genmeta.MaxInspect is
// skipped); a file with none, or one that does not parse, yields an empty blob.
func ReadFLAC(path string) (Blob, error) {
	f, err := os.Open(path)
	if err != nil {
		return Blob{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return Blob{}, err
	}
	head := make([]byte, id3HeaderLen)
	n, _ := f.ReadAt(head, 0)
	pos := int64(0)
	if _, _, size, ok := parseID3Header(head[:n]); ok { // a tag in front of the stream
		pos = int64(id3HeaderLen + size)
	}
	var magic [4]byte
	if _, err := f.ReadAt(magic[:], pos); err != nil || string(magic[:]) != "fLaC" {
		return Blob{}, nil
	}
	pos += 4
	for i := 0; i < flacMaxBlocks; i++ {
		var h [4]byte
		if _, err := f.ReadAt(h[:], pos); err != nil {
			break
		}
		last, typ := h[0]&0x80 != 0, h[0]&0x7f
		size := int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3])
		if pos+4+size > fi.Size() {
			break
		}
		if typ == 4 && size <= genmeta.MaxInspect {
			body := make([]byte, size)
			if _, err := f.ReadAt(body, pos+4); err != nil {
				break
			}
			return vorbisComments(body), nil
		}
		if last {
			break
		}
		pos += 4 + size
	}
	return Blob{}, nil
}

// ReadOgg reads the layers of an Ogg Vorbis or Opus file: the comment packet is put together from the pages of the first logical stream (at most 1 MiB of
// pages are read); a file with none, or one that does not parse, yields an empty blob.
func ReadOgg(path string) (Blob, error) {
	f, err := os.Open(path)
	if err != nil {
		return Blob{}, err
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, 64<<10)
	var serial uint32
	var packets [][]byte
	var cur []byte
	consumed := 0
	for first := true; len(packets) < 2; first = false {
		var h [27]byte
		if _, err := io.ReadFull(br, h[:]); err != nil || string(h[:4]) != "OggS" || h[4] != 0 {
			return Blob{}, nil
		}
		ser := binary.LittleEndian.Uint32(h[14:18])
		if first {
			serial = ser
		}
		table := make([]byte, h[26])
		if _, err := io.ReadFull(br, table); err != nil {
			return Blob{}, nil
		}
		bodyLen := 0
		for _, l := range table {
			bodyLen += int(l)
		}
		consumed += len(h) + len(table) + bodyLen
		if consumed > oggHeaderBound {
			return Blob{}, nil
		}
		body := make([]byte, bodyLen)
		if _, err := io.ReadFull(br, body); err != nil {
			return Blob{}, nil
		}
		if ser != serial {
			continue
		}
		off := 0
		for _, l := range table {
			cur = append(cur, body[off:off+int(l)]...)
			off += int(l)
			if l < 255 {
				packets = append(packets, cur)
				cur = nil
				if len(packets) == 2 {
					break
				}
			}
		}
	}
	switch p := packets[1]; {
	case bytes.HasPrefix(p, []byte("\x03vorbis")):
		return vorbisComments(p[7:]), nil
	case bytes.HasPrefix(p, []byte("OpusTags")):
		return vorbisComments(p[8:]), nil
	}
	return Blob{}, nil
}

// WriteVorbis puts the layers in the Vorbis comments of the .flac, .ogg or .opus file at path without re-encoding: ffmpeg copies every stream and reads the
// tags from a metadata file. The tags the file already had are kept, except the layers being written (in any case, with "." or "_"); a key whose value is ""
// is removed. The file is replaced only when ffmpeg succeeded.
func WriteVorbis(ctx context.Context, r runner.CommandRunner, path string, texts map[string]string) error {
	layers, err := layerValues(texts)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if len(layers) == 0 {
		return nil
	}
	ext := filepath.Ext(path)
	if ext != ".flac" {
		total := 0
		for _, v := range layers {
			total += len(v)
		}
		if total > oggHeaderBound-(8<<10) {
			return fmt.Errorf("%s: the recipe is too large for the comment header of an Ogg stream", filepath.Base(path))
		}
	}
	tags, codec := audioTags(ctx, r, path)
	merged := map[string]string{}
	for k, v := range tags {
		if lk := layerKey(k); lk != "" {
			if _, mine := layers[lk]; mine {
				continue
			}
		}
		merged[k] = v
	}
	for k, v := range layers {
		if v != "" {
			merged[strings.ToUpper(strings.ReplaceAll(k, ".", "_"))] = v
		}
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
	tmp := strings.TrimSuffix(path, ext) + ".recipe" + ext
	defer os.Remove(tmp)
	// The old comments are in the global tags of a FLAC and in the tags of the stream of an Ogg: all of them go to the global tags of the new file
	// (merged above) and the audio streams do not bring their own back. The muxer follows the content, not the name.
	args := []string{"-y", "-v", "error", "-i", path, "-i", meta.Name(), "-map", "0", "-map_metadata", "1", "-map_metadata:s:a", "-1", "-c", "copy"}
	switch codec {
	case "flac":
		args = append(args, "-f", "flac")
	case "vorbis":
		args = append(args, "-f", "ogg")
	case "opus":
		args = append(args, "-f", "opus")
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

// audioTags are the tags of an audio file as ffprobe shows them, those of the container and those of its audio streams (an Ogg keeps its comments in the
// stream), and the codec of the first audio stream. A file that cannot be probed has none.
func audioTags(ctx context.Context, r runner.CommandRunner, path string) (map[string]string, string) {
	out, err := r.Run(ctx, "ffprobe", []string{"-v", "error", "-show_entries", "format_tags:stream_tags:stream=codec_type,codec_name", "-of", "json", path})
	if err != nil || len(out) > genmeta.MaxInspect {
		return nil, ""
	}
	var doc struct {
		Format  struct{ Tags map[string]string } `json:"format"`
		Streams []struct {
			CodecType string            `json:"codec_type"`
			CodecName string            `json:"codec_name"`
			Tags      map[string]string `json:"tags"`
		} `json:"streams"`
	}
	if json.Unmarshal(out, &doc) != nil {
		return nil, ""
	}
	tags, codec := map[string]string{}, ""
	for k, v := range doc.Format.Tags {
		tags[k] = v
	}
	for _, s := range doc.Streams {
		if s.CodecType != "audio" {
			continue
		}
		if codec == "" {
			codec = s.CodecName
		}
		for k, v := range s.Tags {
			if _, dup := tags[k]; !dup {
				tags[k] = v
			}
		}
	}
	return tags, codec
}

// audioKind is the container of an audio file by its first bytes: "mp3", "wav", "flac", "ogg" or "".
func audioKind(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := make([]byte, 12)
	n, _ := io.ReadFull(f, h)
	h = h[:n]
	switch {
	case bytes.HasPrefix(h, []byte("ID3")):
		return "mp3", nil
	case len(h) >= 12 && string(h[:4]) == "RIFF" && string(h[8:12]) == "WAVE":
		return "wav", nil
	case bytes.HasPrefix(h, []byte("fLaC")):
		return "flac", nil
	case bytes.HasPrefix(h, []byte("OggS")):
		return "ogg", nil
	case len(h) >= 2 && h[0] == 0xFF && h[1]&0xE0 == 0xE0 && h[1]&0x06 != 0:
		return "mp3", nil // an MPEG audio frame with no tag in front
	}
	return "", nil
}

// ReadAudio reads the layers of an audio file, choosing the reader by what the file is (ID3 tag or MPEG frame, RIFF/WAVE, fLaC, OggS) and not by its
// name; a file that is none of them yields an empty blob and no error.
func ReadAudio(ctx context.Context, r runner.CommandRunner, path string) (Blob, error) {
	kind, err := audioKind(path)
	if err != nil {
		return Blob{}, err
	}
	switch kind {
	case "mp3":
		return ReadMP3(path)
	case "wav":
		return ReadWAV(path)
	case "flac":
		return ReadFLAC(path)
	case "ogg":
		return ReadOgg(path)
	}
	return Blob{}, nil
}

// StripAudio takes the recipe and the dataset out of an audio file with the writer of its container; a file that is none of them is left alone.
func StripAudio(ctx context.Context, r runner.CommandRunner, path string) error {
	kind, err := audioKind(path)
	if err != nil {
		return err
	}
	both := map[string]string{KeyRecipe: "", KeyDataset: ""}
	switch kind {
	case "mp3":
		return WriteMP3(path, both)
	case "wav":
		return WriteWAV(path, both)
	case "flac", "ogg":
		if b, err := ReadAudio(ctx, r, path); err == nil && b.Recipe == "" && b.Dataset == "" {
			return nil // nothing to take out: no ffmpeg pass over the file
		}
		return WriteVorbis(ctx, r, path, both)
	}
	return nil
}
