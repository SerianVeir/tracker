package handlers

import "testing"

func TestSessionCookieSignature(t *testing.T) {
	h := &Handler{sessionSecret: []byte("test-session-secret-with-at-least-32-bytes")}
	sessionID := "0123456789abcdef0123456789abcdef"
	cookie := h.signSessionCookie(sessionID)

	got, valid := h.verifySessionCookie(cookie)
	if !valid || got != sessionID {
		t.Fatalf("подпись действительной cookie не прошла проверку")
	}

	if _, valid := h.verifySessionCookie(cookie + "x"); valid {
		t.Fatal("изменённая cookie прошла проверку")
	}
}
