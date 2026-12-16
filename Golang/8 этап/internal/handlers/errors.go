package handlers

import (
	"bytes"
	"log"
	"net/http"
	"strings"
)

func (h *Handler) renderErrorPage(w http.ResponseWriter, status int) {
	templateName := "error500"
	if status == http.StatusNotFound {
		templateName = "error404"
	}

	var output bytes.Buffer
	if err := h.tmpl.ExecuteTemplate(&output, templateName, nil); err != nil {
		log.Printf("Ошибка отображения страницы %d: %v", status, err)
		http.Error(w, http.StatusText(status), status)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(output.Bytes())
}

func (h *Handler) NotFound(w http.ResponseWriter, r *http.Request) {
	h.renderErrorPage(w, http.StatusNotFound)
}

func (h *Handler) PanicTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Метод не разрешён", http.StatusMethodNotAllowed)
		return
	}
	panic("Тестовая паника для проверки middleware")
}

func (h *Handler) internalError(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeJSONError(w, http.StatusInternalServerError, "Внутренняя ошибка сервера")
		return
	}
	h.renderErrorPage(w, http.StatusInternalServerError)
}
