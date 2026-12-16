package handlers

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tracker/internal/models"
)

type expenseFormValues struct {
	Amount      string
	Description string
	Date        string
	CategoryID  int
}

func expenseValuesFromRequest(r *http.Request) expenseFormValues {
	categoryID, _ := strconv.Atoi(r.FormValue("category_id"))
	return expenseFormValues{
		Amount:      r.FormValue("amount"),
		Description: r.FormValue("description"),
		Date:        r.FormValue("date"),
		CategoryID:  categoryID,
	}
}

func validateExpenseValues(values expenseFormValues, categories []models.Category) (*models.Expense, string) {
	amount, err := strconv.ParseFloat(strings.TrimSpace(values.Amount), 64)
	if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 {
		return nil, "Сумма должна быть положительным числом"
	}

	description := strings.TrimSpace(values.Description)
	if description == "" {
		return nil, "Укажите описание траты"
	}
	if utf8.RuneCountInString(description) > 200 {
		return nil, "Описание не должно превышать 200 символов"
	}

	date, err := time.Parse("2006-01-02", values.Date)
	if err != nil || date.Format("2006-01-02") != values.Date {
		return nil, "Укажите корректную дату"
	}

	categoryExists := false
	for _, category := range categories {
		if category.ID == values.CategoryID {
			categoryExists = true
			break
		}
	}
	if !categoryExists {
		return nil, "Выберите существующую категорию"
	}

	return &models.Expense{
		Amount:      amount,
		Description: description,
		Date:        date,
		CategoryID:  values.CategoryID,
	}, ""
}
