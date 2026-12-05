// MVP do saude-financeira em Go.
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
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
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
	cfg, err := configurar(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	var store Armazem
	banco := os.Getenv("DATABASE_URL")
	if banco != "" {
		store, err = abrirPostgres(banco)
		log.Println("dados no PostgreSQL")
	} else {
		store, err = abrirStore(filepath.Join(dir, "banco.json"))
		log.Println("dados em arquivo (defina DATABASE_URL para usar PostgreSQL)")
	}
	if err != nil {
		log.Fatal(err)
	}
	chave, err := chaveJWT(dir)
	if err != nil {
		log.Fatal(err)
	}
	app := &App{store: store, chave: chave, seguro: cfg.Seguro, temporario: cfg.Heroku && banco == "",
		baseURL: cfg.BaseURL, provedores: provedores(os.Getenv),
		agora: func() time.Time { return time.Now().In(local) }, tentativas: map[string][]time.Time{}}
	rotas := app.rotas()
	if cfg.Heroku {
		rotas = exigirHTTPS(rotas)
	}
	log.Println("ouvindo em " + cfg.Endereco)
	srv := &http.Server{Addr: cfg.Endereco, Handler: rotas, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
