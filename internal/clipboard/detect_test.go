package clipboard

import (
	"encoding/binary"
	"testing"
)

func makeISOBMFF(major string, compatible ...string) []byte {
	size := 16 + len(compatible)*4
	buf := make([]byte, size)
	binary.BigEndian.PutUint32(buf[0:4], uint32(size))
	copy(buf[4:8], "ftyp")
	copy(buf[8:12], major)
	for i, brand := range compatible {
		copy(buf[16+i*4:20+i*4], brand)
	}
	return buf
}

func TestDetectImage(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		wantMIME string
		wantExt  string
		wantOK   bool
	}{
		{name: "png", data: append([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, 0, 0), wantMIME: "image/png", wantExt: "png", wantOK: true},
		{name: "jpeg", data: []byte{0xff, 0xd8, 0xff, 0xe0, 0, 0}, wantMIME: "image/jpeg", wantExt: "jpg", wantOK: true},
		{name: "gif", data: []byte("GIF89a\x01\x00"), wantMIME: "image/gif", wantExt: "gif", wantOK: true},
		{name: "webp", data: []byte("RIFF\x00\x00\x00\x00WEBPxxxx"), wantMIME: "image/webp", wantExt: "webp", wantOK: true},
		{name: "heic", data: makeISOBMFF("heic", "mif1", "heic"), wantMIME: "image/heic", wantExt: "heic", wantOK: true},
		{name: "heic via mif1 compatible", data: makeISOBMFF("mif1", "heic"), wantMIME: "image/heic", wantExt: "heic", wantOK: true},
		{name: "heif", data: makeISOBMFF("mif1", "mif1"), wantMIME: "image/heif", wantExt: "heif", wantOK: true},
		{name: "avif unsupported", data: makeISOBMFF("avif", "mif1", "avif"), wantOK: false},
		{name: "svg unsupported", data: []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>"), wantOK: false},
		{name: "random unsupported", data: []byte("hello world"), wantOK: false},
		{name: "empty", data: nil, wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DetectImage(tt.data)
			if ok != tt.wantOK {
				t.Fatalf("DetectImage() ok = %v, want %v", ok, tt.wantOK)
			}
			if !tt.wantOK {
				return
			}
			if got.MIME != tt.wantMIME || got.Ext != tt.wantExt {
				t.Fatalf("DetectImage() = %+v, want MIME=%s Ext=%s", got, tt.wantMIME, tt.wantExt)
			}
		})
	}
}
