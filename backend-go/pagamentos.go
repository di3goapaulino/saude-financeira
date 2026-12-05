package main

import (
	"math"
	"net/http"
	"slices"
	"time"
)

// Pendencia é algo que ainda falta pagar.
type Pendencia struct {
	Tipo  string  `json:"kind"` // subscriptions, loans, cards
	ID    string  `json:"id"`
	Nome  string  `json:"name"`
	Valor float64 `json:"amount"`
}

// pagoNoMes informa se há pagamento do item no mês (AAAA-MM).
func pagoNoMes(b Banco, userID, tipo string, id any, mes string) bool {
	return slices.ContainsFunc(b.doUsuario("transactions", userID), func(t Item) bool {
		data, _ := t["date"].(string)
		return t["paidKind"] == tipo && t["paidId"] == id && len(data) >= 7 && data[:7] == mes
	})
}

func itemDo(b Banco, recurso, userID string, id any) Item {
	for _, it := range b.doUsuario(recurso, userID) {
		if it["id"] == id {
			return it
		}
	}
	return nil
}

// pagar cria a despesa e atualiza saldo, dívida ou limite numa única gravação.
// valor zero usa o padrão: mensalidade, parcela ou total usado no cartão.
func (a *App) pagar(userID, tipo, id, contaID, categoriaID string, valor int64) error {
	return a.store.alterarDe(userID, func(b *Banco) error {
		if tipo != "subscriptions" && tipo != "loans" && tipo != "cards" {
			return naoEncontrado
		}
		it := itemDo(*b, tipo, userID, id)
		if it == nil {
			return naoEncontrado
		}
		if contaID != "" && itemDo(*b, "accounts", userID, contaID) == nil {
			return falha{400, "Conta inexistente"}
		}
		if itemDo(*b, "categories", userID, categoriaID) == nil {
			return falha{400, "Categoria inexistente"}
		}
		hoje := a.agora().Format(time.DateOnly)
		if tipo != "cards" && pagoNoMes(*b, userID, tipo, id, hoje[:7]) {
			return falha{409, "Pagamento deste mês já registrado"}
		}
		nome, _ := it["name"].(string)
		t := Item{"id": novoID(), "userId": userID, "type": "EXPENSE", "date": hoje,
			"accountId": contaID, "categoryId": categoriaID, "paidKind": tipo, "paidId": id}

		switch tipo {
		case "subscriptions":
			if it["active"] != true {
				return falha{400, "Assinatura inativa"}
			}
			if valor == 0 {
				valor = centavos(it["amount"])
			}
			t["description"] = "Assinatura: " + nome
		case "loans":
			devedor := centavos(it["remainingBalance"])
			if devedor <= 0 {
				return falha{400, "Empréstimo já quitado"}
			}
			if valor == 0 {
				valor = centavos(it["monthlyInstallment"])
			}
			abatido := min(valor, devedor)
			parcelas := min(1, centavos(it["remainingInstallments"]))
			it["remainingBalance"] = devedor - abatido
			it["remainingInstallments"] = centavos(it["remainingInstallments"]) - parcelas
			t["debtReduced"], t["installmentsReduced"] = abatido, parcelas
			t["description"] = "Parcela: " + nome
		case "cards":
			usado := centavos(it["limitAmount"]) - centavos(it["availableLimit"])
			if valor == 0 {
				valor = usado
			}
			if usado <= 0 || valor > usado {
				return falha{400, "O pagamento não pode ser maior que o valor usado no cartão"}
			}
			it["availableLimit"] = centavos(it["availableLimit"]) + valor
			t["limitRestored"] = valor
			t["description"] = "Fatura: " + nome
		}
		if valor <= 0 {
			return falha{400, "Valor inválido"}
		}
		t["amount"] = valor
		ajustarSaldo(b, t, 1)
		b.Itens["transactions"] = append(b.Itens["transactions"], t)
		return nil
	})
}

// desfazerPagamento devolve dívida ou limite. O saldo é tratado por ajustarSaldo.
func desfazerPagamento(b *Banco, t Item) {
	tipo, _ := t["paidKind"].(string)
	if tipo == "" {
		return
	}
	it := itemDo(*b, tipo, t["userId"].(string), t["paidId"])
	if it == nil {
		return
	}
	switch tipo {
	case "loans":
		it["remainingBalance"] = centavos(it["remainingBalance"]) + centavos(t["debtReduced"])
		it["remainingInstallments"] = centavos(it["remainingInstallments"]) + centavos(t["installmentsReduced"])
	case "cards":
		it["availableLimit"] = max(0, centavos(it["availableLimit"])-centavos(t["limitRestored"]))
	}
}

func (a *App) rotaPagar(w http.ResponseWriter, r *http.Request, u Usuario, rec Recurso) {
	m, err := corpo(w, r)
	if err != nil {
		falhar(w, err)
		return
	}
	conta, ok := m["accountId"].(string)
	categoria, _ := m["categoryId"].(string)
	valor := 0.0
	if v, informado := m["amount"]; informado {
		valor, _ = v.(float64)
		if valor < 0.01 || valor > maxReais {
			falhar(w, falha{400, "Valor inválido"})
			return
		}
	}
	if !ok {
		falhar(w, falha{400, "Informe a conta ou deixe-a vazia"})
		return
	}
	if err := a.pagar(u.ID, rec.Nome, r.PathValue("id"), conta, categoria, int64(math.Round(valor*100))); err != nil {
		falhar(w, err)
		return
	}
	w.WriteHeader(204)
}
