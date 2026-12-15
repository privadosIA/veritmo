package recipe

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const glbTestJSON = `{"asset":{"version":"2.0","generator":"test <b>","extras":{"keep":{"a":[1,2.50,3]}}},"scene":0,"scenes":[{"nodes":[]}],"buffers":[{"byteLength":12}],"unknown":{"x":1e3}}`

// glbBytes builds a GLB by hand: the JSON chunk (padded with spaces), a BIN chunk (padded with zeros) and, if tail is not empty, bytes after the declared length.
func glbBytes(js string, bin, tail []byte) []byte {
	for len(js)%4 != 0 {
		js += " "
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	total := 12 + 8 + len(js) + 8 + len(bin)
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, []uint32{glbMagic, 2, uint32(total), uint32(len(js)), glbJSON})
	b.WriteString(js)
	binary.Write(&b, binary.LittleEndian, []uint32{uint32(len(bin)), 0x004E4942})
	b.Write(bin)
	b.Write(tail)
	return b.Bytes()
}

func writeTemp(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o640); err != nil {
		t.Fatal(err)
	}
	return p
}

// glbParts splits a GLB into its JSON text and the bytes from the BIN chunk on.
func glbParts(t *testing.T, data []byte) (js string, rest []byte, total uint32) {
	t.Helper()
	if len(data) < 20 || string(data[:4]) != "glTF" {
		t.Fatal("not a GLB")
	}
	total = binary.LittleEndian.Uint32(data[8:12])
	n := int(binary.LittleEndian.Uint32(data[12:16]))
	if n%4 != 0 {
		t.Fatalf("the JSON chunk is %d bytes, not a multiple of 4", n)
	}
	return string(data[20 : 20+n]), data[20+n:], total
}

func binBytes() []byte {
	b := make([]byte, 1000)
	for i := range b {
		b[i] = byte(i * 7)
	}
	return b
}

func TestGLBWriteReadKeepsTheRest(t *testing.T) {
	bin := binBytes()
	tail := []byte("TAIL")
	p := writeTemp(t, "m.glb", glbBytes(glbTestJSON, bin, tail))
	_, restBefore, _ := glbParts(t, mustRead(t, p))
	big := `{"v":1,"note":"` + strings.Repeat("a scene with some words and ", 400) + `<&>"}`
	if err := WriteGLB(p, map[string]string{KeyRecipe: big, KeyDataset: `[{"a":1}]`, KeyParameters: "ignored"}); err != nil {
		t.Fatal(err)
	}
	b, err := ReadGLB(p)
	if err != nil {
		t.Fatal(err)
	}
	if b.Recipe != big || b.Dataset != `[{"a":1}]` || b.Parameters != "" {
		t.Fatalf("read back %+v", b)
	}
	data := mustRead(t, p)
	js, rest, total := glbParts(t, data)
	if !bytes.Equal(rest, restBefore) {
		t.Fatal("the BIN chunk and the bytes after it changed")
	}
	if sha256.Sum256(rest) != sha256.Sum256(restBefore) || int(total) != len(data)-len(tail) {
		t.Fatalf("header length %d, file %d", total, len(data))
	}
	if !strings.Contains(js, `"unknown":{"x":1e3}`) || !strings.Contains(js, `[1,2.50,3]`) {
		t.Fatalf("the JSON lost a key: %s", js)
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(js), &root); err != nil {
		t.Fatal(err)
	}
	asset := root["asset"].(map[string]any)
	if asset["generator"] != "test <b>" || root["scene"] != float64(0) {
		t.Fatalf("keys changed: %v", root)
	}
	extras := asset["extras"].(map[string]any)
	if _, ok := extras["keep"]; !ok {
		t.Fatalf("extras.keep is gone: %v", extras)
	}
	if !strings.HasPrefix(extras["veritmo"].(map[string]any)["recipe"].(string), "deflate:") {
		t.Fatal("a recipe over 2 KiB should be stored deflated")
	}
	if strings.Contains(js, "\\u003c") || !strings.Contains(js, "test <b>") {
		t.Fatalf("the JSON was HTML-escaped: %s", js)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode %v", fi.Mode())
	}
	ents, _ := os.ReadDir(filepath.Dir(p))
	if len(ents) != 1 {
		t.Fatalf("temporary files left: %v", ents)
	}
}

func TestGLBReplaceRemoveStrip(t *testing.T) {
	p := writeTemp(t, "m.glb", glbBytes(glbTestJSON, binBytes(), nil))
	must(t, WriteGLB(p, map[string]string{KeyRecipe: `{"v":1}`, KeyDataset: "[1]"}))
	must(t, WriteGLB(p, map[string]string{KeyRecipe: `{"v":2}`}))
	b, _ := ReadGLB(p)
	if b.Recipe != `{"v":2}` || b.Dataset != "[1]" {
		t.Fatalf("replace: %+v", b)
	}
	must(t, WriteGLB(p, map[string]string{KeyDataset: ""}))
	b, _ = ReadGLB(p)
	if b.Recipe != `{"v":2}` || b.Dataset != "" {
		t.Fatalf("remove one: %+v", b)
	}
	must(t, StripGLB(p))
	b, err := ReadGLB(p)
	if err != nil || !b.Empty() {
		t.Fatalf("strip: %+v %v", b, err)
	}
	js, _, _ := glbParts(t, mustRead(t, p))
	if strings.Contains(js, "veritmo") || !strings.Contains(js, `"keep"`) {
		t.Fatalf("strip left %s", js)
	}
	// nothing to remove: the file is not touched
	before := mustRead(t, p)
	must(t, StripGLB(p))
	must(t, WriteGLB(p, map[string]string{KeyRecipe: ""}))
	if !bytes.Equal(before, mustRead(t, p)) {
		t.Fatal("the file changed with nothing to remove")
	}
}

func TestGLBWithoutExtrasAndWithBigBIN(t *testing.T) {
	js := `{"asset":{"version":"2.0"}}`
	bin := bytes.Repeat([]byte{0xAB}, 3<<20)
	p := writeTemp(t, "big.glb", glbBytes(js, bin, nil))
	if b, err := ReadGLB(p); err != nil || !b.Empty() {
		t.Fatalf("%+v %v", b, err)
	}
	_, rest0, _ := glbParts(t, mustRead(t, p))
	must(t, WriteGLB(p, map[string]string{KeyRecipe: `{"v":1}`}))
	_, rest1, _ := glbParts(t, mustRead(t, p))
	if sha256.Sum256(rest0) != sha256.Sum256(rest1) {
		t.Fatal("the BIN chunk changed")
	}
	if b, _ := ReadGLB(p); b.Recipe != `{"v":1}` {
		t.Fatalf("%+v", b)
	}
}

func TestGLBHostileInputs(t *testing.T) {
	good := glbBytes(glbTestJSON, binBytes(), nil)
	mut := func(f func(b []byte)) []byte {
		b := append([]byte(nil), good...)
		f(b)
		return b
	}
	cases := map[string][]byte{
		"empty":        nil,
		"short":        good[:15],
		"bad magic":    mut(func(b []byte) { b[0] = 'X' }),
		"version 1":    mut(func(b []byte) { b[4] = 1 }),
		"length big":   mut(func(b []byte) { binary.LittleEndian.PutUint32(b[8:], uint32(len(b))+100) }),
		"length tiny":  mut(func(b []byte) { binary.LittleEndian.PutUint32(b[8:], 8) }),
		"json huge":    mut(func(b []byte) { binary.LittleEndian.PutUint32(b[12:], 0xFFFFFFF0) }),
		"json 17 MiB":  mut(func(b []byte) { binary.LittleEndian.PutUint32(b[12:], 17<<20) }),
		"not json":     mut(func(b []byte) { binary.LittleEndian.PutUint32(b[16:], 0x004E4942) }),
		"truncated":    good[:60],
		"json garbage": glbBytes(`{"asset":`, nil, nil),
		"json array":   glbBytes(`[1,2]`, nil, nil),
		"no asset":     glbBytes(`{"scene":0}`, nil, nil),
	}
	for name, data := range cases {
		p := writeTemp(t, "h.glb", data)
		if _, err := ReadGLB(p); err == nil && name != "no asset" {
			t.Errorf("%s: read gave no error", name)
		}
		err := WriteGLB(p, map[string]string{KeyRecipe: `{"v":1}`})
		if err == nil {
			t.Errorf("%s: write gave no error", name)
		}
		if !bytes.Equal(mustRead(t, p), data) {
			t.Errorf("%s: the file was touched", name)
		}
		_ = StripGLB(p)
		if !bytes.Equal(mustRead(t, p), data) {
			t.Errorf("%s: strip touched the file", name)
		}
	}
	// extras that is not an object: refused on write
	p := writeTemp(t, "x.glb", glbBytes(`{"asset":{"version":"2.0","extras":[1]}}`, nil, nil))
	if err := WriteGLB(p, map[string]string{KeyRecipe: "{}"}); err == nil {
		t.Error("extras as an array should be refused")
	}
	// every truncation of a valid file reads without a panic
	for n := 0; n < len(good); n += 7 {
		p := writeTemp(t, "t.glb", good[:n])
		_, _ = ReadGLB(p)
	}
}

func TestGLBBombedLayerIsIgnored(t *testing.T) {
	p := writeTemp(t, "b.glb", glbBytes(`{"asset":{"version":"2.0","extras":{"veritmo":{"recipe":"deflate:!!!notbase64","dataset":5}}}}`, nil, nil))
	b, err := ReadGLB(p)
	if err != nil || !b.Empty() {
		t.Fatalf("%+v %v", b, err)
	}
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
