// Package codec normalizes supported encoded images to oriented, straight sRGB
// RGBA8. Native codecs and color management are independent of Studio policy.
package codec

/*
#cgo pkg-config: libjpeg libheif lcms2 libwebp libtiff-4
#include "native.h"
*/
import "C"

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"unsafe"

	"github.com/goliatone/go-imagefx/raster"
)

var ErrDecode = errors.New("cannot decode image")
var ErrSize = errors.New("photo canvas exceeds the 40 megapixel or 32768 pixel edge limit")
var ErrProfile = errors.New("cannot convert embedded ICC profile; export an sRGB PNG or TIFF")

const maxProfile = 16 << 20

// Image owns normalized pixels; HasProfile distinguishes assumed sRGB inputs.
type Image struct {
	Pixels     raster.Buffer
	HasProfile bool
}
type Decoder struct{}

func sizeOK(w, h int) bool {
	return w > 0 && h > 0 && w <= 32768 && h <= 32768 && int64(w)*int64(h) <= 40000000
}

func (Decoder) Decode(ctx context.Context, encoded []byte) (Image, error) {
	var out Image
	if e := ctx.Err(); e != nil {
		return out, e
	}
	if len(encoded) == 0 {
		return out, ErrDecode
	}
	var profile, exif []byte
	orientation := 1
	space := 0
	if bytes.HasPrefix(encoded, []byte("\x89PNG\r\n\x1a\n")) {
		cfg, e := png.DecodeConfig(bytes.NewReader(encoded))
		if e != nil {
			return out, ErrDecode
		}
		if !sizeOK(cfg.Width, cfg.Height) {
			return out, ErrSize
		}
		profile, exif, e = pngMetadata(encoded)
		if e != nil {
			return out, e
		}
		im, e := png.Decode(bytes.NewReader(encoded))
		if e != nil {
			return out, ErrDecode
		}
		out.Pixels, e = rgba(ctx, im)
		if e != nil {
			return Image{}, e
		}
	} else {
		format := 0
		switch {
		case len(encoded) > 2 && encoded[0] == 255 && encoded[1] == 216:
			format = 1
			profile, exif = jpegMetadata(encoded)
		case len(encoded) > 12 && string(encoded[:4]) == "RIFF" && string(encoded[8:12]) == "WEBP":
			format = 3
			profile, exif = webpMetadata(encoded)
		case len(encoded) > 4 && (string(encoded[:4]) == "II*\x00" || string(encoded[:4]) == "MM\x00*" || string(encoded[:4]) == "II+\x00" || string(encoded[:4]) == "MM\x00+"):
			format = 4
		case len(encoded) > 12 && string(encoded[4:8]) == "ftyp":
			format = 2
		default:
			return out, ErrDecode
		}
		r := C.raster_decode((*C.uchar)(unsafe.Pointer(&encoded[0])), C.size_t(len(encoded)), C.int(format))
		defer C.raster_decoded_free(&r)
		switch r.error {
		case 0:
		case 2:
			return out, ErrSize
		default:
			return out, ErrDecode
		}
		if r.pixels == nil || !sizeOK(int(r.width), int(r.height)) {
			return out, ErrDecode
		}
		out.Pixels = raster.Buffer{Width: int(r.width), Height: int(r.height), Channels: 4, Pixels: C.GoBytes(unsafe.Pointer(r.pixels), C.int(r.width*r.height*4))}
		space = int(r.space)
		orientation = int(r.orientation)
		if r.profile_len > 0 {
			profile = C.GoBytes(unsafe.Pointer(r.profile), C.int(r.profile_len))
		}
		C.raster_decoded_free(&r) // Release native copies before color/orientation allocations.
	}
	if len(exif) > 0 {
		orientation = exifOrientation(exif)
	}
	if e := ctx.Err(); e != nil {
		return Image{}, e
	}
	var p *C.uchar
	if len(profile) > 0 {
		p = (*C.uchar)(unsafe.Pointer(&profile[0]))
	}
	b := out.Pixels
	if C.raster_color((*C.uchar)(unsafe.Pointer(&b.Pixels[0])), C.int(b.Width), C.int(b.Height), C.int(space), p, C.size_t(len(profile))) == 0 {
		return Image{}, ErrProfile
	}
	out.HasProfile = len(profile) > 0
	if orientation >= 2 && orientation <= 8 {
		var e error
		out.Pixels, e = orient(ctx, b, orientation)
		if e != nil {
			return Image{}, e
		}
	}
	if e := ctx.Err(); e != nil {
		return Image{}, e
	}
	return out, nil
}
func rgba(ctx context.Context, im image.Image) (raster.Buffer, error) {
	bounds := im.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if im, ok := im.(*image.NRGBA); ok && im.Stride == w*4 {
		return raster.Buffer{Width: w, Height: h, Channels: 4, Pixels: im.Pix[:w*h*4]}, ctx.Err()
	}
	b := raster.Buffer{Width: w, Height: h, Channels: 4, Pixels: make([]byte, w*h*4)}
	for y := 0; y < h; y++ {
		if e := ctx.Err(); e != nil {
			return raster.Buffer{}, e
		}
		for x := 0; x < w; x++ {
			var p color.NRGBA
			if gray, ok := im.(*image.Gray16); ok {
				v := gray.Gray16At(x+bounds.Min.X, y+bounds.Min.Y).Y
				p = color.NRGBA{uint8(min(v, 255)), uint8(min(v, 255)), uint8(min(v, 255)), 255}
			} else if straight, ok := im.(*image.NRGBA64); ok {
				v := straight.NRGBA64At(x+bounds.Min.X, y+bounds.Min.Y)
				p = color.NRGBA{uint8(v.R >> 8), uint8(v.G >> 8), uint8(v.B >> 8), uint8(v.A >> 8)}
			} else {
				p = color.NRGBAModel.Convert(im.At(x+bounds.Min.X, y+bounds.Min.Y)).(color.NRGBA)
			}
			i := (y*w + x) * 4
			b.Pixels[i], b.Pixels[i+1], b.Pixels[i+2], b.Pixels[i+3] = p.R, p.G, p.B, p.A
		}
	}
	return b, nil
}
func orient(ctx context.Context, b raster.Buffer, o int) (raster.Buffer, error) {
	w, h := b.Width, b.Height
	if o >= 5 {
		w, h = h, w
	}
	out := raster.Buffer{Width: w, Height: h, Channels: 4, Pixels: make([]byte, w*h*4)}
	for y := 0; y < h; y++ {
		if e := ctx.Err(); e != nil {
			return raster.Buffer{}, e
		}
		for x := 0; x < w; x++ {
			sx, sy := x, y
			switch o {
			case 2:
				sx = b.Width - 1 - x
			case 3:
				sx, sy = b.Width-1-x, b.Height-1-y
			case 4:
				sy = b.Height - 1 - y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, b.Height-1-x
			case 7:
				sx, sy = b.Width-1-y, b.Height-1-x
			case 8:
				sx, sy = b.Width-1-y, x
			}
			copy(out.Pixels[(y*w+x)*4:], b.Pixels[(sy*b.Width+sx)*4:][:4])
		}
	}
	return out, nil
}
func exifOrientation(b []byte) int {
	b = bytes.TrimPrefix(b, []byte("Exif\x00\x00"))
	if len(b) < 8 {
		return 1
	}
	var order binary.ByteOrder
	if string(b[:2]) == "II" {
		order = binary.LittleEndian
	} else if string(b[:2]) == "MM" {
		order = binary.BigEndian
	} else {
		return 1
	}
	off := uint64(order.Uint32(b[4:8]))
	if off > uint64(len(b)-2) {
		return 1
	}
	n := int(order.Uint16(b[off : off+2]))
	off += 2
	for i := 0; i < n; i++ {
		if off+12 > uint64(len(b)) {
			return 1
		}
		p := b[off : off+12]
		if order.Uint16(p[:2]) == 274 && order.Uint16(p[2:4]) == 3 && order.Uint32(p[4:8]) == 1 {
			return int(order.Uint16(p[8:10]))
		}
		off += 12
	}
	return 1
}
func pngMetadata(b []byte) (profile, exif []byte, err error) {
	for off := 8; off+12 <= len(b); {
		n := uint64(binary.BigEndian.Uint32(b[off : off+4]))
		if n > uint64(len(b)-off-12) {
			return nil, nil, ErrDecode
		}
		kind := string(b[off+4 : off+8])
		p := b[off+8 : off+8+int(n)]
		if kind == "iCCP" {
			zero := bytes.IndexByte(p, 0)
			if zero < 1 || zero+2 > len(p) || p[zero+1] != 0 {
				return nil, nil, ErrProfile
			}
			z, e := zlib.NewReader(bytes.NewReader(p[zero+2:]))
			if e != nil {
				return nil, nil, ErrProfile
			}
			profile, e = io.ReadAll(io.LimitReader(z, maxProfile+1))
			z.Close()
			if e != nil || len(profile) > maxProfile {
				return nil, nil, ErrProfile
			}
		}
		if kind == "eXIf" {
			exif = bytes.Clone(p)
		}
		off += int(n) + 12
	}
	return
}
func jpegMetadata(b []byte) (profile, exif []byte) {
	parts := map[int][]byte{}
	count := 0
	for off := 2; off+4 <= len(b); {
		if b[off] != 255 {
			break
		}
		marker := b[off+1]
		off += 2
		if marker == 0xda || marker == 0xd9 {
			break
		}
		if marker == 255 {
			off--
			continue
		}
		n := int(binary.BigEndian.Uint16(b[off : off+2]))
		if n < 2 || n > len(b)-off {
			break
		}
		p := b[off+2 : off+n]
		off += n
		if marker == 0xe1 && bytes.HasPrefix(p, []byte("Exif\x00\x00")) {
			exif = bytes.Clone(p)
		}
		if marker == 0xe2 && len(p) >= 14 && string(p[:12]) == "ICC_PROFILE\x00" {
			parts[int(p[12])] = p[14:]
			count = int(p[13])
		}
	}
	if count > 0 && len(parts) == count {
		for i := 1; i <= count; i++ {
			p, ok := parts[i]
			if !ok {
				return nil, exif
			}
			profile = append(profile, p...)
			if len(profile) > maxProfile {
				return []byte{0}, exif
			}
		}
	}
	return
}
func webpMetadata(b []byte) (profile, exif []byte) {
	for off := 12; off+8 <= len(b); {
		n := uint64(binary.LittleEndian.Uint32(b[off+4 : off+8]))
		if n > uint64(len(b)-off-8) {
			break
		}
		p := b[off+8 : off+8+int(n)]
		switch string(b[off : off+4]) {
		case "ICCP":
			profile = bytes.Clone(p)
		case "EXIF":
			exif = bytes.Clone(p)
		}
		off += 8 + int(n) + (int(n) & 1)
	}
	return
}
