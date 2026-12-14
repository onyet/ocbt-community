# OCBT Community

Aplikasi ujian berbasis komputer (CBT) untuk sekolah: Go, React/TypeScript, shadcn/ui, Tailwind, dan SQLite dalam satu executable per OS/arsitektur. Tidak membutuhkan PHP, MySQL, Node.js, atau web server terpisah di mesin pengguna.

Kapasitas 300 pengguna bersamaan belum disertifikasi. Ukur di perangkat keras sekolah (bagian Kapasitas) dan lakukan uji coba lengkap sebelum ujian resmi.

## Tampilan

**Control Center** (komputer server)

| Ringkasan | Jaringan & akses |
| --- | --- |
| ![Ringkasan Control Center: status server, memori, dan database](screenshoot/control-center-1.png) | ![Alamat LAN dan QR untuk membuka aplikasi dari perangkat lain](screenshoot/control-center-2.png) |

**Ruang administrasi sekolah**

| Dashboard | Pengumuman |
| --- | --- |
| ![Dashboard admin dengan ringkasan peserta, kelas, bank soal, dan jadwal](screenshoot/dashboard-1.png) | ![Penulisan pengumuman dengan editor teks kaya dan unggah gambar](screenshoot/dashboard-2.png) |

| Data Master | Peserta Ujian |
| --- | --- |
| ![Daftar data master kelas](screenshoot/dashboard-3.png) | ![Daftar peserta dengan pencarian dan filter](screenshoot/dashboard-4.png) |

| Materi & Tugas |
| --- |
| ![Form materi dan tugas dengan editor teks kaya](screenshoot/dashboard-5.png) |

## Pemasangan

Setiap rilis menyediakan paket untuk macOS (Intel dan Apple Silicon), Linux (amd64 dan arm64), dan Windows (amd64). Tidak ada dependensi lain.

**macOS dan Linux**

```sh
curl -fsSL https://github.com/onyet/ocbt-community/releases/latest/download/install.sh | sh
```

**Windows (PowerShell)**

```powershell
irm https://github.com/onyet/ocbt-community/releases/latest/download/install.ps1 | iex
```

Skrip memilih paket sesuai sistem, memeriksa checksum SHA-256, lalu memasang `ocbt` (`/usr/local/bin` atau `~/.local/bin` di macOS/Linux, `%LOCALAPPDATA%\Programs\ocbt` di Windows). Pilih versi tertentu dengan `OCBT_VERSION=0.1.0`, dan lokasi pemasangan dengan `OCBT_PREFIX`.

Pemasangan manual: unduh paket dari halaman [Releases](https://github.com/onyet/ocbt-community/releases), ekstrak, lalu jalankan `ocbt` (`ocbt.exe` di Windows). Cocokkan hash unduhan dengan `SHA256SUMS`.

Binary belum ditandatangani. Jika paket diunduh lewat browser, macOS dapat menahannya (`xattr -d com.apple.quarantine ocbt`) dan Windows SmartScreen dapat menampilkan peringatan (pilih **More info**, lalu **Run anyway**). Pemasangan lewat skrip di atas tidak mengalami hal ini.

Setelah terpasang, jalankan `ocbt`. Browser membuka Control Center; tekan **Start server** untuk membuka aplikasi bagi peserta. Cara kerja lengkapnya ada di bagian Menjalankan dashboard.

## Fitur

**Pengelolaan server**
- Control Center di browser pada `127.0.0.1`: Start/Stop/Restart server aplikasi, IP bind dan port, URL/QR akses, uji koneksi perangkat, log, dan status runtime.
- CLI `serve`, `status`, `start`, `stop`, `restart`, `doctor`, `restore`, `version`.
- Backup zip (database + media) dan restore langsung dari Control Center, atau lewat CLI saat server berhenti.
- HTTPS opsional (`--tls-cert`, `--tls-key`) dengan cookie `Secure`.

**Administrasi**
- Setup sekolah dan admin, profil sekolah, master akademik (kelas, level, ruang, sesi, mapel, jurusan, jenis ujian, agama), impor master CSV dengan preview per baris.
- Akun siswa dan staf (guru, proktor, pengawas): impor CSV/XLSX, foto, pengarsipan, reset password, pembatasan percobaan login, audit perubahan.
- Registrasi calon siswa dengan persetujuan admin. Admin dapat menampilkan atau menyembunyikan formulir registrasi di halaman login.
- Migrasi data dari sistem CBT lama lewat Control Center: unggah dump SQL, dry-run, cadangan otomatis, lalu terapkan.

**Ujian**
- Bank soal pilihan ganda/esai dengan media gambar/audio, salin bank, impor Excel, Candy CSV, dan DOCX.
- Jadwal dengan target kelas/ruang/sesi/agama, token, pengacakan soal dan opsi, batas jumlah soal, mode nilai, KKM, dan publikasi hasil.
- Portal siswa: aturan dan token, autosave dengan ACK/retry, timer, tanda ragu, pengiriman, dan riwayat hasil.
- Pemantauan peserta dan tindakan proktor (reset login, blokir, perpanjang, selesaikan, acak ulang).
- Koreksi esai oleh guru, laporan hasil, cetak kartu, daftar hadir, berita acara, soal, dan jawaban peserta.

**Pembelajaran dan komunikasi**
- Materi dan tugas dengan editor teks kaya, lampiran, pengumpulan, penilaian, dan komentar.
- Absensi harian per kelas: tandai hadir, izin, sakit, atau alpha untuk seluruh siswa lalu simpan sekaligus, dengan ringkasan per status.
- Pengumuman internal/eksternal dengan editor teks kaya, gambar inline yang disimpan di server, dan sanitasi HTML di sisi server.
- Banner halaman login.

**Antarmuka**
- Dashboard per peran, tema terang/gelap/sistem, tampilan ponsel.
- Halaman yang sedang dibuka tersimpan di URL (`#/absensi`), sehingga refresh dan tombol kembali tetap berada di halaman yang sama.

## Belum tersedia

- Sinkronisasi server pusat, Dapodik, dan integrasi Zoom/meeting.
- Impor soal format Bee dan impor/ekspor `.xls` biner.
- Sertifikasi kapasitas dan audit keamanan formal.

## Kapasitas

SQLite memakai satu koneksi tulis, sehingga penulisan terserialisasi. Ukur di perangkat keras ujian sekolah sebelum menetapkan batas.

```sh
go run ./scripts/capacity_bench.go -students 50 -saves 10
go run ./scripts/capacity_http_bench.go -base http://127.0.0.1:8080 -stages 25,50,100
# login serentak ratusan klien: tambah -spread 10s agar tidak melampaui backlog listener OS
```

Pilih jumlah pekerja terbesar dengan `err=0` dan p95 yang dapat diterima. Catat hasil pada mesin yang akan dipakai ujian, bukan pada laptop pengembangan.

## Cadangan dan pemulihan

Buat cadangan dari Control Center. Untuk memulihkan lewat CLI, hentikan proses terlebih dahulu:

```sh
ocbt restore --data-dir /path/data --file /path/ocbt-backup-….zip
ocbt dashboard --data-dir /path/data
```

## Build dari source

Prasyarat pengembangan: Go **1.26 atau lebih baru**, Node.js **22.12 atau lebih baru**, dan npm. Mesin pengguna binary tidak membutuhkan Go, Node.js, PHP, MySQL, atau web server terpisah.

```sh
npm --prefix web ci
npm run build
```

Hasil build lokal: `bin/ocbt` atau `bin/ocbt.exe`. Frontend dikompilasi dahulu, lalu dimasukkan ke executable melalui `go:embed`. Menjalankan `go build` langsung pada checkout baru tanpa `web/dist/` akan gagal; gunakan perintah build di atas.

Toolchain Go di lokasi khusus dapat dipilih melalui environment `GO_BIN`. Versi aplikasi dapat ditentukan melalui `OCBT_VERSION` saat build.

```sh
GO_BIN=/path/to/go npm run build
OCBT_VERSION=0.1.0 npm run build:all
```

`build:all` menghasilkan Windows amd64, Linux amd64/arm64, dan macOS amd64/arm64, beserta `bin/SHA256SUMS`. Semua menggunakan `CGO_ENABLED=0`. Cross-compilation yang berhasil tidak menggantikan pengujian runtime pada masing-masing OS. Signing/notarization dan bundle desktop belum termasuk.

## Menjalankan dashboard

```sh
./bin/ocbt
```

Di Windows, jalankan `bin\ocbt.exe`. Browser otomatis dibuka ke Control Center. Server aplikasi awalnya berhenti; tekan **Start server** untuk membuka listener aplikasi. Default Control Center: `127.0.0.1:8090`; default aplikasi: semua interface IPv4 pada port `8080`.

Terminal menampilkan tautan dengan token lokal. Token ditukar dengan cookie HttpOnly, kemudian dihapus dari URL browser. Tautan tersebut memberikan akses pengelola: buka di komputer server dan jangan dibagikan sebagai alamat peserta. Alamat yang dibagikan berasal dari panel **Jaringan & akses**, tanpa token.

```sh
./bin/ocbt --no-browser --data-dir ./data
```

Penutupan tab browser tidak mematikan proses. **Stop server** hanya menghentikan listener aplikasi; hentikan proses terminal dengan Ctrl+C untuk keluar sepenuhnya.

## Ubuntu Server / tanpa GUI

```sh
./ocbt-linux-amd64 serve --host 0.0.0.0 --port 8080 --data-dir /path/yang-dapat-ditulis/ocbt
```

`serve` langsung menyalakan server aplikasi, berjalan foreground, dan tidak mencoba membuka browser. Tidak membutuhkan GTK, WebKit, atau desktop. Untuk instalasi service, tersedia contoh [systemd](deploy/ocbt.service.example); sesuaikan path/user, lalu pasang menggunakan prosedur administrasi server Anda.

CLI pengelola harus menggunakan direktori data yang sama:

```sh
./ocbt-linux-amd64 status --data-dir /path/yang-dapat-ditulis/ocbt
./ocbt-linux-amd64 stop --data-dir /path/yang-dapat-ditulis/ocbt
./ocbt-linux-amd64 start --data-dir /path/yang-dapat-ditulis/ocbt
./ocbt-linux-amd64 doctor
```

Untuk dashboard dari komputer lain, gunakan SSH tunnel ke port control, lalu buka tautan lokal yang ditampilkan server. Endpoint pengelola tidak tersedia pada port aplikasi LAN.

## Jaringan dan data

1. Mulai server, pilih alamat LAN, lalu buka alamat/QR dari perangkat lain di jaringan yang sama.
2. Pada halaman aplikasi, klik **Uji koneksi perangkat ini**.
3. Control Center menampilkan konfirmasi perangkat lain jika sumber koneksi bukan alamat komputer server sendiri. Status tersebut adalah bukti tes terakhir, bukan pemantauan koneksi terus-menerus.

Menemukan IP atau berhasil bind tidak membuktikan firewall/router/AP isolation mengizinkan akses. Versi ini tidak membuat hotspot, mengubah firewall, atau membuka akses internet otomatis. Port aplikasi menyediakan login dan fitur sesuai peran, termasuk portal ujian siswa; tautan token lokal Control Center tetap hanya untuk pengelola.

Direktori default berasal dari `os.UserConfigDir()` ditambah `ocbt`: umumnya `~/Library/Application Support/ocbt` pada macOS, `%AppData%\ocbt` pada Windows, dan `$XDG_CONFIG_HOME/ocbt` atau `~/.config/ocbt` pada Linux.

Isi direktori: `ocbt.sqlite` (beserta WAL/SHM ketika aktif), folder `media/` dan `backups/`, `runtime.log`, arsip `runtime.log.1`, `instance.lock`, dan `control.json` selama proses aktif. File terakhir berisi credential CLI. Gunakan direktori milik user aplikasi dengan akses terbatas; izin Windows mengikuti ACL direktori. Jangan menaruh database aktif pada network share. Direktori data tidak masuk executable sehingga konfigurasi tetap bertahan saat binary diganti.

Log UI memuat maksimal 200 entri sesi aktif dan diperbarui setiap 2 detik. File log dirotasi sekitar 5 MiB dengan satu arsip. Alokasi heap Go bukan total RAM/RSS mesin.

Listener aplikasi memakai HTTP biasa secara default. Untuk HTTPS, jalankan `dashboard`/`serve` dengan `--tls-cert` dan `--tls-key` (pasangan file PEM). Saat TLS aktif, cookie sesi aplikasi juga memakai flag `Secure`. Kebijakan operasional untuk penghentian server saat ujian aktif, uji kapasitas, dan audit keamanan menyeluruh masih perlu diselesaikan; versi ini belum siap untuk ujian produksi.

## Pengujian

```sh
npm --prefix web ci && npm run build   # frontend dibangun lebih dulu
go vet ./...
go test -race ./...

# Pengujian browser terhadap binary hasil build
npx --prefix web playwright install chromium
npm run test:web

# Drill lapangan dengan binary asli (backup, restore, TLS, konflik port)
node scripts/field_drill.mjs
```

Tes browser dan drill memakai direktori data sementara dan port lokal. Screenshot berada di `test-results/` dan tidak masuk Git.

## Membuat rilis

Rilis dibuat dari tag `vX.Y.Z`. Workflow [release](.github/workflows/release.yml) membangun semua platform, menjalankan `go vet` dan `go test`, membuat paket beserta `SHA256SUMS`, lalu menerbitkan GitHub Release dengan skrip pemasang terlampir.

1. Naikkan `version` di `package.json` dan tambahkan bagian versi tersebut di `CHANGELOG.md`, lalu commit ke `main`.
2. Jalankan `node scripts/release.mjs X.Y.Z --push`. Skrip memeriksa bahwa pohon kerja bersih, branch `main`, versi dan changelog cocok, lalu membuat dan mengirim tag.
3. Pantau tab Actions. Tag dengan akhiran seperti `-rc.1` terbit sebagai pre-release.

Paket dapat dicoba secara lokal tanpa menerbitkan apa pun:

```sh
OCBT_VERSION=0.1.0 node scripts/build.mjs --all && OCBT_VERSION=0.1.0 node scripts/package.mjs
ls bin/release
```
