package handlers

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"tracker/internal/models"
	"tracker/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

const sessionCookieName = "expense_session"
const sessionDuration = 7 * 24 * time.Hour

type contextKey string

const userIDContextKey contextKey = "userID"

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

type authPageData struct {
	Error string
	Email string
}

type statsPageData struct {
	Year     string
	DateFrom string
	DateTo   string
}

func NewHandler(repo *repository.ExpenseRepository) *Handler {
	return &Handler{
		repo: repo,
		tmpl: template.Must(template.ParseGlob("web/templates/*.html")),
	}
}

func (h *Handler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || cookie.Value == "" {
			h.clearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		userID, err := h.repo.GetSessionUserID(cookie.Value, time.Now().Unix())
		if errors.Is(err, sql.ErrNoRows) {
			_ = h.repo.DeleteSession(cookie.Value)
			h.clearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if err != nil {
			log.Printf("Ошибка проверки сессии: %v", err)
			http.Error(w, "Не удалось проверить авторизацию", http.StatusInternalServerError)
			return
		}

		ctx := context.WithValue(r.Context(), userIDContextKey, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.renderAuthPage(w, "register", authPageData{})
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			h.renderAuthPage(w, "register", authPageData{Error: "Не удалось прочитать форму"})
			return
		}

		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		password := r.FormValue("password")
		confirmPassword := r.FormValue("confirm_password")

		parsedEmail, err := mail.ParseAddress(email)
		if err != nil || parsedEmail.Address != email {
			h.renderAuthPage(w, "register", authPageData{Error: "Укажите корректный email", Email: email})
			return
		}
		if len(password) < 8 || len(password) > 72 {
			h.renderAuthPage(w, "register", authPageData{Error: "Пароль должен содержать от 8 до 72 байт", Email: email})
			return
		}
		if password != confirmPassword {
			h.renderAuthPage(w, "register", authPageData{Error: "Пароли не совпадают", Email: email})
			return
		}

		passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			log.Printf("Ошибка хэширования пароля: %v", err)
			http.Error(w, "Не удалось обработать пароль", http.StatusInternalServerError)
			return
		}

		userID, err := h.repo.CreateUser(email, string(passwordHash))
		if err != nil {
			log.Printf("Ошибка создания пользователя: %v", err)
			h.renderAuthPage(w, "register", authPageData{Error: "Не удалось создать аккаунт. Возможно, этот email уже зарегистрирован", Email: email})
			return
		}

		if err := h.createSession(w, r, userID); err != nil {
			log.Printf("Ошибка создания сессии: %v", err)
			http.Error(w, "Аккаунт создан, но не удалось выполнить вход", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.renderAuthPage(w, "login", authPageData{})
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			h.renderAuthPage(w, "login", authPageData{Error: "Не удалось прочитать форму"})
			return
		}

		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		password := r.FormValue("password")
		user, err := h.repo.GetUserByEmail(email)
		if err != nil || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
			h.renderAuthPage(w, "login", authPageData{Error: "Неверный email или пароль", Email: email})
			return
		}

		if err := h.createSession(w, r, user.ID); err != nil {
			log.Printf("Ошибка создания сессии: %v", err)
			http.Error(w, "Не удалось выполнить вход", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		return
	}

	if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
		if err := h.repo.DeleteSession(cookie.Value); err != nil {
			log.Printf("Ошибка удаления сессии: %v", err)
		}
	}
	h.clearSessionCookie(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *Handler) createSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	randomBytes := make([]byte, 32)
	if _, err := rand.Read(randomBytes); err != nil {
		return err
	}

	sessionID := hex.EncodeToString(randomBytes)
	expiresAt := time.Now().Add(sessionDuration)
	if err := h.repo.CreateSession(sessionID, userID, expiresAt.Unix()); err != nil {
		return err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionID,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(sessionDuration.Seconds()),
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) renderAuthPage(w http.ResponseWriter, templateName string, data authPageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.tmpl.ExecuteTemplate(w, templateName, data); err != nil {
		log.Printf("Ошибка отображения страницы авторизации: %v", err)
	}
}

func currentUserID(ctx context.Context) int64 {
	userID, _ := ctx.Value(userIDContextKey).(int64)
	return userID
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

	expenses, err := h.repo.GetAll(currentUserID(r.Context()), filter)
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
		log.Printf("Ошибка отображения списка трат: %v", err)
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

	expense := &models.Expense{
		Amount:      amount,
		Description: strings.TrimSpace(r.FormValue("description")),
		Date:        date,
		CategoryID:  categoryID,
	}
	if expense.Description == "" {
		http.Error(w, "Укажите описание траты", http.StatusBadRequest)
		return
	}

	if err := h.repo.Create(currentUserID(r.Context()), expense); err != nil {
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

	userID := currentUserID(r.Context())
	expense, err := h.repo.GetByID(id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Трата не найдена", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("Ошибка получения расхода: %v", err)
		http.Error(w, "Не удалось загрузить расход", http.StatusInternalServerError)
		return
	}

	categories, err := h.repo.GetCategories()
	if err != nil {
		log.Printf("Ошибка получения категорий: %v", err)
		http.Error(w, "Не удалось загрузить категории", http.StatusInternalServerError)
		return
	}

	data := editExpenseData{Expense: expense, Categories: categories}
	if err := h.tmpl.ExecuteTemplate(w, "edit", data); err != nil {
		log.Printf("Ошибка отображения формы редактирования: %v", err)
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

	expense := &models.Expense{
		ID:          id,
		Amount:      amount,
		Description: strings.TrimSpace(r.FormValue("description")),
		Date:        date,
		CategoryID:  categoryID,
	}
	if expense.Description == "" {
		http.Error(w, "Укажите описание траты", http.StatusBadRequest)
		return
	}

	if err := h.repo.Update(currentUserID(r.Context()), expense); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Трата не найдена", http.StatusNotFound)
			return
		}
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

	if err := h.repo.Delete(id, currentUserID(r.Context())); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Трата не найдена", http.StatusNotFound)
			return
		}
		log.Printf("Ошибка удаления расхода: %v", err)
		http.Error(w, "Не удалось удалить расход", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) StatsPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		return
	}

	query := r.URL.Query()
	dateFrom := query.Get("from")
	dateTo := query.Get("to")
	if dateFrom != "" {
		if _, err := time.Parse("2006-01-02", dateFrom); err != nil {
			http.Error(w, "Некорректная дата начала периода", http.StatusBadRequest)
			return
		}
	}
	if dateTo != "" {
		if _, err := time.Parse("2006-01-02", dateTo); err != nil {
			http.Error(w, "Некорректная дата окончания периода", http.StatusBadRequest)
			return
		}
	}
	if dateFrom != "" && dateTo != "" && dateFrom > dateTo {
		http.Error(w, "Дата начала периода не может быть позже даты окончания", http.StatusBadRequest)
		return
	}

	year := query.Get("year")
	if year == "" {
		year = strconv.Itoa(time.Now().Year())
	}
	yearNumber, err := strconv.Atoi(year)
	if err != nil || yearNumber < 1 || yearNumber > 9999 {
		http.Error(w, "Некорректный год", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.tmpl.ExecuteTemplate(w, "stats", statsPageData{Year: year, DateFrom: dateFrom, DateTo: dateTo}); err != nil {
		log.Printf("Ошибка отображения статистики: %v", err)
	}
}

func (h *Handler) StatsByCategory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
		return
	}

	query := r.URL.Query()
	dateFrom := query.Get("from")
	dateTo := query.Get("to")
	if dateFrom != "" {
		if _, err := time.Parse("2006-01-02", dateFrom); err != nil {
			writeJSONError(w, http.StatusBadRequest, "Некорректная дата начала периода")
			return
		}
	}
	if dateTo != "" {
		if _, err := time.Parse("2006-01-02", dateTo); err != nil {
			writeJSONError(w, http.StatusBadRequest, "Некорректная дата окончания периода")
			return
		}
	}
	if dateFrom != "" && dateTo != "" && dateFrom > dateTo {
		writeJSONError(w, http.StatusBadRequest, "Дата начала периода не может быть позже даты окончания")
		return
	}

	stats, err := h.repo.GetStatsByCategory(currentUserID(r.Context()), dateFrom, dateTo)
	if err != nil {
		log.Printf("Ошибка получения статистики по категориям: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Не удалось получить статистику")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *Handler) StatsByMonth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "Метод не разрешён")
		return
	}

	year := r.URL.Query().Get("year")
	if year == "" {
		year = strconv.Itoa(time.Now().Year())
	}
	yearNumber, err := strconv.Atoi(year)
	if err != nil || yearNumber < 1 || yearNumber > 9999 {
		writeJSONError(w, http.StatusBadRequest, "Некорректный год")
		return
	}

	stats, err := h.repo.GetStatsByMonth(currentUserID(r.Context()), year)
	if err != nil {
		log.Printf("Ошибка получения статистики по месяцам: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Не удалось получить статистику")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("Ошибка формирования JSON: %v", err)
	}
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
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
