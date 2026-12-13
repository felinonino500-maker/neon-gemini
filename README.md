# Gemini Neon CLI

CLI Golang untuk chat multi-turn dengan Gemini dan menyimpan sesi serta riwayat pesan di Neon PostgreSQL.

## Prasyarat

- Go 1.24 atau lebih baru
- API key Gemini dari Google AI Studio
- Database Neon PostgreSQL

## Konfigurasi

```bash
cp .env.example .env
```

Isi `GEMINI_API_KEY` dan `DATABASE_URL`. Connection string Neon harus memakai TLS, biasanya dengan `sslmode=require`.

## Menjalankan

```bash
go mod tidy
go run ./cmd/gemini-neon-cli
```

Aplikasi membuat tabel yang diperlukan saat pertama kali berjalan. File migrasi yang setara tersedia di `migrations/001_init.sql`.

## Perintah CLI

- `/new` membuat sesi baru.
- `/sessions` menampilkan 20 sesi terakhir.
- `/tables` menampilkan daftar tabel pada database Neon.
- `/schema <nama-tabel>` menampilkan kolom, tipe data, nullable, dan default tabel pada schema `public`.
- `/sql <permintaan>` membuat query SQL PostgreSQL dari bahasa natural berdasarkan schema Neon.
- `/use <session-id>` melanjutkan sesi tertentu.
- `/history` menampilkan pesan pada sesi aktif.
- `/exit` keluar.

Model default adalah `gemini-2.5-flash`. Ubah dengan `GEMINI_MODEL`. Untuk melanjutkan sesi tertentu sejak awal, set `SESSION_ID` di environment.

## Function calling Gemini

Gemini diberi tiga tool read-only yang dapat dipanggil otomatis ketika pertanyaan membutuhkan metadata atau contoh data database:

- `list_tables` mengambil daftar tabel pengguna.
- `get_table_schema` mengambil kolom, tipe data, nullable, dan default dari satu tabel pada schema `public`.
- `get_table_rows` membaca contoh isi tabel pada schema `public`, maksimal 50 baris.

Contoh pertanyaan:

```text
Tabel apa saja yang ada di database saya?
Jelaskan struktur tabel products.
Tampilkan 5 data dari tabel products.
```

Tool hanya membaca metadata dan baris tabel dengan `SELECT`. Tool tidak menjalankan `INSERT`, `UPDATE`, `DELETE`, `DROP`, atau query SQL bebas. Nama tabel divalidasi dan jumlah baris dibatasi maksimal 50.

## Text-to-SQL

Contoh:

```text
/sql tampilkan total penjualan per produk pada bulan ini
```

Gemini membaca daftar tabel dan kolom dari schema `public`, lalu menghasilkan satu query PostgreSQL. Query hanya ditampilkan dan tidak dijalankan otomatis. Hasilnya divalidasi agar dimulai dengan `SELECT` atau `WITH`, tidak berisi beberapa statement, dan tidak mengandung operasi tulis.

## Build

```bash
go build -o bin/gemini-neon-cli ./cmd/gemini-neon-cli
```

Jangan commit `.env` atau API key ke repository.
