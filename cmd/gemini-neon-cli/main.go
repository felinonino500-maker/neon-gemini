package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"google.golang.org/genai"
)

const defaultModel = "gemini-2.5-flash"

type message struct {
	Role    string
	Content string
}

type app struct {
	ctx     context.Context
	db      *pgxpool.Pool
	gemini  *genai.Client
	model   string
	session string
	history []message
}

func main() {
	_ = godotenv.Load(".env.local")
	_ = godotenv.Load()

	ctx := context.Background()
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	apiKey := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if dbURL == "" {
		log.Fatal("DATABASE_URL belum diatur")
	}
	if apiKey == "" {
		log.Fatal("GEMINI_API_KEY belum diatur")
	}

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("gagal membuat koneksi database: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("gagal terhubung ke Neon: %v", err)
	}
	if err := migrate(ctx, pool); err != nil {
		log.Fatalf("gagal menjalankan migrasi: %v", err)
	}

	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		log.Fatalf("gagal membuat client Gemini: %v", err)
	}

	model := os.Getenv("GEMINI_MODEL")
	if model == "" {
		model = defaultModel
	}
	sessionID := strings.TrimSpace(os.Getenv("SESSION_ID"))
	if sessionID == "" {
		sessionID, err = createSession(ctx, pool, model)
		if err != nil {
			log.Fatalf("gagal membuat sesi: %v", err)
		}
	}
	history, err := loadMessages(ctx, pool, sessionID)
	if err != nil {
		log.Fatalf("gagal memuat riwayat: %v", err)
	}

	a := &app{ctx: ctx, db: pool, gemini: client, model: model, session: sessionID, history: history}
	fmt.Printf("Gemini Neon CLI | model=%s | session=%s\n", model, sessionID)
	fmt.Println("Ketik pesan. Perintah: /new, /sessions, /tables, /schema <table>, /sql <permintaan>, /use <id>, /history, /exit")
	a.run()
}

func (a *app) run() {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 1024), 1024*1024)
	for {
		fmt.Print("\n> ")
		if !scanner.Scan() {
			return
		}
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}
		if strings.HasPrefix(input, "/") {
			if a.command(input) {
				return
			}
			continue
		}
		a.send(input)
	}
}

func (a *app) command(input string) bool {
	parts := strings.Fields(input)
	switch parts[0] {
	case "/exit", "/quit":
		fmt.Println("Sampai jumpa.")
		return true
	case "/new":
		id, err := createSession(a.ctx, a.db, a.model)
		if err != nil {
			fmt.Printf("gagal membuat sesi: %v\n", err)
			return false
		}
		a.session, a.history = id, nil
		fmt.Printf("Sesi baru: %s\n", id)
	case "/sessions":
		rows, err := a.db.Query(a.ctx, `SELECT id, model, created_at FROM chat_sessions ORDER BY created_at DESC LIMIT 20`)
		if err != nil {
			fmt.Printf("gagal mengambil sesi: %v\n", err)
			return false
		}
		defer rows.Close()
		for rows.Next() {
			var id, model string
			var created time.Time
			if err := rows.Scan(&id, &model, &created); err == nil {
				marker := " "
				if id == a.session {
					marker = "*"
				}
				fmt.Printf("%s %s  %s  %s\n", marker, id, model, created.Local().Format("2006-01-02 15:04"))
			}
		}
	case "/tables":
		rows, err := a.db.Query(a.ctx, `SELECT table_schema, table_name FROM information_schema.tables WHERE table_type = 'BASE TABLE' AND table_schema NOT IN ('pg_catalog', 'information_schema') ORDER BY table_schema, table_name`)
		if err != nil {
			fmt.Printf("gagal mengambil daftar tabel: %v\n", err)
			return false
		}
		defer rows.Close()
		found := false
		for rows.Next() {
			var schema, table string
			if err := rows.Scan(&schema, &table); err == nil {
				fmt.Printf("%s.%s\n", schema, table)
				found = true
			}
		}
		if err := rows.Err(); err != nil {
			fmt.Printf("gagal membaca daftar tabel: %v\n", err)
		} else if !found {
			fmt.Println("Tidak ada tabel yang ditemukan.")
		}
	case "/schema":
		if len(parts) != 2 {
			fmt.Println("penggunaan: /schema <nama-tabel>")
			return false
		}
		rows, err := a.db.Query(a.ctx, `SELECT column_name, data_type, is_nullable, COALESCE(column_default, '') FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1 ORDER BY ordinal_position`, parts[1])
		if err != nil {
			fmt.Printf("gagal mengambil struktur tabel: %v\n", err)
			return false
		}
		defer rows.Close()
		found := false
		fmt.Println("COLUMN\tTYPE\tNULLABLE\tDEFAULT")
		for rows.Next() {
			var name, dataType, nullable, defaultValue string
			if err := rows.Scan(&name, &dataType, &nullable, &defaultValue); err == nil {
				fmt.Printf("%s\t%s\t%s\t%s\n", name, dataType, nullable, defaultValue)
				found = true
			}
		}
		if err := rows.Err(); err != nil {
			fmt.Printf("gagal membaca struktur tabel: %v\n", err)
		} else if !found {
			fmt.Printf("Tabel public.%s tidak ditemukan atau tidak memiliki kolom.\n", parts[1])
		}
	case "/sql":
		request := strings.TrimSpace(strings.TrimPrefix(input, "/sql"))
		if request == "" {
			fmt.Println("penggunaan: /sql <permintaan dalam bahasa natural>")
			return false
		}
		a.generateSQL(request)
	case "/use":
		if len(parts) != 2 {
			fmt.Println("penggunaan: /use <session-id>")
			return false
		}
		h, err := loadMessages(a.ctx, a.db, parts[1])
		if err != nil {
			fmt.Printf("gagal memuat sesi: %v\n", err)
			return false
		}
		a.session, a.history = parts[1], h
		fmt.Printf("Beralih ke sesi %s (%d pesan)\n", a.session, len(a.history))
	case "/history":
		for _, m := range a.history {
			fmt.Printf("[%s] %s\n", m.Role, m.Content)
		}
	default:
		fmt.Println("Perintah tidak dikenal. Gunakan /new, /sessions, /tables, /schema <table>, /sql <permintaan>, /use <id>, /history, atau /exit.")
	}
	return false
}

func (a *app) send(input string) {
	if err := saveMessage(a.ctx, a.db, a.session, "user", input); err != nil {
		fmt.Printf("gagal menyimpan pesan: %v\n", err)
		return
	}
	history := make([]*genai.Content, 0, len(a.history))
	for _, m := range a.history {
		history = append(history, &genai.Content{Role: roleForGemini(m.Role), Parts: []*genai.Part{{Text: m.Content}}})
	}
	chat, err := a.gemini.Chats.Create(a.ctx, a.model, &genai.GenerateContentConfig{Tools: neonTools()}, history)
	if err != nil {
		fmt.Printf("gagal membuat chat: %v\n", err)
		return
	}
	response, err := chat.SendMessage(a.ctx, genai.Part{Text: input})
	if err != nil {
		fmt.Printf("gagal memanggil Gemini: %v\n", err)
		return
	}

	for round := 0; round < 3; round++ {
		calls := functionCalls(response)
		if len(calls) == 0 {
			break
		}
		var toolParts []genai.Part
		for _, call := range calls {
			fmt.Printf("[tool: %s]\n", call.Name)
			result := a.executeTool(call)
			toolParts = append(toolParts, genai.Part{FunctionResponse: &genai.FunctionResponse{
				ID:       call.ID,
				Name:     call.Name,
				Response: result,
			}})
		}
		response, err = chat.SendMessage(a.ctx, toolParts...)
		if err != nil {
			fmt.Printf("gagal mengirim hasil tool ke Gemini: %v\n", err)
			return
		}
	}

	text := strings.TrimSpace(response.Text())
	if text == "" {
		fmt.Println("Gemini tidak mengembalikan teks.")
		return
	}
	fmt.Printf("\n%s\n", text)
	if err := saveMessage(a.ctx, a.db, a.session, "model", text); err != nil {
		fmt.Printf("gagal menyimpan respons: %v\n", err)
		return
	}
	a.history = append(a.history, message{Role: "user", Content: input}, message{Role: "model", Content: text})
}

func (a *app) generateSQL(request string) {
	schema, err := a.databaseSchemaForSQL()
	if err != nil {
		fmt.Printf("gagal membaca schema Neon: %v\n", err)
		return
	}
	prompt := fmt.Sprintf(`Anda adalah generator SQL PostgreSQL untuk database Neon.
Buat satu query SQL read-only berdasarkan permintaan pengguna dan schema berikut.
Aturan:
- Output hanya SQL tanpa markdown, tanpa komentar, dan tanpa penjelasan.
- Query harus dimulai dengan SELECT atau WITH.
- Jangan gunakan INSERT, UPDATE, DELETE, DROP, ALTER, TRUNCATE, CREATE, GRANT, atau COPY.
- Gunakan hanya tabel dan kolom yang ada pada schema.
- Gunakan schema public jika nama tabel ambigu.
- Tambahkan LIMIT 100 jika permintaan tidak menyebutkan jumlah baris atau agregasi.

Schema:
%s

Permintaan pengguna:
%s`, schema, request)
	response, err := a.gemini.Models.GenerateContent(a.ctx, a.model, []*genai.Content{{Role: genai.RoleUser, Parts: []*genai.Part{{Text: prompt}}}}, nil)
	if err != nil {
		fmt.Printf("gagal membuat SQL dengan Gemini: %v\n", err)
		return
	}
	sql := cleanSQL(response.Text())
	if !isReadOnlySQL(sql) {
		fmt.Println("Gemini menghasilkan SQL yang tidak lolos validasi read-only:")
		fmt.Println(sql)
		return
	}
	fmt.Println("SQL hasil generate (belum dijalankan):")
	fmt.Println(sql)
	fmt.Println("Periksa SQL ini sebelum menjalankannya di database.")
}

func (a *app) databaseSchemaForSQL() (string, error) {
	rows, err := a.db.Query(a.ctx, `SELECT table_name, column_name, data_type FROM information_schema.columns WHERE table_schema = 'public' ORDER BY table_name, ordinal_position`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var builder strings.Builder
	currentTable := ""
	for rows.Next() {
		var table, column, dataType string
		if err := rows.Scan(&table, &column, &dataType); err != nil {
			return "", err
		}
		if table != currentTable {
			if currentTable != "" {
				builder.WriteString(")\n")
			}
			fmt.Fprintf(&builder, "public.%s (", table)
			currentTable = table
		} else {
			builder.WriteString(", ")
		}
		fmt.Fprintf(&builder, "%s %s", column, dataType)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if currentTable != "" {
		builder.WriteString(")")
	}
	return builder.String(), nil
}

func cleanSQL(sql string) string {
	sql = strings.TrimSpace(sql)
	sql = strings.TrimPrefix(sql, "```sql")
	sql = strings.TrimPrefix(sql, "```SQL")
	sql = strings.TrimSuffix(sql, "```")
	return strings.TrimSpace(strings.TrimSuffix(sql, ";"))
}

func isReadOnlySQL(sql string) bool {
	upper := strings.ToUpper(strings.TrimSpace(sql))
	if !(strings.HasPrefix(upper, "SELECT ") || strings.HasPrefix(upper, "SELECT\n") || strings.HasPrefix(upper, "WITH ") || strings.HasPrefix(upper, "WITH\n")) {
		return false
	}
	if strings.Contains(sql, ";") {
		return false
	}
	for _, keyword := range []string{"INSERT ", "UPDATE ", "DELETE ", "DROP ", "ALTER ", "TRUNCATE ", "CREATE ", "GRANT ", "COPY "} {
		if strings.Contains(upper, keyword) {
			return false
		}
	}
	return true
}

func neonTools() []*genai.Tool {
	return []*genai.Tool{{FunctionDeclarations: []*genai.FunctionDeclaration{
		{
			Name:        "list_tables",
			Description: "List user tables in the public schema of the connected Neon database. Read-only.",
		},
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
		{
			Name:        "get_table_rows",
			Description: "Read a limited sample of rows from one table in the public schema. Read-only. Never use this tool for secrets or unrestricted data export.",
			ParametersJsonSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"table_name": map[string]any{
						"type":        "string",
						"description": "The exact table name in the public schema.",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "Number of rows to return, from 1 to 50. Defaults to 10.",
					},
				},
				"required": []string{"table_name"},
			},
		},
		{
			Name:        "get_table_relationships",
			Description: "List foreign-key relationships between tables in the public schema and classify them as many-to-one, one-to-many, or one-to-one when the foreign key is unique. Read-only.",
			ParametersJsonSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"table_name": map[string]any{
						"type":        "string",
						"description": "Optional table name to filter relationships involving that table.",
					},
				},
			},
		},
	}}}
}

func functionCalls(response *genai.GenerateContentResponse) []*genai.FunctionCall {
	if response == nil || len(response.Candidates) == 0 || response.Candidates[0].Content == nil {
		return nil
	}
	var calls []*genai.FunctionCall
	for _, part := range response.Candidates[0].Content.Parts {
		if part != nil && part.FunctionCall != nil {
			calls = append(calls, part.FunctionCall)
		}
	}
	return calls
}

func (a *app) executeTool(call *genai.FunctionCall) map[string]any {
	switch call.Name {
	case "list_tables":
		return a.listTables()
	case "get_table_schema":
		tableName, ok := call.Args["table_name"].(string)
		if !ok || strings.TrimSpace(tableName) == "" {
			return map[string]any{"error": "table_name wajib berupa string yang tidak kosong"}
		}
		return a.tableSchema(strings.TrimSpace(tableName))
	case "get_table_rows":
		tableName, ok := call.Args["table_name"].(string)
		if !ok || strings.TrimSpace(tableName) == "" {
			return map[string]any{"error": "table_name wajib berupa string yang tidak kosong"}
		}
		limit := 10
		if rawLimit, ok := call.Args["limit"].(float64); ok {
			limit = int(rawLimit)
		}
		return a.tableRows(strings.TrimSpace(tableName), limit)
	case "get_table_relationships":
		tableName, _ := call.Args["table_name"].(string)
		return a.tableRelationships(strings.TrimSpace(tableName))
	default:
		return map[string]any{"error": "tool tidak diizinkan: " + call.Name}
	}
}

func (a *app) listTables() map[string]any {
	rows, err := a.db.Query(a.ctx, `SELECT table_schema, table_name FROM information_schema.tables WHERE table_type = 'BASE TABLE' AND table_schema NOT IN ('pg_catalog', 'information_schema') ORDER BY table_schema, table_name`)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	defer rows.Close()
	var tables []map[string]string
	for rows.Next() {
		var schema, table string
		if err := rows.Scan(&schema, &table); err != nil {
			return map[string]any{"error": err.Error()}
		}
		tables = append(tables, map[string]string{"schema": schema, "table": table})
	}
	if err := rows.Err(); err != nil {
		return map[string]any{"error": err.Error()}
	}
	return map[string]any{"tables": tables}
}

func (a *app) tableSchema(tableName string) map[string]any {
	rows, err := a.db.Query(a.ctx, `SELECT column_name, data_type, is_nullable, COALESCE(column_default, '') FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1 ORDER BY ordinal_position`, tableName)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	defer rows.Close()
	var columns []map[string]string
	for rows.Next() {
		var name, dataType, nullable, defaultValue string
		if err := rows.Scan(&name, &dataType, &nullable, &defaultValue); err != nil {
			return map[string]any{"error": err.Error()}
		}
		columns = append(columns, map[string]string{"name": name, "type": dataType, "nullable": nullable, "default": defaultValue})
	}
	if err := rows.Err(); err != nil {
		return map[string]any{"error": err.Error()}
	}
	if len(columns) == 0 {
		return map[string]any{"error": "tabel public." + tableName + " tidak ditemukan"}
	}
	return map[string]any{"table": "public." + tableName, "columns": columns}
}

func (a *app) tableRows(tableName string, limit int) map[string]any {
	if !validTableName(tableName) {
		return map[string]any{"error": "nama tabel tidak valid"}
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}

	var exists bool
	if err := a.db.QueryRow(a.ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = $1)`, tableName).Scan(&exists); err != nil {
		return map[string]any{"error": err.Error()}
	}
	if !exists {
		return map[string]any{"error": "tabel public." + tableName + " tidak ditemukan"}
	}

	query := `SELECT * FROM "public"."` + tableName + `" LIMIT $1`
	rows, err := a.db.Query(a.ctx, query, limit)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	defer rows.Close()

	fieldDescriptions := rows.FieldDescriptions()
	columns := make([]string, len(fieldDescriptions))
	for i, field := range fieldDescriptions {
		columns[i] = string(field.Name)
	}
	var data []map[string]any
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		row := make(map[string]any, len(columns))
		for i, column := range columns {
			row[column] = values[i]
		}
		data = append(data, row)
	}
	if err := rows.Err(); err != nil {
		return map[string]any{"error": err.Error()}
	}
	return map[string]any{"table": "public." + tableName, "columns": columns, "rows": data, "count": len(data), "limit": limit}
}

func validTableName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

func (a *app) tableRelationships(tableName string) map[string]any {
	rows, err := a.db.Query(a.ctx, `
		SELECT DISTINCT
			kcu.table_name AS child_table,
			kcu.column_name AS child_column,
			ccu.table_name AS parent_table,
			ccu.column_name AS parent_column,
			CASE WHEN EXISTS (
				SELECT 1
				FROM information_schema.table_constraints AS uc
				JOIN information_schema.key_column_usage AS ukcu
					ON uc.constraint_name = ukcu.constraint_name
					AND uc.table_schema = ukcu.table_schema
					AND uc.table_name = ukcu.table_name
				WHERE uc.constraint_type IN ('UNIQUE', 'PRIMARY KEY')
					AND uc.table_schema = 'public'
					AND ukcu.table_name = kcu.table_name
					AND ukcu.column_name = kcu.column_name
			) THEN 'one-to-one' ELSE 'many-to-one' END AS child_to_parent
		FROM information_schema.table_constraints AS tc
		JOIN information_schema.key_column_usage AS kcu
			ON tc.constraint_name = kcu.constraint_name
			AND tc.table_schema = kcu.table_schema
			AND tc.table_name = kcu.table_name
		JOIN information_schema.constraint_column_usage AS ccu
			ON ccu.constraint_name = tc.constraint_name
			AND ccu.table_schema = tc.table_schema
		WHERE tc.constraint_type = 'FOREIGN KEY'
			AND tc.table_schema = 'public'
			AND ($1 = '' OR kcu.table_name = $1 OR ccu.table_name = $1)
		ORDER BY kcu.table_name, kcu.column_name`, tableName)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	defer rows.Close()

	var relationships []map[string]string
	for rows.Next() {
		var childTable, childColumn, parentTable, parentColumn, childToParent string
		if err := rows.Scan(&childTable, &childColumn, &parentTable, &parentColumn, &childToParent); err != nil {
			return map[string]any{"error": err.Error()}
		}
		parentToChild := "one-to-many"
		if childToParent == "one-to-one" {
			parentToChild = "one-to-one"
		}
		relationships = append(relationships, map[string]string{
			"child_table":     "public." + childTable,
			"child_column":    childColumn,
			"parent_table":    "public." + parentTable,
			"parent_column":   parentColumn,
			"child_to_parent": childToParent,
			"parent_to_child": parentToChild,
		})
	}
	if err := rows.Err(); err != nil {
		return map[string]any{"error": err.Error()}
	}
	return map[string]any{"relationships": relationships, "count": len(relationships)}
}

func roleForGemini(role string) string {
	if role == "model" {
		return genai.RoleModel
	}
	return genai.RoleUser
}

func migrate(ctx context.Context, db *pgxpool.Pool) error {
	_, err := db.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS pgcrypto; CREATE TABLE IF NOT EXISTS chat_sessions (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), model TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now()); CREATE TABLE IF NOT EXISTS chat_messages (id BIGSERIAL PRIMARY KEY, session_id UUID NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE, role TEXT NOT NULL CHECK (role IN ('user','model')), content TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now()); CREATE INDEX IF NOT EXISTS chat_messages_session_idx ON chat_messages(session_id, created_at);`)
	return err
}

func createSession(ctx context.Context, db *pgxpool.Pool, model string) (string, error) {
	var id string
	err := db.QueryRow(ctx, `INSERT INTO chat_sessions (model) VALUES ($1) RETURNING id`, model).Scan(&id)
	return id, err
}

func loadMessages(ctx context.Context, db *pgxpool.Pool, sessionID string) ([]message, error) {
	rows, err := db.Query(ctx, `SELECT role, content FROM chat_messages WHERE session_id = $1 ORDER BY created_at, id`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []message
	for rows.Next() {
		var m message
		if err := rows.Scan(&m.Role, &m.Content); err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

func saveMessage(ctx context.Context, db *pgxpool.Pool, sessionID, role, content string) error {
	_, err := db.Exec(ctx, `INSERT INTO chat_messages (session_id, role, content) VALUES ($1, $2, $3)`, sessionID, role, content)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}
