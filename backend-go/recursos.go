package main

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

type Campo struct {
	Nome     string  `json:"name"`
	Rotulo   string  `json:"label"`
	Tipo     string  `json:"type"` // text, money, int, date, bool, select, category, account
	Min      int64   `json:"min,omitempty"`
	Max      int64   `json:"max,omitempty"`
	Opcoes   []Opcao `json:"options,omitempty"`
	Padrao   any     `json:"default,omitempty"`
	Negativo bool    `json:"negative,omitempty"`
}

type Opcao struct {
	Valor  string `json:"value"`
	Rotulo string `json:"label"`
}

type Recurso struct {
	Nome   string  `json:"name"`
	Titulo string  `json:"title"`
	Campos []Campo `json:"fields"`
}

func texto(n, r string) Campo    { return Campo{Nome: n, Rotulo: r, Tipo: "text"} }
func dinheiro(n, r string) Campo { return Campo{Nome: n, Rotulo: r, Tipo: "money"} }
func inteiro(n, r string, min, max int64) Campo {
	return Campo{Nome: n, Rotulo: r, Tipo: "int", Min: min, Max: max}
}

// recursos define os cadastros; a API e as telas são geradas a partir daqui.
var recursos = []Recurso{
	{"transactions", "Lançamentos", []Campo{
		texto("description", "Descrição"), dinheiro("amount", "Valor"),
		{Nome: "type", Rotulo: "Tipo", Tipo: "select", Opcoes: []Opcao{{"EXPENSE", "Despesa"}, {"INCOME", "Receita"}}},
		{Nome: "categoryId", Rotulo: "Categoria", Tipo: "category"},
		{Nome: "date", Rotulo: "Data", Tipo: "date"},
		{Nome: "accountId", Rotulo: "Conta", Tipo: "account"},
	}},
	{"accounts", "Contas", []Campo{
		texto("name", "Nome"), texto("bank", "Banco"),
		{Nome: "currentBalance", Rotulo: "Saldo atual", Tipo: "money", Negativo: true},
	}},
	{"cards", "Cartões", []Campo{
		texto("name", "Nome"), texto("brand", "Bandeira"),
		dinheiro("limitAmount", "Limite"), dinheiro("availableLimit", "Limite disponível"),
		inteiro("closingDay", "Dia de fechamento", 1, 31), inteiro("dueDay", "Dia de vencimento", 1, 31),
	}},
	{"loans", "Empréstimos", []Campo{
		texto("name", "Nome"), texto("institution", "Instituição"),
		dinheiro("remainingBalance", "Saldo devedor"), dinheiro("monthlyInstallment", "Parcela mensal"),
		inteiro("remainingInstallments", "Parcelas restantes", 0, 600),
	}},
	{"subscriptions", "Assinaturas", []Campo{
		texto("name", "Nome"), dinheiro("amount", "Valor mensal"),
		inteiro("billingDay", "Dia da cobrança", 1, 31),
		{Nome: "active", Rotulo: "Ativa", Tipo: "bool", Padrao: true},
	}},
	{"budgets", "Orçamentos", []Campo{
		inteiro("month", "Mês", 1, 12), inteiro("year", "Ano", 2000, 2100),
		dinheiro("plannedIncome", "Receita prevista"), dinheiro("plannedExpense", "Despesa prevista"),
	}},
	{"categories", "Categorias", []Campo{texto("name", "Nome")}},
}

func achar(nome string) (Recurso, bool) {
	for _, r := range recursos {
		if r.Nome == nome {
			return r, true
		}
	}
	return Recurso{}, false
}

const maxReais = 1e12

// validar converte a entrada da API (reais) para o formato guardado (centavos).
// Campos desconhecidos, como id e userId, são descartados.
func (r Recurso) validar(in map[string]any) (Item, error) {
	out := Item{}
	for _, c := range r.Campos {
		v := in[c.Nome]
		erro := fmt.Errorf("Campo %q inválido", c.Rotulo)
		switch c.Tipo {
		case "account": // opcional: sem conta, o saldo não muda
			s, ok := v.(string)
			if v != nil && !ok {
				return nil, erro
			}
			out[c.Nome] = s
		case "text", "select", "date", "category":
			s, ok := v.(string)
			s = strings.TrimSpace(s)
			if !ok || s == "" || strings.ContainsRune(s, 0) || utf8.RuneCountInString(s) > 120 {
				return nil, erro
			}
			if c.Tipo == "date" {
				if _, err := time.Parse(time.DateOnly, s); err != nil {
					return nil, erro
				}
			}
			if c.Tipo == "select" && s != c.Opcoes[0].Valor && s != c.Opcoes[1].Valor {
				return nil, erro
			}
			out[c.Nome] = s
		case "money":
			n, ok := v.(float64)
			if !ok || math.Abs(n) > maxReais || (n < 0 && !c.Negativo) {
				return nil, erro
			}
			out[c.Nome] = int64(math.Round(n * 100))
		case "int":
			n, ok := v.(float64)
			if !ok || n != math.Trunc(n) || n < float64(c.Min) || n > float64(c.Max) {
				return nil, erro
			}
			out[c.Nome] = int64(n)
		case "bool":
			b, ok := v.(bool)
			if !ok {
				return nil, erro
			}
			out[c.Nome] = b
		}
	}
	if r.Nome == "cards" && centavos(out["availableLimit"]) > centavos(out["limitAmount"]) {
		return nil, fmt.Errorf("O limite disponível não pode ser maior que o limite")
	}
	return out, nil
}

// saida devolve o item com dinheiro em reais e sem o dono.
func (r Recurso) saida(it Item) Item {
	out := Item{"id": it["id"]}
	if it["paidKind"] != nil {
		out["paidKind"] = it["paidKind"]
	}
	for _, c := range r.Campos {
		if c.Tipo == "money" {
			out[c.Nome] = float64(centavos(it[c.Nome])) / 100
		} else {
			out[c.Nome] = it[c.Nome]
		}
	}
	return out
}
