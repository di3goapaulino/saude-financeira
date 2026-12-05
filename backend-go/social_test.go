package main

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
)

func TestLoginSocial(t *testing.T) {
	var desafio string
	perfil := `{"sub":"123","name":"Gil","email":"gil@x.com","email_verified":true}`
	falso := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			soma := sha256.Sum256([]byte(r.FormValue("code_verifier")))
			if r.FormValue("code") != "bom" || b64.EncodeToString(soma[:]) != desafio {
				w.WriteHeader(400)
				return
			}
			w.Write([]byte(`{"access_token":"t"}`))
			return
		}
		w.Write([]byte(perfil))
	}))
	defer falso.Close()

	a := novoApp(t, filepath.Join(t.TempDir(), "banco.json"))
	a.baseURL = "http://example.com"
	a.provedores = []Provedor{{ID: "google", ClientID: "c", Segredo: "s", PKCE: true,
		AutorizarURL: falso.URL + "/auth", TokenURL: falso.URL + "/token", UsuURL: falso.URL + "/me"}}
	h := a.rotas()

	// entrar devolve o destino final e o cookie de sessão, se houver.
	entrar := func(codigo, estadoForcado string) (string, *http.Cookie) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/auth/google/start", nil))
		destino, _ := url.Parse(w.Header().Get("Location"))
		desafio = destino.Query().Get("code_challenge")
		estado := destino.Query().Get("state")
		if estadoForcado != "" {
			estado = estadoForcado
		}
		req := httptest.NewRequest("GET", "/api/auth/google/callback?code="+codigo+"&state="+estado, nil)
		req.AddCookie(w.Result().Cookies()[0])
		w = httptest.NewRecorder()
		h.ServeHTTP(w, req)
		for _, c := range w.Result().Cookies() {
			if c.Name == "sessao" {
				return w.Header().Get("Location"), c
			}
		}
		return w.Header().Get("Location"), nil
	}
	if d, c := entrar("bom", "forjado"); c != nil || d != "/?erro=social" {
		t.Fatal("aceitou state forjado")
	}
	if _, c := entrar("ruim", ""); c != nil {
		t.Fatal("aceitou código inválido")
	}
	for range 2 {
		d, c := entrar("bom", "")
		if d != "/" || c == nil {
			t.Fatalf("login falhou: %s", d)
		}
		m, _ := chamar(t, h, c, "GET", "/api/me", "", 200)
		if m["name"] != "Gil" {
			t.Fatalf("perfil inesperado: %v", m)
		}
	}
	if u, err := a.store.usuarioPorIdentidade("google:123"); err != nil || len(doEmail(t, a, u.Email, "categories")) != 8 {
		t.Fatal("duplicou o usuário")
	}
	// Conta social não aceita senha.
	chamar(t, h, nil, "POST", "/api/auth/login", `{"email":"gil@x.com","password":""}`, 401)
	// Mesmo e-mail de uma conta com senha não é unido.
	chamar(t, h, nil, "POST", "/api/auth/register", `{"name":"Ana","email":"ana@x.com","password":"segredo123"}`, 200)
	perfil = `{"sub":"999","name":"Outro","email":"ana@x.com","email_verified":true}`
	if d, c := entrar("bom", ""); c != nil || d != "/?erro=email" {
		t.Fatalf("uniu contas pelo e-mail: %s", d)
	}
	// Sem cookie do fluxo, nada acontece.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/auth/google/callback?code=bom&state=a", nil))
	if w.Header().Get("Location") != "/?erro=social" {
		t.Fatal("aceitou retorno sem cookie")
	}
}
