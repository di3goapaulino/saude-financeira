// MVP do saude-financeira em Go, só com a biblioteca padrão.
package main

import (
	"cmp"
	"crypto/rand"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
	_ "time/tzdata"
)

// chaveJWT usa JWT_SECRET ou cria um segredo aleatório guardado junto dos dados.
func chaveJWT(dir string) ([]byte, error) {
	if s := os.Getenv("JWT_SECRET"); s != "" {
		if len(s) < 32 {
			return nil, errors.New("JWT_SECRET precisa ter pelo menos 32 caracteres")
		}
		return []byte(s), nil
	}
	caminho := filepath.Join(dir, "jwt.key")
	b, err := os.ReadFile(caminho)
	if errors.Is(err, fs.ErrNotExist) {
		b = make([]byte, 32)
		rand.Read(b)
		return b, os.WriteFile(caminho, b, 0o600)
	}
	if err == nil && len(b) < 32 {
		err = errors.New("jwt.key inválido; apague o arquivo")
	}
	return b, err
}

func main() {
	local, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		log.Fatal(err)
	}
	dir := cmp.Or(os.Getenv("DATA_DIR"), "data")
	store, err := abrirStore(filepath.Join(dir, "banco.json"))
	if err != nil {
		log.Fatal(err)
	}
	chave, err := chaveJWT(dir)
	if err != nil {
		log.Fatal(err)
	}
	app := &App{store: store, chave: chave, seguro: os.Getenv("COOKIE_SECURE") == "1",
		agora: func() time.Time { return time.Now().In(local) }, tentativas: map[string][]time.Time{}}
	endereco := cmp.Or(os.Getenv("ADDR"), "127.0.0.1:8083")
	log.Println("abra http://" + endereco)
	srv := &http.Server{Addr: endereco, Handler: app.rotas(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
