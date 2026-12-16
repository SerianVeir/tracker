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
