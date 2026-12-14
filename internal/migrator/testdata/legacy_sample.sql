-- Synthetic legacy-style dump for migrator tests (anonymous, no real PII).
CREATE TABLE IF NOT EXISTS setting (
  id INT PRIMARY KEY,
  aplikasi VARCHAR(100),
  sekolah VARCHAR(150),
  waktu VARCHAR(80)
);
CREATE TABLE IF NOT EXISTS agama (
  id_agama INT PRIMARY KEY,
  nama VARCHAR(50)
);
CREATE TABLE IF NOT EXISTS kelas (
  id_kelas VARCHAR(20) PRIMARY KEY,
  nama VARCHAR(80)
);
CREATE TABLE IF NOT EXISTS ruang (
  kode VARCHAR(20) PRIMARY KEY,
  nama VARCHAR(80)
);
CREATE TABLE IF NOT EXISTS sesi (
  kode VARCHAR(20) PRIMARY KEY,
  nama VARCHAR(80)
);
CREATE TABLE IF NOT EXISTS siswa (
  id_siswa INT PRIMARY KEY,
  id_kelas VARCHAR(20),
  nis VARCHAR(40),
  nama VARCHAR(120),
  ruang VARCHAR(20),
  sesi INT,
  username VARCHAR(50),
  password TEXT,
  agama VARCHAR(50),
  status INT
);
CREATE TABLE IF NOT EXISTS pengawas (
  id_pengawas INT PRIMARY KEY,
  nip VARCHAR(50),
  nama VARCHAR(50),
  username VARCHAR(30),
  password TEXT,
  level VARCHAR(10)
);
CREATE TABLE IF NOT EXISTS mapel (
  id_mapel INT PRIMARY KEY,
  kode VARCHAR(40),
  idguru VARCHAR(10),
  nama VARCHAR(80),
  status VARCHAR(2)
);
CREATE TABLE IF NOT EXISTS soal (
  id_soal INT PRIMARY KEY,
  id_mapel INT,
  nomor INT,
  soal LONGTEXT,
  jenis INT,
  pilA LONGTEXT,
  pilB LONGTEXT,
  pilC LONGTEXT,
  pilD LONGTEXT,
  pilE LONGTEXT,
  jawaban VARCHAR(1)
);
CREATE TABLE IF NOT EXISTS ujian (
  id_ujian INT PRIMARY KEY,
  id_mapel INT,
  id_guru INT,
  kode_ujian VARCHAR(30),
  nama VARCHAR(100),
  jml_soal INT,
  jml_esai INT,
  bobot_pg INT,
  bobot_esai INT,
  tampil_pg INT,
  tampil_esai INT,
  lama_ujian INT,
  tgl_ujian DATETIME,
  tgl_selesai DATETIME,
  kelas VARCHAR(255),
  acak INT,
  token INT,
  status INT,
  hasil INT,
  kkm VARCHAR(20),
  soal_agama VARCHAR(50)
);
CREATE TABLE IF NOT EXISTS nilai (
  id_nilai INT PRIMARY KEY,
  id_ujian INT,
  id_mapel INT,
  id_siswa INT,
  ujian_mulai VARCHAR(20),
  ujian_selesai VARCHAR(20),
  jml_benar INT,
  jml_salah INT,
  skor DOUBLE,
  total DOUBLE,
  status INT
);
CREATE TABLE IF NOT EXISTS file_pendukung (
  id INT PRIMARY KEY,
  nama VARCHAR(120)
);

INSERT INTO setting(id,aplikasi,sekolah,waktu) VALUES(1,'E-GANESHA','SMA Contoh Migrasi','Asia/Jakarta');
INSERT INTO agama(id_agama,nama) VALUES(1,'Islam'),(2,'Kristen');
INSERT INTO kelas(id_kelas,nama) VALUES('X-01','Kelas X Satu'),('XI-02','Kelas XI Dua');
INSERT INTO ruang(kode,nama) VALUES('R1','Lab 1');
INSERT INTO sesi(kode,nama) VALUES('1','Sesi 1');
INSERT INTO siswa(id_siswa,id_kelas,nis,nama,ruang,sesi,username,password,agama,status) VALUES
(1,'X-01','000123','Siswa Satu','R1',1,'siswa000123','password-siswa','Islam',1),
(2,'X-01','000124','Siswa Dua','R1',1,'siswa000124','password-siswa','Kristen',1),
(3,'XI-02','000125','Siswa Tiga','R1',1,'siswa000125','password-siswa','Islam',1);
INSERT INTO pengawas(id_pengawas,nip,nama,username,password,level) VALUES
(1,'-','Administrator','admin_migrasi','password-admin-123','admin'),
(2,'00001','Guru Contoh','guru1','password-guru','guru'),
(3,'00002','Proktor Contoh','proktor1','password-proktor','proktor');
INSERT INTO mapel(id_mapel,kode,idguru,nama,status) VALUES(1,'MAT-X','2','Matematika X','1'),(2,'BIN-X','2','Bahasa X','1');
INSERT INTO soal(id_soal,id_mapel,nomor,soal,jenis,pilA,pilB,pilC,pilD,pilE,jawaban) VALUES
(1,1,1,'Berapakah 1+1?',1,'2','3','4','5','6','A'),
(2,1,2,'Berapakah 2+2?',1,'3','4','5','6','7','B'),
(3,1,3,'Jelaskan langkah penjumlahan.',2,'','','','','',''),
(4,2,1,'Sinonim cepat?',1,'lambat','lekas','malas','diam','tidur','B');
INSERT INTO ujian(id_ujian,id_mapel,id_guru,kode_ujian,nama,jml_soal,jml_esai,bobot_pg,bobot_esai,tampil_pg,tampil_esai,lama_ujian,tgl_ujian,tgl_selesai,kelas,acak,token,status,hasil,kkm,soal_agama) VALUES
(1,1,2,'UTS-MAT','UTS Matematika',2,1,70,30,2,1,90,'2026-06-01 07:00:00','2026-06-01 09:00:00','X-01',1,0,1,0,'70',''),
(2,2,2,'UTS-BIN','UTS Bahasa',1,0,100,0,1,0,60,'2026-06-02 07:00:00','2026-06-02 08:00:00','X-01',0,1,1,1,'75','Islam');
INSERT INTO nilai(id_nilai,id_ujian,id_mapel,id_siswa,ujian_mulai,ujian_selesai,jml_benar,jml_salah,skor,total,status) VALUES
(1,1,1,1,'2026-06-01 07:05:00','2026-06-01 07:40:00',1,1,35,50,1),
(2,1,1,2,'2026-06-01 07:05:00',NULL,0,0,0,0,0);
INSERT INTO file_pendukung(id,nama) VALUES(1,'contoh.png');
