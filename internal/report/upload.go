package report

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/labstack/echo/v5"
	"presence/internal/report/reportdb"
)

const maxFile = 8 << 20

var extensions = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "application/pdf": ".pdf"}

func (s *service) upload(c *echo.Context) error {
	req := c.Request()
	req.Body = http.MaxBytesReader(c.Response(), req.Body, maxFile+(64<<10))
	err := req.ParseMultipartForm(maxFile)
	if req.MultipartForm != nil {
		defer req.MultipartForm.RemoveAll()
	}
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			return echo.NewHTTPError(413, "file too large")
		}
		return echo.NewHTTPError(400, "invalid multipart request")
	}
	f, _, err := req.FormFile("file")
	if err != nil {
		return echo.NewHTTPError(422, "file required")
	}
	defer f.Close()
	var prefix [512]byte
	n, err := io.ReadFull(f, prefix[:])
	if err != nil && err != io.ErrUnexpectedEOF {
		return echo.NewHTTPError(422, "invalid file")
	}
	media := http.DetectContentType(prefix[:n])
	if extensions[media] == "" {
		return echo.NewHTTPError(415, "expected JPEG, PNG or PDF")
	}
	if _, err = f.Seek(0, 0); err != nil {
		return err
	}
	var b [16]byte
	rand.Read(b[:])
	id := hex.EncodeToString(b[:])
	dest := filepath.Join(s.dir, id)
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	size, err := io.Copy(out, io.LimitReader(f, maxFile+1))
	closeErr := out.Close()
	if err != nil || closeErr != nil {
		os.Remove(dest)
		return errors.Join(err, closeErr)
	}
	if size > maxFile {
		os.Remove(dest)
		return echo.NewHTTPError(413, "file too large")
	}
	err = s.q.RegisterUpload(req.Context(), reportdb.RegisterUploadParams{ID: id, OwnerID: c.Get("user_id").(int64), MediaType: media, SizeBytes: size})
	if err != nil {
		os.Remove(dest)
		return err
	}
	return c.JSON(201, map[string]any{"id": id, "size_bytes": size, "media_type": media})
}
func (s *service) download(c *echo.Context) error {
	row, err := s.q.VisibleUpload(c.Request().Context(), reportdb.VisibleUploadParams{ID: c.Param("id"), OwnerID: c.Get("user_id").(int64), Staff: staff(c)})
	if err != nil {
		return dbError(err)
	}
	f, err := os.Open(filepath.Join(s.dir, row.ID))
	if err != nil {
		return err
	}
	defer f.Close()
	c.Response().Header().Set("Content-Disposition", "attachment; filename="+row.ID+extensions[row.MediaType])
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	c.Response().Header().Set("Cache-Control", "private, no-store")
	return c.Stream(200, row.MediaType, f)
}
