package gate

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// newPicture returns a small picture as Go writes it, with the chunks IHDR,
// PLTE, tRNS, IDAT and IEND.
func newPicture(t testing.TB) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, 4, 3), color.Palette{color.Transparent, color.Black, color.White})
	img.SetColorIndex(1, 1, 1)
	img.SetColorIndex(2, 2, 2)
	return encode(t, img, png.DefaultCompression)
}

func encode(t testing.TB, img image.Image, level png.CompressionLevel) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: level}).Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// spelling returns a grey picture whose pixels are the bytes of text. They are
// not compressed, so the text is in the file as it is.
func spelling(t *testing.T, text string) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, len(text), 1))
	copy(img.Pix, text)
	return encode(t, img, png.NoCompression)
}

// chunk returns a part of a PNG file: the size of its data, its type, the data
// and a checksum of type and data.
func chunk(kind string, data []byte) []byte {
	c := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	c = append(append(c, kind...), data...)
	return binary.BigEndian.AppendUint32(c, crc32.ChecksumIEEE(c[4:]))
}

// rework returns a copy of a picture in which each chunk is replaced by what
// change returns for its type and data.
func rework(picture []byte, change func(kind string, data []byte) []byte) []byte {
	out := slices.Clone(picture[:8])
	for rest := picture[8:]; len(rest) > 0; {
		end := 12 + int(binary.BigEndian.Uint32(rest))
		out = append(out, change(string(rest[4:8]), rest[8:end-4])...)
		rest = rest[end:]
	}
	return out
}

// before returns a copy of a picture with more chunks before those of a type.
func before(picture []byte, kind string, more ...[]byte) []byte {
	return rework(picture, func(k string, data []byte) []byte {
		if k == kind {
			return append(bytes.Join(more, nil), chunk(k, data)...)
		}
		return chunk(k, data)
	})
}

// replaced returns a copy of a picture in which change has replaced the data of
// the chunks of a type.
func replaced(picture []byte, kind string, change func(data []byte) []byte) []byte {
	return rework(picture, func(k string, data []byte) []byte {
		if k == kind {
			return chunk(k, change(slices.Clone(data)))
		}
		return chunk(k, data)
	})
}

// sized returns a copy of a picture whose header gives it another width and height.
func sized(picture []byte, width, height uint32) []byte {
	return replaced(picture, "IHDR", func(header []byte) []byte {
		binary.BigEndian.PutUint32(header, width)
		binary.BigEndian.PutUint32(header[4:], height)
		return header
	})
}

// changed returns a copy of a picture with one byte changed.
func changed(picture []byte, at int, to byte) []byte {
	out := slices.Clone(picture)
	out[at] = to
	return out
}

// padded returns a copy of a picture with zeros after its end, up to a size.
func padded(picture []byte, size int) []byte {
	return append(slices.Clone(picture), make([]byte, size-len(picture))...)
}

func compressed(text string) []byte {
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	z.Write([]byte(text))
	z.Close()
	return b.Bytes()
}

// paletted returns a picture with a palette, one pixel high, whose pixels are
// the entries of the palette at these places.
func paletted(t testing.TB, palette color.Palette, pixels ...uint8) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, len(pixels), 1), palette)
	copy(img.Pix, pixels)
	return encode(t, img, png.DefaultCompression)
}

// greys returns a palette of 256 grey colours, and the places of all of them.
func greys() (color.Palette, []uint8) {
	var palette color.Palette
	var places []uint8
	for i := range 256 {
		palette = append(palette, color.Gray{uint8(i)})
		places = append(places, uint8(i))
	}
	return palette, places
}

// withPixel returns a picture of 4 by 3 pixels whose last pixel has a colour.
// The others are fully transparent and black.
func withPixel(t testing.TB, img draw.Image, c color.Color) []byte {
	t.Helper()
	img.Set(3, 2, c)
	return encode(t, img, png.DefaultCompression)
}

// asTheGuideSays re-encodes a picture as docs/development.md says: it reads
// it, draws it into an image.RGBA and writes that.
func asTheGuideSays(t testing.TB, picture []byte) []byte {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(picture))
	if err != nil {
		t.Fatal(err)
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return encode(t, rgba, png.DefaultCompression)
}

// noise returns a picture larger than 512 KB, because noise does not compress.
func noise(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA64(image.Rect(0, 0, 300, 300))
	random := rand.New(rand.NewPCG(1, 2))
	for i := range img.Pix {
		img.Pix[i] = byte(random.Uint32())
	}
	return encode(t, img, png.DefaultCompression)
}

func TestFileAcceptsPlainPictures(t *testing.T) {
	s := NewScanner([]Term{{What: "your login name", Text: "jd"}})
	picture := newPicture(t)
	all, places := greys()
	for _, c := range []struct {
		name    string
		picture []byte
	}{
		{"as Go writes it", picture},
		{"in the colours of sRGB, as pngquant --strip writes it", before(picture, "PLTE", chunk("sRGB", []byte{0}), chunk("gAMA", []byte{0, 0, 0xb1, 0x8f}))},
		{"in the colours of sRGB, for a picture of absolute colours", before(picture, "PLTE", chunk("sRGB", []byte{3}))},
		{"with 256 colours, each of them used", paletted(t, all, places...)},
		{"without a palette", encode(t, image.NewRGBA(image.Rect(0, 0, 2, 2)), png.DefaultCompression)},
		{"with black fully transparent pixels and a nearly transparent one", withPixel(t, image.NewNRGBA(image.Rect(0, 0, 4, 3)), color.NRGBA{0, 'o', 'r', 1})},
		{"the same in 16 bits", withPixel(t, image.NewNRGBA64(image.Rect(0, 0, 4, 3)), color.NRGBA64{0, 'o', 'r', 1})},
		{"the same in 16 bits, with only the high byte of the alpha", withPixel(t, image.NewNRGBA64(image.Rect(0, 0, 4, 3)), color.NRGBA64{0, 'o', 'r', 0x100})},
		{"with a nearly transparent colour in its palette", paletted(t, color.Palette{color.Black, color.NRGBA{'Z', 'o', 'r', 1}}, 0, 1)},
		{"re-encoded as the guide says", asTheGuideSays(t, before(paletted(t, color.Palette{color.Black, color.NRGBA{'Z', 'o', 'r', 0}, color.White}, 0, 1),
			"IDAT", chunk("tEXt", []byte("Comment\x00made up"))))},
		{"with its pixels in two chunks", rework(picture, func(kind string, data []byte) []byte {
			if kind == "IDAT" {
				return append(chunk(kind, data[:5]), chunk(kind, data[5:])...)
			}
			return chunk(kind, data)
		})},
		{"with an empty chunk of pixels after the others", before(picture, "IEND", chunk("IDAT", nil))},
		{"whose bytes spell a private word", spelling(t, " jd ")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := report(s.File("docs/images/screen.png", c.picture)); got != nil {
				t.Errorf("got %q, want nothing", got)
			}
		})
	}
}

// A picture can hide text in other chunks, after its end and after its pixels.
func TestFileRefusesPicturesThatAreNotPlain(t *testing.T) {
	s := NewScanner([]Term{{What: "a name", Text: "Zorp"}})
	picture := newPicture(t)
	const (
		metadata = ", which can hide private data. Strip its metadata, or re-encode it as a plain PNG"
		hidden   = ", which can hide private data. Re-encode it as a plain PNG"
		damaged  = ". Re-encode it as a plain PNG"
		smaller  = ". Make it smaller"
		unseen   = ", which can hide private data. Re-encode it from an image.RGBA"
	)
	grey := encode(t, image.NewGray(image.Rect(0, 0, 4, 3)), png.DefaultCompression)
	opaque := image.NewRGBA(image.Rect(0, 0, 4, 3))
	draw.Draw(opaque, opaque.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)
	trueColour := encode(t, opaque, png.DefaultCompression)
	for _, c := range []struct {
		name    string
		picture []byte
		want    string
	}{
		{"a text", before(picture, "IDAT", chunk("tEXt", []byte("Comment\x00made up"))), "with a chunk of type tEXt" + metadata},
		{"a compressed text", before(picture, "IDAT", chunk("zTXt", append([]byte("Comment\x00\x00"), compressed("made up")...))), "with a chunk of type zTXt" + metadata},
		{"an international text", before(picture, "IDAT", chunk("iTXt", []byte("Comment\x00\x00\x00\x00\x00made up"))), "with a chunk of type iTXt" + metadata},
		{"details of a camera", before(picture, "IDAT", chunk("eXIf", []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x00"))), "with a chunk of type eXIf" + metadata},
		{"the colour profile of a screen", before(picture, "PLTE", chunk("iCCP", append([]byte("Display\x00\x00"), compressed("made up")...))), "with a chunk of type iCCP" + metadata},
		{"the time it was changed", before(picture, "IEND", chunk("tIME", []byte{0x07, 0xea, 12, 17, 10, 20, 30})), "with a chunk of type tIME" + metadata},
		{"a private chunk", before(picture, "IDAT", chunk("prVt", []byte("made up"))), "with a chunk of type prVt" + metadata},
		{"a chunk whose type is a private word", before(picture, "IDAT", chunk("ZORP", nil)), "with a chunk of type ***" + metadata},
		{"a chunk whose type is not letters", before(picture, "IDAT", chunk("\x1b[2J", nil)), "with a chunk of type ***" + metadata},
		{"data after its end", append(slices.Clone(picture), "made up"...), "with data after its end" + hidden},
		{"a second end", append(slices.Clone(picture), chunk("IEND", nil)...), "with data after its end" + hidden},
		{"data after its pixels in the same chunk", replaced(picture, "IDAT", func(data []byte) []byte { return append(data, "made up"...) }), "with data after its pixels" + hidden},
		{"data after its pixels in a chunk of its own", before(picture, "IEND", chunk("IDAT", []byte{1})), "with data after its pixels" + hidden},
		// image/png skips these three without reading their values.
		{"an unknown colour space", before(picture, "PLTE", chunk("sRGB", []byte{4})), "with a chunk of type sRGB of an unusual value" + hidden},
		{"a high gamma", before(picture, "PLTE", chunk("gAMA", []byte("Zorp"))), "with a chunk of type gAMA of an unusual value" + hidden},
		{"a low gamma", before(picture, "PLTE", chunk("gAMA", []byte("\x00\x00Zo"))), "with a chunk of type gAMA of an unusual value" + hidden},
		{"a gamma that is cut short", before(picture, "PLTE", chunk("gAMA", []byte("Zo"))), "with a chunk of type gAMA of the wrong size" + hidden},
		{"the size of its pixels", before(picture, "PLTE", chunk("pHYs", []byte("Zorpville"))), "with a chunk of type pHYs" + metadata},
		{"data in its end", rework(picture, func(kind string, data []byte) []byte {
			if kind == "IEND" {
				return chunk(kind, []byte("made up"))
			}
			return chunk(kind, data)
		}), "with a chunk of type IEND of the wrong size" + hidden},
		{"a header that is cut short", replaced(picture, "IHDR", func(data []byte) []byte { return data[:4] }), "with a chunk of type IHDR of the wrong size" + hidden},
		{"a chunk that comes twice", before(picture, "PLTE", chunk("sRGB", []byte{0}), chunk("sRGB", []byte{0})), "with two chunks of type sRGB" + hidden},
		// The bytes of colours that no pixel shows are in the file as they are.
		{"a last colour in its palette that no pixel uses", paletted(t, color.Palette{color.Black, color.White, color.RGBA{'Z', 'o', 'r', 0xff}}, 0, 1), "with colours in its palette that no pixel uses" + unseen},
		{"a first colour in its palette that no pixel uses", paletted(t, color.Palette{color.RGBA{'Z', 'o', 'r', 0xff}, color.Black, color.White}, 1, 2), "with colours in its palette that no pixel uses" + unseen},
		{"transparency for more colours than its palette has", replaced(picture, "tRNS", func(data []byte) []byte { return append(data, "Zorp"...) }), "with colours in its palette that no pixel uses" + unseen},
		{"a palette in true colour, which image/png skips", before(trueColour, "IDAT", chunk("PLTE", []byte("Zorpville"))), "that uses no palette, with a chunk of type PLTE" + hidden},
		{"a palette in true colour with alpha", before(encode(t, image.NewRGBA(image.Rect(0, 0, 4, 3)), png.DefaultCompression), "IDAT", chunk("PLTE", []byte("Zorpville"))), "that uses no palette, with a chunk of type PLTE" + hidden},
		{"a transparent colour in grey", before(grey, "IDAT", chunk("tRNS", []byte("Zo"))), "that uses no palette, with a chunk of type tRNS" + hidden},
		{"a transparent colour in true colour", before(trueColour, "IDAT", chunk("tRNS", []byte("Zorpvi"))), "that uses no palette, with a chunk of type tRNS" + hidden},
		// Nobody sees the colour of a pixel that is fully transparent.
		{"the colour of a transparent palette entry", paletted(t, color.Palette{color.Black, color.NRGBA{'Z', 'o', 'r', 0}}, 0, 1), "whose fully transparent pixels have a colour" + unseen},
		// Only the last byte of these colours is set.
		{"the colour of a transparent pixel", withPixel(t, image.NewNRGBA(image.Rect(0, 0, 4, 3)), color.NRGBA{0, 0, 'r', 0}), "whose fully transparent pixels have a colour" + unseen},
		{"the colour of a transparent pixel of 16 bits", withPixel(t, image.NewNRGBA64(image.Rect(0, 0, 4, 3)), color.NRGBA64{0, 0, 'r', 0}), "whose fully transparent pixels have a colour" + unseen},
		{"a wrong checksum", changed(picture, 32, picture[32]^1), "with a wrong checksum" + damaged},
		{"a chunk longer than the file", changed(picture, len(picture)-12, 1), "that is cut off" + damaged},
		{"no end", picture[:len(picture)-12], "that is cut off" + damaged},
		{"the end cut off", picture[:len(picture)-1], "that is cut off" + damaged},
		{"another signature", changed(picture, 1, 'J'), "that does not begin like a PNG file" + damaged},
		{"another first chunk", rework(picture, func(kind string, data []byte) []byte {
			if kind == "IHDR" {
				return append(chunk("sRGB", []byte{0}), chunk(kind, data)...)
			}
			return chunk(kind, data)
		}), "whose first chunk is not IHDR" + damaged},
		{"pixels that cannot be read", replaced(picture, "IDAT", func([]byte) []byte { return []byte("made up") }), "that cannot be decoded" + damaged},
		{"pixels with a wrong checksum", replaced(picture, "IDAT", func(data []byte) []byte { data[len(data)-1] ^= 1; return data }), "that cannot be decoded" + damaged},
		{"too few pixels", sized(picture, 4, 4), "that cannot be decoded" + damaged},
		{"exactly 32 million pixels", sized(picture, 8000, 4000), "that cannot be decoded" + damaged},
		{"more than 32 million pixels", sized(picture, 32_000_001, 1), "with more than 32 million pixels" + smaller},
		{"more than 32 million pixels in both directions", sized(picture, 1<<31-1, 1<<31-1), "with more than 32 million pixels" + smaller},
		{"more than 512 KB", noise(t), "larger than 512 KB" + smaller},
		{"exactly 512 KB", padded(picture, 512<<10), "with data after its end" + hidden},
		{"one byte more than 512 KB", padded(picture, 512<<10+1), "larger than 512 KB" + smaller},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := report(s.File("docs/images/screen.png", c.picture))
			if want := []string{"docs/images/screen.png: a picture " + c.want}; !slices.Equal(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestFileAcceptsPicturesOnlyAsDocsImagesNamePng(t *testing.T) {
	s := NewScanner([]Term{{What: "a name", Text: "Zorp"}})
	picture := newPicture(t)
	const binary = ": a binary file, which can hide private data. Pictures are accepted as docs/images/<name>.png"
	for _, c := range []struct {
		path    string
		picture []byte
		want    []string
	}{
		{"docs/images/screen.png", picture, nil},
		{"docs/images/screen.PNG", picture, []string{"docs/images/screen.PNG" + binary}},
		{"docs/images/screen.png.orig", picture, []string{"docs/images/screen.png.orig" + binary}},
		{"docs/screen.png", picture, []string{"docs/screen.png" + binary}},
		{"docs/images/old/screen.png", picture, []string{"docs/images/old/screen.png" + binary}},
		{"web/docs/images/screen.png", picture, []string{"web/docs/images/screen.png" + binary}},
		{"docs/images/zorp.png", picture[:20], []string{"docs/images/***: a picture that is cut off. Re-encode it as a plain PNG"}},
	} {
		t.Run(c.path, func(t *testing.T) {
			if got := report(s.File(c.path, c.picture)); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// Its bytes are compressed pixels, in which a key can turn up by chance.
func TestObjectsLeavesPicturesOutOfTheSearchForKeys(t *testing.T) {
	picture := string(newPicture(t))
	batch := "blob " + strings.Repeat("1", 40) + " " + strconv.Itoa(len(picture)) + " docs/images/screen.png\n" + picture + "\n" +
		"blob " + strings.Repeat("2", 40) + " 5 notes.md\nnotes\n"
	_, texts, err := NewScanner(nil).objects(batch)
	if want := []text{{"notes.md", "notes"}}; err != nil || !slices.Equal(texts, want) {
		t.Errorf("got %q and %v, want %q", texts, err, want)
	}
}
