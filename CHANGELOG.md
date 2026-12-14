# Changelog

Semua perubahan penting pada OCBT Community dicatat di sini. Format mengikuti [Keep a Changelog](https://keepachangelog.com/) dan versi mengikuti [Semantic Versioning](https://semver.org/).

## [0.1.0] - 2026-12-14

Rilis publik pertama.

### Fitur
- Control Center di browser untuk mengelola server aplikasi, alamat jaringan, QR akses, log, cadangan, dan pemulihan.
- Master akademik, akun siswa dan staf dengan impor CSV/XLSX, serta registrasi calon siswa yang dapat dibuka atau ditutup admin.
- Bank soal pilihan ganda dan esai dengan media, impor Excel, Candy CSV, dan DOCX.
- Jadwal ujian dengan target kelas, ruang, sesi, dan agama, token, pengacakan, KKM, dan publikasi hasil.
- Portal siswa dengan autosave, timer, tanda ragu, dan riwayat hasil.
- Pemantauan peserta, tindakan proktor, koreksi esai, laporan nilai, dan cetak kartu, daftar hadir, berita acara, serta soal.
- Materi dan tugas dengan editor teks kaya, absensi harian per kelas, banner, dan pengumuman dengan gambar inline.
- Migrasi data dari sistem CBT lama lewat dump SQL, dengan dry-run dan cadangan otomatis.
- Satu executable untuk Windows, Linux, dan macOS; HTTPS opsional.

### Belum tersedia
- Sinkronisasi server pusat, Dapodik, dan integrasi Zoom.
- Impor soal format Bee dan impor/ekspor `.xls` biner.
- Sertifikasi kapasitas 300 pengguna dan audit keamanan formal.
