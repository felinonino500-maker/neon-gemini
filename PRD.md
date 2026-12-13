# Product Requirements Document: Neon Gemini CLI

**Status:** Draft v1.1  
**Tanggal:** 13 Desember 2026  
**Repository:** <https://github.com/felinino500-maker/neon-gemini>

## 1. Ringkasan produk

Neon Gemini CLI adalah aplikasi command-line berbasis Golang untuk berinteraksi dengan Gemini dan Neon PostgreSQL melalui chat. Aplikasi menyimpan riwayat percakapan, menyediakan Gemini tools untuk membaca metadata database, menampilkan contoh data tabel, menemukan hubungan foreign key, dan menghasilkan SQL dari bahasa natural.

Produk dirancang untuk developer yang ingin memahami database atau membuat query tanpa berpindah antara terminal, dashboard database, dan aplikasi AI.

## 2. Masalah yang ingin diselesaikan

Developer sering harus melakukan beberapa langkah untuk menjawab pertanyaan database sederhana:

- Mengingat nama tabel dan kolom.
- Membaca foreign key untuk memahami relasi.
- Menulis query `JOIN` secara manual.
- Membuat query agregasi untuk report.
- Memindahkan hasil query ke chat AI untuk mendapatkan penjelasan.

Neon Gemini CLI menyatukan chat Gemini dengan akses metadata Neon yang terkontrol. Gemini dapat meminta metadata melalui tool, lalu membantu pengguna membuat SQL yang dapat diperiksa.

## 3. Tujuan produk

### Tujuan utama

1. Menyediakan chat CLI yang menyimpan sesi dan riwayat di Neon.
2. Membuat Gemini dapat memahami struktur database melalui tools read-only.
3. Menghasilkan SQL PostgreSQL dari bahasa natural.
4. Membantu pengguna membuat query `JOIN` berdasarkan relasi tabel.
5. Menjaga agar SQL hasil generate tidak mengubah database secara otomatis.
6. Menyediakan ekstensi generator scaffold aplikasi web Golang CRUD berbasis relasi one-to-many.

### Indikator keberhasilan

- Pengguna dapat menjalankan chat setelah mengisi dua environment variable.
- Gemini dapat menemukan tabel, kolom, contoh baris, dan relasi foreign key.
- Pengguna dapat menghasilkan query `SELECT` dengan `JOIN` melalui `/sql`.
- Tidak ada operasi tulis yang dijalankan otomatis oleh fitur Text-to-SQL.
- Pengguna dapat menghasilkan scaffold aplikasi web Golang CRUD one-to-many untuk ditinjau sebelum dijalankan.
- Scaffold memiliki endpoint POST, GET, PUT, DELETE untuk data anak berdasarkan `parent_id` dan halaman uji web sederhana.
- Proyek dapat dibangun dengan `go build` dan diverifikasi dengan `go vet` serta `go test`.

## 4. Di luar ruang lingkup v1

Fitur berikut tidak termasuk dalam versi awal:

- Eksekusi SQL tulis otomatis ke database produksi.
- Query SQL bebas tanpa validasi.
- Migrasi schema bisnis selain tabel internal aplikasi.
- Dashboard web.
- Manajemen banyak organisasi atau banyak akun pengguna.
- Sinkronisasi database selain PostgreSQL/Neon.
- MCP server terpisah.
- Export data tanpa batas.

## 5. Target pengguna

### Developer backend

Membutuhkan bantuan untuk membaca schema, memahami relasi, dan menulis query PostgreSQL.

### Developer pemula

Membutuhkan penjelasan bahasa natural tentang tabel, kolom, foreign key, dan query.

### Data analyst teknis

Membutuhkan cara cepat membuat query agregasi dan `JOIN` untuk eksplorasi data.

## 6. User stories

- Sebagai developer, saya ingin bertanya dalam bahasa natural agar dapat mengetahui tabel yang tersedia.
- Sebagai developer, saya ingin melihat struktur kolom sebuah tabel tanpa membuka dashboard Neon.
- Sebagai developer, saya ingin melihat contoh isi tabel dengan batas jumlah baris.
- Sebagai developer, saya ingin melihat hubungan one-to-many, many-to-one, dan one-to-one antar tabel.
- Sebagai developer, saya ingin meminta SQL `JOIN` berdasarkan hubungan tabel.
- Sebagai developer, saya ingin meninjau SQL sebelum query tersebut dijalankan.
- Sebagai developer, saya ingin melanjutkan sesi chat yang tersimpan di Neon.
- Sebagai developer, saya ingin meminta metadata relasi one-to-many antara tabel induk dan anak.
- Sebagai developer, saya ingin menghasilkan scaffold aplikasi web Golang CRUD untuk data anak berdasarkan `parent_id`.
- Sebagai developer, saya ingin meninjau source code hasil generator sebelum menjalankannya.
- Sebagai developer, saya ingin generator menggunakan query berparameter dan koneksi Neon yang aman.

## 7. Fitur fungsional

### 7.1 Chat multi-turn

Pengguna dapat mengirim pesan melalui terminal. Gemini menerima riwayat sesi aktif agar pertanyaan lanjutan tetap memiliki konteks.

Contoh:

```text
> Saya memiliki tabel orders dan users.
> Buatkan query untuk menghitung order per user.
> Sekarang gunakan LEFT JOIN agar user tanpa order tetap muncul.
```

### 7.2 Manajemen sesi

Perintah yang diperlukan:

| Perintah | Perilaku |
| --- | --- |
| `/new` | Membuat sesi baru. |
| `/sessions` | Menampilkan 20 sesi terakhir. |
| `/use <session-id>` | Memilih sesi tertentu. |
| `/history` | Menampilkan pesan sesi aktif. |
| `/exit` | Mengakhiri aplikasi. |

Setiap sesi menyimpan model Gemini dan waktu pembuatan.

### 7.3 Daftar tabel

Perintah lokal:

```text
/tables
```

Tool Gemini:

```text
list_tables
```

Tool membaca tabel pengguna dari schema `public` melalui `information_schema.tables`.

### 7.4 Struktur tabel

Perintah lokal:

```text
/schema products
```

Tool Gemini:

```text
get_table_schema
```

Output minimal:

- Nama kolom.
- Tipe data.
- Status nullable.
- Default value.

### 7.5 Contoh isi tabel

Tool Gemini:

```text
get_table_rows
```

Tool menerima nama tabel dan jumlah baris. Default 10 baris dan batas absolut 50 baris.

Contoh chat:

```text
> Tampilkan 5 data dari tabel products.
```

Tool tidak menerima SQL mentah dan hanya membaca schema `public`.

### 7.6 Hubungan tabel

Tool Gemini:

```text
get_table_relationships
```

Tool membaca foreign key dan mengembalikan:

- Tabel anak.
- Kolom foreign key.
- Tabel induk.
- Kolom referensi.
- Kardinalitas dari anak ke induk.
- Kardinalitas dari induk ke anak.

Klasifikasi:

| Kondisi | Klasifikasi |
| --- | --- |
| Banyak baris anak mengarah ke satu baris induk | `many-to-one` |
| Satu baris induk memiliki banyak baris anak | `one-to-many` |
| Foreign key memiliki constraint `UNIQUE` atau menjadi primary key | `one-to-one` |

Contoh chat:

```text
> Bagaimana hubungan users dan posts?
> Tampilkan hubungan one-to-one antara users dan profiles.
```

### 7.7 Text-to-SQL

Perintah:

```text
/sql <permintaan bahasa natural>
```

Contoh:

```text
/sql tampilkan nama user dan jumlah order masing-masing
```

Alur:

1. CLI membaca tabel dan kolom dari Neon.
2. CLI menggabungkan schema dengan permintaan pengguna.
3. Gemini membuat satu query PostgreSQL.
4. CLI membersihkan output markdown.
5. CLI memvalidasi query read-only.
6. CLI menampilkan SQL untuk ditinjau.

Mode v1 tidak menjalankan SQL secara otomatis.

### 7.8 SQL JOIN

Text-to-SQL harus mendukung permintaan seperti:

```text
/sql gabungkan orders dan users berdasarkan orders.user_id = users.id
```

```text
/sql tampilkan semua user dan jumlah order, termasuk user tanpa order
```

```text
/sql gabungkan orders, order_items, dan products lalu tampilkan total per produk
```

Gemini dapat menghasilkan `INNER JOIN`, `LEFT JOIN`, beberapa JOIN, agregasi, `GROUP BY`, `ORDER BY`, dan `LIMIT` selama tabel serta kolom tersedia pada schema yang diberikan.

### 7.9 SQL CRUD sebagai referensi

Dokumentasi boleh menampilkan contoh `INSERT`, `UPDATE`, dan `DELETE`, tetapi validator Text-to-SQL v1 menolak operasi tulis. Query tersebut tidak boleh dieksekusi otomatis.

Jika eksekusi CRUD ditambahkan pada versi berikutnya, operasi harus memiliki:

- Konfirmasi pengguna.
- Role database khusus.
- Transaksi.
- Audit log.
- Rollback.
- Allowlist tabel dan kolom.

### 7.10 Generator aplikasi web CRUD one-to-many

Produk memiliki ekstensi generator kode untuk membuat scaffold aplikasi web Golang CRUD berdasarkan relasi one-to-many pada schema `public`.

#### Tool `get_onetomany_metadata`

Tool membaca metadata tabel induk dan tabel anak dari Neon:

- Nama tabel induk.
- Nama tabel anak.
- Kolom primary key induk.
- Kolom foreign key anak.
- Kolom data anak yang tersedia.
- Tipe data, nullable, dan default.
- Informasi constraint relasi.

Tool hanya membaca metadata. Tool tidak membaca seluruh isi tabel dan tidak mengubah database.

Contoh chat:

```text
> Ambil metadata one-to-many antara users sebagai parent dan posts sebagai child.
```

#### Tool `generate_onetomany_crud_app`

Tool menghasilkan source code aplikasi web Golang berdasarkan metadata yang sudah diperiksa. Output minimal terdiri dari:

- Server HTTP Golang.
- Endpoint `POST` untuk membuat data anak dengan `parent_id`.
- Endpoint `GET` untuk mengambil data anak berdasarkan `parent_id`.
- Endpoint `PUT` untuk memperbarui data anak berdasarkan ID.
- Endpoint `DELETE` untuk menghapus data anak berdasarkan ID.
- Halaman uji web sederhana untuk mencoba endpoint.
- File konfigurasi environment.
- README untuk menjalankan scaffold.

Contoh chat:

```text
> Buatkan scaffold CRUD Golang untuk posts sebagai child dari users.
> Gunakan parent_id dari users.id dan sertakan halaman uji web.
```

Generator menghasilkan source code untuk ditinjau. Generator tidak menjalankan source code, tidak melakukan migrasi otomatis, dan tidak menulis data ke database produksi.

#### Keamanan generator

- Nama tabel, kolom, dan foreign key harus lolos regex `^[a-zA-Z_][a-zA-Z0-9_]*$`.
- Generator hanya menggunakan identifier yang berasal dari metadata terverifikasi.
- Query hasil scaffold menggunakan parameter PostgreSQL seperti `$1` dan `$2`.
- Nilai `parent_id`, ID data, dan field form tidak boleh dirangkai ke string SQL.
- Koneksi Neon harus menggunakan `sslmode=require`.
- Untuk deployment, connection string pooler Neon dengan host `-pooler` direkomendasikan.
- Source code harus ditinjau sebelum build, dijalankan, atau dipasang ke environment produksi.

## 8. Minimum tools untuk Text-to-SQL

Untuk generate SQL tanpa eksekusi, komponen minimum adalah:

1. Gemini client.
2. Schema reader Neon.
3. SQL validator.

Function calling tidak wajib untuk mode `/sql`. Function calling digunakan untuk chat database yang membutuhkan data atau metadata saat percakapan berlangsung.

Untuk ekstensi generator one-to-many, function calling mencakup dua tool tambahan:

1. `get_onetomany_metadata` untuk membaca dan memvalidasi struktur relasi induk–anak.
2. `generate_onetomany_crud_app` untuk menghasilkan source code scaffold berdasarkan metadata tersebut.

Tool generator tidak boleh menjalankan scaffold atau SQL tulis. Hasilnya hanya berupa file source code untuk ditinjau.

Untuk menjalankan SQL read-only, diperlukan tambahan:

4. Read-only query executor.
5. Query timeout.
6. Batas jumlah baris.
7. Result formatter.
8. Konfirmasi pengguna.

Untuk generator scaffold, diperlukan tambahan:

9. Metadata relasi one-to-many yang tervalidasi.
10. Identifier validator.
11. Template source code Golang.
12. Pemeriksaan hasil generate sebelum file disimpan atau di-commit.

## 9. Arsitektur teknis

```text
+------------------+
| User terminal    |
+--------+---------+
         |
         v
+------------------+
| CLI Go           |
| session manager  |
| tool dispatcher  |
| SQL validator    |
+----+--------+----+
     |        |
     |        +----------------+
     v                         v
+----------+          +------------------+
| Gemini   |          | Neon PostgreSQL  |
| API      |          | sessions/data    |
+----------+          +------------------+
```

### Komponen aplikasi

| Komponen | Tanggung jawab |
| --- | --- |
| `main` | Inisialisasi environment, DB, Gemini, sesi, dan loop CLI. |
| `sessionManager` | Membuat, memilih, memuat, dan menyimpan sesi chat. |
| `neonTools` | Mendeklarasikan tools untuk Gemini. |
| `functionCalls` | Mengambil FunctionCall dari response Gemini. |
| `executeTool` | Whitelist dan dispatch tool. |
| `listTables` | Membaca daftar tabel. |
| `tableSchema` | Membaca metadata kolom. |
| `tableRows` | Membaca sample baris terbatas. |
| `tableRelationships` | Membaca foreign key dan kardinalitas. |
| `getOneToManyMetadata` | Membaca dan memvalidasi metadata tabel induk–anak untuk generator. |
| `generateOneToManyCRUDApp` | Menghasilkan template source code web Golang CRUD dan halaman uji. |
| `generateSQL` | Membuat SQL dari schema dan prompt. |
| `isReadOnlySQL` | Menolak SQL non-read-only. |
| `migrate` | Membuat tabel sesi dan pesan. |

## 10. Model data aplikasi

### `chat_sessions`

| Kolom | Tipe | Keterangan |
| --- | --- | --- |
| `id` | UUID | Primary key sesi. |
| `model` | TEXT | Nama model Gemini. |
| `created_at` | TIMESTAMPTZ | Waktu pembuatan. |

### `chat_messages`

| Kolom | Tipe | Keterangan |
| --- | --- | --- |
| `id` | BIGSERIAL | Primary key pesan. |
| `session_id` | UUID | Foreign key ke `chat_sessions`. |
| `role` | TEXT | `user` atau `model`. |
| `content` | TEXT | Isi pesan. |
| `created_at` | TIMESTAMPTZ | Waktu pesan. |

## 11. Konfigurasi

Environment variable minimum:

```env
GEMINI_API_KEY=your-gemini-api-key
DATABASE_URL=postgresql://user:password@host/neondb?sslmode=require
```

Opsional:

```env
GEMINI_MODEL=gemini-2.5-flash
SESSION_ID=uuid-sesi-yang-ingin-dilanjutkan
```

## 12. Persyaratan nonfungsional

### Keamanan

- API key tidak boleh ditulis ke source code.
- `.env` harus masuk `.gitignore`.
- Tool database harus read-only.
- Nama tool harus diperiksa melalui whitelist.
- Nama tabel, kolom, dan foreign key harus divalidasi dengan regex `^[a-zA-Z_][a-zA-Z0-9_]*$` sebelum digunakan sebagai identifier pada query atau template generator.
- Hasil `get_table_rows` dibatasi maksimal 50 baris.
- SQL Text-to-SQL tidak boleh dieksekusi otomatis.
- Generator CRUD hanya menghasilkan source code untuk ditinjau dan tidak menulis ke database produksi.
- Query scaffold harus menggunakan parameter `$1`, `$2`, dan seterusnya untuk nilai input.
- Koneksi Neon harus menggunakan `sslmode=require`; deployment direkomendasikan memakai connection string pooler dengan host `-pooler`.

### Keandalan

- Aplikasi harus menampilkan error koneksi dengan jelas.
- Kegagalan Gemini tidak boleh menghapus riwayat sesi.
- Kegagalan query harus dikembalikan sebagai error yang dapat dipahami.
- Loop function calling dibatasi maksimal tiga putaran per pesan.

### Performa

- Query metadata harus memiliki filter schema `public`.
- Riwayat yang dikirim ke Gemini harus dibatasi atau diringkas jika sesi sangat panjang pada versi berikutnya.
- Query sample data harus memiliki `LIMIT`.

### Maintainability

- Kode harus diformat dengan `gofmt`.
- Build harus lulus `go vet` dan `go test`.
- Tool baru harus memiliki deklarasi, dispatcher, implementasi, dan dokumentasi.

## 13. Acceptance criteria v1

### Setup

- [ ] `cp env.sample .env` menghasilkan template konfigurasi.
- [ ] Aplikasi gagal dengan pesan jelas jika `GEMINI_API_KEY` kosong.
- [ ] Aplikasi gagal dengan pesan jelas jika `DATABASE_URL` kosong.
- [ ] Aplikasi dapat terhubung ke Neon dengan `sslmode=require`.
- [ ] Migrasi tabel otomatis berhasil.

### Chat

- [ ] Pengguna dapat mengirim pesan biasa.
- [ ] Respons Gemini tampil di terminal.
- [ ] Pesan user dan model tersimpan di Neon.
- [ ] Sesi baru dapat dibuat.
- [ ] Sesi lama dapat dipilih kembali.

### Tools

- [ ] `list_tables` mengembalikan tabel pada schema `public`.
- [ ] `get_table_schema` mengembalikan kolom dan tipe data.
- [ ] `get_table_rows` mengembalikan maksimal 50 baris.
- [ ] `get_table_relationships` mengembalikan foreign key dan arah relasi.
- [ ] `get_onetomany_metadata` mengembalikan struktur parent, child, primary key, foreign key, kolom, dan tipe data.
- [ ] `get_onetomany_metadata` menolak nama tabel, kolom, atau foreign key yang tidak cocok dengan regex identifier.
- [ ] `generate_onetomany_crud_app` menghasilkan source code web Golang untuk endpoint POST, GET, PUT, dan DELETE.
- [ ] Scaffold menggunakan `parent_id` untuk mengambil data anak berdasarkan parent.
- [ ] Scaffold menyertakan halaman uji web sederhana.
- [ ] Source code hasil generator menggunakan query parameterized seperti `$1` dan `$2`.
- [ ] Generator tidak menjalankan source code, migrasi, atau SQL tulis secara otomatis.
- [ ] Nama tool yang tidak dikenal ditolak.
- [ ] Tool tidak menjalankan operasi tulis.

### Text-to-SQL

- [ ] `/sql` menerima permintaan bahasa natural.
- [ ] Schema database dikirim sebagai konteks ke Gemini.
- [ ] SQL `SELECT` dapat ditampilkan.
- [ ] SQL dengan `JOIN` dapat dibuat jika schema mendukung.
- [ ] SQL multiple statement ditolak.
- [ ] SQL tulis ditolak.
- [ ] SQL tidak dijalankan otomatis.

### Generator scaffold

- [ ] Metadata one-to-many dapat ditinjau sebelum generate.
- [ ] Identifier tabel dan kolom tervalidasi.
- [ ] Hasil generate dapat dibaca dan ditinjau sebelum build.
- [ ] Koneksi yang dicontohkan memakai `sslmode=require`.

### Kualitas kode

- [ ] `gofmt` berhasil.
- [ ] `go vet ./...` berhasil.
- [ ] `go test ./...` berhasil.
- [ ] `go build ./cmd/gemini-neon-cli` berhasil.
- [ ] README dan dokumentasi di `docs` diperbarui.

## 14. Roadmap

### v1.0 - Chat dan metadata

- Chat multi-turn.
- Penyimpanan sesi Neon.
- Tools metadata read-only.
- Text-to-SQL generate-only.

### v1.1 - Query read-only dan generator scaffold

- Eksekusi `SELECT` setelah konfirmasi.
- Query timeout.
- Batas hasil dan pagination.
- Formatter tabel terminal.
- `get_onetomany_metadata`.
- `generate_onetomany_crud_app`.
- Scaffold web Golang CRUD one-to-many.
- Halaman uji web sederhana.

### v1.2 - Report terkontrol

- Tool report dengan query yang sudah ditentukan.
- Template report penjualan, customer, dan inventory.
- Export CSV.
- Audit log.

### v2.0 - Operasi data terkontrol

- CRUD dengan konfirmasi eksplisit.
- Role database terpisah.
- Transaksi dan rollback.
- Policy per tabel dan kolom.

## 15. Risiko dan mitigasi

| Risiko | Dampak | Mitigasi |
| --- | --- | --- |
| Gemini mengarang nama kolom | SQL gagal atau hasil salah | Kirim schema aktual dan validasi identifier. |
| Query terlalu besar | Beban database atau output berlebihan | `LIMIT`, timeout, dan batas ukuran hasil. |
| Data sensitif terkirim ke Gemini | Kebocoran informasi | Allowlist tabel/kolom dan masking data. |
| Function call tidak dikenal | Aplikasi error | Whitelist pada `executeTool`. |
| SQL tulis dieksekusi tanpa sengaja | Data rusak | Mode generate-only dan validator read-only. |
| Relasi composite salah diklasifikasikan | Join tidak akurat | Tampilkan constraint detail dan tambahkan dukungan composite key pada versi berikutnya. |
| Nama kolom atau relasi salah pada scaffold | Kode gagal build atau endpoint mengakses kolom yang salah | Validasi metadata, regex identifier, allowlist kolom, dan pemeriksaan source code sebelum build. |
| Scaffold menulis data ke produksi tanpa review | Perubahan data tidak diinginkan | Generator hanya menghasilkan source code, memakai parameterized query, dan tidak menjalankan migrasi atau SQL tulis. |
| Connection string Neon tanpa TLS atau pooler | Koneksi gagal atau kurang sesuai untuk deployment | Validasi `sslmode=require` dan dokumentasikan host `-pooler` untuk deployment. |

## 16. Referensi proyek

- [README.md](README.md)
- [Dokumentasi Gemini tools](docs/gemini-tools.md)
- [Dokumentasi Text-to-SQL](docs/text-to-sql.md)
- [Source diagram tools](docs/genai-tools-neon.mmd)
- [Ilustrasi diagram tools](docs/genai-tools-neon.png)
- [Migrasi database](migrations/001_init.sql)
