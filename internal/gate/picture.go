package gate

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image/png"
	"io"
	"regexp"
)

// picture is where pictures for the documentation go, such as the screens in
// the README. People look at what they show. The checks make sure that they
// hold nothing else.
var picture = regexp.MustCompile(`^docs/images/[^/]+\.png$`)

// plainChunks are the parts of a PNG file that show its pixels, with the size
// that the PNG standard sets for some of them. image/png checks the others.
// Other parts can hold text, such as names, places and times.
var plainChunks = map[string]int{"IHDR": 13, "PLTE": -1, "tRNS": -1, "sRGB": 1, "gAMA": 4, "pHYs": 9, "IDAT": -1, "IEND": 0}

const (
	pngSignature = "\x89PNG\r\n\x1a\n"
	maxPicture   = 512 << 10
	// image/png makes room for all pixels before it reads them.
	maxPixels = 32_000_000

	reencode = "Re-encode it as a plain PNG"
	hiding   = ", which can hide private data. "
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
		case kind == "IHDR" && uint64(binary.BigEndian.Uint32(data))*uint64(binary.BigEndian.Uint32(data[4:])) > maxPixels:
			return "a picture with more than 32 million pixels. Make it smaller"
		}
		seen[kind] = true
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
	if err == nil {
		_, err = png.Decode(bytes.NewReader(content))
	}
	if err != nil {
		return "a picture that cannot be decoded. " + reencode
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
