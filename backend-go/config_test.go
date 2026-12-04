package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConfigHeroku(t *testing.T) {
	env := map[string]string{"DYNO": "web.1", "PORT": "5000"}
	ler := func(k string) string { return env[k] }
	if _, err := configurar(ler); err == nil {
		t.Fatal("deveria exigir JWT_SECRET")
	}
	env["JWT_SECRET"] = "x"
	c, err := configurar(ler)
	if err != nil || c.Endereco != ":5000" || !c.Seguro {
		t.Fatalf("config inesperada: %+v %v", c, err)
	}
	local, err := configurar(func(string) string { return "" })
	if err != nil || local.Endereco != "127.0.0.1:8083" || local.Seguro {
		t.Fatalf("config local inesperada: %+v %v", local, err)
	}
}

func TestHTTPS(t *testing.T) {
	h := exigirHTTPS(http.NotFoundHandler())
	for _, c := range []struct {
		metodo, proto string
		quer          int
	}{{"GET", "http", 308}, {"POST", "http", 403}, {"GET", "https", 404}} {
		r := httptest.NewRequest(c.metodo, "/x", nil)
		r.Header.Set("X-Forwarded-Proto", c.proto)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.quer {
			t.Errorf("%+v: status %d", c, w.Code)
		}
	}
}
