package codec

/*
#cgo pkg-config: zlib-ng
#include "native.h"
*/
import "C"
import (
	"bytes"
	"context"
	"encoding/binary"
	"github.com/goliatone/go-imagefx/raster"
	"hash/crc32"
	"math"
	"sort"
	"strings"
	"unsafe"
)

// PNG emits deterministic Pillow-compatible PNG bytes. Channels may be 1,3 or4.
// Input is packed, copied neither into native storage nor retained after return.
type PNGOptions struct {
	// Bilevel packs gray8 samples (>=128 white) into a one-bit PNG.
	Bilevel bool
	DPI     float64
	Text    map[string]string
}

func PNG(ctx context.Context, width, height, channels int, pixels []byte) ([]byte, error) {
	return PNGWithOptions(ctx, width, height, channels, pixels, PNGOptions{})
}
func PNGWithOptions(ctx context.Context, width, height, channels int, pixels []byte, options PNGOptions) ([]byte, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if !sizeOK(width, height) || (channels != 1 && channels != 3 && channels != 4) || len(pixels) != width*height*channels {
		return nil, raster.ErrInvalid
	}
	if math.IsNaN(options.DPI) || math.IsInf(options.DPI, 0) || options.DPI < 0 || options.DPI > 100000 || options.Bilevel && channels != 1 {
		return nil, raster.ErrInvalid
	}
	encodedWidth := width
	if options.Bilevel {
		encodedWidth = (width + 7) / 8
		packed := make([]byte, encodedWidth*height)
		for y := 0; y < height; y++ {
			if e := ctx.Err(); e != nil {
				return nil, e
			}
			for x := 0; x < width; x++ {
				if pixels[y*width+x] >= 128 {
					packed[y*encodedWidth+x/8] |= 1 << uint(7-x%8)
				}
			}
		}
		pixels = packed
	}
	var n C.size_t
	p := C.raster_png_data((*C.uchar)(unsafe.Pointer(&pixels[0])), C.int(encodedWidth), C.int(height), C.int(channels), &n)
	if p == nil {
		return nil, ErrDecode
	}
	defer C.raster_encoded_free(p)
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	compressed := unsafe.Slice((*byte)(unsafe.Pointer(p)), int(n))
	var out bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(kind string, data []byte) {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(len(data)))
		out.Write(b[:])
		out.WriteString(kind)
		out.Write(data)
		hash := crc32.NewIEEE()
		hash.Write([]byte(kind))
		hash.Write(data)
		binary.BigEndian.PutUint32(b[:], hash.Sum32())
		out.Write(b[:])
	}
	var header [13]byte
	binary.BigEndian.PutUint32(header[:4], uint32(width))
	binary.BigEndian.PutUint32(header[4:8], uint32(height))
	header[8] = 8
	if options.Bilevel {
		header[8] = 1
	}
	switch channels {
	case 3:
		header[9] = 2
	case 4:
		header[9] = 6
	}
	chunk("IHDR", header[:])
	keys := make([]string, 0, len(options.Text))
	for key := range options.Text {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := options.Text[key]
		if len(key) < 1 || len(key) > 79 || strings.ContainsRune(key, 0) || strings.ContainsRune(value, 0) || len(value) > 1<<20 {
			return nil, raster.ErrInvalid
		}
		for _, r := range key + value {
			if r > 255 {
				return nil, raster.ErrInvalid
			}
		}
		data := []byte{}
		for _, r := range key {
			data = append(data, byte(r))
		}
		data = append(data, 0)
		for _, r := range value {
			data = append(data, byte(r))
		}
		chunk("tEXt", data)
	}
	if options.DPI > 0 {
		var physical [9]byte
		n := uint32(options.DPI/0.0254 + 0.5)
		binary.BigEndian.PutUint32(physical[:4], n)
		binary.BigEndian.PutUint32(physical[4:8], n)
		physical[8] = 1
		chunk("pHYs", physical[:])
	}
	block := max(65536, width*4)
	for len(compressed) > 0 {
		k := min(block, len(compressed))
		chunk("IDAT", compressed[:k])
		compressed = compressed[k:]
	}
	chunk("IEND", nil)
	return out.Bytes(), nil
}

// JPEG accepts packed RGB8 and baseline quality 1..100.
func JPEG(ctx context.Context, width, height, quality int, rgb []byte) ([]byte, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if !sizeOK(width, height) || quality < 1 || quality > 100 || len(rgb) != width*height*3 {
		return nil, raster.ErrInvalid
	}
	var n C.size_t
	p := C.raster_jpeg_data((*C.uchar)(unsafe.Pointer(&rgb[0])), C.int(width), C.int(height), C.int(quality), &n)
	if p == nil {
		return nil, ErrDecode
	}
	defer C.raster_encoded_free(p)
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	return C.GoBytes(unsafe.Pointer(p), C.int(n)), nil
}
