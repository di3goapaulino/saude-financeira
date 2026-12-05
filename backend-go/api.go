package main

import (
	"crypto/hmac"
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed web
var arquivos embed.FS

type falha struct {
	status int
	msg    string
}

func (f falha) Error() string { return f.msg }

var naoEncontrado = falha{404, "Registro não encontrado"}

type App struct {
	store      Armazem
	chave      []byte
	agora      func() time.Time
	seguro     bool   // cookie somente por HTTPS
	temporario bool   // dados se perdem ao reiniciar (Heroku)
	baseURL    string // endereço público, usado no retorno das redes
	provedores []Provedor

	mu         sync.Mutex
	tentativas map[string][]time.Time
}

const (
	sessao    = 8 * time.Hour
	maxFalhas = 5
	janela    = 15 * time.Minute
)

func novoID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return b64.EncodeToString(b)
}

func responder(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func falhar(w http.ResponseWriter, err error) {
	var f falha
	if !errors.As(err, &f) {
		log.Print(err)
		f = falha{500, "Erro interno"}
	}
	responder(w, f.status, map[string]string{"message": f.msg})
}

// corpo exige JSON, o que também impede envios por formulários de outros sites.
func corpo(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return nil, falha{415, "Envie JSON"}
	}
	var m map[string]any
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&m) != nil {
		return nil, falha{400, "JSON inválido"}
	}
	return m, nil
}

func (a *App) cookie(w http.ResponseWriter, valor string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: "sessao", Value: valor, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: a.seguro, SameSite: http.SameSiteStrictMode})
}

func (a *App) entrar(w http.ResponseWriter, u Usuario) {
	a.cookie(w, gerarToken(u.ID, a.chave, a.agora().Add(sessao)), int(sessao.Seconds()))
	responder(w, 200, map[string]string{"name": u.Nome, "email": u.Email})
}

// usuario identifica a sessão. Erro significa falha no armazenamento, não sessão inválida.
func (a *App) usuario(r *http.Request) (Usuario, bool, error) {
	c, err := r.Cookie("sessao")
	if err != nil {
		return Usuario{}, false, nil
	}
	id, err := validarToken(c.Value, a.chave, a.agora())
	if err != nil {
		return Usuario{}, false, nil
	}
	u, err := a.store.usuarioPorID(id)
	if err != nil {
		return Usuario{}, false, err
	}
	return u, u.ID != "", nil
}

// bloqueado registra a tentativa e informa se o e-mail excedeu o limite.
func (a *App) bloqueado(email string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	t := slices.DeleteFunc(a.tentativas[email], func(x time.Time) bool { return a.agora().Sub(x) > janela })
	if len(t) >= maxFalhas {
		a.tentativas[email] = t
		return true
	}
	a.tentativas[email] = append(t, a.agora())
	return false
}

func categoriasIniciais(userID string) []Item {
	out := []Item{}
	for _, n := range []string{"Moradia", "Alimentação", "Transporte", "Saúde", "Educação", "Lazer", "Salário", "Outros"} {
		out = append(out, Item{"id": novoID(), "userId": userID, "name": n})
	}
	return out
}

func (a *App) registrar(w http.ResponseWriter, r *http.Request) {
	m, err := corpo(w, r)
	if err != nil {
		falhar(w, err)
		return
	}
	nome, _ := m["name"].(string)
	email, _ := m["email"].(string)
	senha, _ := m["password"].(string)
	nome, email = strings.TrimSpace(nome), strings.ToLower(strings.TrimSpace(email))
	end, err := mail.ParseAddress(email)
	if strings.ContainsRune(nome+email, 0) || nome == "" || utf8.RuneCountInString(nome) > 80 || err != nil || end.Address != email ||
		utf8.RuneCountInString(senha) < 8 || len(senha) > 128 {
		falhar(w, falha{400, "Informe nome, e-mail válido e senha com pelo menos 8 caracteres"})
		return
	}
	u := Usuario{ID: novoID(), Nome: nome, Email: email}
	u.Sal, u.Hash = novaSenha(senha)
	err = a.store.criarUsuario(u, categoriasIniciais(u.ID))
	if errors.Is(err, errJaExiste) {
		err = falha{409, "E-mail já cadastrado"}
	}
	if err != nil {
		falhar(w, err)
		return
	}
	a.entrar(w, u)
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	m, err := corpo(w, r)
	if err != nil {
		falhar(w, err)
		return
	}
	email, _ := m["email"].(string)
	senha, _ := m["password"].(string)
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) > 254 || len(senha) > 128 {
		falhar(w, falha{401, "E-mail ou senha inválidos"})
		return
	}
	if a.bloqueado(email) {
		falhar(w, falha{429, "Muitas tentativas. Aguarde 15 minutos"})
		return
	}
	u, err := a.store.usuarioPorEmail(email)
	if err != nil {
		falhar(w, err)
		return
	}
	// O hash é calculado mesmo sem usuário, para não revelar quais e-mails existem.
	if !hmac.Equal(hashSenha(senha, u.Sal), u.Hash) || u.ID == "" {
		falhar(w, falha{401, "E-mail ou senha inválidos"})
		return
	}
	a.mu.Lock()
	delete(a.tentativas, email)
	a.mu.Unlock()
	a.entrar(w, u)
}

// salvar cria (id vazio) ou atualiza um item, sempre restrito ao dono.
func (a *App) salvar(rec Recurso, userID, id string, in map[string]any) (Item, error) {
	it, err := rec.validar(in)
	if err != nil {
		return nil, falha{400, err.Error()}
	}
	it["userId"] = userID
	err = a.store.alterarDe(userID, func(b *Banco) error {
		posicao := -1
		for i, x := range b.Itens[rec.Nome] {
			if x["id"] == id && x["userId"] == userID {
				posicao = i
			}
		}
		if id != "" && posicao < 0 {
			return naoEncontrado
		}
		if rec.Nome == "transactions" && posicao >= 0 && b.Itens[rec.Nome][posicao]["paidKind"] != nil {
			return falha{409, "Pagamento não pode ser editado. Exclua e registre novamente"}
		}
		if rec.Nome == "transactions" && !slices.ContainsFunc(b.doUsuario("categories", userID),
			func(c Item) bool { return c["id"] == it["categoryId"] }) {
			return falha{400, "Categoria inexistente"}
		}
		if rec.Nome == "transactions" && temConta(it) {
			if !slices.ContainsFunc(b.doUsuario("accounts", userID),
				func(c Item) bool { return c["id"] == it["accountId"] }) {
				return falha{400, "Conta inexistente"}
			}
			if it["date"].(string) > a.agora().Format(time.DateOnly) {
				return falha{400, "Lançamento com data futura não pode alterar o saldo. Deixe sem conta"}
			}
		}
		if rec.Nome == "budgets" && slices.ContainsFunc(b.doUsuario("budgets", userID), func(o Item) bool {
			return o["id"] != id && centavos(o["month"]) == centavos(it["month"]) && centavos(o["year"]) == centavos(it["year"])
		}) {
			return falha{409, "Já existe um orçamento para esse mês"}
		}
		if rec.Nome == "transactions" {
			if posicao >= 0 {
				ajustarSaldo(b, b.Itens[rec.Nome][posicao], -1)
			}
			ajustarSaldo(b, it, 1)
		}
		if id == "" {
			it["id"] = novoID()
			b.Itens[rec.Nome] = append(b.Itens[rec.Nome], it)
		} else {
			it["id"] = id
			b.Itens[rec.Nome][posicao] = it
		}
		return nil
	})
	return it, err
}

func (a *App) excluir(rec Recurso, userID, id string) error {
	return a.store.alterarDe(userID, func(b *Banco) error {
		i := slices.IndexFunc(b.Itens[rec.Nome], func(x Item) bool { return x["id"] == id && x["userId"] == userID })
		if i < 0 {
			return naoEncontrado
		}
		if rec.Nome == "categories" && slices.ContainsFunc(b.doUsuario("transactions", userID),
			func(t Item) bool { return t["categoryId"] == id }) {
			return falha{409, "Categoria em uso por lançamentos"}
		}
		if rec.Nome == "accounts" && slices.ContainsFunc(b.doUsuario("transactions", userID),
			func(t Item) bool { return t["accountId"] == id }) {
			return falha{409, "Conta em uso por lançamentos"}
		}
		if rec.Nome == "transactions" {
			ajustarSaldo(b, b.Itens[rec.Nome][i], -1)
			desfazerPagamento(b, b.Itens[rec.Nome][i])
		}
		b.Itens[rec.Nome] = slices.Delete(b.Itens[rec.Nome], i, i+1)
		return nil
	})
}

func (a *App) rotas() http.Handler {
	mux := http.NewServeMux()
	web, err := fs.Sub(arquivos, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServerFS(web))
	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, _ *http.Request) {
		redes := []map[string]string{}
		for _, p := range a.provedores {
			redes = append(redes, map[string]string{"id": p.ID, "name": p.Nome})
		}
		responder(w, 200, map[string]any{"temporary": a.temporario, "providers": redes})
	})
	mux.HandleFunc("GET /api/auth/{provedor}/start", a.iniciarSocial)
	mux.HandleFunc("GET /api/auth/{provedor}/callback", a.retornoSocial)
	mux.HandleFunc("POST /api/auth/register", a.registrar)
	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if _, err := corpo(w, r); err != nil {
			falhar(w, err)
			return
		}
		a.cookie(w, "", -1)
		w.WriteHeader(204)
	})

	logado := func(rota string, h func(http.ResponseWriter, *http.Request, Usuario)) {
		mux.HandleFunc(rota, func(w http.ResponseWriter, r *http.Request) {
			u, ok, err := a.usuario(r)
			if err != nil {
				falhar(w, err)
				return
			}
			if !ok {
				falhar(w, falha{401, "Faça login"})
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			h(w, r, u)
		})
	}
	logado("GET /api/me", func(w http.ResponseWriter, _ *http.Request, u Usuario) {
		responder(w, 200, map[string]any{"name": u.Nome, "email": u.Email, "resources": recursos})
	})
	logado("GET /api/dashboard", func(w http.ResponseWriter, _ *http.Request, u Usuario) {
		var p Painel
		if err := a.store.lerDe(u.ID, func(b Banco) { p = calcularPainel(b, u.ID, a.agora()) }); err != nil {
			falhar(w, err)
			return
		}
		responder(w, 200, p)
	})

	com := func(rota string, h func(http.ResponseWriter, *http.Request, Usuario, Recurso)) {
		logado(rota, func(w http.ResponseWriter, r *http.Request, u Usuario) {
			rec, ok := achar(r.PathValue("recurso"))
			if !ok {
				falhar(w, naoEncontrado)
				return
			}
			h(w, r, u, rec)
		})
	}
	com("GET /api/{recurso}", func(w http.ResponseWriter, _ *http.Request, u Usuario, rec Recurso) {
		out := []Item{}
		err := a.store.lerDe(u.ID, func(b Banco) {
			for _, it := range b.doUsuario(rec.Nome, u.ID) {
				out = append(out, rec.saida(it))
			}
		})
		if err != nil {
			falhar(w, err)
			return
		}
		responder(w, 200, out)
	})
	com("GET /api/{recurso}/{id}", func(w http.ResponseWriter, r *http.Request, u Usuario, rec Recurso) {
		var out Item
		err := a.store.lerDe(u.ID, func(b Banco) {
			for _, it := range b.doUsuario(rec.Nome, u.ID) {
				if it["id"] == r.PathValue("id") {
					out = rec.saida(it)
				}
			}
		})
		if err != nil {
			falhar(w, err)
			return
		}
		if out == nil {
			falhar(w, naoEncontrado)
			return
		}
		responder(w, 200, out)
	})
	gravar := func(status int) func(http.ResponseWriter, *http.Request, Usuario, Recurso) {
		return func(w http.ResponseWriter, r *http.Request, u Usuario, rec Recurso) {
			m, err := corpo(w, r)
			if err != nil {
				falhar(w, err)
				return
			}
			it, err := a.salvar(rec, u.ID, r.PathValue("id"), m)
			if err != nil {
				falhar(w, err)
				return
			}
			responder(w, status, rec.saida(it))
		}
	}
	com("POST /api/{recurso}", gravar(201))
	com("POST /api/{recurso}/{id}/pay", a.rotaPagar)
	com("PUT /api/{recurso}/{id}", gravar(200))
	com("DELETE /api/{recurso}/{id}", func(w http.ResponseWriter, r *http.Request, u Usuario, rec Recurso) {
		if err := a.excluir(rec, u.ID, r.PathValue("id")); err != nil {
			falhar(w, err)
			return
		}
		w.WriteHeader(204)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}
