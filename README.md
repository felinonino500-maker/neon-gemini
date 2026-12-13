# Neon Gemini

CLI Golang untuk chat dengan Gemini, membaca metadata Neon PostgreSQL melalui function calling, melihat contoh isi tabel, dan mengubah bahasa natural menjadi SQL PostgreSQL.

Repository: <https://github.com/felinonino500-maker/neon-gemini>

## Fitur

- Chat multi-turn dengan Gemini.
- Penyimpanan sesi dan riwayat chat di Neon PostgreSQL.
- Function calling Gemini untuk metadata database.
- Daftar tabel melalui `list_tables`.
- Struktur kolom melalui `get_table_schema`.
- Contoh isi tabel melalui `get_table_rows`.
- Hubungan foreign key melalui `get_table_relationships`.
- Text-to-SQL melalui perintah `/sql`.
- Migrasi tabel otomatis saat aplikasi pertama kali dijalankan.
- Query data dibatasi read-only dan maksimal 50 baris untuk tool isi tabel.

## Arsitektur

```text
Pengguna
   |
   v
CLI Go
   | \
   |  \--> Neon PostgreSQL
   v
Gemini API
   |
   +--> list_tables
   +--> get_table_schema
   +--> get_table_rows
```

Gemini hanya dapat memanggil tool yang dideklarasikan aplikasi. Tool database menggunakan query terkontrol dan tidak menerima SQL bebas.

## Prasyarat

- Go 1.24 atau lebih baru.
- API key Gemini dari Google AI Studio.
- Database Neon PostgreSQL.
- Git, jika ingin mengambil source dari GitHub.

## Instalasi

Clone repository:

```bash
git clone https://github.com/felinonino500-maker/neon-gemini.git
cd neon-gemini
```

Unduh dependency:

```bash
go mod tidy
```

## Konfigurasi

Salin file contoh environment:

```bash
cp env.sample .env
```

Isi `.env`:

```env
GEMINI_API_KEY=your-gemini-api-key
DATABASE_URL=postgresql://user:password@host/neondb?sslmode=require
GEMINI_MODEL=gemini-2.5-flash
```

`DATABASE_URL` harus menggunakan koneksi TLS Neon, biasanya dengan `sslmode=require`.

Jangan commit `.env` ke Git. File `.env` sudah masuk `.gitignore`.

## Menjalankan aplikasi

Dengan Go:

```bash
go run ./cmd/gemini-neon-cli
```

Atau build binary:

```bash
go build -o bin/gemini-neon-cli ./cmd/gemini-neon-cli
./bin/gemini-neon-cli
```

Output awal kira-kira seperti ini:

```text
Gemini Neon CLI | model=gemini-2.5-flash | session=...
Ketik pesan. Perintah: /new, /sessions, /tables, /schema <table>, /sql <permintaan>, /use <id>, /history, /exit
```

## Chat biasa

Tulis pertanyaan setelah prompt `>`:

```text
> Apa itu goroutine di Golang?
> Buatkan contoh REST API menggunakan pgx.
```

Riwayat percakapan disimpan di tabel `chat_messages` dan dipakai kembali selama sesi aktif.

## Perintah CLI

| Perintah | Keterangan |
| --- | --- |
| `/new` | Membuat sesi baru. |
| `/sessions` | Menampilkan 20 sesi terakhir. |
| `/tables` | Menampilkan tabel pada database Neon. |
| `/schema products` | Menampilkan kolom dan tipe data tabel `products`. |
| `/sql <permintaan>` | Membuat query SQL dari bahasa natural. |
| `/use <session-id>` | Beralih ke sesi tertentu. |
| `/history` | Menampilkan riwayat sesi aktif. |
| `/exit` | Keluar dari CLI. |

## Function calling Gemini

Gemini diberi empat tool read-only:

### `list_tables`

Mengambil daftar tabel pengguna dari database Neon.

Contoh pertanyaan:

```text
> Tabel apa saja yang ada di database saya?
```

### `get_table_schema`

Mengambil nama kolom, tipe data, nullable, dan default dari tabel pada schema `public`.

```text
> Jelaskan struktur tabel products.
```

### `get_table_rows`

Mengambil contoh isi tabel. Jumlah baris default adalah 10 dan dibatasi maksimal 50.

```text
> Tampilkan 5 data dari tabel products.
```

### `get_table_relationships`

Membaca foreign key dan mengklasifikasikan hubungan sebagai `many-to-one`, `one-to-many`, atau `one-to-one` jika foreign key memiliki constraint unik.

```text
> Bagaimana hubungan antara users dan posts?
> Tampilkan hubungan one-to-one antara users dan profiles.
```

Tool hanya membaca schema `public` dan tidak menjalankan operasi tulis.

## Text-to-SQL

Gunakan `/sql` untuk mengubah permintaan natural menjadi query PostgreSQL:

```text
> /sql tampilkan total penjualan per produk pada bulan ini
```

Contoh lain:

```text
> /sql gabungkan tabel orders dan users berdasarkan user_id
> /sql tampilkan 10 user terbaru beserta jumlah ordernya
```

Gemini membaca schema tabel dan kolom dari Neon. SQL hanya ditampilkan dan **tidak dijalankan otomatis**.

Validasi text-to-SQL:

- Query harus dimulai dengan `SELECT` atau `WITH`.
- Multiple statement ditolak.
- `INSERT`, `UPDATE`, `DELETE`, `DROP`, `ALTER`, `TRUNCATE`, `CREATE`, `GRANT`, dan `COPY` ditolak.
- Jika bukan agregasi atau permintaan jumlah tertentu, Gemini diarahkan menambahkan `LIMIT 100`.

## Struktur proyek

```text
.
├── cmd/gemini-neon-cli/main.go  # aplikasi CLI dan integrasi Gemini/Neon
├── migrations/001_init.sql      # schema tabel sesi dan pesan
├── docs/genai-tools-neon.mmd    # source diagram arsitektur
├── docs/genai-tools-neon.png    # ilustrasi arsitektur vertikal
├── env.sample                   # contoh konfigurasi
├── .env.example                 # contoh konfigurasi alternatif
├── go.mod
└── go.sum
```

## Database

Aplikasi membuat tabel berikut secara otomatis:

- `chat_sessions`: menyimpan ID sesi dan model Gemini.
- `chat_messages`: menyimpan pesan user dan respons model.

Migrasi manual tersedia di:

```text
migrations/001_init.sql
```

## Validasi lokal

Jalankan pemeriksaan proyek:

```bash
gofmt -w cmd/gemini-neon-cli/main.go
go vet ./...
go test ./...
go build -o bin/gemini-neon-cli ./cmd/gemini-neon-cli
```

## Keamanan

- API key hanya dibaca dari environment variable.
- `.env` tidak di-commit.
- Tool database hanya memakai query yang telah ditentukan.
- Nama tabel untuk `get_table_rows` divalidasi.
- Isi tabel dibatasi maksimal 50 baris.
- Text-to-SQL hanya ditampilkan dan tidak dieksekusi otomatis.
- Query text-to-SQL diperiksa agar operasi tulis ditolak.

## Lisensi

Proyek ini menggunakan lisensi MIT. Lihat file [LICENSE](LICENSE).
