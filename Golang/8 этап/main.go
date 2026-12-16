package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"

	"tracker/internal/config"
	"tracker/internal/handlers"
	"tracker/internal/repository"

	_ "modernc.org/sqlite"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	db, err := sql.Open("sqlite", cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.Ping(); err != nil {
		log.Fatalf("Не удалось подключиться к базе данных: %v", err)
	}

	if err := migrate(db); err != nil {
		log.Fatalf("Не удалось подготовить базу данных: %v", err)
	}

	repo := repository.NewExpenseRepository(db)
	h := handlers.NewHandler(repo, cfg.SessionSecret)

	mux := http.NewServeMux()
	mux.HandleFunc("/register", h.Register)
	mux.HandleFunc("/login", h.Login)
	mux.HandleFunc("/logout", h.Logout)
	mux.Handle("/export/csv", h.RequireAuth(http.HandlerFunc(h.ExportCSV)))
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			h.NotFound(w, r)
			return
		}
		h.RequireAuth(http.HandlerFunc(h.ListExpenses)).ServeHTTP(w, r)
	})
	mux.Handle("/expenses", h.RequireAuth(http.HandlerFunc(h.CreateExpense)))
	mux.Handle("/edit", h.RequireAuth(http.HandlerFunc(h.EditExpense)))
	mux.Handle("/update", h.RequireAuth(http.HandlerFunc(h.UpdateExpense)))
	mux.Handle("/delete", h.RequireAuth(http.HandlerFunc(h.DeleteExpense)))
	mux.Handle("/stats", h.RequireAuth(http.HandlerFunc(h.StatsPage)))
	mux.Handle("/api/stats/by-category", h.RequireAuth(http.HandlerFunc(h.StatsByCategory)))
	mux.Handle("/api/stats/by-month", h.RequireAuth(http.HandlerFunc(h.StatsByMonth)))
	mux.Handle("/debug/panic", h.RequireAuth(http.HandlerFunc(h.PanicTest)))
	mux.HandleFunc("/about", h.AboutHandler)
	mux.HandleFunc("/ping", h.PingHandler)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           h.LoggingMiddleware(h.RecoveryMiddleware(mux)),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("Сервер запущен на http://localhost:%s", cfg.Port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func migrate(db *sql.DB) error {
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return err
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	statements := []string{
		`CREATE TABLE IF NOT EXISTS categories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE
		)`,
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			email TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			session_id TEXT PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			expires_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS expenses (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			amount REAL NOT NULL,
			description TEXT NOT NULL,
			date DATE NOT NULL,
			category_id INTEGER REFERENCES categories(id),
			user_id INTEGER REFERENCES users(id)
		)`,
	}

	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}

	defaultCategories := []string{"Еда", "Транспорт", "Жильё", "Развлечения", "Покупки", "Здоровье", "Прочее"}
	for _, name := range defaultCategories {
		if _, err := tx.Exec("INSERT OR IGNORE INTO categories (name) VALUES (?)", name); err != nil {
			return err
		}
	}

	hasCategoryID, err := hasColumn(tx, "expenses", "category_id")
	if err != nil {
		return err
	}
	if !hasCategoryID {
		if _, err := tx.Exec("ALTER TABLE expenses ADD COLUMN category_id INTEGER REFERENCES categories(id)"); err != nil {
			return err
		}
	}

	hasUserID, err := hasColumn(tx, "expenses", "user_id")
	if err != nil {
		return err
	}
	if !hasUserID {
		if _, err := tx.Exec("ALTER TABLE expenses ADD COLUMN user_id INTEGER REFERENCES users(id)"); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`
		UPDATE expenses
		SET category_id = (SELECT id FROM categories WHERE name = 'Прочее')
		WHERE category_id IS NULL
		   OR NOT EXISTS (SELECT 1 FROM categories WHERE categories.id = expenses.category_id)
	`); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		UPDATE expenses
		SET user_id = NULL
		WHERE user_id IS NOT NULL
		  AND NOT EXISTS (SELECT 1 FROM users WHERE users.id = expenses.user_id)
	`); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE expenses SET date = substr(CAST(date AS TEXT), 1, 10) WHERE length(CAST(date AS TEXT)) > 10"); err != nil {
		return err
	}
	if _, err := tx.Exec("CREATE INDEX IF NOT EXISTS idx_expenses_user_date ON expenses(user_id, date)"); err != nil {
		return err
	}
	if _, err := tx.Exec("CREATE INDEX IF NOT EXISTS idx_expenses_user_category_date ON expenses(user_id, category_id, date)"); err != nil {
		return err
	}
	if _, err := tx.Exec("CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at)"); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM sessions WHERE expires_at <= ?", time.Now().Unix()); err != nil {
		return err
	}

	return tx.Commit()
}

func hasColumn(tx *sql.Tx, tableName, columnName string) (bool, error) {
	rows, err := tx.Query("PRAGMA table_info(" + tableName + ")")
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name string
		var columnType string
		var notNull int
		var defaultValue sql.NullString
		var primaryKey int
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, err
		}
		if name == columnName {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return false, nil
}
