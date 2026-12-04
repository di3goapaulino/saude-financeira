package main

// ajustarSaldo aplica (sinal 1) ou desfaz (sinal -1) o efeito de um lançamento
// na conta vinculada. Lançamentos sem conta não alteram saldo.
func ajustarSaldo(b *Banco, lancamento Item, sinal int64) {
	valor := sinal * centavos(lancamento["amount"])
	if lancamento["type"] == "EXPENSE" {
		valor = -valor
	}
	for _, conta := range b.doUsuario("accounts", lancamento["userId"].(string)) {
		if conta["id"] == lancamento["accountId"] {
			conta["currentBalance"] = centavos(conta["currentBalance"]) + valor
		}
	}
}

func temConta(it Item) bool {
	id, _ := it["accountId"].(string)
	return id != ""
}
