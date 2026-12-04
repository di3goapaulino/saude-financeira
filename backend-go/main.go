// Piloto em Go do backend saude-financeira. Dados em memória.
package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	_ "time/tzdata"
)

type contaJSON struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Bank           string   `json:"bank"`
	CurrentBalance Centavos `json:"currentBalance"`
}

func escrever(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func rotas(d Dados, chave []byte, agora func() time.Time) http.Handler {
	mux := http.NewServeMux()
	protegida := func(rota string, h func(http.ResponseWriter, *http.Request, string)) {
		mux.HandleFunc(rota, func(w http.ResponseWriter, r *http.Request) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			user, err := validarToken(token, chave, agora())
			if !ok || err != nil {
				http.Error(w, "não autorizado", http.StatusUnauthorized)
				return
			}
			h(w, r, user)
		})
	}
	protegida("GET /api/dashboard/summary", func(w http.ResponseWriter, _ *http.Request, user string) {
		escrever(w, CalcularResumo(d, user, agora()))
	})
	// A conta só é devolvida se pertencer a quem está logado.
	protegida("GET /api/accounts/{id}", func(w http.ResponseWriter, r *http.Request, user string) {
		for _, c := range d.Contas {
			if c.ID == r.PathValue("id") && c.UserID == user {
				escrever(w, contaJSON{c.ID, c.Name, c.Bank, c.Saldo})
				return
			}
		}
		http.Error(w, "Conta bancária não encontrada", http.StatusNotFound)
	})
	return mux
}

func exemplo(hoje time.Time) Dados {
	const u = "demo@local.com"
	return Dados{
		Contas:      []Conta{{"1", u, "Principal", "Itau", deReais(5000)}},
		Cartoes:     []Cartao{{u, deReais(3000), deReais(2200)}},
		Emprestimos: []Emprestimo{{u, "ACTIVE", deReais(12000)}},
		Assinaturas: []Assinatura{{u, true, deReais(55.90)}},
		Transacoes: []Transacao{
			{u, "EXPENSE", deReais(1200), hoje},
			{u, "INCOME", deReais(4000), hoje},
		},
	}
}

func main() {
	local, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		log.Fatal(err)
	}
	agora := func() time.Time { return time.Now().In(local) }

	// Sem segredo padrão: gera um aleatório a cada execução da demonstração.
	chave := []byte(os.Getenv("JWT_SECRET"))
	if len(chave) == 0 {
		chave = make([]byte, 32)
		rand.Read(chave)
	} else if len(chave) < 32 {
		log.Fatal("JWT_SECRET precisa ter pelo menos 32 caracteres")
	}
	porta := os.Getenv("PORT")
	if porta == "" {
		porta = "8083"
	}
	fmt.Println("Token de demonstração:", gerarToken("demo@local.com", chave, agora().Add(time.Hour)))
	log.Println("ouvindo em http://localhost:" + porta)
	srv := &http.Server{Addr: "127.0.0.1:" + porta, Handler: rotas(exemplo(agora()), chave, agora), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
