package handlers

import (
	"testing"

	"tracker/internal/models"
)

func TestValidateExpenseValues(t *testing.T) {
	categories := []models.Category{{ID: 1, Name: "Еда"}}
	valid := expenseFormValues{
		Amount:      "125.50",
		Description: "Обед",
		Date:        "2026-12-10",
		CategoryID:  1,
	}

	cases := []struct {
		name   string
		values expenseFormValues
		valid  bool
	}{
		{name: "valid expense", values: valid, valid: true},
		{name: "negative amount", values: expenseFormValues{Amount: "-1", Description: "Обед", Date: "2026-12-10", CategoryID: 1}},
		{name: "zero amount", values: expenseFormValues{Amount: "0", Description: "Обед", Date: "2026-12-10", CategoryID: 1}},
		{name: "not a number", values: expenseFormValues{Amount: "abc", Description: "Обед", Date: "2026-12-10", CategoryID: 1}},
		{name: "empty description", values: expenseFormValues{Amount: "10", Description: " ", Date: "2026-12-10", CategoryID: 1}},
		{name: "invalid date", values: expenseFormValues{Amount: "10", Description: "Обед", Date: "2026-02-30", CategoryID: 1}},
		{name: "unknown category", values: expenseFormValues{Amount: "10", Description: "Обед", Date: "2026-12-10", CategoryID: 2}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, message := validateExpenseValues(testCase.values, categories)
			if testCase.valid && message != "" {
				t.Fatalf("неожиданная ошибка: %s", message)
			}
			if !testCase.valid && message == "" {
				t.Fatal("ожидалась ошибка валидации")
			}
		})
	}
}
