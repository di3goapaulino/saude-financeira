package main

import (
	"errors"
	"net/http"
	"strings"
)

type Config struct {
	Heroku   bool
	Endereco string
	Seguro   bool // cookie somente por HTTPS
	BaseURL  string
}

// configurar lê o ambiente. No Heroku (variável DYNO) a porta vem de PORT,
// o cookie exige HTTPS e JWT_SECRET é obrigatório.
func configurar(env func(string) string) (Config, error) {
	c := Config{Heroku: env("DYNO") != "", Endereco: "127.0.0.1:8083"}
	c.Seguro = c.Heroku || env("COOKIE_SECURE") == "1"
	if c.Heroku {
		if env("PORT") == "" || env("JWT_SECRET") == "" {
			return c, errors.New("no Heroku, PORT e JWT_SECRET são obrigatórios")
		}
		c.Endereco = ":" + env("PORT")
	}
	if v := env("ADDR"); v != "" {
		c.Endereco = v
	}
	c.BaseURL = strings.TrimRight(env("BASE_URL"), "/")
	if c.BaseURL == "" {
		if c.Heroku && len(provedores(env)) > 0 {
			return c, errors.New("defina BASE_URL para usar o login por rede social")
		}
		c.BaseURL = "http://127.0.0.1:8083"
	}
	return c, nil
}

// exigirHTTPS usa o cabeçalho que o roteador do Heroku acrescenta.
func exigirHTTPS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Forwarded-Proto") != "https" {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "Use HTTPS", http.StatusForbidden)
				return
			}
			http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusPermanentRedirect)
			return
		}
		w.Header().Set("Strict-Transport-Security", "max-age=86400")
		h.ServeHTTP(w, r)
	})
}
