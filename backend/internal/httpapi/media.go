package httpapi

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg" // teaches image.DecodeConfig to read JPEG
	_ "image/png"  // and PNG
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	evgen "billevents/backend/internal/events/gen"
)

// MediaStore is where uploaded files live. *storage.Local fits; so will BillPay's storage later.
type MediaStore interface {
	Save(key string, r io.Reader) error
	Delete(key string) error
	Path(key string) (string, bool)
}

const (
	maxImageBytes = 5 << 20 // 5 MB
	minImageWidth = 600
	minImageHigh  = 300
	maxImageSide  = 6000
)

type uploadedImage struct {
	data          []byte
	contentType   string
	ext           string
	width, height int
}

// readImage reads and checks an uploaded photo. On a problem it returns a status and a message.
func readImage(c *gin.Context) (uploadedImage, int, string) {
	// The file plus a little room for the form wrapped around it.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImageBytes+(1<<20))
	fh, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) || strings.Contains(err.Error(), "too large") {
			return uploadedImage{}, http.StatusRequestEntityTooLarge, "the photo must be 5 MB or smaller"
		}
		return uploadedImage{}, http.StatusBadRequest, "send the photo as a form field named \"file\""
	}
	if fh.Size > maxImageBytes {
		return uploadedImage{}, http.StatusRequestEntityTooLarge, "the photo must be 5 MB or smaller"
	}
	f, err := fh.Open()
	if err != nil {
		return uploadedImage{}, http.StatusBadRequest, "the photo could not be read"
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
	if err != nil || len(data) > maxImageBytes {
		return uploadedImage{}, http.StatusBadRequest, "the photo could not be read"
	}

	// Look at the BYTES, never the file name or what the browser claims.
	kind := http.DetectContentType(data)
	ext := map[string]string{"image/jpeg": "jpg", "image/png": "png"}[kind]
	if ext == "" {
		return uploadedImage{}, http.StatusUnsupportedMediaType, "the photo must be a JPG or PNG image"
	}
	// Reads only the header: enough to prove it is a picture and learn its size.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return uploadedImage{}, http.StatusUnsupportedMediaType, "the file is not a readable image"
	}
	if cfg.Width < minImageWidth || cfg.Height < minImageHigh {
		return uploadedImage{}, http.StatusUnprocessableEntity, "the photo is too small: use at least 600 by 300 pixels"
	}
	if cfg.Width > maxImageSide || cfg.Height > maxImageSide {
		return uploadedImage{}, http.StatusUnprocessableEntity, "the photo is too large: at most 6000 pixels on each side"
	}
	return uploadedImage{data: data, contentType: kind, ext: ext, width: cfg.Width, height: cfg.Height}, 0, ""
}

// GET /media/:key   (event photos are public, like the events themselves)
func handleMedia(m MediaStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		path, ok := m.Path(c.Param("key"))
		if ok {
			_, err := os.Stat(path)
			ok = err == nil
		}
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		// The name is random and never reused, so browsers may keep the file for a year.
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.Header("X-Content-Type-Options", "nosniff")
		c.File(path)
	}
}

// mediaURL turns a storage key into the address a browser asks for (nil when there is none).
func mediaURL(key string) any {
	if key == "" {
		return nil
	}
	return "/media/" + key
}

func imageViews(rows []evgen.ListEventImagesRow) []gin.H {
	out := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		out = append(out, gin.H{"id": r.ID, "url": "/media/" + r.StorageKey, "width": r.Width, "height": r.Height})
	}
	return out
}

func coverURL(rows []evgen.ListEventImagesRow) any {
	if len(rows) == 0 {
		return nil
	}
	return "/media/" + rows[0].StorageKey
}
