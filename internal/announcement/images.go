package announcement

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Image policy: small, raster-only (no SVG/script carriers), served from this
// server only. The limits are enforced here and again by CHECK constraints.
const (
	MaxImageBytes          = 2 << 20
	MaxImageDimension      = 4096
	MaxImagesPerAnnounce   = 8
	ImageURLPrefix         = "/api/announcements/images/"
	imageRelativeDirectory = "announcements"
)

var imageSrcPattern = regexp.MustCompile(`^` + regexp.QuoteMeta(ImageURLPrefix) + `([0-9]{1,18})$`)

type Image struct {
	ID     int64  `json:"id"`
	URL    string `json:"url"`
	Mime   string `json:"mime"`
	Bytes  int    `json:"bytes"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

var imageExt = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif"}

func (s *Service) requireAdmin(ctx context.Context, actorID int64) error {
	var role string
	var active bool
	if err := s.db.QueryRowContext(ctx, "SELECT role,active FROM users WHERE id=?", actorID).Scan(&role, &active); err != nil || role != "admin" || !active {
		return fmt.Errorf("hanya admin aktif yang dapat mengelola pengumuman")
	}
	return nil
}

// StoreImage validates and saves an uploaded image under media/announcements so
// it is included in backups. The bytes are sniffed and decoded; the filename and
// the client's Content-Type are ignored.
func (s *Service) StoreImage(ctx context.Context, actorID int64, r io.Reader) (Image, error) {
	if s.dataDir == "" {
		return Image{}, fmt.Errorf("penyimpanan gambar belum dikonfigurasi")
	}
	if err := s.requireAdmin(ctx, actorID); err != nil {
		return Image{}, err
	}
	data, err := io.ReadAll(io.LimitReader(r, MaxImageBytes+1))
	if err != nil {
		return Image{}, fmt.Errorf("gagal membaca gambar")
	}
	if len(data) == 0 {
		return Image{}, fmt.Errorf("gambar kosong")
	}
	if len(data) > MaxImageBytes {
		return Image{}, fmt.Errorf("gambar maksimal %d MB", MaxImageBytes>>20)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Image{}, fmt.Errorf("berkas bukan gambar PNG, JPEG, atau GIF yang valid")
	}
	mime := "image/" + format
	if _, ok := imageExt[mime]; !ok {
		return Image{}, fmt.Errorf("format gambar tidak didukung")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxImageDimension || cfg.Height > MaxImageDimension {
		return Image{}, fmt.Errorf("dimensi gambar maksimal %d×%d piksel", MaxImageDimension, MaxImageDimension)
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	rel := filepath.ToSlash(filepath.Join(imageRelativeDirectory, digest[:2], digest+imageExt[mime]))
	abs := filepath.Join(s.dataDir, "media", filepath.FromSlash(rel))
	if err = os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		return Image{}, err
	}
	if err = os.WriteFile(abs, data, 0600); err != nil {
		return Image{}, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO announcement_images(mime,byte_size,width,height,sha256,relative_path,created_by,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		mime, len(data), cfg.Width, cfg.Height, digest, rel, actorID, s.now().UTC().Format("2006-01-02T15:04:05.000000000Z07:00"))
	if err != nil {
		return Image{}, err
	}
	id, _ := res.LastInsertId()
	return Image{ID: id, URL: ImageURLPrefix + strconv.FormatInt(id, 10), Mime: mime, Bytes: len(data), Width: cfg.Width, Height: cfg.Height}, nil
}

// OpenImage returns the file path and MIME type of an image the caller may see:
// admins can see everything; other roles only images that belong to a published
// announcement addressed to them.
func (s *Service) OpenImage(ctx context.Context, userID int64, role string, id int64) (path, mime string, err error) {
	var rel string
	var announcementAudience sql.NullString
	err = s.db.QueryRowContext(ctx, `SELECT i.relative_path,i.mime,a.audience FROM announcement_images i LEFT JOIN announcements a ON a.id=i.announcement_id WHERE i.id=?`, id).
		Scan(&rel, &mime, &announcementAudience)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", fmt.Errorf("gambar tidak ditemukan")
	}
	if err != nil {
		return "", "", err
	}
	if role != "admin" {
		want := "internal"
		if role == "student" {
			want = "external"
		}
		if !announcementAudience.Valid || announcementAudience.String != want {
			return "", "", fmt.Errorf("gambar tidak ditemukan")
		}
	}
	if s.dataDir == "" {
		return "", "", fmt.Errorf("gambar tidak ditemukan")
	}
	base := filepath.Join(s.dataDir, "media")
	abs := filepath.Join(base, filepath.FromSlash(rel))
	if within, relErr := filepath.Rel(base, abs); relErr != nil || strings.HasPrefix(within, "..") {
		return "", "", fmt.Errorf("gambar tidak ditemukan")
	}
	return abs, mime, nil
}

// restrictImages drops every <img> whose src is not one of this server's
// announcement images and returns the ids that remain. It runs on already
// sanitised HTML, so it only needs to understand well-formed tags.
func restrictImages(sanitized string) (string, []int64) {
	if !strings.Contains(sanitized, "<img") {
		return sanitized, nil
	}
	var out strings.Builder
	var ids []int64
	z := html.NewTokenizer(strings.NewReader(sanitized))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		raw := z.Raw()
		if tt == html.StartTagToken || tt == html.SelfClosingTagToken {
			if name, hasAttr := z.TagName(); string(name) == "img" {
				src := ""
				for hasAttr {
					var k, v []byte
					k, v, hasAttr = z.TagAttr()
					if string(k) == "src" {
						src = string(v)
					}
				}
				m := imageSrcPattern.FindStringSubmatch(src)
				if m == nil {
					continue
				}
				id, _ := strconv.ParseInt(m[1], 10, 64)
				ids = append(ids, id)
			}
		}
		out.Write(raw)
	}
	return out.String(), ids
}

// linkImages attaches uploaded images to a new announcement. Only images the
// actor uploaded and that are not used elsewhere may be linked.
func linkImages(ctx context.Context, tx *sql.Tx, announcementID, actorID int64, ids []int64) error {
	for _, id := range ids {
		res, err := tx.ExecContext(ctx, "UPDATE announcement_images SET announcement_id=? WHERE id=? AND created_by=? AND announcement_id IS NULL", announcementID, id, actorID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return fmt.Errorf("gambar #%d tidak dapat dipakai (bukan unggahan Anda atau sudah dipakai pengumuman lain)", id)
		}
	}
	return nil
}
