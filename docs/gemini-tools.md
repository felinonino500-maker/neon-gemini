# Gemini tools pada Neon Gemini CLI

Dokumen ini menjelaskan cara kerja Gemini tools pada proyek `neon-gemini`, mulai dari deklarasi tool di Go sampai tool dijalankan terhadap Neon PostgreSQL.

## Ilustrasi alur

![Alur genai.Tool, Gemini, CLI Go, dan Neon](genai-tools-neon.png)

Alur utamanya adalah:

```text
Pengguna
   |
   v
CLI Go mengirim prompt dan daftar tools
   |
   v
Gemini memilih: jawab langsung atau memanggil tool
   |
   v
FunctionCall diterima CLI
   |
   v
CLI menjalankan fungsi lokal yang diizinkan
   |
   v
Neon mengembalikan hasil query
   |
   v
FunctionResponse dikirim kembali ke Gemini
   |
   v
Gemini membuat jawaban akhir
```

## Apa kegunaan Gemini tools?

Gemini dapat memahami bahasa natural, tetapi tidak memiliki akses langsung ke database aplikasi. Tools menjadi penghubung antara keputusan Gemini dan kode Go yang memiliki akses ke Neon.

Tanpa tools, Gemini hanya dapat menjawab berdasarkan teks yang dikirim ke API:

```text
User -> Gemini -> jawaban teks
```

Dengan tools, Gemini dapat meminta data yang tersedia di aplikasi:

```text
User -> Gemini -> FunctionCall -> CLI Go -> Neon -> FunctionResponse -> Gemini -> jawaban
```

Gemini tidak menjalankan fungsi Go secara langsung. Gemini hanya mengembalikan permintaan terstruktur bernama `FunctionCall`. CLI yang memeriksa nama fungsi, mengambil argumennya, menjalankan fungsi lokal, dan mengirim hasilnya kembali.

## Tools yang tersedia

| Nama tool | Kegunaan | Akses |
| --- | --- | --- |
| `list_tables` | Menampilkan daftar tabel pengguna pada database. | Read-only |
| `get_table_schema` | Menampilkan kolom, tipe data, nullable, dan default sebuah tabel. | Read-only |
| `get_table_rows` | Menampilkan contoh isi tabel dengan batas maksimal 50 baris. | Read-only |
| `get_table_relationships` | Menampilkan foreign key dan klasifikasi `many-to-one`, `one-to-many`, atau `one-to-one`. | Read-only |

Nama tool harus konsisten antara deklarasi, hasil `FunctionCall`, dan `switch` eksekusi di Go.

Contoh pertanyaan relasi:

```text
> Tampilkan hubungan one-to-many antara users dan posts.
> Apakah profiles dan users memiliki hubungan one-to-one?
> Tabel apa yang menjadi parent dari order_items?
```

Tool membaca foreign key dari `information_schema`. Relasi dari tabel anak ke tabel induk disebut `many-to-one`. Arah sebaliknya disebut `one-to-many`. Jika kolom foreign key memiliki constraint `UNIQUE` atau menjadi primary key, tool mengklasifikasikannya sebagai `one-to-one`.

## Cara membuat deklarasi tool

Deklarasi tool dibuat pada fungsi `neonTools()` di `cmd/gemini-neon-cli/main.go`.

Contoh deklarasi tanpa parameter:

```go
{
    Name:        "list_tables",
    Description: "List user tables in the public schema of the connected Neon database. Read-only.",
},
```

Contoh deklarasi dengan parameter:

```go
{
    Name:        "get_table_schema",
    Description: "Get columns, data types, nullable flags, and defaults for one table in the public schema. Read-only.",
    ParametersJsonSchema: map[string]any{
        "type": "object",
        "properties": map[string]any{
            "table_name": map[string]any{
                "type":        "string",
                "description": "The exact table name in the public schema.",
            },
        },
        "required": []string{"table_name"},
    },
},
```

Deklarasi tersebut dikirim ke Gemini melalui `GenerateContentConfig.Tools`:

```go
chat, err := a.gemini.Chats.Create(
    a.ctx,
    a.model,
    &genai.GenerateContentConfig{
        Tools: neonTools(),
    },
    history,
)
```

## Cara Gemini memilih tool

Gemini membaca tiga bagian penting dari deklarasi tool:

1. `Name` memberi identitas fungsi.
2. `Description` menjelaskan kapan fungsi digunakan.
3. `ParametersJsonSchema` menjelaskan argumen yang wajib dikirim.

Contoh hubungan bahasa natural dan tool:

| Permintaan pengguna | Tool yang diharapkan |
| --- | --- |
| `Tabel apa saja yang tersedia?` | `list_tables` |
| `Apa kolom pada tabel products?` | `get_table_schema` dengan `table_name=products` |
| `Tampilkan 5 data dari users.` | `get_table_rows` dengan `table_name=users`, `limit=5` |
| `Jelaskan konsep goroutine.` | Tidak memakai tool; jawab langsung |

Deskripsi tool harus menyebutkan tujuan dan batas akses. Deskripsi yang terlalu umum dapat membuat Gemini memilih tool yang keliru.

## Aturan penamaan agar Gemini memahami tool

Gunakan nama yang:

- Spesifik terhadap tindakan.
- Menggunakan kata kerja.
- Konsisten dengan argumen.
- Tidak memiliki arti ganda.
- Menggambarkan hasil yang dikembalikan.

Contoh nama yang baik:

```text
list_tables
get_table_schema
get_table_rows
```

Contoh nama yang kurang baik:

```text
data
helper
run
process
get_info
```

`get_info` terlalu umum. Gemini tidak dapat mengetahui apakah fungsi tersebut mengambil schema, isi tabel, pengguna, atau report.

### Hubungan nama tool dan implementasi Go

Nama pada deklarasi harus sama dengan nama pada `switch`:

```go
func (a *app) executeTool(call *genai.FunctionCall) map[string]any {
    switch call.Name {
    case "list_tables":
        return a.listTables()

    case "get_table_schema":
        return a.tableSchema(tableName)

    case "get_table_rows":
        return a.tableRows(tableName, limit)

    default:
        return map[string]any{
            "error": "tool tidak diizinkan: " + call.Name,
        }
    }
}
```

Jika nama pada deklarasi adalah `get_table_rows`, tetapi `switch` hanya menangani `read_rows`, tool akan menghasilkan error karena tidak ada implementasi dengan nama yang sama.

## Siklus FunctionCall dan FunctionResponse

### 1. User mengirim pertanyaan

```text
> Tampilkan 5 data dari tabel products.
```

### 2. Gemini mengembalikan FunctionCall

Secara konsep, hasilnya seperti ini:

```json
{
  "name": "get_table_rows",
  "args": {
    "table_name": "products",
    "limit": 5
  }
}
```

Di Go, hasil tersebut dibaca melalui:

```go
func functionCalls(response *genai.GenerateContentResponse) []*genai.FunctionCall {
    // mengambil FunctionCall dari candidate pertama
}
```

### 3. CLI menjalankan tool

```go
result := a.executeTool(call)
```

`executeTool` hanya mengizinkan nama tool yang ada di whitelist.

### 4. Hasil dikirim kembali ke Gemini

```go
toolPart := genai.Part{
    FunctionResponse: &genai.FunctionResponse{
        ID:       call.ID,
        Name:     call.Name,
        Response: result,
    },
}

response, err = chat.SendMessage(a.ctx, toolPart)
```

### 5. Gemini membuat jawaban akhir

Gemini menerima hasil query dan menjawab dalam bahasa natural:

```text
Tabel products memiliki 5 data. Kolom yang terlihat adalah id, name, price, dan created_at.
```

## Cara memakai tools dari chat

Jalankan CLI:

```bash
go run ./cmd/gemini-neon-cli
```

Kemudian tulis pertanyaan natural:

```text
> Tabel apa saja yang ada di database saya?
> Jelaskan struktur tabel orders.
> Tampilkan 10 data terbaru dari products.
```

Perintah lokal juga tetap tersedia:

```text
> /tables
> /schema products
```

Perintah `/tables` dan `/schema` diproses langsung oleh CLI. Pertanyaan natural diproses Gemini, yang dapat memilih tool secara otomatis.

## Keamanan tool

Tools database pada proyek ini bersifat read-only.

### Pembatasan yang diterapkan

- Hanya schema `public` yang dibaca.
- `get_table_rows` dibatasi maksimal 50 baris.
- Nama tabel divalidasi sebelum dipakai pada identifier SQL.
- Query isi tabel menggunakan `SELECT`.
- Tool tidak menerima SQL bebas dari Gemini.
- Nama tool diperiksa melalui whitelist pada `executeTool`.
- Tool tidak menjalankan `INSERT`, `UPDATE`, `DELETE`, `DROP`, atau `ALTER`.

### Mengapa nama tabel tetap divalidasi?

Parameter SQL seperti nilai filter dapat menggunakan placeholder `$1`. Nama tabel adalah identifier dan tidak dapat dipasang langsung sebagai `$1`. Karena itu, nama tabel harus divalidasi sebelum dirangkai ke query.

Contoh batasan nama tabel:

```text
products       valid
order_items    valid
products;DROP  ditolak
users--        ditolak
```

## Text-to-SQL berbeda dari function calling metadata

Text-to-SQL digunakan melalui perintah:

```text
/sql tampilkan total penjualan per produk
```

Pada mode ini, Gemini menerima daftar tabel dan kolom, lalu menghasilkan SQL. SQL hanya ditampilkan dan tidak dijalankan otomatis.

Function calling metadata digunakan ketika Gemini perlu mengambil informasi database saat menjawab chat:

```text
> Apa saja tabel di database saya?
```

Keduanya dapat dipakai bersama:

```text
User meminta report
   |
   v
Gemini membutuhkan schema
   |
   v
get_table_schema
   |
   v
Gemini membuat SQL
   |
   v
SQL ditampilkan untuk diperiksa
```

## Menambahkan tool baru

Gunakan langkah berikut:

1. Tentukan tujuan tool dalam satu kalimat.
2. Pilih nama yang spesifik dan konsisten.
3. Tulis `Description` yang menjelaskan kapan tool digunakan.
4. Definisikan `ParametersJsonSchema` jika tool memiliki parameter.
5. Tambahkan deklarasi pada `neonTools()`.
6. Tambahkan case pada `executeTool()`.
7. Implementasikan fungsi lokal yang menjalankan pekerjaan.
8. Validasi input dan batasi akses database.
9. Tambahkan contoh pada dokumentasi.
10. Jalankan validasi proyek.

Validasi:

```bash
gofmt -w cmd/gemini-neon-cli/main.go
go vet ./...
go test ./...
go build -o bin/gemini-neon-cli ./cmd/gemini-neon-cli
```

## Rekomendasi penamaan tool report

Untuk report dengan query `JOIN`, gunakan nama yang jelas dan query yang sudah ditentukan:

```text
generate_monthly_sales_report
generate_top_products_report
```

Hindari tool seperti:

```text
run_any_sql
execute_query
unrestricted_report
```

Nama tersebut mendorong akses yang terlalu luas. Untuk kebutuhan report production, lebih aman membuat tool khusus dengan query yang sudah ditulis dan diuji di kode Go.
