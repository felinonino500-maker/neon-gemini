# Chat menggunakan Text-to-SQL

Dokumen ini menjelaskan cara menggunakan fasilitas Text-to-SQL pada `neon-gemini` dan komponen minimum yang diperlukan agar Gemini dapat mengubah pertanyaan bahasa natural menjadi query PostgreSQL.

## Apa itu Text-to-SQL?

Text-to-SQL mengubah permintaan seperti:

```text
Tampilkan total penjualan per produk pada bulan ini.
```

menjadi query PostgreSQL:

```sql
SELECT
    p.name,
    SUM(oi.quantity * oi.price) AS total_sales
FROM public.products AS p
JOIN public.order_items AS oi ON oi.product_id = p.id
WHERE oi.created_at >= date_trunc('month', CURRENT_DATE)
GROUP BY p.name
ORDER BY total_sales DESC
LIMIT 100
```

Pada versi saat ini, SQL hanya dibuat dan ditampilkan. Query belum dijalankan otomatis.

## Cara menggunakan dari chat

Jalankan aplikasi:

```bash
cd neon-gemini
go run ./cmd/gemini-neon-cli
```

Gunakan perintah `/sql` diikuti permintaan dalam bahasa natural:

```text
> /sql tampilkan total penjualan per produk bulan ini
```

```text
> /sql gabungkan tabel orders dan users berdasarkan user_id
```

```text
> /sql tampilkan 10 user terbaru
```

```text
> /sql hitung jumlah order untuk setiap customer
```

Aplikasi mengambil daftar tabel dan kolom dari Neon, mengirimkannya bersama permintaan ke Gemini, kemudian menampilkan SQL hasil generate.

## Format chat yang disarankan

Tulis empat informasi jika tersedia:

1. Tabel yang ingin dipakai.
2. Kolom yang ingin ditampilkan.
3. Relasi antar tabel.
4. Filter, pengurutan, atau batas jumlah baris.

Contoh yang jelas:

```text
/sql dari tabel orders dan users, tampilkan nama user, jumlah order,
serta total nilai order untuk bulan ini, urutkan dari total terbesar
```

Contoh yang kurang jelas:

```text
/sql buat report
```

Jika nama tabel dan relasi belum diketahui, lihat schema terlebih dahulu:

```text
> /tables
> /schema orders
> /schema users
```

Setelah itu, ulangi permintaan `/sql` dengan nama tabel dan kolom yang benar.

## Alur Text-to-SQL pada aplikasi

```text
User menulis /sql <permintaan>
        |
        v
CLI membaca schema public dari Neon
        |
        v
CLI mengirim schema + permintaan ke Gemini
        |
        v
Gemini menghasilkan satu query PostgreSQL
        |
        v
CLI membersihkan dan memvalidasi SQL
        |
        v
SQL ditampilkan untuk diperiksa
```

Fungsi utama pada kode Go:

```go
func (a *app) generateSQL(request string)
```

Fungsi tersebut melakukan langkah berikut:

- Membaca tabel dan kolom dari `information_schema.columns`.
- Membuat prompt Text-to-SQL.
- Memanggil `a.gemini.Models.GenerateContent(...)`.
- Membersihkan markdown code fence jika Gemini mengembalikannya.
- Memeriksa apakah query bersifat read-only.
- Menampilkan SQL tanpa menjalankannya.

## Minimum komponen yang diperlukan

Untuk fasilitas **generate SQL saja**, minimum yang diperlukan adalah tiga komponen aplikasi berikut.

### 1. Gemini client

CLI membutuhkan client Gemini dan API key:

```go
client, err := genai.NewClient(ctx, &genai.ClientConfig{
    APIKey:  apiKey,
    Backend: genai.BackendGeminiAPI,
})
```

Environment variable:

```env
GEMINI_API_KEY=your-gemini-api-key
```

### 2. Schema reader

Gemini harus mengetahui nama tabel dan kolom. Aplikasi mengambil informasi tersebut dari Neon:

```sql
SELECT table_name, column_name, data_type
FROM information_schema.columns
WHERE table_schema = 'public'
ORDER BY table_name, ordinal_position;
```

Schema dikirim sebagai konteks ke Gemini. Tanpa schema, Gemini dapat mengarang nama tabel atau kolom yang tidak ada.

### 3. SQL validator

Aplikasi perlu memeriksa SQL yang dibuat sebelum menampilkannya atau menjalankannya. Validator minimum harus:

- Mengizinkan hanya `SELECT` atau `WITH`.
- Menolak multiple statement.
- Menolak `INSERT`.
- Menolak `UPDATE`.
- Menolak `DELETE`.
- Menolak `DROP`.
- Menolak `ALTER`.
- Menolak `TRUNCATE`.
- Menolak `CREATE`.
- Menolak `GRANT`.
- Menolak `COPY`.

Pada proyek ini, validator digunakan walaupun SQL belum dijalankan.

## Apakah memerlukan Gemini tool?

Untuk mode `/sql` saat ini, **tidak memerlukan function calling tool**.

Alurnya menggunakan pemanggilan model biasa:

```text
CLI mengambil schema Neon
        |
        v
CLI mengirim schema ke Gemini
        |
        v
Gemini menghasilkan SQL
```

Jadi minimum komponennya adalah:

```text
Gemini API + Neon schema reader + SQL validator
```

Tool `list_tables`, `get_table_schema`, dan `get_table_rows` tetap berguna untuk chat database biasa, tetapi tidak wajib untuk menghasilkan SQL melalui perintah `/sql`.

## Jika SQL ingin dijalankan

Jika fitur ingin dikembangkan menjadi:

```text
User meminta report
        |
        v
Gemini membuat SQL
        |
        v
Aplikasi menjalankan SQL ke Neon
        |
        v
Gemini menjelaskan hasil
```

maka diperlukan komponen tambahan.

### Minimum tambahan untuk eksekusi read-only

#### 1. Read-only query executor

Tambahkan fungsi seperti:

```go
func (a *app) runReadOnlyQuery(sql string) (any, error)
```

Fungsi ini harus:

- Menjalankan hanya query yang sudah lolos validator.
- Menggunakan koneksi database dengan role read-only.
- Membatasi jumlah baris.
- Memberi timeout query.
- Membatasi ukuran hasil.
- Mengembalikan nama kolom dan baris sebagai data terstruktur.

#### 2. User confirmation

Sebelum query dijalankan, CLI sebaiknya menampilkan SQL:

```text
SQL yang akan dijalankan:
SELECT ...

Jalankan query ini? [y/N]
```

Query tidak boleh dijalankan hanya karena Gemini memintanya.

#### 3. Result formatter

Hasil query perlu diubah menjadi format yang dapat dibaca Gemini:

```json
{
  "columns": ["product_name", "total_sales"],
  "rows": [
    {
      "product_name": "Keyboard",
      "total_sales": 1250000
    }
  ],
  "count": 1
}
```

## Minimum tools berdasarkan kebutuhan

| Kebutuhan | Komponen minimum |
| --- | --- |
| Membuat SQL dan menampilkannya | Gemini client, schema reader, SQL validator |
| Melihat daftar tabel di chat | `list_tables` |
| Melihat struktur kolom | `get_table_schema` |
| Melihat contoh isi tabel | `get_table_rows` |
| Menjalankan SQL hasil generate | Read-only query executor, validator, confirmation, result formatter |
| Membuat report tetap | Tool khusus report dengan query teruji |
| Report dinamis dengan JOIN | Text-to-SQL + validator + executor read-only + confirmation |

## Perbedaan tool khusus report dan Text-to-SQL

### Tool khusus report

Contoh:

```text
generate_monthly_sales_report
```

Query sudah ditentukan di kode Go. Pendekatan ini paling mudah diaudit dan aman untuk report penting.

### Text-to-SQL

Contoh:

```text
/sql tampilkan total penjualan per produk bulan ini
```

Query dibuat dinamis oleh Gemini. Pendekatan ini fleksibel, tetapi membutuhkan validasi yang lebih ketat sebelum query dijalankan.

## Rekomendasi keamanan

Untuk tahap pengembangan, gunakan mode generate-only:

```text
Prompt -> SQL -> tampilkan -> manusia memeriksa
```

Untuk production:

- Gunakan user database read-only.
- Jangan izinkan SQL bebas tanpa validator.
- Jangan izinkan `SELECT *` pada tabel yang memiliki data sensitif.
- Tambahkan daftar tabel dan kolom yang boleh diakses.
- Tambahkan `LIMIT` atau pagination.
- Gunakan timeout query.
- Catat prompt, SQL, user, waktu, dan status eksekusi.
- Minta konfirmasi sebelum menjalankan query.
- Jangan mengirim password, token, atau data rahasia ke Gemini.

## Contoh konfigurasi

Buat file environment:

```bash
cp env.sample .env
```

Isi minimal:

```env
GEMINI_API_KEY=your-gemini-api-key
DATABASE_URL=postgresql://user:password@host/neondb?sslmode=require
GEMINI_MODEL=gemini-2.5-flash
```

## Ringkasan

Untuk fasilitas Text-to-SQL generate-only, minimum tool yang diperlukan bukan function calling, melainkan:

```text
1. Gemini client untuk menghasilkan SQL.
2. Schema reader untuk memberi konteks tabel dan kolom.
3. SQL validator untuk menolak query berbahaya.
```

Jika SQL akan dijalankan, tambahkan:

```text
4. Read-only query executor.
5. Konfirmasi pengguna.
6. Result formatter.
```

Pada implementasi saat ini, `/sql` berhenti setelah SQL ditampilkan. Database tidak dimodifikasi dan query hasil generate tidak dieksekusi otomatis.
