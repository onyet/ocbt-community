package announcement

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ocbt/internal/academic"
	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type imageFixture struct {
	dir     string
	svc     *Service
	store   *storage.Store
	teacher identity.User
	student academic.Student
}

func newImageFixture(t *testing.T) *imageFixture {
	t.Helper()
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.DB.Close() })
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-admin-123"}); err != nil {
		t.Fatal(err)
	}
	f := &imageFixture{dir: dir, store: store, svc: New(store.DB, dir)}
	if f.teacher, err = ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru", DisplayName: "Guru", Role: "teacher", Password: "password-guru-123"}); err != nil {
		t.Fatal(err)
	}
	if f.student, err = academic.New(store.DB).CreateStudent(ctx, 1, academic.StudentInput{StudentNumber: "001", Username: "siswa", DisplayName: "Siswa", Password: "password-siswa-123"}); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestStoreImageEnforcesTypeSizeAndRole(t *testing.T) {
	f := newImageFixture(t)
	ctx := context.Background()
	img, err := f.svc.StoreImage(ctx, 1, bytes.NewReader(pngBytes(t, 40, 20)))
	if err != nil || img.Mime != "image/png" || img.Width != 40 || img.Height != 20 || img.URL != fmt.Sprintf("/api/announcements/images/%d", img.ID) {
		t.Fatalf("img=%+v err=%v", img, err)
	}
	var rel string
	if err = f.store.DB.QueryRow("SELECT relative_path FROM announcement_images WHERE id=?", img.ID).Scan(&rel); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rel, "announcements/") {
		t.Fatalf("images must live under media/ so backups include them: %s", rel)
	}
	if _, err = os.Stat(filepath.Join(f.dir, "media", filepath.FromSlash(rel))); err != nil {
		t.Fatal(err)
	}
	reject := map[string][]byte{
		"svg":       []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`),
		"html":      []byte("<html><script>alert(1)</script></html>"),
		"garbage":   []byte("bukan gambar"),
		"empty":     {},
		"too large": append(pngBytes(t, 10, 10), bytes.Repeat([]byte{0}, MaxImageBytes)...),
		"too wide":  pngBytes(t, MaxImageDimension+1, 1),
	}
	for name, data := range reject {
		if _, err = f.svc.StoreImage(ctx, 1, bytes.NewReader(data)); err == nil {
			t.Errorf("%s must be rejected", name)
		}
	}
	if _, err = f.svc.StoreImage(ctx, f.teacher.ID, bytes.NewReader(pngBytes(t, 5, 5))); err == nil {
		t.Error("teacher must not upload announcement images")
	}
	if _, err = New(f.store.DB).StoreImage(ctx, 1, bytes.NewReader(pngBytes(t, 5, 5))); err == nil {
		t.Error("service without a data dir must refuse uploads")
	}
}

func TestRestrictImagesKeepsOnlyOwnAnnouncementImages(t *testing.T) {
	in := `<p>a</p><img src="/api/announcements/images/7" alt="ok"><img src="https://evil.example/x.png"><img src="//evil.example/y.png"><img src="/api/announcements/images/7/../../secret"><img src="data:image/png;base64,AAAA"><img src="/api/announcements/images/9"><p>z</p>`
	out, ids := restrictImages(in)
	if len(ids) != 2 || ids[0] != 7 || ids[1] != 9 {
		t.Fatalf("ids=%v out=%s", ids, out)
	}
	for _, bad := range []string{"evil.example", "data:", "secret"} {
		if strings.Contains(out, bad) {
			t.Fatalf("%q survived: %s", bad, out)
		}
	}
	if !strings.Contains(out, "<p>a</p>") || !strings.Contains(out, "<p>z</p>") {
		t.Fatalf("text lost: %s", out)
	}
	if clean, none := restrictImages("<p>tanpa gambar</p>"); clean != "<p>tanpa gambar</p>" || none != nil {
		t.Fatalf("no-image fast path: %q %v", clean, none)
	}
}

func TestAnnouncementImagesAreLinkedScopedAndCleanedUp(t *testing.T) {
	f := newImageFixture(t)
	ctx := context.Background()
	img, err := f.svc.StoreImage(ctx, 1, bytes.NewReader(pngBytes(t, 30, 30)))
	if err != nil {
		t.Fatal(err)
	}
	body := `<p>Denah ruang</p><img src="` + img.URL + `" alt="denah"><img src="https://evil.example/t.png">`
	// An unlinked upload is visible to admins only.
	if _, _, err = f.svc.OpenImage(ctx, 1, "admin", img.ID); err != nil {
		t.Fatalf("admin draft image: %v", err)
	}
	if _, _, err = f.svc.OpenImage(ctx, f.student.UserID, "student", img.ID); err == nil {
		t.Fatal("student must not see an unpublished image")
	}
	// An image uploaded by someone else cannot be hijacked by this announcement.
	if _, err = f.store.DB.Exec("UPDATE announcement_images SET created_by=? WHERE id=?", f.teacher.ID, img.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.Create(ctx, 1, Input{Title: "Curian", Body: body, Audience: "external"}); err == nil {
		t.Fatal("an image uploaded by another account must not be linkable")
	}
	if _, err = f.store.DB.Exec("UPDATE announcement_images SET created_by=1 WHERE id=?", img.ID); err != nil {
		t.Fatal(err)
	}
	item, err := f.svc.Create(ctx, 1, Input{Title: "Denah", Body: body, Audience: "external"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(item.Body, "evil.example") || !strings.Contains(item.Body, img.URL) {
		t.Fatalf("stored body = %s", item.Body)
	}
	if _, _, err = f.svc.OpenImage(ctx, f.student.UserID, "student", img.ID); err != nil {
		t.Fatalf("student must see an image of an external announcement: %v", err)
	}
	if _, _, err = f.svc.OpenImage(ctx, f.teacher.ID, "teacher", img.ID); err == nil {
		t.Fatal("teacher must not see an image that belongs to a student announcement")
	}
	// The same image cannot be reused by a second announcement.
	if _, err = f.svc.Create(ctx, 1, Input{Title: "Pakai ulang", Body: body, Audience: "internal"}); err == nil {
		t.Fatal("an image may belong to one announcement only")
	}
	var rel string
	if err = f.store.DB.QueryRow("SELECT relative_path FROM announcement_images WHERE id=?", img.ID).Scan(&rel); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(f.dir, "media", filepath.FromSlash(rel))
	if err = f.svc.Delete(ctx, 1, item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("image file must be removed with its announcement, stat err=%v", err)
	}
	var n int
	if err = f.store.DB.QueryRow("SELECT COUNT(*) FROM announcement_images").Scan(&n); err != nil || n != 0 {
		t.Fatalf("image rows left: %d %v", n, err)
	}
}

func TestSameImageBytesSurviveDeletingOneAnnouncement(t *testing.T) {
	f := newImageFixture(t)
	ctx := context.Background()
	data := pngBytes(t, 12, 12)
	var items []Announcement
	var rel string
	for i := 0; i < 2; i++ {
		img, err := f.svc.StoreImage(ctx, 1, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		item, err := f.svc.Create(ctx, 1, Input{Title: fmt.Sprintf("Info %d", i), Body: `<img src="` + img.URL + `">`, Audience: "external"})
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
		if err = f.store.DB.QueryRow("SELECT relative_path FROM announcement_images WHERE id=?", img.ID).Scan(&rel); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(f.dir, "media", filepath.FromSlash(rel))
	if err := f.svc.Delete(ctx, 1, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("shared file removed while still referenced: %v", err)
	}
	if err := f.svc.Delete(ctx, 1, items[1].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("last reference gone, file must be removed: %v", err)
	}
}

func TestTooManyImagesRejected(t *testing.T) {
	f := newImageFixture(t)
	ctx := context.Background()
	var body strings.Builder
	for i := 0; i <= MaxImagesPerAnnounce; i++ {
		img, err := f.svc.StoreImage(ctx, 1, bytes.NewReader(pngBytes(t, 5+i, 5)))
		if err != nil {
			t.Fatal(err)
		}
		body.WriteString(`<img src="` + img.URL + `">`)
	}
	if _, err := f.svc.Create(ctx, 1, Input{Title: "Terlalu banyak", Body: body.String(), Audience: "external"}); err == nil || !strings.Contains(err.Error(), "maksimal") {
		t.Fatalf("err=%v", err)
	}
}

// A service built without a data directory must not delete rows whose files it
// cannot locate, and must never resolve media paths against the working directory.
func TestDeleteWithoutDataDirKeepsAnnouncementWithImages(t *testing.T) {
	f := newImageFixture(t)
	ctx := context.Background()
	img, err := f.svc.StoreImage(ctx, 1, bytes.NewReader(pngBytes(t, 12, 12)))
	if err != nil {
		t.Fatal(err)
	}
	item, err := f.svc.Create(ctx, 1, Input{Title: "Denah", Body: `<img src="` + img.URL + `">`, Audience: "external"})
	if err != nil {
		t.Fatal(err)
	}
	var rel string
	if err = f.store.DB.QueryRowContext(ctx, "SELECT relative_path FROM announcement_images WHERE id=?", img.ID).Scan(&rel); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(f.dir, "media", filepath.FromSlash(rel))

	blind := New(f.store.DB) // same database, no data directory
	if err = blind.Delete(ctx, 1, item.ID); err == nil || !strings.Contains(err.Error(), "dibatalkan") {
		t.Fatalf("delete should be refused, got %v", err)
	}
	var n int
	_ = f.store.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM announcements WHERE id=?", item.ID).Scan(&n)
	if n != 1 {
		t.Fatal("announcement was deleted although its images could not be removed")
	}
	if _, statErr := os.Stat(file); statErr != nil {
		t.Fatalf("image file must still exist: %v", statErr)
	}
	if _, _, err = blind.OpenImage(ctx, 1, "admin", img.ID); err == nil {
		t.Fatal("OpenImage must not resolve paths without a data directory")
	}
	// Announcements without images can still be deleted without a data directory.
	plain, err := f.svc.Create(ctx, 1, Input{Title: "Teks saja", Body: "<p>Halo</p>", Audience: "external"})
	if err != nil {
		t.Fatal(err)
	}
	if err = blind.Delete(ctx, 1, plain.ID); err != nil {
		t.Fatalf("text-only announcement should delete: %v", err)
	}
	// The configured service still cleans up as before.
	if err = f.svc.Delete(ctx, 1, item.ID); err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(file); !os.IsNotExist(statErr) {
		t.Fatalf("image file should be removed, stat err=%v", statErr)
	}
}
