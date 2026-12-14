package announcement

import (
	"context"
	"database/sql"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/microcosm-cc/bluemonday"
)

var ugcPolicy = bluemonday.UGCPolicy()

// prepareBody sanitizes HTML then preserves plain-text newlines for HTML display.
func prepareBody(raw string) string {
	sanitized := strings.TrimSpace(ugcPolicy.Sanitize(raw))
	if sanitized == "" {
		return ""
	}
	// Plain text (no tags left): escape and keep line breaks so frontend
	// dangerouslySetInnerHTML does not collapse newlines into spaces.
	if !strings.Contains(sanitized, "<") {
		return strings.ReplaceAll(html.EscapeString(sanitized), "\n", "<br>")
	}
	return sanitized
}

type Service struct {
	db      *sql.DB
	now     func() time.Time
	dataDir string
}

// New creates the service. dataDir is only needed for inline image uploads.
func New(db *sql.DB, dataDir ...string) *Service {
	s := &Service{db: db, now: time.Now}
	if len(dataDir) > 0 {
		s.dataDir = dataDir[0]
	}
	return s
}

type Announcement struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Audience  string    `json:"audience"`
	CreatedBy int64     `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
}

type Input struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Audience string `json:"audience"`
}

func validate(in *Input) ([]int64, error) {
	in.Title = strings.TrimSpace(in.Title)
	var imageIDs []int64
	in.Body, imageIDs = restrictImages(prepareBody(in.Body))
	if len(imageIDs) > MaxImagesPerAnnounce {
		return nil, fmt.Errorf("maksimal %d gambar per pengumuman", MaxImagesPerAnnounce)
	}
	in.Audience = strings.TrimSpace(in.Audience)
	if len([]rune(in.Title)) < 2 || len([]rune(in.Title)) > 120 {
		return nil, fmt.Errorf("judul pengumuman harus 2–120 karakter")
	}
	if len([]rune(in.Body)) < 1 || len([]rune(in.Body)) > 20000 {
		return nil, fmt.Errorf("isi pengumuman harus 1–20.000 karakter")
	}
	if in.Audience != "internal" && in.Audience != "external" {
		return nil, fmt.Errorf("sasaran pengumuman tidak valid")
	}
	return imageIDs, nil
}

func (s *Service) List(ctx context.Context, userID int64, role string) ([]Announcement, error) {
	if userID <= 0 {
		return nil, fmt.Errorf("akun tidak valid")
	}
	var audience string
	switch role {
	case "student":
		audience = "external"
	case "admin":
		audience = "all"
	case "teacher", "proctor", "supervisor":
		audience = "internal"
	default:
		return nil, fmt.Errorf("peran pengumuman tidak valid")
	}
	var active int
	var actualRole string
	if err := s.db.QueryRowContext(ctx, "SELECT role,active FROM users WHERE id=?", userID).Scan(&actualRole, &active); err != nil || active != 1 || actualRole != role {
		return nil, fmt.Errorf("akun tidak aktif atau peran tidak cocok")
	}
	query := `SELECT a.id,a.title,a.body,a.audience,COALESCE(a.created_by,0),a.created_at
		FROM announcements a`
	args := []any{}
	if audience != "all" {
		query += " WHERE a.audience=?"
		args = append(args, audience)
	}
	query += " ORDER BY a.created_at DESC,a.id DESC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Announcement{}
	for rows.Next() {
		var item Announcement
		var stamp string
		if err := rows.Scan(&item.ID, &item.Title, &item.Body, &item.Audience, &item.CreatedBy, &stamp); err != nil {
			return nil, err
		}
		item.CreatedAt, err = time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return nil, fmt.Errorf("waktu pengumuman tidak valid")
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Service) Create(ctx context.Context, actorID int64, in Input) (Announcement, error) {
	imageIDs, err := validate(&in)
	if err != nil {
		return Announcement{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Announcement{}, err
	}
	defer tx.Rollback()
	var role string
	var active bool
	if err = tx.QueryRowContext(ctx, "SELECT role,active FROM users WHERE id=?", actorID).Scan(&role, &active); err != nil || role != "admin" || !active {
		return Announcement{}, fmt.Errorf("hanya admin aktif yang dapat membuat pengumuman")
	}
	createdAt := s.now().UTC()
	stamp := createdAt.Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, "INSERT INTO announcements(title,body,audience,created_by,created_at) VALUES(?,?,?,?,?)", in.Title, in.Body, in.Audience, actorID, stamp)
	if err != nil {
		return Announcement{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Announcement{}, err
	}
	if err = linkImages(ctx, tx, id, actorID, imageIDs); err != nil {
		return Announcement{}, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,detail_json,created_at) VALUES(?,'announcement.create','announcement',?,'{}',?)", actorID, fmt.Sprint(id), stamp); err != nil {
		return Announcement{}, err
	}
	if err = tx.Commit(); err != nil {
		return Announcement{}, err
	}
	return Announcement{ID: id, Title: in.Title, Body: in.Body, Audience: in.Audience, CreatedBy: actorID, CreatedAt: createdAt}, nil
}

func (s *Service) Delete(ctx context.Context, actorID, id int64) error {
	if id <= 0 {
		return fmt.Errorf("ID pengumuman tidak valid")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var role string
	var active bool
	if err = tx.QueryRowContext(ctx, "SELECT role,active FROM users WHERE id=?", actorID).Scan(&role, &active); err != nil || role != "admin" || !active {
		return fmt.Errorf("hanya admin aktif yang dapat menghapus pengumuman")
	}
	var imagePaths []string
	pathRows, err := tx.QueryContext(ctx, "SELECT relative_path FROM announcement_images WHERE announcement_id=?", id)
	if err != nil {
		return err
	}
	for pathRows.Next() {
		var rel string
		if err = pathRows.Scan(&rel); err != nil {
			pathRows.Close()
			return err
		}
		imagePaths = append(imagePaths, rel)
	}
	if err = pathRows.Close(); err != nil {
		return err
	}
	// Without a data directory the files cannot be located, so deleting the
	// rows would orphan them for good. Refuse before anything changes.
	if len(imagePaths) > 0 && s.dataDir == "" {
		return fmt.Errorf("pengumuman memuat gambar tetapi penyimpanan gambar belum dikonfigurasi; penghapusan dibatalkan")
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM announcements WHERE id=?", id)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return fmt.Errorf("pengumuman tidak ditemukan")
	}
	stamp := s.now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,detail_json,created_at) VALUES(?,'announcement.delete','announcement',?,'{}',?)", actorID, fmt.Sprint(id), stamp); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.removeUnreferencedImages(ctx, imagePaths)
	return nil
}

// removeUnreferencedImages deletes image files no row points to any more. Files
// are content-addressed, so the same bytes may back several rows.
func (s *Service) removeUnreferencedImages(ctx context.Context, relPaths []string) {
	if s.dataDir == "" {
		return // never resolve against the working directory
	}
	for _, rel := range relPaths {
		var n int
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM announcement_images WHERE relative_path=?", rel).Scan(&n); err == nil && n == 0 {
			_ = os.Remove(filepath.Join(s.dataDir, "media", filepath.FromSlash(rel)))
		}
	}
}
