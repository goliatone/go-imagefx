package codec_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"github.com/goliatone/go-imagefx/codec"
	"hash/crc32"
	"os"
	"testing"
)

func TestDecodeLimitsAndCancellation(t *testing.T) {
	d := codec.Decoder{}
	for _, raw := range [][]byte{nil, []byte("not an image"), {255, 216, 255}, []byte("II*\x00broken")} {
		if _, e := d.Decode(context.Background(), raw); !errors.Is(e, codec.ErrDecode) {
			t.Fatalf("malformed source: %v", e)
		}
	}
	raw, e := codec.PNG(context.Background(), 1, 1, 4, []byte{1, 2, 3, 255})
	if e != nil {
		t.Fatal(e)
	}
	binary.BigEndian.PutUint32(raw[16:20], 40001)
	binary.BigEndian.PutUint32(raw[29:33], crc32.ChecksumIEEE(raw[12:29]))
	if _, e = d.Decode(context.Background(), raw); !errors.Is(e, codec.ErrSize) {
		t.Fatalf("oversized header: %v", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = d.Decode(ctx, raw); !errors.Is(e, context.Canceled) {
		t.Fatalf("cancelled decode: %v", e)
	}
}
func TestDecodeLocalSourceIsNotUploadLimited(t *testing.T) {
	raw, e := os.ReadFile("testdata/oriented.jpg")
	if e != nil {
		t.Fatal(e)
	}
	want, e := (codec.Decoder{}).Decode(context.Background(), raw)
	if e != nil {
		t.Fatal(e)
	}
	// Valid encoded image with trailing data, as can occur in local source files.
	large := make([]byte, (64<<20)+1)
	copy(large, raw)
	got, e := (codec.Decoder{}).Decode(context.Background(), large)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(got.Pixels.Pixels, want.Pixels.Pixels) {
		t.Fatal("local source changed")
	}
}
