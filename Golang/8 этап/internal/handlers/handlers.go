package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	repo          *repository.ExpenseRepository
	tmpl          *template.Template
	sessionSecret []byte
}

type expenseListData struct {
	Expenses           []models.Expense
	Categories         []models.Category
	SelectedCategoryID int
	DateFrom           string
	DateTo             string
	FormError          string
	FormAmount         string
	FormDescription    string
	FormDate           string
	FormCategoryID     int
}

type editExpenseData struct {
	Expense     *models.Expense
	Categories  []models.Category
	Error       string
	Amount      string
	Description string
	Date        string
	CategoryID  int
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

func NewHandler(repo *repository.ExpenseRepository, sessionSecret string) *Handler {
	return &Handler{
		repo:          repo,
		tmpl:          template.Must(template.ParseGlob("web/templates/*.html")),
		sessionSecret: []byte(sessionSecret),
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

		sessionID, valid := h.verifySessionCookie(cookie.Value)
		if !valid {
			h.clearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		userID, err := h.repo.GetSessionUserID(sessionID, time.Now().Unix())
		if errors.Is(err, sql.ErrNoRows) {
			_ = h.repo.DeleteSession(sessionID)
			h.clearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if err != nil {
			log.Printf("Ошибка проверки сессии: %v", err)
			h.internalError(w, r)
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
			h.internalError(w, r)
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
			h.internalError(w, r)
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
			h.internalError(w, r)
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
		if sessionID, valid := h.verifySessionCookie(cookie.Value); valid {
			if err := h.repo.DeleteSession(sessionID); err != nil {
				log.Printf("Ошибка удаления сессии: %v", err)
			}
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
		Value:    h.signSessionCookie(sessionID),
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(sessionDuration.Seconds()),
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (h *Handler) signSessionCookie(sessionID string) string {
	mac := hmac.New(sha256.New, h.sessionSecret)
	_, _ = mac.Write([]byte(sessionID))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return sessionID + "." + signature
}

func (h *Handler) verifySessionCookie(value string) (string, bool) {
	parts := strings.SplitN(value, ".", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", false
	}
	expected := h.signSessionCookie(parts[0])
	expectedParts := strings.SplitN(expected, ".", 2)
	providedSignature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", false
	}
	expectedSignature, err := base64.RawURLEncoding.DecodeString(expectedParts[1])
	if err != nil || !hmac.Equal(providedSignature, expectedSignature) {
		return "", false
	}
	return parts[0], true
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

	h.renderExpenseList(w, r, filter, expenseFormValues{}, "", http.StatusOK)
}

func (h *Handler) renderExpenseList(w http.ResponseWriter, r *http.Request, filter models.ExpenseFilter, values expenseFormValues, formError string, status int) {
	categories, err := h.repo.GetCategories()
	if err != nil {
		log.Printf("Ошибка получения категорий: %v", err)
		h.renderErrorPage(w, http.StatusInternalServerError)
		return
	}

	expenses, err := h.repo.GetAll(currentUserID(r.Context()), filter)
	if err != nil {
		log.Printf("Ошибка получения расходов: %v", err)
		h.renderErrorPage(w, http.StatusInternalServerError)
		return
	}

	data := expenseListData{
		Expenses:           expenses,
		Categories:         categories,
		SelectedCategoryID: filter.CategoryID,
		DateFrom:           filter.DateFrom,
		DateTo:             filter.DateTo,
		FormError:          formError,
		FormAmount:         values.Amount,
		FormDescription:    values.Description,
		FormDate:           values.Date,
		FormCategoryID:     values.CategoryID,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if status != http.StatusOK {
		w.WriteHeader(status)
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
		h.renderExpenseList(w, r, models.ExpenseFilter{}, expenseFormValues{}, "Не удалось прочитать форму", http.StatusBadRequest)
		return
	}

	values := expenseValuesFromRequest(r)
	categories, err := h.repo.GetCategories()
	if err != nil {
		log.Printf("Ошибка получения категорий: %v", err)
		h.renderErrorPage(w, http.StatusInternalServerError)
		return
	}

	expense, validationError := validateExpenseValues(values, categories)
	if validationError != "" {
		h.renderExpenseList(w, r, models.ExpenseFilter{}, values, validationError, http.StatusBadRequest)
		return
	}

	if err := h.repo.Create(currentUserID(r.Context()), expense); err != nil {
		log.Printf("Ошибка сохранения расхода: %v", err)
		h.renderErrorPage(w, http.StatusInternalServerError)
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
		h.renderErrorPage(w, http.StatusNotFound)
		return
	}

	expense, err := h.repo.GetByID(id, currentUserID(r.Context()))
	if errors.Is(err, sql.ErrNoRows) {
		h.renderErrorPage(w, http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("Ошибка получения расхода: %v", err)
		h.renderErrorPage(w, http.StatusInternalServerError)
		return
	}

	categories, err := h.repo.GetCategories()
	if err != nil {
		log.Printf("Ошибка получения категорий: %v", err)
		h.renderErrorPage(w, http.StatusInternalServerError)
		return
	}

	data := editExpenseData{
		Expense:     expense,
		Categories:  categories,
		Amount:      strconv.FormatFloat(expense.Amount, 'f', 2, 64),
		Description: expense.Description,
		Date:        expense.Date.Format("2006-01-02"),
		CategoryID:  expense.CategoryID,
	}
	h.renderEditPage(w, data, http.StatusOK)
}

func (h *Handler) renderEditPage(w http.ResponseWriter, data editExpenseData, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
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
		h.renderErrorPage(w, http.StatusNotFound)
		return
	}

	userID := currentUserID(r.Context())
	existingExpense, err := h.repo.GetByID(id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		h.renderErrorPage(w, http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("Ошибка получения расхода перед обновлением: %v", err)
		h.renderErrorPage(w, http.StatusInternalServerError)
		return
	}

	categories, err := h.repo.GetCategories()
	if err != nil {
		log.Printf("Ошибка получения категорий: %v", err)
		h.renderErrorPage(w, http.StatusInternalServerError)
		return
	}

	values := expenseValuesFromRequest(r)
	expense, validationError := validateExpenseValues(values, categories)
	data := editExpenseData{
		Expense:     existingExpense,
		Categories:  categories,
		Error:       validationError,
		Amount:      values.Amount,
		Description: values.Description,
		Date:        values.Date,
		CategoryID:  values.CategoryID,
	}
	if validationError != "" {
		h.renderEditPage(w, data, http.StatusBadRequest)
		return
	}

	expense.ID = id
	if err := h.repo.Update(userID, expense); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.renderErrorPage(w, http.StatusNotFound)
			return
		}
		log.Printf("Ошибка обновления расхода: %v", err)
		h.renderErrorPage(w, http.StatusInternalServerError)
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
		h.renderErrorPage(w, http.StatusNotFound)
		return
	}

	if err := h.repo.Delete(id, currentUserID(r.Context())); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.renderErrorPage(w, http.StatusNotFound)
			return
		}
		log.Printf("Ошибка удаления расхода: %v", err)
		h.renderErrorPage(w, http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		return
	}

	expenses, err := h.repo.GetAll(currentUserID(r.Context()), models.ExpenseFilter{})
	if err != nil {
		log.Printf("Ошибка подготовки CSV-экспорта: %v", err)
		h.internalError(w, r)
		return
	}

	filename := "expenses_" + time.Now().Format("2006-01-02") + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})

	csvWriter := csv.NewWriter(w)
	if err := csvWriter.Write([]string{"Дата", "Описание", "Категория", "Сумма"}); err != nil {
		log.Printf("Ошибка записи заголовка CSV: %v", err)
		return
	}
	for _, expense := range expenses {
		record := []string{
			expense.Date.Format("2006-01-02"),
			expense.Description,
			expense.CategoryName,
			strconv.FormatFloat(expense.Amount, 'f', 2, 64),
		}
		if err := csvWriter.Write(record); err != nil {
			log.Printf("Ошибка записи строки CSV: %v", err)
			return
		}
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		log.Printf("Ошибка завершения CSV-экспорта: %v", err)
	}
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
