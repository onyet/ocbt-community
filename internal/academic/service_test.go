package academic

import (
	"context"
	"fmt"
	"testing"

	"ocbt/internal/identity"
	"ocbt/internal/storage"
)

func TestMasterAndStudentLifecycle(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ids := identity.New(store.DB)
	ctx := context.Background()
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA Contoh", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	s := New(store.DB)
	class, err := s.CreateMaster(ctx, 1, "class", MasterInput{Code: "x-a", Name: "Kelas X A"})
	if err != nil {
		t.Fatal(err)
	}
	class, err = s.UpdateMaster(ctx, 1, class.ID, MasterInput{Code: "X-A", Name: "Kelas X A"})
	if err != nil || class.Code != "X-A" || class.Kind != "class" || !class.Active {
		t.Fatalf("update master_data class: %+v err=%v", class, err)
	}
	room, err := s.CreateMaster(ctx, 1, "room", MasterInput{Code: "R-01", Name: "Ruang 01"})
	if err != nil {
		t.Fatal(err)
	}
	session, err := s.CreateMaster(ctx, 1, "school-session", MasterInput{Code: "S-1", Name: "Sesi 1"})
	if err != nil {
		t.Fatal(err)
	}
	student, err := s.CreateStudent(ctx, 1, StudentInput{StudentNumber: "00127", Username: "s00127", DisplayName: "Budi Siswa", Password: "rahasia-123", ClassID: &class.ID, RoomID: &room.ID, SchoolSessionID: &session.ID})
	if err != nil {
		t.Fatal(err)
	}
	items, err := s.ListStudents(ctx, "00127")
	if err != nil || len(items) != 1 || items[0].StudentNumber != "00127" || items[0].ClassName != "Kelas X A" || items[0].RoomName != "Ruang 01" || items[0].SchoolSessionName != "Sesi 1" {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	updated, err := s.UpdateStudent(ctx, 1, student.ID, StudentUpdate{StudentNumber: "00128", Username: "s00128", DisplayName: "Budi Diperbarui", ClassID: &class.ID, RoomID: &room.ID, SchoolSessionID: &session.ID})
	if err != nil || updated.StudentNumber != "00128" {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	pageResult, err := s.ListStudentsPage(ctx, "Budi", 1, 1)
	if err != nil || pageResult.Total != 1 || len(pageResult.Items) != 1 || pageResult.Pages != 1 {
		t.Fatalf("page=%+v err=%v", pageResult, err)
	}
	roomPage, err := s.FilterStudents(ctx, StudentFilter{RoomID: &room.ID, Page: 1, PageSize: 25})
	if err != nil || roomPage.Total != 1 || len(roomPage.Items) != 1 {
		t.Fatalf("room filter=%+v err=%v", roomPage, err)
	}
	sessionPage, err := s.FilterStudents(ctx, StudentFilter{SchoolSessionID: &session.ID, Page: 1, PageSize: 25})
	if err != nil || sessionPage.Total != 1 || len(sessionPage.Items) != 1 {
		t.Fatalf("session filter=%+v err=%v", sessionPage, err)
	}
	login, err := ids.Login(ctx, updated.Username, "rahasia-123")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetStudentActive(ctx, 1, student.ID, false); err != nil {
		t.Fatal(err)
	}
	updated, err = s.UpdateStudent(ctx, 1, student.ID, StudentUpdate{StudentNumber: "00128", Username: "s00128", DisplayName: "Budi Diperbarui", ClassID: &class.ID, RoomID: &room.ID, SchoolSessionID: &session.ID})
	if err != nil || updated.Active {
		t.Fatalf("inactive student edit: %+v, %v", updated, err)
	}

	if _, err = ids.Authenticate(ctx, login.Token); err != identity.ErrInvalidCredentials {
		t.Fatalf("session remains active: %v", err)
	}
	if err = s.SetMasterActive(ctx, 1, class.ID, false); err != nil {
		t.Fatal(err)
	}
	active, _ := s.ListMasters(ctx, "class", false)
	all, _ := s.ListMasters(ctx, "class", true)
	if len(active) != 0 || len(all) != 1 || all[0].Active {
		t.Fatalf("active=%+v all=%+v", active, all)
	}
}

func TestStudentFiltersAndBatchImport(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA Contoh", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	s := New(store.DB)
	class, _ := s.CreateMaster(ctx, 1, "class", MasterInput{Code: "XI-A", Name: "Kelas XI A"})
	rows := make([]StudentInput, 10)
	for i := range rows {
		rows[i] = StudentInput{StudentNumber: fmt.Sprintf("%04d", i), Username: fmt.Sprintf("batch%03d", i), DisplayName: fmt.Sprintf("Siswa %03d", i), Password: "rahasia-batch", ClassID: &class.ID}
	}
	rows = append(rows, rows[0])
	result, err := s.ImportStudents(ctx, 1, rows)
	if err != nil || result.Imported != 10 || len(result.Errors) != 1 || result.Errors[0].Row != 12 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	active := true
	page, err := s.FilterStudents(ctx, StudentFilter{ClassID: &class.ID, Active: &active, Page: 2, PageSize: 4})
	if err != nil || page.Total != 10 || page.Pages != 3 || len(page.Items) != 4 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
}

func TestStudentCreationIsAtomic(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	_ = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA Contoh", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"})
	s := New(store.DB)
	in := StudentInput{StudentNumber: "01", Username: "murid", DisplayName: "Murid Satu", Password: "rahasia-123"}
	if _, err = s.CreateStudent(ctx, 1, in); err != nil {
		t.Fatal(err)
	}
	in.Username = "murid-dua"
	if _, err = s.CreateStudent(ctx, 1, in); err == nil {
		t.Fatal("duplicate student number accepted")
	}
	var count int
	store.DB.QueryRow("SELECT COUNT(*) FROM users WHERE role='student'").Scan(&count)
	if count != 1 {
		t.Fatalf("partial user inserted: %d", count)
	}
}

func TestAcademicMutationsRequireActiveAdmin(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	teacher, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "guru.scope", DisplayName: "Guru Scope", Role: "teacher", Password: "password-guru-123"})
	if err != nil {
		t.Fatal(err)
	}
	proctor, err := ids.CreateStaff(ctx, 1, identity.AccountInput{Username: "proktor.scope", DisplayName: "Proktor Scope", Role: "proctor", Password: "password-proktor-123"})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store.DB)
	class, err := s.CreateMaster(ctx, 1, "class", MasterInput{Code: "X-SCOPE", Name: "Kelas Scope"})
	if err != nil {
		t.Fatal(err)
	}
	room, err := s.CreateMaster(ctx, 1, "room", MasterInput{Code: "R-SCOPE", Name: "Ruang Scope"})
	if err != nil {
		t.Fatal(err)
	}
	session, err := s.CreateMaster(ctx, 1, "school-session", MasterInput{Code: "S-SCOPE", Name: "Sesi Scope"})
	if err != nil {
		t.Fatal(err)
	}
	student, err := s.CreateStudent(ctx, 1, StudentInput{StudentNumber: "SCOPE-01", Username: "siswa.scope", DisplayName: "Siswa Scope", Password: "password-siswa", ClassID: &class.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateMaster(ctx, teacher.ID, "class", MasterInput{Code: "X-NEW", Name: "Kelas Baru"}); err == nil {
		t.Fatal("teacher created master data")
	}
	if _, err = s.UpdateMaster(ctx, teacher.ID, class.ID, MasterInput{Code: "X-HACK", Name: "Kelas Diubah"}); err == nil {
		t.Fatal("teacher updated master data")
	}
	if err = s.SetMasterActive(ctx, teacher.ID, class.ID, false); err == nil {
		t.Fatal("teacher archived master data")
	}
	if _, err = s.CreateStudent(ctx, teacher.ID, StudentInput{StudentNumber: "SCOPE-02", Username: "siswa.scope2", DisplayName: "Siswa Dua", Password: "password-siswa", ClassID: &class.ID}); err == nil {
		t.Fatal("teacher created a student through the service")
	}
	if _, err = s.ImportStudents(ctx, teacher.ID, []StudentInput{{StudentNumber: "SCOPE-03", Username: "siswa.scope3", DisplayName: "Siswa Tiga", Password: "password-siswa"}}); err == nil {
		t.Fatal("teacher imported students through the service")
	}
	if _, err = s.UpdateStudent(ctx, teacher.ID, student.ID, StudentUpdate{StudentNumber: "SCOPE-01", Username: "siswa.scope", DisplayName: "Nama Diubah", ClassID: &class.ID}); err == nil {
		t.Fatal("teacher updated student data")
	}
	if err = s.SetStudentActive(ctx, teacher.ID, student.ID, false); err == nil {
		t.Fatal("teacher deactivated a student")
	}
	if err = s.SetStaffRooms(ctx, teacher.ID, proctor.ID, []int64{room.ID}); err == nil {
		t.Fatal("teacher changed proctor room assignment")
	}
	if err = s.SetStaffSessions(ctx, teacher.ID, proctor.ID, []int64{session.ID}); err == nil {
		t.Fatal("teacher changed proctor session assignment")
	}
	var students, classes, roomAssignments, sessionAssignments int
	if err = store.DB.QueryRow("SELECT COUNT(*) FROM students").Scan(&students); err != nil {
		t.Fatal(err)
	}
	if err = store.DB.QueryRow("SELECT COUNT(*) FROM master_data WHERE kind='class'").Scan(&classes); err != nil {
		t.Fatal(err)
	}
	if err = store.DB.QueryRow("SELECT COUNT(*) FROM staff_room_assignments").Scan(&roomAssignments); err != nil {
		t.Fatal(err)
	}
	if err = store.DB.QueryRow("SELECT COUNT(*) FROM staff_session_assignments").Scan(&sessionAssignments); err != nil {
		t.Fatal(err)
	}
	if students != 1 || classes != 1 || roomAssignments != 0 || sessionAssignments != 0 {
		t.Fatalf("unauthorized requests changed data: students=%d classes=%d room assignments=%d session assignments=%d", students, classes, roomAssignments, sessionAssignments)
	}
}

func TestReligionMasterAndStudentValidation(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	ids := identity.New(store.DB)
	if err = ids.Setup(ctx, identity.SetupInput{SchoolName: "SMA", Timezone: "Asia/Jakarta", AdminName: "Admin", Username: "admin", Password: "password-kuat-123"}); err != nil {
		t.Fatal(err)
	}
	s := New(store.DB)
	seeded, err := s.ListMasters(ctx, "religion", false)
	if err != nil || len(seeded) < 7 {
		t.Fatalf("seeded religions=%d err=%v", len(seeded), err)
	}
	created, err := s.CreateMaster(ctx, 1, "religion", MasterInput{Code: "KEP", Name: "Kepercayaan"})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := s.UpdateMaster(ctx, 1, created.ID, MasterInput{Code: "KEP", Name: "Kepercayaan Lokal"})
	if err != nil || updated.Name != "Kepercayaan Lokal" || updated.Kind != "religion" {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	if err = s.SetMasterActive(ctx, 1, created.ID, false); err != nil {
		t.Fatal(err)
	}
	active, err := s.ListMasters(ctx, "religion", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range active {
		if item.ID == created.ID {
			t.Fatal("archived religion still listed as active")
		}
	}
	class, err := s.CreateMaster(ctx, 1, "class", MasterInput{Code: "X-REL", Name: "Kelas Agama"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateStudent(ctx, 1, StudentInput{StudentNumber: "R-01", Username: "siswa.islam", DisplayName: "Siswa Islam", Password: "password-siswa", ClassID: &class.ID, Religion: "Islam"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateStudent(ctx, 1, StudentInput{StudentNumber: "R-02", Username: "siswa.kosong", DisplayName: "Siswa Kosong", Password: "password-siswa", ClassID: &class.ID, Religion: ""}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateStudent(ctx, 1, StudentInput{StudentNumber: "R-03", Username: "siswa.salah", DisplayName: "Siswa Salah", Password: "password-siswa", ClassID: &class.ID, Religion: "TidakAda"}); err == nil {
		t.Fatal("invalid religion accepted")
	}
	if _, err = s.CreateStudent(ctx, 1, StudentInput{StudentNumber: "R-04", Username: "siswa.arsip", DisplayName: "Siswa Arsip", Password: "password-siswa", ClassID: &class.ID, Religion: "Kepercayaan Lokal"}); err == nil {
		t.Fatal("archived religion accepted")
	}
}
