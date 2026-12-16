package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"html/template"
)

func TestRecoveryMiddleware(t *testing.T) {
	tmpl, err := template.ParseFiles("../../web/templates/error500.html")
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{tmpl: tmpl}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("test panic")
	})
	wrapped := h.RecoveryMiddleware(next)
	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	response := httptest.NewRecorder()

	wrapped.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("получен статус %d, ожидался %d", response.Code, http.StatusInternalServerError)
	}
	if response.Body.Len() == 0 {
		t.Fatal("страница ошибки не сформирована")
	}
}

func TestLoggingMiddlewareRecordsStatus(t *testing.T) {
	h := &Handler{}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	wrapped := h.LoggingMiddleware(next)
	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	response := httptest.NewRecorder()

	wrapped.ServeHTTP(response, request)

	if response.Code != http.StatusAccepted {
		t.Fatalf("получен статус %d, ожидался %d", response.Code, http.StatusAccepted)
	}
}
