package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var hoje = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

// bancos já limpos neste processo, para um "reinício" no mesmo teste manter os dados.
var preparados = map[string]bool{}

// novoApp usa arquivo ou, com TEST_DATABASE_URL, um PostgreSQL de teste.
func novoApp(t *testing.T, caminho string) *App {
	var s Armazem
	var err error
	if banco := os.Getenv("TEST_DATABASE_URL"); banco != "" {
		endereco, erro := url.Parse(banco)
		// Os testes apagam tudo: só rodam em banco cujo nome termina em _test.
		if erro != nil || !strings.HasSuffix(endereco.Path, "_test") {
			t.Fatal("TEST_DATABASE_URL deve apontar para um banco terminado em _test")
		}
		var pg *Postgres
		pg, err = abrirPostgres(banco)
		if err == nil {
			t.Cleanup(func() { pg.db.Close() })
			if !preparados[caminho] {
				_, err = pg.db.Exec("TRUNCATE users CASCADE")
				preparados[caminho] = true
			}
		}
		s = pg
	} else {
		s, err = abrirStore(caminho)
	}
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
	if p["currentBalance"] != 6000.10 || p["monthlySubscriptions"] != 150.0 || p["pendingCommitments"] != 150.0 || p["dailyAvailableAmount"] != 201.72 {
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

func TestPagamentos(t *testing.T) {
	a := novoApp(t, filepath.Join(t.TempDir(), "banco.json"))
	h := a.rotas()
	_, ana := chamar(t, h, nil, "POST", "/api/auth/register", `{"name":"Ana","email":"ana@x.com","password":"segredo123"}`, 200)
	_, bia := chamar(t, h, nil, "POST", "/api/auth/register", `{"name":"Bia","email":"bia@x.com","password":"segredo123"}`, 200)
	criar := func(rota, body string) string {
		m, _ := chamar(t, h, ana, "POST", rota, body, 201)
		return m["id"].(string)
	}
	conta := criar("/api/accounts", `{"name":"CC","bank":"B","currentBalance":5000}`)
	emprestimo := criar("/api/loans", `{"name":"Carro","institution":"X","remainingBalance":1000,"monthlyInstallment":400,"remainingInstallments":3}`)
	cartao := criar("/api/cards", `{"name":"C","brand":"V","limitAmount":3000,"availableLimit":2200,"closingDay":1,"dueDay":8}`)
	assinatura := criar("/api/subscriptions", `{"name":"S","amount":50,"billingDay":1,"active":true}`)
	var categoria string
	categoria = doEmail(t, a, "ana@x.com", "categories")[0]["id"].(string)
	pagar := func(c *http.Cookie, tipo, id, extra string, quer int) {
		t.Helper()
		chamar(t, h, c, "POST", "/api/"+tipo+"/"+id+"/pay",
			`{"accountId":"`+conta+`","categoryId":"`+categoria+`"`+extra+`}`, quer)
	}
	confere := func(rota, campo string, quer float64) {
		t.Helper()
		m, _ := chamar(t, h, ana, "GET", rota, "", 200)
		if m[campo] != quer {
			t.Fatalf("%s %s = %v, esperado %v", rota, campo, m[campo], quer)
		}
	}
	pagar(bia, "loans", emprestimo, "", 404)
	pagar(ana, "cards", cartao, `,"amount":900`, 400)
	pagar(ana, "cards", cartao, `,"amount":-1`, 400)
	pagar(ana, "loans", emprestimo, "", 204)
	pagar(ana, "loans", emprestimo, "", 409)
	pagar(ana, "subscriptions", assinatura, "", 204)
	pagar(ana, "cards", cartao, `,"amount":300`, 204)
	confere("/api/accounts/"+conta, "currentBalance", 4250)
	confere("/api/loans/"+emprestimo, "remainingBalance", 600)
	confere("/api/loans/"+emprestimo, "remainingInstallments", 2)
	confere("/api/cards/"+cartao, "availableLimit", 2500)
	confere("/api/dashboard", "pendingCommitments", 500) // só o restante da fatura
	confere("/api/dashboard", "monthExpense", 450)       // sem a fatura

	var pagamentos []string
	for _, x := range doEmail(t, a, "ana@x.com", "transactions") {
		pagamentos = append(pagamentos, x["id"].(string))
	}
	chamar(t, h, ana, "PUT", "/api/transactions/"+pagamentos[0],
		`{"description":"x","amount":1,"type":"EXPENSE","categoryId":"`+categoria+`","date":"2026-12-03"}`, 409)
	for _, id := range pagamentos {
		chamar(t, h, ana, "DELETE", "/api/transactions/"+id, "", 204)
	}
	confere("/api/accounts/"+conta, "currentBalance", 5000)
	confere("/api/loans/"+emprestimo, "remainingBalance", 1000)
	confere("/api/loans/"+emprestimo, "remainingInstallments", 3)
	confere("/api/cards/"+cartao, "availableLimit", 2200)
	confere("/api/dashboard", "pendingCommitments", 1250)
}

func doEmail(t *testing.T, a *App, email, recurso string) (itens []Item) {
	t.Helper()
	u, err := a.store.usuarioPorEmail(email)
	if err != nil || u.ID == "" {
		t.Fatalf("usuário %s não encontrado: %v", email, err)
	}
	if err := a.store.lerDe(u.ID, func(b Banco) { itens = b.doUsuario(recurso, u.ID) }); err != nil {
		t.Fatal(err)
	}
	return itens
}

// Gravações simultâneas não podem perder atualização de saldo nem pagar duas vezes.
func TestSimultaneas(t *testing.T) {
	a := novoApp(t, filepath.Join(t.TempDir(), "banco.json"))
	h := a.rotas()
	_, ana := chamar(t, h, nil, "POST", "/api/auth/register", `{"name":"Ana","email":"ana@x.com","password":"segredo123"}`, 200)
	conta, _ := chamar(t, h, ana, "POST", "/api/accounts", `{"name":"CC","bank":"B","currentBalance":1000}`, 201)
	assinatura, _ := chamar(t, h, ana, "POST", "/api/subscriptions", `{"name":"S","amount":100,"billingDay":1,"active":true}`, 201)
	categoria := doEmail(t, a, "ana@x.com", "categories")[0]["id"].(string)
	vinculo := `"accountId":"` + conta["id"].(string) + `","categoryId":"` + categoria + `"`

	enviar := func(rota, body string) int {
		req := httptest.NewRequest("POST", rota, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(ana)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	var espera sync.WaitGroup
	var pagos atomic.Int32
	for range 10 {
		espera.Add(2)
		go func() {
			defer espera.Done()
			if s := enviar("/api/transactions", `{"description":"x","amount":1,"type":"EXPENSE","date":"2026-12-03",`+vinculo+`}`); s != 201 {
				t.Errorf("lançamento: %d", s)
			}
		}()
		go func() {
			defer espera.Done()
			if enviar("/api/subscriptions/"+assinatura["id"].(string)+"/pay", `{`+vinculo+`}`) == 204 {
				pagos.Add(1)
			}
		}()
	}
	espera.Wait()
	m, _ := chamar(t, h, ana, "GET", "/api/accounts/"+conta["id"].(string), "", 200)
	if pagos.Load() != 1 || m["currentBalance"] != 890.0 {
		t.Fatalf("pagamentos %d, saldo %v", pagos.Load(), m["currentBalance"])
	}
}
