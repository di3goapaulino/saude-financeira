package main

import (
	"slices"
	"strings"
	"time"
)

type Fatia struct {
	Nome  string  `json:"name"`
	Valor float64 `json:"amount"`
}

type Orcamento struct {
	Receita float64 `json:"plannedIncome"`
	Despesa float64 `json:"plannedExpense"`
}

type Painel struct {
	Saldo        float64     `json:"currentBalance"`
	Receitas     float64     `json:"monthIncome"`
	Despesas     float64     `json:"monthExpense"`
	DividaTotal  float64     `json:"totalDebt"`
	DividaCartao float64     `json:"creditCardDebt"`
	Parcelas     float64     `json:"loanInstallments"`
	Assinaturas  float64     `json:"monthlySubscriptions"`
	Compromissos float64     `json:"pendingCommitments"`
	PorDia       float64     `json:"dailyAvailableAmount"`
	Orcamento    *Orcamento  `json:"budget"`
	Categorias   []Fatia     `json:"expensesByCategory"`
	Alertas      []string    `json:"alerts"`
	Pendentes    []Pendencia `json:"pending"`
}

func reais(c int64) float64 { return float64(c) / 100 }

func calcularPainel(b Banco, userID string, hoje time.Time) Painel {
	var saldo, receitas, despesas, cartao, emprestimos, parcelas, assinaturas, aCobrar int64
	mes := hoje.Format("2006-01")
	pendentes := []Pendencia{}
	pendente := func(tipo string, it Item, valor int64) {
		nome, _ := it["name"].(string)
		id, _ := it["id"].(string)
		pendentes = append(pendentes, Pendencia{tipo, id, nome, reais(valor)})
		aCobrar += valor
	}
	for _, c := range b.doUsuario("accounts", userID) {
		saldo += centavos(c["currentBalance"])
	}
	for _, c := range b.doUsuario("cards", userID) {
		usado := centavos(c["limitAmount"]) - centavos(c["availableLimit"])
		cartao += usado
		if usado > 0 {
			pendente("cards", c, usado)
		}
	}
	for _, e := range b.doUsuario("loans", userID) {
		if devedor := centavos(e["remainingBalance"]); devedor > 0 {
			emprestimos += devedor
			parcelas += centavos(e["monthlyInstallment"])
			if !pagoNoMes(b, userID, "loans", e["id"], mes) {
				pendente("loans", e, centavos(e["monthlyInstallment"]))
			}
		}
	}
	ultimoDia := time.Date(hoje.Year(), hoje.Month()+1, 0, 0, 0, 0, 0, hoje.Location()).Day()
	for _, a := range b.doUsuario("subscriptions", userID) {
		if a["active"] != true {
			continue
		}
		assinaturas += centavos(a["amount"])
		if !pagoNoMes(b, userID, "subscriptions", a["id"], mes) {
			pendente("subscriptions", a, centavos(a["amount"]))
		}
	}
	nomes := map[any]string{}
	for _, c := range b.doUsuario("categories", userID) {
		nomes[c["id"]], _ = c["name"].(string)
	}
	porCategoria := map[string]int64{}
	for _, t := range b.doUsuario("transactions", userID) {
		data, _ := t["date"].(string)
		// Pagar a fatura não é uma nova despesa: as compras já foram lançadas.
		if !strings.HasPrefix(data, mes) || t["paidKind"] == "cards" {
			continue
		}
		if t["type"] == "INCOME" {
			receitas += centavos(t["amount"])
			continue
		}
		despesas += centavos(t["amount"])
		porCategoria[nomes[t["categoryId"]]] += centavos(t["amount"])
	}

	// Disponível por dia: o saldo menos o que ainda precisa ser pago.
	// Despesas já lançadas não são subtraídas de novo: o saldo informado já as reflete.
	compromissos := aCobrar
	dias := int64(ultimoDia - hoje.Day() + 1)

	p := Painel{
		Saldo: reais(saldo), Receitas: reais(receitas), Despesas: reais(despesas),
		DividaTotal: reais(cartao + emprestimos), DividaCartao: reais(cartao),
		Parcelas: reais(parcelas), Assinaturas: reais(assinaturas),
		Compromissos: reais(compromissos), PorDia: reais(max(0, (saldo-compromissos)/dias)),
		Categorias: []Fatia{}, Alertas: []string{}, Pendentes: pendentes,
	}
	for nome, v := range porCategoria {
		p.Categorias = append(p.Categorias, Fatia{nome, reais(v)})
	}
	slices.SortFunc(p.Categorias, func(a, b Fatia) int {
		if a.Valor != b.Valor {
			if a.Valor > b.Valor {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Nome, b.Nome)
	})
	for _, o := range b.doUsuario("budgets", userID) {
		if centavos(o["month"]) == int64(hoje.Month()) && centavos(o["year"]) == int64(hoje.Year()) {
			previsto := centavos(o["plannedExpense"])
			p.Orcamento = &Orcamento{reais(centavos(o["plannedIncome"])), reais(previsto)}
			if despesas > previsto {
				p.Alertas = append(p.Alertas, "As despesas do mês passaram do orçamento.")
			}
		}
	}
	if saldo < compromissos {
		p.Alertas = append(p.Alertas, "O saldo não cobre os compromissos pendentes.")
	}
	if receitas > 0 && despesas > receitas {
		p.Alertas = append(p.Alertas, "Neste mês você gastou mais do que recebeu.")
	}
	return p
}
