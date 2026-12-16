package models

import "time"

type Expense struct {
	ID           int
	Amount       float64
	Description  string
	Date         time.Time
	CategoryID   int
	CategoryName string
	UserID       int64
}

type Category struct {
	ID   int
	Name string
}

type ExpenseFilter struct {
	CategoryID int
	DateFrom   string
	DateTo     string
}

type User struct {
	ID           int64
	Email        string
	PasswordHash string
}

type CategoryStat struct {
	Category string  `json:"category"`
	Total    float64 `json:"total"`
}

type MonthStat struct {
	Month string  `json:"month"`
	Total float64 `json:"total"`
}
