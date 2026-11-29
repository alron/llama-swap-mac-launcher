// screenshots prepares the README's screenshots (docs/screenshots.md):
//
//	screenshots convert -readme README.md -out docs/images DIR
//	screenshots fill FILE x0,y0,x1,y1 [x0,y0,x1,y1 ...]
//
// convert takes each PNG in DIR whose name the README uses, converts it to
// sRGB with sips (so it looks the same in every browser), re-encodes it
// with Go's image/png, which writes only the image (no display profile,
// EXIF, XMP or capture time), writes it into -out, and checks the result.
// Files the README doesn't use are listed and skipped, so a stray capture
// isn't committed. fill paints rectangles black, in pixels from the image's
// top left, for other apps' menu-bar items that crept into a shot.
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const srgb = "/System/Library/ColorSync/Profiles/sRGB Profile.icc"

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "convert":
		err = convertCmd(os.Args[2:])
	case "fill":
		err = fillCmd(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "screenshots:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: screenshots convert [-readme README.md] [-out docs/images] DIR\n"+
		"       screenshots fill FILE x0,y0,x1,y1 [...]")
	os.Exit(2)
}

func convertCmd(args []string) error {
	fs := flag.NewFlagSet("convert", flag.ExitOnError)
	readme := fs.String("readme", "README.md", "the README whose images these are")
	out := fs.String("out", "docs/images", "where the converted images go")
	_ = fs.Parse(args) // ExitOnError
	if fs.NArg() != 1 {
		usage()
	}
	text, err := os.ReadFile(*readme) // #nosec G304 -- the repository's README, named on the command line
	if err != nil {
		return err
	}
	wanted := imageNames(string(text))
	entries, err := os.ReadDir(fs.Arg(0))
	if err != nil {
		return err
	}
	var done []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.EqualFold(filepath.Ext(name), ".png") {
			continue
		}
		if !slices.Contains(wanted, name) {
			fmt.Printf("skipped %s: the README doesn't use it\n", name)
			continue
		}
		dst := filepath.Join(*out, name)
		if err := convert(filepath.Join(fs.Arg(0), name), dst); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		b, _ := os.ReadFile(dst) // #nosec G304 -- the file just written
		cfg, _ := png.DecodeConfig(bytes.NewReader(b))
		fmt.Printf("%-24s %4d × %-4d %6d bytes\n", name, cfg.Width, cfg.Height, len(b))
		done = append(done, name)
	}
	for _, name := range wanted {
		if !slices.Contains(done, name) {
			fmt.Printf("not in %s, kept as it was: %s\n", fs.Arg(0), name)
		}
	}
	return nil
}

// imageNames are the files under docs/images/ that the README shows.
func imageNames(readme string) []string {
	var names []string
	for _, m := range regexp.MustCompile(`docs/images/([A-Za-z0-9._-]+\.png)`).FindAllStringSubmatch(readme, -1) {
		if !slices.Contains(names, m[1]) {
			names = append(names, m[1])
		}
	}
	return names
}

// convert makes src sRGB with sips, then re-encodes it into dst, and checks
// that dst carries nothing but the image.
func convert(src, dst string) error {
	tmp, err := os.MkdirTemp("", "screenshots")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	matched := filepath.Join(tmp, "srgb.png")
	cmd := exec.Command("/usr/bin/sips", "--matchTo", srgb, src, "--out", matched) // #nosec G204 -- sips with a file the user named
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sips: %v: %s", err, strings.TrimSpace(string(out)))
	}
	f, err := os.Open(matched) // #nosec G304 -- sips's output, in our own temporary folder
	if err != nil {
		return err
	}
	defer f.Close()
	var buf bytes.Buffer
	if err := reencode(f, &buf); err != nil {
		return err
	}
	if extra := ancillary(buf.Bytes()); len(extra) > 0 {
		return fmt.Errorf("the re-encoded image still has %v", extra)
	}
	return os.WriteFile(dst, buf.Bytes(), 0o644) // #nosec G306 -- an image for the public README
}

// reencode decodes a PNG and writes it again with Go's encoder, as 8 bits a
// channel, keeping transparency. Go writes only the chunks the image needs.
func reencode(r io.Reader, w io.Writer) error {
	img, err := png.Decode(r)
	if err != nil {
		return err
	}
	return encode(w, img)
}

// encode writes img as an 8-bit NRGBA PNG, which has only the image's chunks.
func encode(w io.Writer, img image.Image) error {
	if _, ok := img.(*image.NRGBA); !ok {
		n := image.NewNRGBA(img.Bounds())
		draw.Draw(n, n.Bounds(), img, img.Bounds().Min, draw.Src)
		img = n
	}
	return (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(w, img)
}

// ancillary lists a PNG's chunks beyond the image itself (IHDR, PLTE, tRNS,
// IDAT, IEND): iCCP, eXIf, iTXt, tEXt, tIME and the like.
func ancillary(b []byte) []string {
	var extra []string
	if len(b) < 8 {
		return []string{"not a PNG"}
	}
	for i := 8; i+8 <= len(b); {
		n := int(binary.BigEndian.Uint32(b[i:]))
		kind := string(b[i+4 : i+8])
		switch kind {
		case "IHDR", "PLTE", "tRNS", "IDAT", "IEND":
		default:
			if !slices.Contains(extra, kind) {
				extra = append(extra, kind)
			}
		}
		i += 12 + n
	}
	return extra
}

func fillCmd(args []string) error {
	if len(args) < 2 {
		usage()
	}
	var rects []image.Rectangle
	for _, a := range args[1:] {
		r, err := parseRect(a)
		if err != nil {
			return err
		}
		rects = append(rects, r)
	}
	return fill(args[0], rects)
}

func parseRect(s string) (image.Rectangle, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 4 {
		return image.Rectangle{}, fmt.Errorf("%q isn't x0,y0,x1,y1", s)
	}
	var n [4]int
	for i, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || v < 0 {
			return image.Rectangle{}, fmt.Errorf("%q isn't x0,y0,x1,y1 in whole pixels", s)
		}
		n[i] = v
	}
	r := image.Rect(n[0], n[1], n[2], n[3])
	if r.Empty() {
		return image.Rectangle{}, fmt.Errorf("%q is empty", s)
	}
	return r, nil
}

// fill paints rects black in the PNG at path, in place, and re-encodes it.
func fill(path string, rects []image.Rectangle) error {
	b, err := os.ReadFile(path) // #nosec G304 -- an image the user named
	if err != nil {
		return err
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return err
	}
	n := image.NewNRGBA(img.Bounds())
	draw.Draw(n, n.Bounds(), img, img.Bounds().Min, draw.Src)
	for _, r := range rects {
		r = r.Add(n.Bounds().Min)
		if !r.In(n.Bounds()) {
			return fmt.Errorf("%v isn't inside the image, %v", r, n.Bounds())
		}
		draw.Draw(n, r, image.NewUniform(color.Black), image.Point{}, draw.Src)
	}
	var buf bytes.Buffer
	if err := encode(&buf, n); err != nil {
		return err
	}
	if extra := ancillary(buf.Bytes()); len(extra) > 0 {
		return errors.New("the image still has " + strings.Join(extra, ", "))
	}
	return os.WriteFile(path, buf.Bytes(), 0o644) // #nosec G306 -- an image for the public README
}
