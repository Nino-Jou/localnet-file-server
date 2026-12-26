package clipboard

import (
	"bytes"
	"encoding/binary"
)

// ImageInfo 描述检测到的图片格式。
type ImageInfo struct {
	MIME string
	Ext  string
}

var (
	pngMagic  = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	gif87a    = []byte("GIF87a")
	gif89a    = []byte("GIF89a")
	jpegMagic = []byte{0xff, 0xd8, 0xff}
)

// DetectImage 通过文件头魔数检测图片格式。
// 目前支持 PNG、JPEG、GIF、WebP、HEIC、HEIF。
func DetectImage(data []byte) (ImageInfo, bool) {
	switch {
	case bytes.HasPrefix(data, pngMagic):
		return ImageInfo{MIME: "image/png", Ext: "png"}, true
	case bytes.HasPrefix(data, jpegMagic):
		return ImageInfo{MIME: "image/jpeg", Ext: "jpg"}, true
	case bytes.HasPrefix(data, gif87a) || bytes.HasPrefix(data, gif89a):
		return ImageInfo{MIME: "image/gif", Ext: "gif"}, true
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return ImageInfo{MIME: "image/webp", Ext: "webp"}, true
	default:
		return detectISOBMFFImage(data)
	}
}

func detectISOBMFFImage(data []byte) (ImageInfo, bool) {
	if len(data) < 12 || string(data[4:8]) != "ftyp" {
		return ImageInfo{}, false
	}
	boxSize := int(binary.BigEndian.Uint32(data[:4]))
	end := len(data)
	if boxSize >= 16 && boxSize < end {
		end = boxSize
	}
	if end > len(data) {
		end = len(data)
	}

	brands := make([]string, 0, 8)
	brands = append(brands, string(data[8:12]))
	for offset := 16; offset+4 <= end; offset += 4 {
		brands = append(brands, string(data[offset:offset+4]))
	}
	hasBrand := func(names ...string) bool {
		for _, brand := range brands {
			for _, name := range names {
				if brand == name {
					return true
				}
			}
		}
		return false
	}

	// AVIF/AVIS 不在当前支持范围内，避免被 mif1 兼容品牌误判为 HEIF。
	if hasBrand("avif", "avis") {
		return ImageInfo{}, false
	}
	if hasBrand("heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs") {
		return ImageInfo{MIME: "image/heic", Ext: "heic"}, true
	}
	if hasBrand("mif1", "msf1") {
		return ImageInfo{MIME: "image/heif", Ext: "heif"}, true
	}
	return ImageInfo{}, false
}
