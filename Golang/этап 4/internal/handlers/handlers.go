package handlers

import (
	"database/sql"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"time"

	"tracker/internal/models"
	"tracker/internal/repository"
)

type Handler struct {
	repo *repository.ExpenseRepository
	tmpl *template.Template
}

type expenseListData struct {
	Expenses           []models.Expense
	Categories         []models.Category
	SelectedCategoryID int
	DateFrom           string
	DateTo             string
}

type editExpenseData struct {
	Expense    *models.Expense
	Categories []models.Category
}

func NewHandler(repo *repository.ExpenseRepository) *Handler {
	return &Handler{
		repo: repo,
		tmpl: template.Must(template.ParseGlob("web/templates/*.html")),
	}
}

func (h *Handler) ListExpenses(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		return
	}

	query := r.URL.Query()
	filter := models.ExpenseFilter{
		DateFrom: query.Get("from"),
		DateTo:   query.Get("to"),
	}

	if categoryValue := query.Get("category"); categoryValue != "" {
		categoryID, err := strconv.Atoi(categoryValue)
		if err != nil || categoryID < 1 {
			http.Error(w, "Некорректный идентификатор категории", http.StatusBadRequest)
			return
		}
		filter.CategoryID = categoryID
	}

	if filter.DateFrom != "" {
		if _, err := time.Parse("2006-01-02", filter.DateFrom); err != nil {
			http.Error(w, "Некорректная дата начала периода", http.StatusBadRequest)
			return
		}
	}
	if filter.DateTo != "" {
		if _, err := time.Parse("2006-01-02", filter.DateTo); err != nil {
			http.Error(w, "Некорректная дата окончания периода", http.StatusBadRequest)
			return
		}
	}
	if filter.DateFrom != "" && filter.DateTo != "" && filter.DateFrom > filter.DateTo {
		http.Error(w, "Дата начала периода не может быть позже даты окончания", http.StatusBadRequest)
		return
	}

	categories, err := h.repo.GetCategories()
	if err != nil {
		log.Printf("Ошибка получения категорий: %v", err)
		http.Error(w, "Не удалось загрузить категории", http.StatusInternalServerError)
		return
	}

	expenses, err := h.repo.GetAll(filter)
	if err != nil {
		log.Printf("Ошибка получения расходов: %v", err)
		http.Error(w, "Не удалось загрузить расходы", http.StatusInternalServerError)
		return
	}

	data := expenseListData{
		Expenses:           expenses,
		Categories:         categories,
		SelectedCategoryID: filter.CategoryID,
		DateFrom:           filter.DateFrom,
		DateTo:             filter.DateTo,
	}
	if err := h.tmpl.ExecuteTemplate(w, "layout", data); err != nil {
		log.Printf("ошибка отображения списка трат: %v", err)
	}
}

func (h *Handler) CreateExpense(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать форму", http.StatusBadRequest)
		return
	}

	amount, err := strconv.ParseFloat(r.FormValue("amount"), 64)
	if err != nil || amount <= 0 {
		http.Error(w, "Сумма должна быть положительным числом", http.StatusBadRequest)
		return
	}
	categoryID, err := strconv.Atoi(r.FormValue("category_id"))
	if err != nil || categoryID < 1 {
		http.Error(w, "Выберите категорию", http.StatusBadRequest)
		return
	}
	date, err := time.Parse("2006-01-02", r.FormValue("date"))
	if err != nil {
		http.Error(w, "Укажите корректную дату", http.StatusBadRequest)
		return
	}

	newExpense := &models.Expense{
		Amount:      amount,
		Description: r.FormValue("description"),
		Date:        date,
		CategoryID:  categoryID,
	}
	if newExpense.Description == "" {
		http.Error(w, "Укажите описание траты", http.StatusBadRequest)
		return
	}

	if err := h.repo.Create(newExpense); err != nil {
		log.Printf("Ошибка сохранения расхода: %v", err)
		http.Error(w, "Не удалось сохранить расход", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) EditExpense(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		return
	}

	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || id < 1 {
		http.Error(w, "Некорректный идентификатор траты", http.StatusBadRequest)
		return
	}
	expense, err := h.repo.GetByID(id)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Трата не найдена", http.StatusNotFound)
			return
		}
		log.Printf("Ошибка получения расхода: %v", err)
		http.Error(w, "Не удалось загрузить расход", http.StatusInternalServerError)
		return
	}
	categories, err := h.repo.GetCategories()
	if err != nil {
		log.Printf("Ошибка получения категорий для редактирования: %v", err)
		http.Error(w, "Не удалось загрузить категории", http.StatusInternalServerError)
		return
	}

	data := editExpenseData{
		Expense:    expense,
		Categories: categories,
	}
	if err := h.tmpl.ExecuteTemplate(w, "edit", data); err != nil {
		log.Printf("ошибка отображения формы редактирования: %v", err)
	}
}

func (h *Handler) UpdateExpense(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать форму", http.StatusBadRequest)
		return
	}

	id, err := strconv.Atoi(r.FormValue("id"))
	if err != nil || id < 1 {
		http.Error(w, "Некорректный идентификатор траты", http.StatusBadRequest)
		return
	}
	amount, err := strconv.ParseFloat(r.FormValue("amount"), 64)
	if err != nil || amount <= 0 {
		http.Error(w, "Сумма должна быть положительным числом", http.StatusBadRequest)
		return
	}
	categoryID, err := strconv.Atoi(r.FormValue("category_id"))
	if err != nil || categoryID < 1 {
		http.Error(w, "Выберите категорию", http.StatusBadRequest)
		return
	}
	date, err := time.Parse("2006-01-02", r.FormValue("date"))
	if err != nil {
		http.Error(w, "Укажите корректную дату", http.StatusBadRequest)
		return
	}

	updateExpense := &models.Expense{
		ID:          id,
		Amount:      amount,
		Description: r.FormValue("description"),
		Date:        date,
		CategoryID:  categoryID,
	}
	if updateExpense.Description == "" {
		http.Error(w, "Укажите описание траты", http.StatusBadRequest)
		return
	}

	if err := h.repo.Update(updateExpense); err != nil {
		log.Printf("Ошибка обновления расхода: %v", err)
		http.Error(w, "Не удалось обновить расход", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) DeleteExpense(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать форму", http.StatusBadRequest)
		return
	}

	id, err := strconv.Atoi(r.FormValue("id"))
	if err != nil || id < 1 {
		http.Error(w, "Некорректный идентификатор траты", http.StatusBadRequest)
		return
	}
	if err := h.repo.Delete(id); err != nil {
		log.Printf("Ошибка удаления расхода: %v", err)
		http.Error(w, "Не удалось удалить расход", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) AboutHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		return
	}
	w.Write([]byte("Это учебный проект по веб-разработке на Go"))
}

func (h *Handler) PingHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}
	w.Write([]byte("pong"))
}
