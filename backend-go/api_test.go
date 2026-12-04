package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var hoje = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

func novoApp(t *testing.T, caminho string) *App {
	s, err := abrirStore(caminho)
	if err != nil {
		t.Fatal(err)
	}
	return &App{store: s, chave: []byte("chave-de-teste-com-32-caracteres!"),
		agora: func() time.Time { return hoje }, tentativas: map[string][]time.Time{}}
}

func chamar(t *testing.T, h http.Handler, c *http.Cookie, metodo, rota, body string, quer int) (map[string]any, *http.Cookie) {
	t.Helper()
	req := httptest.NewRequest(metodo, rota, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if c != nil {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != quer {
		t.Fatalf("%s %s: status %d, esperado %d: %s", metodo, rota, w.Code, quer, w.Body)
	}
	var m map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	if cs := w.Result().Cookies(); len(cs) > 0 {
		c = cs[0]
	}
	return m, c
}

func TestFluxo(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "banco.json")
	h := novoApp(t, caminho).rotas()
	_, ana := chamar(t, h, nil, "POST", "/api/auth/register", `{"name":"Ana","email":"ana@x.com","password":"segredo123"}`, 200)
	_, bia := chamar(t, h, nil, "POST", "/api/auth/register", `{"name":"Bia","email":"bia@x.com","password":"segredo123"}`, 200)
	chamar(t, h, nil, "POST", "/api/auth/register", `{"name":"Ana","email":"ANA@x.com","password":"segredo123"}`, 409)
	chamar(t, h, nil, "GET", "/api/accounts", "", 401)

	conta, _ := chamar(t, h, ana, "POST", "/api/accounts", `{"name":"CC","bank":"Itau","currentBalance":5000,"userId":"outro"}`, 201)
	url := "/api/accounts/" + conta["id"].(string)
	novo := `{"name":"CC","bank":"Itau","currentBalance":6000.10}`
	chamar(t, h, bia, "GET", url, "", 404)
	chamar(t, h, bia, "PUT", url, novo, 404)
	chamar(t, h, bia, "DELETE", url, "", 404)
	chamar(t, h, ana, "PUT", url, novo, 200)

	chamar(t, h, ana, "POST", "/api/subscriptions", `{"name":"Já cobrada","amount":50,"billingDay":1,"active":true}`, 201)
	chamar(t, h, ana, "POST", "/api/subscriptions", `{"name":"A cobrar","amount":100,"billingDay":31,"active":true}`, 201)
	chamar(t, h, ana, "POST", "/api/transactions", `{"description":"x","amount":1,"type":"EXPENSE","categoryId":"nao-existe","date":"2026-12-01"}`, 400)
	chamar(t, h, ana, "POST", "/api/cards", `{"name":"c","brand":"v","limitAmount":10,"availableLimit":20,"closingDay":1,"dueDay":8}`, 400)

	// Os dados sobrevivem a um reinício.
	h = novoApp(t, caminho).rotas()
	_, ana = chamar(t, h, nil, "POST", "/api/auth/login", `{"email":"ana@x.com","password":"segredo123"}`, 200)
	p, _ := chamar(t, h, ana, "GET", "/api/dashboard", "", 200)
	if p["currentBalance"] != 6000.10 || p["monthlySubscriptions"] != 150.0 || p["pendingCommitments"] != 100.0 || p["dailyAvailableAmount"] != 203.45 {
		t.Fatalf("painel inesperado: %v", p)
	}
	p, _ = chamar(t, h, bia, "GET", "/api/dashboard", "", 200)
	if p["currentBalance"] != 0.0 {
		t.Fatalf("Bia vê dados da Ana: %v", p)
	}
	chamar(t, h, ana, "DELETE", url, "", 204)

	for range maxFalhas {
		chamar(t, h, nil, "POST", "/api/auth/login", `{"email":"bia@x.com","password":"errada"}`, 401)
	}
	chamar(t, h, nil, "POST", "/api/auth/login", `{"email":"bia@x.com","password":"errada"}`, 429)
}

func TestSaldo(t *testing.T) {
	h := novoApp(t, filepath.Join(t.TempDir(), "banco.json")).rotas()
	_, ana := chamar(t, h, nil, "POST", "/api/auth/register", `{"name":"Ana","email":"ana@x.com","password":"segredo123"}`, 200)
	_, bia := chamar(t, h, nil, "POST", "/api/auth/register", `{"name":"Bia","email":"bia@x.com","password":"segredo123"}`, 200)
	novaConta := func(c *http.Cookie) string {
		m, _ := chamar(t, h, c, "POST", "/api/accounts", `{"name":"CC","bank":"B","currentBalance":1000}`, 201)
		return m["id"].(string)
	}
	a, b, alheia := novaConta(ana), novaConta(ana), novaConta(bia)
	var categoria string
	{
		req := httptest.NewRequest("GET", "/api/categories", nil)
		req.AddCookie(ana)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var cs []Item
		json.Unmarshal(w.Body.Bytes(), &cs)
		categoria = cs[0]["id"].(string)
	}
	corpoT := func(valor, tipo, conta, data string) string {
		return `{"description":"x","amount":` + valor + `,"type":"` + tipo + `","categoryId":"` + categoria +
			`","accountId":"` + conta + `","date":"` + data + `"}`
	}
	saldo := func(c *http.Cookie, id string, quer float64) {
		t.Helper()
		m, _ := chamar(t, h, c, "GET", "/api/accounts/"+id, "", 200)
		if m["currentBalance"] != quer {
			t.Fatalf("saldo %v, esperado %v", m["currentBalance"], quer)
		}
	}
	m, _ := chamar(t, h, ana, "POST", "/api/transactions", corpoT("100.10", "EXPENSE", a, "2026-12-03"), 201)
	url := "/api/transactions/" + m["id"].(string)
	saldo(ana, a, 899.90)
	chamar(t, h, ana, "PUT", url, corpoT("200", "EXPENSE", a, "2026-12-03"), 200)
	saldo(ana, a, 800)
	chamar(t, h, ana, "PUT", url, corpoT("200", "INCOME", b, "2026-12-03"), 200)
	saldo(ana, a, 1000)
	saldo(ana, b, 1200)
	// Operações recusadas não mexem em saldo.
	chamar(t, h, ana, "PUT", url, corpoT("5", "EXPENSE", alheia, "2026-12-03"), 400)
	chamar(t, h, ana, "PUT", url, corpoT("5", "EXPENSE", a, "2026-12-04"), 400)
	chamar(t, h, bia, "DELETE", url, "", 404)
	chamar(t, h, ana, "DELETE", "/api/accounts/"+b, "", 409)
	saldo(ana, b, 1200)
	saldo(bia, alheia, 1000)
	chamar(t, h, ana, "PUT", url, corpoT("200", "INCOME", "", "2026-12-03"), 200)
	saldo(ana, b, 1000)
	chamar(t, h, ana, "PUT", url, corpoT("50", "EXPENSE", a, "2026-12-03"), 200)
	chamar(t, h, ana, "DELETE", url, "", 204)
	saldo(ana, a, 1000)
}
