package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Provedor descreve uma rede social usada para entrar (OAuth 2.0).
type Provedor struct {
	ID, Nome                       string
	ClientID, Segredo              string
	AutorizarURL, TokenURL, UsuURL string
	Escopo                         string
	PKCE                           bool
	TokenPorGET                    bool // Facebook
	TokenBasic                     bool // X
}

// Perfil é o mínimo que guardamos de quem entrou.
type Perfil struct{ ID, Nome, Email string }

// provedores devolve apenas as redes com credenciais configuradas.
func provedores(env func(string) string) []Provedor {
	todos := []Provedor{
		{ID: "google", Nome: "Google", PKCE: true, Escopo: "openid email profile",
			AutorizarURL: "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL:     "https://oauth2.googleapis.com/token",
			UsuURL:       "https://openidconnect.googleapis.com/v1/userinfo"},
		{ID: "facebook", Nome: "Facebook", TokenPorGET: true, Escopo: "public_profile,email",
			AutorizarURL: "https://www.facebook.com/v26.0/dialog/oauth",
			TokenURL:     "https://graph.facebook.com/v26.0/oauth/access_token",
			UsuURL:       "https://graph.facebook.com/v26.0/me?fields=id,name,email"},
		{ID: "x", Nome: "X", PKCE: true, TokenBasic: true, Escopo: "tweet.read users.read",
			AutorizarURL: "https://x.com/i/oauth2/authorize",
			TokenURL:     "https://api.x.com/2/oauth2/token",
			UsuURL:       "https://api.x.com/2/users/me"},
	}
	ativos := []Provedor{}
	for _, p := range todos {
		prefixo := strings.ToUpper(p.ID)
		p.ClientID, p.Segredo = env(prefixo+"_CLIENT_ID"), env(prefixo+"_CLIENT_SECRET")
		if p.ClientID != "" && p.Segredo != "" {
			ativos = append(ativos, p)
		}
	}
	return ativos
}

var clienteHTTP = &http.Client{Timeout: 10 * time.Second}

func pedirJSON(req *http.Request, destino any) error {
	req.Header.Set("Accept", "application/json")
	r, err := clienteHTTP.Do(req)
	if err != nil {
		// url.Error traz a URL, que pode conter o segredo.
		var ue *url.Error
		if errors.As(err, &ue) {
			return ue.Err
		}
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("%s respondeu %d", req.URL.Host, r.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(destino)
}

// perfil troca o código pelo token e consulta os dados do usuário.
func (p Provedor) perfil(ctx context.Context, codigo, retorno, verificador string) (Perfil, error) {
	dados := url.Values{"grant_type": {"authorization_code"}, "code": {codigo},
		"redirect_uri": {retorno}, "client_id": {p.ClientID}}
	if p.PKCE {
		dados.Set("code_verifier", verificador)
	}
	if !p.TokenBasic {
		dados.Set("client_secret", p.Segredo)
	}
	var req *http.Request
	var err error
	if p.TokenPorGET {
		req, err = http.NewRequestWithContext(ctx, "GET", p.TokenURL+"?"+dados.Encode(), nil)
	} else {
		req, err = http.NewRequestWithContext(ctx, "POST", p.TokenURL, strings.NewReader(dados.Encode()))
	}
	if err != nil {
		return Perfil{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if p.TokenBasic {
		req.SetBasicAuth(url.QueryEscape(p.ClientID), url.QueryEscape(p.Segredo))
	}
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := pedirJSON(req, &token); err != nil {
		return Perfil{}, err
	}
	if token.AccessToken == "" {
		return Perfil{}, errors.New("resposta sem token")
	}
	req, err = http.NewRequestWithContext(ctx, "GET", p.UsuURL, nil)
	if err != nil {
		return Perfil{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	var u struct {
		Sub, ID, Name, Email string
		Verificado           bool `json:"email_verified"`
		Data                 struct{ ID, Name string }
	}
	if err := pedirJSON(req, &u); err != nil {
		return Perfil{}, err
	}
	perfil := Perfil{cmp.Or(u.Sub, u.ID, u.Data.ID), cmp.Or(u.Name, u.Data.Name), strings.ToLower(u.Email)}
	if p.ID == "google" && !u.Verificado {
		perfil.Email = ""
	}
	if perfil.ID == "" {
		return Perfil{}, errors.New("resposta sem identificador")
	}
	return perfil, nil
}

func aleatorio() string {
	b := make([]byte, 32)
	rand.Read(b)
	return b64.EncodeToString(b)
}

func (a *App) provedor(id string) (Provedor, bool) {
	i := slices.IndexFunc(a.provedores, func(p Provedor) bool { return p.ID == id })
	if i < 0 {
		return Provedor{}, false
	}
	return a.provedores[i], true
}

// O cookie do fluxo precisa ser Lax: a volta da rede social vem de outro site.
func (a *App) cookieFluxo(w http.ResponseWriter, valor string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: "oauth", Value: valor, Path: "/api/auth/", MaxAge: maxAge,
		HttpOnly: true, Secure: a.seguro, SameSite: http.SameSiteLaxMode})
}

func (a *App) retorno(p Provedor) string { return a.baseURL + "/api/auth/" + p.ID + "/callback" }

func (a *App) iniciarSocial(w http.ResponseWriter, r *http.Request) {
	p, ok := a.provedor(r.PathValue("provedor"))
	if !ok {
		falhar(w, naoEncontrado)
		return
	}
	// O cookie só volta se o fluxo começar no mesmo endereço do retorno.
	if base, err := url.Parse(a.baseURL); err == nil && base.Host != r.Host {
		http.Redirect(w, r, a.baseURL+r.URL.Path, http.StatusFound)
		return
	}
	estado, verificador := aleatorio(), aleatorio()
	a.cookieFluxo(w, p.ID+"."+estado+"."+verificador, 600)
	q := url.Values{"response_type": {"code"}, "client_id": {p.ClientID},
		"redirect_uri": {a.retorno(p)}, "scope": {p.Escopo}, "state": {estado}}
	if p.PKCE {
		desafio := sha256.Sum256([]byte(verificador))
		q.Set("code_challenge", b64.EncodeToString(desafio[:]))
		q.Set("code_challenge_method", "S256")
	}
	http.Redirect(w, r, p.AutorizarURL+"?"+q.Encode(), http.StatusFound)
}

var errEmailEmUso = errors.New("e-mail em uso")

func (a *App) retornoSocial(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	voltar := func(codigo string) { http.Redirect(w, r, "/?erro="+codigo, http.StatusFound) }
	p, ok := a.provedor(r.PathValue("provedor"))
	if !ok {
		falhar(w, naoEncontrado)
		return
	}
	c, err := r.Cookie("oauth")
	a.cookieFluxo(w, "", -1)
	if err != nil {
		voltar("social")
		return
	}
	partes := strings.Split(c.Value, ".")
	q := r.URL.Query()
	if len(partes) != 3 || partes[0] != p.ID ||
		subtle.ConstantTimeCompare([]byte(partes[1]), []byte(q.Get("state"))) != 1 || q.Get("code") == "" {
		voltar("social")
		return
	}
	perfil, err := p.perfil(r.Context(), q.Get("code"), a.retorno(p), partes[2])
	if err != nil {
		log.Printf("login com %s falhou: %v", p.ID, err)
		voltar("social")
		return
	}
	u, err := a.usuarioSocial(p, perfil)
	if errors.Is(err, errEmailEmUso) {
		voltar("email")
		return
	}
	if err != nil {
		log.Print(err)
		voltar("social")
		return
	}
	a.cookie(w, gerarToken(u.ID, a.chave, a.agora().Add(sessao)), int(sessao.Seconds()))
	http.Redirect(w, r, "/", http.StatusFound)
}

// usuarioSocial acha a conta pela identidade na rede ou cria uma nova.
// Contas não são unidas pelo e-mail: o cadastro por senha não o verifica,
// e unir permitiria que alguém capturasse a conta de outra pessoa.
func (a *App) usuarioSocial(p Provedor, perfil Perfil) (Usuario, error) {
	identidade := p.ID + ":" + perfil.ID
	var u Usuario
	err := a.store.alterar(func(b *Banco) error {
		for _, x := range b.Usuarios {
			if slices.Contains(x.Identidades, identidade) {
				u = x
				return nil
			}
		}
		if perfil.Email != "" && slices.ContainsFunc(b.Usuarios, func(x Usuario) bool { return x.Email == perfil.Email }) {
			return errEmailEmUso
		}
		nome := []rune(cmp.Or(strings.TrimSpace(perfil.Nome), "Usuário"))
		u = Usuario{ID: novoID(), Nome: string(nome[:min(len(nome), 80)]), Email: perfil.Email,
			Identidades: []string{identidade}}
		criarUsuario(b, u)
		return nil
	})
	return u, err
}
