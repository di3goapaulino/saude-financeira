package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

var hoje = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

func TestResumo(t *testing.T) {
	r := CalcularResumo(exemplo(hoje), "demo@local.com", hoje)
	quer := Resumo{500000, 1280000, 80000, 5590, 120000, (500000 - 120000 - 5590) / 29}
	if r != quer {
		t.Fatalf("obtido %+v, esperado %+v", r, quer)
	}
}

func TestAcesso(t *testing.T) {
	chave := []byte("chave-de-teste-com-32-caracteres!")
	h := rotas(exemplo(hoje), chave, func() time.Time { return hoje })
	dono := gerarToken("demo@local.com", chave, hoje.Add(time.Hour))
	casos := []struct {
		nome, token string
		quer        int
	}{
		{"dono", dono, 200},
		{"outro usuário", gerarToken("outro@local.com", chave, hoje.Add(time.Hour)), 404},
		{"expirado", gerarToken("demo@local.com", chave, hoje.Add(-time.Hour)), 401},
		{"assinatura errada", gerarToken("demo@local.com", []byte("x"), hoje.Add(time.Hour)), 401},
		{"sem token", "", 401},
	}
	for _, c := range casos {
		req := httptest.NewRequest(http.MethodGet, "/api/accounts/1", nil)
		req.Header.Set("Authorization", "Bearer "+c.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != c.quer {
			t.Errorf("%s: status %d, esperado %d", c.nome, w.Code, c.quer)
		}
	}
}
