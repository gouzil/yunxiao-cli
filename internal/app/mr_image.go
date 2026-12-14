package app

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/gouzil/yunxiao-cli/internal/yunxiao"
)

func readCommentImage(filename string) (yunxiao.CommentImage, error) {
	var image yunxiao.CommentImage
	f, err := os.Open(filename)
	if err != nil {
		return image, err
	}
	defer f.Close()
	const limit = 10 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return image, err
	}
	if len(data) > limit {
		return image, fmt.Errorf("%s exceeds the 10 MiB image limit", filename)
	}
	switch http.DetectContentType(data) {
	case "image/png":
		image.Extension = "png"
	case "image/jpeg":
		image.Extension = "jpg"
	case "image/gif":
		image.Extension = "gif"
	case "image/webp":
		image.Extension = "webp"
	default:
		var root struct {
			XMLName xml.Name `xml:"svg"`
		}
		if xml.Unmarshal(data, &root) != nil {
			return image, fmt.Errorf("%s: expected a PNG, JPEG, GIF, WebP or SVG image", filename)
		}
		image.Extension = "svg"
	}
	image.Data = data
	return image, nil
}
