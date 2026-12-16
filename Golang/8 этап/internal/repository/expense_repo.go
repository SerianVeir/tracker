package repository

import (
	"database/sql"
	"fmt"
	"time"

	"tracker/internal/models"
)

type ExpenseRepository struct {
	db *sql.DB
}

func NewExpenseRepository(db *sql.DB) *ExpenseRepository {
	return &ExpenseRepository{db: db}
}

func (r *ExpenseRepository) GetCategories() ([]models.Category, error) {
	rows, err := r.db.Query("SELECT id, name FROM categories ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	categories := make([]models.Category, 0)
	for rows.Next() {
		var category models.Category
		if err := rows.Scan(&category.ID, &category.Name); err != nil {
			return nil, err
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return categories, nil
}

func (r *ExpenseRepository) Create(userID int64, expense *models.Expense) error {
	_, err := r.db.Exec(
		"INSERT INTO expenses (amount, description, date, category_id, user_id) VALUES (?, ?, ?, ?, ?)",
		expense.Amount,
		expense.Description,
		expense.Date.Format("2006-01-02"),
		expense.CategoryID,
		userID,
	)
	return err
}

func (r *ExpenseRepository) GetAll(userID int64, filter models.ExpenseFilter) ([]models.Expense, error) {
	query := `
		SELECT e.id, e.amount, e.description, e.date, e.category_id, c.name
		FROM expenses e
		JOIN categories c ON c.id = e.category_id
		WHERE e.user_id = ?`
	args := []any{userID}

	if filter.CategoryID > 0 {
		query += " AND e.category_id = ?"
		args = append(args, filter.CategoryID)
	}
	if filter.DateFrom != "" {
		query += " AND date(e.date) >= date(?)"
		args = append(args, filter.DateFrom)
	}
	if filter.DateTo != "" {
		query += " AND date(e.date) <= date(?)"
		args = append(args, filter.DateTo)
	}
	query += " ORDER BY date(e.date) DESC, e.id DESC"

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	expenses := make([]models.Expense, 0)
	for rows.Next() {
		var expense models.Expense
		var dateValue any
		if err := rows.Scan(
			&expense.ID,
			&expense.Amount,
			&expense.Description,
			&dateValue,
			&expense.CategoryID,
			&expense.CategoryName,
		); err != nil {
			return nil, err
		}
		expense.Date, err = parseDate(dateValue)
		if err != nil {
			return nil, err
		}
		expenses = append(expenses, expense)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return expenses, nil
}

func (r *ExpenseRepository) GetByID(id int, userID int64) (*models.Expense, error) {
	var expense models.Expense
	var dateValue any

	err := r.db.QueryRow(`
		SELECT e.id, e.amount, e.description, e.date, e.category_id, c.name
		FROM expenses e
		JOIN categories c ON c.id = e.category_id
		WHERE e.id = ? AND e.user_id = ?`, id, userID,
	).Scan(
		&expense.ID,
		&expense.Amount,
		&expense.Description,
		&dateValue,
		&expense.CategoryID,
		&expense.CategoryName,
	)
	if err != nil {
		return nil, err
	}

	expense.Date, err = parseDate(dateValue)
	if err != nil {
		return nil, err
	}
	return &expense, nil
}

func (r *ExpenseRepository) Update(userID int64, expense *models.Expense) error {
	result, err := r.db.Exec(
		"UPDATE expenses SET amount = ?, description = ?, date = ?, category_id = ? WHERE id = ? AND user_id = ?",
		expense.Amount,
		expense.Description,
		expense.Date.Format("2006-01-02"),
		expense.CategoryID,
		expense.ID,
		userID,
	)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *ExpenseRepository) Delete(id int, userID int64) error {
	result, err := r.db.Exec("DELETE FROM expenses WHERE id = ? AND user_id = ?", id, userID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *ExpenseRepository) CreateUser(email, passwordHash string) (int64, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	result, err := tx.Exec("INSERT INTO users (email, password_hash) VALUES (?, ?)", email, passwordHash)
	if err != nil {
		return 0, err
	}
	userID, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return userID, nil
}

func (r *ExpenseRepository) GetUserByEmail(email string) (*models.User, error) {
	var user models.User
	err := r.db.QueryRow(
		"SELECT id, email, password_hash FROM users WHERE email = ?",
		email,
	).Scan(&user.ID, &user.Email, &user.PasswordHash)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *ExpenseRepository) CreateSession(sessionID string, userID int64, expiresAt int64) error {
	_, err := r.db.Exec(
		"INSERT INTO sessions (session_id, user_id, expires_at) VALUES (?, ?, ?)",
		sessionID,
		userID,
		expiresAt,
	)
	return err
}

func (r *ExpenseRepository) GetSessionUserID(sessionID string, now int64) (int64, error) {
	var userID int64
	err := r.db.QueryRow(
		"SELECT user_id FROM sessions WHERE session_id = ? AND expires_at > ?",
		sessionID,
		now,
	).Scan(&userID)
	return userID, err
}

func (r *ExpenseRepository) DeleteSession(sessionID string) error {
	_, err := r.db.Exec("DELETE FROM sessions WHERE session_id = ?", sessionID)
	return err
}

func (r *ExpenseRepository) GetStatsByCategory(userID int64, dateFrom, dateTo string) ([]models.CategoryStat, error) {
	query := `
		SELECT c.name, SUM(e.amount)
		FROM expenses e
		JOIN categories c ON c.id = e.category_id
		WHERE e.user_id = ?`
	args := []any{userID}

	if dateFrom != "" {
		query += " AND date(e.date) >= date(?)"
		args = append(args, dateFrom)
	}
	if dateTo != "" {
		query += " AND date(e.date) <= date(?)"
		args = append(args, dateTo)
	}
	query += " GROUP BY c.id, c.name ORDER BY SUM(e.amount) DESC, c.name"

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stats := make([]models.CategoryStat, 0)
	for rows.Next() {
		var stat models.CategoryStat
		if err := rows.Scan(&stat.Category, &stat.Total); err != nil {
			return nil, err
		}
		stats = append(stats, stat)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return stats, nil
}

func (r *ExpenseRepository) GetStatsByMonth(userID int64, year string) ([]models.MonthStat, error) {
	rows, err := r.db.Query(`
		SELECT strftime('%m', date(e.date)) AS month, SUM(e.amount)
		FROM expenses e
		WHERE e.user_id = ? AND strftime('%Y', date(e.date)) = ?
		GROUP BY strftime('%m', date(e.date))
		ORDER BY month`, userID, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	monthlyTotals := make(map[string]float64, 12)
	for rows.Next() {
		var month string
		var total float64
		if err := rows.Scan(&month, &total); err != nil {
			return nil, err
		}
		monthlyTotals[month] = total
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	stats := make([]models.MonthStat, 0, 12)
	for month := 1; month <= 12; month++ {
		monthKey := fmt.Sprintf("%02d", month)
		stats = append(stats, models.MonthStat{Month: monthKey, Total: monthlyTotals[monthKey]})
	}
	return stats, nil
}

func parseDate(value any) (time.Time, error) {
	if date, ok := value.(time.Time); ok {
		return date, nil
	}

	var dateText string
	switch date := value.(type) {
	case string:
		dateText = date
	case []byte:
		dateText = string(date)
	default:
		return time.Time{}, fmt.Errorf("неподдерживаемый формат даты: %T", value)
	}

	layouts := []string{
		"2006-01-02",
		"2006-01-02 15:04:05 -0700 MST",
		"2006-01-02 15:04:05.999999999 -0700 MST",
		"2006-01-02 15:04:05",
		time.RFC3339Nano,
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, dateText)
		if err == nil {
			return parsed, nil
		}
	}

	if len(dateText) >= 10 {
		parsed, err := time.Parse("2006-01-02", dateText[:10])
		if err == nil {
			return parsed, nil
		}
	}

	return time.Time{}, fmt.Errorf("не удалось разобрать дату %q", dateText)
}
