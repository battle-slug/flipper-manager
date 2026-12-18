package gate

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"io"
	"regexp"
	"slices"
)

// picture is where pictures for the documentation go, such as the screens in
// the README. People look at what they show. The checks refuse what else they
// hold, as far as it can be told apart from what they show.
var picture = regexp.MustCompile(`^docs/images/[^/]+\.png$`)

// plainChunks are the parts of a PNG file that show its pixels, with the size
// that the PNG standard sets for some of them. image/png checks the others.
// Other parts can hold text, such as names, places and times.
var plainChunks = map[string]int{"IHDR": 13, "PLTE": -1, "tRNS": -1, "sRGB": 1, "gAMA": 4, "IDAT": -1, "IEND": 0}

const (
	pngSignature = "\x89PNG\r\n\x1a\n"
	maxPicture   = 512 << 10
	// image/png makes room for all pixels before it reads them.
	maxPixels = 32_000_000

	reencode = "Re-encode it as a plain PNG"
	hiding   = ", which can hide private data. "
	fromRGBA = "Re-encode it from an image.RGBA"
)

// checkPicture returns what is wrong with a picture, or nothing if it is a plain
// PNG file.
func (s *Scanner) checkPicture(content []byte) string {
	if len(content) > maxPicture {
		return "a picture larger than 512 KB. Make it smaller"
	}
	rest, ok := bytes.CutPrefix(content, []byte(pngSignature))
	if !ok {
		return "a picture that does not begin like a PNG file. " + reencode
	}
	var pixels []byte // compressed, from all IDAT chunks
	seen := map[string]bool{}
	indexed := false // whether its pixels are entries of a palette
	for kind := ""; kind != "IEND"; {
		// A chunk is the size of its data, its type, the data and a checksum.
		if len(rest) < 12 || uint64(binary.BigEndian.Uint32(rest)) > uint64(len(rest)-12) {
			return "a picture that is cut off. " + reencode
		}
		end := 8 + int(binary.BigEndian.Uint32(rest))
		first := kind == ""
		kind = string(rest[4:8])
		data := rest[8:end]
		if binary.BigEndian.Uint32(rest[end:]) != crc32.ChecksumIEEE(rest[4:end]) {
			return "a picture with a wrong checksum. " + reencode
		}
		rest = rest[end+4:]
		size, plain := plainChunks[kind]
		switch {
		case first && kind != "IHDR":
			return "a picture whose first chunk is not IHDR. " + reencode
		case !plain:
			return "a picture with a chunk of type " + s.chunkName(kind) + hiding + "Strip its metadata, or re-encode it as a plain PNG"
		case size >= 0 && len(data) != size:
			return "a picture with a chunk of type " + kind + " of the wrong size" + hiding + reencode
		case seen[kind] && kind != "IDAT":
			return "a picture with two chunks of type " + kind + hiding + reencode
		case kind == "sRGB" && data[0] > 3, kind == "gAMA" && binary.BigEndian.Uint32(data) != 45455:
			// image/png skips both without reading them. These are the values of
			// the colours of sRGB, which most screens show.
			return "a picture with a chunk of type " + kind + " of an unusual value" + hiding + reencode
		case kind == "IHDR" && uint64(binary.BigEndian.Uint32(data))*uint64(binary.BigEndian.Uint32(data[4:])) > maxPixels:
			return "a picture with more than 32 million pixels. Make it smaller"
		case (kind == "PLTE" || kind == "tRNS") && !indexed:
			// image/png skips a palette in true colour, and does not read every
			// byte of a transparent colour in grey or true colour.
			return "a picture that uses no palette, with a chunk of type " + kind + hiding + reencode
		}
		seen[kind] = true
		if kind == "IHDR" {
			indexed = data[9] == 3
		}
		if kind == "IDAT" {
			pixels = append(pixels, data...)
		}
	}
	if len(rest) > 0 {
		return "a picture with data after its end" + hiding + reencode
	}
	// image/png stops reading when it has all pixels, and skips IDAT chunks
	// after them, so text could hide there.
	idat := bytes.NewReader(pixels)
	z, err := zlib.NewReader(idat)
	if err == nil {
		_, err = io.Copy(io.Discard, z)
	}
	if err == nil && idat.Len() > 0 {
		return "a picture with data after its pixels" + hiding + reencode
	}
	var img image.Image
	if err == nil {
		img, err = png.Decode(bytes.NewReader(content))
	}
	if err != nil {
		return "a picture that cannot be decoded. " + reencode
	}
	return unseen(img)
}

// unseen returns what is wrong with colours that a picture holds but does not
// show: colours in its palette that no pixel uses, and the colour of pixels
// that are fully transparent.
func unseen(img image.Image) string {
	const coloured = "a picture whose fully transparent pixels have a colour" + hiding + fromRGBA
	switch m := img.(type) {
	case *image.Paletted:
		var used [256]bool
		for _, i := range m.Pix {
			used[i] = true
		}
		if slices.Contains(used[:len(m.Palette)], false) {
			return "a picture with colours in its palette that no pixel uses" + hiding + fromRGBA
		}
		for _, c := range m.Palette {
			// image/png gives a colour with an alpha of its own as color.NRGBA.
			if c, ok := c.(color.NRGBA); ok && c.A == 0 && c != (color.NRGBA{}) {
				return coloured
			}
		}
	case *image.NRGBA: // red, green, blue and alpha, 8 bits each
		for p := m.Pix; len(p) > 0; p = p[4:] {
			if p[3] == 0 && [3]byte(p) != [3]byte{} {
				return coloured
			}
		}
	case *image.NRGBA64: // the same, 16 bits each
		for p := m.Pix; len(p) > 0; p = p[8:] {
			if [2]byte(p[6:]) == [2]byte{} && [6]byte(p) != [6]byte{} {
				return coloured
			}
		}
	}
	return ""
}

var chunkType = regexp.MustCompile(`^[A-Za-z]{4}$`)

// chunkName returns the type of a chunk as a finding can show it. The standard
// demands four letters, which can still be a private word.
func (s *Scanner) chunkName(kind string) string {
	if !chunkType.MatchString(kind) || s.Text("", []byte(kind)) != nil {
		return "***"
	}
	return kind
}
