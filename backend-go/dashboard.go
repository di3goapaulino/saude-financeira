package main

import (
	"math"
	"strconv"
	"time"
)

// Centavos guarda dinheiro como inteiro, evitando os erros de arredondamento de float.
type Centavos int64

// MarshalJSON mantém o formato da API Java (número em reais).
func (c Centavos) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatFloat(float64(c)/100, 'f', 2, 64)), nil
}

func deReais(v float64) Centavos { return Centavos(math.Round(v * 100)) }

type Conta struct {
	ID, UserID, Name, Bank string
	Saldo                  Centavos
}

type Cartao struct {
	UserID             string
	Limite, Disponivel Centavos
}

type Emprestimo struct {
	UserID, Status string
	SaldoDevedor   Centavos
}

type Assinatura struct {
	UserID string
	Ativa  bool
	Valor  Centavos
}

type Transacao struct {
	UserID, Tipo string // INCOME | EXPENSE
	Valor        Centavos
	Data         time.Time
}

type Dados struct {
	Contas      []Conta
	Cartoes     []Cartao
	Emprestimos []Emprestimo
	Assinaturas []Assinatura
	Transacoes  []Transacao
}

type Resumo struct {
	CurrentBalance       Centavos `json:"currentBalance"`
	TotalDebt            Centavos `json:"totalDebt"`
	CreditCardDebt       Centavos `json:"creditCardDebt"`
	MonthlySubscriptions Centavos `json:"monthlySubscriptions"`
	MonthlyFixedExpenses Centavos `json:"monthlyFixedExpenses"`
	DailyAvailableAmount Centavos `json:"dailyAvailableAmount"`
}

// CalcularResumo porta DashboardService.getSummary. Diferença intencional:
// só transações EXPENSE contam como gasto (o Java soma também as receitas).
func CalcularResumo(d Dados, userID string, hoje time.Time) Resumo {
	var r Resumo
	for _, c := range d.Contas {
		if c.UserID == userID {
			r.CurrentBalance += c.Saldo
		}
	}
	for _, c := range d.Cartoes {
		if c.UserID == userID {
			r.CreditCardDebt += c.Limite - c.Disponivel
		}
	}
	r.TotalDebt = r.CreditCardDebt
	for _, e := range d.Emprestimos {
		if e.UserID == userID && e.Status == "ACTIVE" {
			r.TotalDebt += e.SaldoDevedor
		}
	}
	for _, a := range d.Assinaturas {
		if a.UserID == userID && a.Ativa {
			r.MonthlySubscriptions += a.Valor
		}
	}
	for _, t := range d.Transacoes {
		if t.UserID == userID && t.Tipo == "EXPENSE" &&
			t.Data.Year() == hoje.Year() && t.Data.Month() == hoje.Month() {
			r.MonthlyFixedExpenses += t.Valor
		}
	}
	ultimoDia := time.Date(hoje.Year(), hoje.Month()+1, 0, 0, 0, 0, 0, hoje.Location()).Day()
	dias := Centavos(ultimoDia - hoje.Day() + 1)
	r.DailyAvailableAmount = max(0, (r.CurrentBalance-r.MonthlyFixedExpenses-r.MonthlySubscriptions)/dias)
	return r
}
