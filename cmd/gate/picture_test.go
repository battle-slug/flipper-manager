package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

// picture returns a grey picture whose pixels are the bytes of text. They are
// not compressed, so the text is in the file as it is.
func picture(t *testing.T, text string) string {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, len(text), 1))
	copy(img.Pix, text)
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.NoCompression}).Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// withUnusedColours returns a black picture whose palette has more colours,
// which no pixel uses and which are the bytes of text.
func withUnusedColours(t *testing.T, text string) string {
	t.Helper()
	palette := color.Palette{color.Black}
	for ; len(text) > 0; text = text[min(3, len(text)):] {
		rgb := []byte(text + "  ")
		palette = append(palette, color.RGBA{rgb[0], rgb[1], rgb[2], 0xff})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewPaletted(image.Rect(0, 0, 4, 4), palette)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// withComment returns a picture with a comment in a tEXt chunk before its end.
func withComment(picture, comment string) string {
	c := binary.BigEndian.AppendUint32(nil, uint32(len(comment)))
	c = append(append(c, "tEXt"...), comment...)
	c = binary.BigEndian.AppendUint32(c, crc32.ChecksumIEEE(c[4:]))
	end := len(picture) - 12
	return picture[:end] + string(c) + picture[end:]
}

const refusedBinary = ": a binary file, which can hide private data. Pictures are accepted as docs/images/<name>.png"

// Testville is on the private list of every test repository. In a picture, it
// is pixels.
func TestEveryCheckAcceptsPlainPicturesOnlyInDocsImages(t *testing.T) {
	plain := picture(t, " Testville ")
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"a plain picture whose bytes spell a private word", map[string]string{"docs/images/screen.png": plain}, ""},
		{"a picture with a comment", map[string]string{"docs/images/screen.png": withComment(plain, "Comment\x00made up")},
			"docs/images/screen.png: a picture with a chunk of type tEXt, which can hide private data."},
		{"a picture with a private word in colours that no pixel uses", map[string]string{"docs/images/screen.png": withUnusedColours(t, " Testville ")},
			"docs/images/screen.png: a picture with colours in its palette that no pixel uses, which can hide private data."},
		{"a picture in another folder", map[string]string{"web/screen.png": plain}, "web/screen.png" + refusedBinary},
		// Git lists each content once, with the first path that it finds.
		{"a copy of a plain picture in another folder", map[string]string{"docs/images/screen.png": plain, "web/screen.png": plain},
			"web/screen.png" + refusedBinary},
		{"a copy of a recording in another folder", map[string]string{"testdata/frame.bin": "\x00frame", "web/frame.bin": "\x00frame"},
			"web/frame.bin" + refusedBinary},
	} {
		for _, check := range []string{"pre-commit", "history", "pre-push"} {
			t.Run(c.name+", "+check, func(t *testing.T) {
				t.Parallel()
				r := newServer(t)
				for path, content := range c.files {
					r.write(path, content)
					r.git("add", path)
				}
				switch check {
				case "pre-commit":
					r.expect(c.want, check)
				case "history":
					r.git("commit", "-qm", "docs: add pictures")
					r.expect(c.want, check)
				default:
					r.git("commit", "-qm", "docs: add pictures")
					r.expectPush(c.want, "main")
				}
			})
		}
	}
}

// The copy is in a later commit than the content that Git lists.
func TestHistoryFindsACopyOfAPictureInALaterCommit(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	plain := picture(t, "plain")
	r.write("docs/images/screen.png", plain)
	r.git("add", ".")
	r.git("commit", "-qm", "docs: add a picture")
	r.write("web/screen.png", plain)
	r.git("add", ".")
	r.git("commit", "-qm", "docs: copy the picture")
	copied := strings.TrimSpace(r.git("rev-parse", "--short=7", "HEAD"))
	r.expect("commit "+copied+" web/screen.png"+refusedBinary, "history")
}
