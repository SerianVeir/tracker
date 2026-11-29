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

func (r *ExpenseRepository) Create(e *models.Expense) error {
	_, err := r.db.Exec(
		"INSERT INTO expenses (amount, description, date, category_id) VALUES (?, ?, ?, ?)",
		e.Amount, e.Description, e.Date.Format("2006-01-02"), e.CategoryID,
	)
	return err
}

func (r *ExpenseRepository) GetAll(filter models.ExpenseFilter) ([]models.Expense, error) {
	query := `
		SELECT e.id, e.amount, e.description, e.date, e.category_id, c.name
		FROM expenses e
		JOIN categories c ON c.id = e.category_id
		WHERE 1 = 1`
	args := make([]any, 0, 3)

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
		var e models.Expense
		var dateValue any
		if err := rows.Scan(
			&e.ID,
			&e.Amount,
			&e.Description,
			&dateValue,
			&e.CategoryID,
			&e.CategoryName,
		); err != nil {
			return nil, err
		}
		e.Date, err = parseDate(dateValue)
		if err != nil {
			return nil, err
		}
		expenses = append(expenses, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return expenses, nil
}

func (r *ExpenseRepository) GetByID(id int) (*models.Expense, error) {
	var e models.Expense
	var dateValue any

	err := r.db.QueryRow(`
		SELECT e.id, e.amount, e.description, e.date, e.category_id, c.name
		FROM expenses e
		JOIN categories c ON c.id = e.category_id
		WHERE e.id = ?`, id,
	).Scan(
		&e.ID,
		&e.Amount,
		&e.Description,
		&dateValue,
		&e.CategoryID,
		&e.CategoryName,
	)
	if err != nil {
		return nil, err
	}

	e.Date, err = parseDate(dateValue)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *ExpenseRepository) Update(e *models.Expense) error {
	_, err := r.db.Exec(
		"UPDATE expenses SET amount = ?, description = ?, date = ?, category_id = ? WHERE id = ?",
		e.Amount, e.Description, e.Date.Format("2006-01-02"), e.CategoryID, e.ID,
	)
	return err
}

func (r *ExpenseRepository) Delete(id int) error {
	_, err := r.db.Exec("DELETE FROM expenses WHERE id = ?", id)
	return err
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
