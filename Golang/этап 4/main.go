package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"

	"tracker/internal/handlers"
	"tracker/internal/repository"

	_ "modernc.org/sqlite"
)

func main() {
	db, err := sql.Open("sqlite", "expenses.db")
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
	h := handlers.NewHandler(repo)

	mux := http.NewServeMux()
	mux.HandleFunc("/", h.ListExpenses)
	mux.HandleFunc("/expenses", h.CreateExpense)
	mux.HandleFunc("/edit", h.EditExpense)
	mux.HandleFunc("/update", h.UpdateExpense)
	mux.HandleFunc("/delete", h.DeleteExpense)
	mux.HandleFunc("/about", h.AboutHandler)
	mux.HandleFunc("/ping", h.PingHandler)

	server := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Println("Сервер запущен на http://localhost:8080")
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

	_, err = tx.Exec(`
		CREATE TABLE IF NOT EXISTS categories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE
		)
	`)
	if err != nil {
		return err
	}

	defaultCategories := []string{
		"Еда",
		"Транспорт",
		"Жильё",
		"Развлечения",
		"Покупки",
		"Здоровье",
		"Прочее",
	}
	for _, name := range defaultCategories {
		if _, err := tx.Exec("INSERT OR IGNORE INTO categories (name) VALUES (?)", name); err != nil {
			return err
		}
	}

	_, err = tx.Exec(`
		CREATE TABLE IF NOT EXISTS expenses (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			amount REAL NOT NULL,
			description TEXT NOT NULL,
			date DATE NOT NULL,
			category_id INTEGER NOT NULL REFERENCES categories(id)
		)
	`)
	if err != nil {
		return err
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

	_, err = tx.Exec(`
		UPDATE expenses
		SET category_id = (SELECT id FROM categories WHERE name = 'Прочее')
		WHERE category_id IS NULL
	`)
	if err != nil {
		return err
	}

	_, err = tx.Exec("UPDATE expenses SET date = substr(CAST(date AS TEXT), 1, 10) WHERE length(CAST(date AS TEXT)) > 10")
	if err != nil {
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
