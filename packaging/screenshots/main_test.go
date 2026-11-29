package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// withChunk is a PNG of img with an extra chunk after IHDR, as a capture
// carries its profile, EXIF and XMP.
func withChunk(t *testing.T, img image.Image, kind string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	ihdrEnd := 8 + 12 + int(binary.BigEndian.Uint32(b[8:]))
	chunk := make([]byte, 12+len(data))
	binary.BigEndian.PutUint32(chunk, uint32(len(data)))
	copy(chunk[4:], kind)
	copy(chunk[8:], data)
	binary.BigEndian.PutUint32(chunk[8+len(data):], crc32.ChecksumIEEE(chunk[4:8+len(data)]))
	return slices.Concat(b[:ihdrEnd], chunk, b[ihdrEnd:])
}

// same compares colours by value: an opaque PNG decodes as RGBA, not NRGBA.
func same(a, b color.Color) bool {
	r1, g1, b1, a1 := a.RGBA()
	r2, g2, b2, a2 := b.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}

func picture() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for y := range 20 {
		for x := range 40 {
			img.Set(x, y, color.NRGBA{uint8(x * 6), uint8(y * 12), 200, 255})
		}
	}
	return img
}

func TestImageNames(t *testing.T) {
	readme := "![a](docs/images/menu.png)\n<img src=\"docs/images/menu-stopped.png\" width=\"366\">\n![b](docs/images/menu.png) docs/images/x.jpg"
	if got := imageNames(readme); !slices.Equal(got, []string{"menu.png", "menu-stopped.png"}) {
		t.Errorf("got %q", got)
	}
}

// Re-encoding keeps the pixels and drops everything else.
func TestReencodeDropsMetadata(t *testing.T) {
	img := picture()
	in := withChunk(t, img, "tEXt", []byte("Software\x00macOS screenshot"))
	if got := ancillary(in); !slices.Equal(got, []string{"tEXt"}) {
		t.Fatalf("the test image's chunks: %v", got)
	}
	var out bytes.Buffer
	if err := reencode(bytes.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if got := ancillary(out.Bytes()); len(got) != 0 {
		t.Errorf("still has %v", got)
	}
	back, _ := png.Decode(bytes.NewReader(out.Bytes()))
	if !same(back.At(13, 7), img.At(13, 7)) {
		t.Errorf("pixel changed: %v, want %v", back.At(13, 7), img.At(13, 7))
	}
}

// convert goes through sips, as the real shots do, and only takes the
// README's images.
func TestConvert(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sips"); err != nil {
		t.Skip("needs macOS's sips")
	}
	dir, out := t.TempDir(), t.TempDir()
	readme := filepath.Join(t.TempDir(), "README.md")
	os.WriteFile(readme, []byte("![m](docs/images/menu.png)\n![a](docs/images/about.png)\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "menu.png"), withChunk(t, picture(), "iTXt", []byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00<x/>")), 0o600)
	os.WriteFile(filepath.Join(dir, "stray.png"), withChunk(t, picture(), "tEXt", []byte("a\x00b")), 0o600)
	if err := convertCmd([]string{"-readme", readme, "-out", out, dir}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "menu.png"))
	if err != nil {
		t.Fatal(err)
	}
	if got := ancillary(b); len(got) != 0 {
		t.Errorf("converted image has %v", got)
	}
	if cfg, _ := png.DecodeConfig(bytes.NewReader(b)); cfg.Width != 40 || cfg.Height != 20 {
		t.Errorf("size %d × %d", cfg.Width, cfg.Height)
	}
	if _, err := os.Stat(filepath.Join(out, "stray.png")); !os.IsNotExist(err) {
		t.Error("an image the README doesn't use was written")
	}
}

func TestFill(t *testing.T) {
	path := filepath.Join(t.TempDir(), "menu.png")
	var buf bytes.Buffer
	png.Encode(&buf, picture())
	os.WriteFile(path, buf.Bytes(), 0o600)
	if err := fillCmd([]string{path, "30,0,40,5"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	img, _ := png.Decode(bytes.NewReader(b))
	if r, g, bl, _ := img.At(35, 2).RGBA(); r|g|bl != 0 {
		t.Errorf("inside the rectangle: %v", img.At(35, 2))
	}
	if !same(img.At(5, 10), picture().At(5, 10)) {
		t.Errorf("outside it changed: %v", img.At(5, 10))
	}
	for _, bad := range []string{"30,0,41,5", "1,2,3", "5,5,5,9", "-1,0,4,4"} {
		if err := fillCmd([]string{path, bad}); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
