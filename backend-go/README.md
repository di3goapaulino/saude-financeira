# Saúde Financeira — MVP em Go

Cadastro e login, CRUD (lançamentos, contas, cartões, empréstimos, assinaturas,
orçamentos e categorias) e dashboard como página inicial. Requer Go 1.24+.

    cd backend-go
    go test ./...
    go run .          # abra http://127.0.0.1:8083

Os dados ficam em `data/banco.json` (fora do git).

Variáveis opcionais: `ADDR`, `DATA_DIR`, `JWT_SECRET` (32+ caracteres),
`COOKIE_SECURE=1` (obrigatório se publicado com HTTPS).

## Regras do dashboard

- Disponível por dia = (saldo − assinaturas a vencer − parcelas − fatura usada
  dos cartões) ÷ dias restantes no mês.
- Parcelas e cartões são sempre considerados pendentes (não há controle de pagamento).
- Lançamentos não alteram o saldo das contas; o saldo é informado pelo usuário.

## Limites do MVP

Arquivo JSON em vez de MongoDB (uma instância só); sem recuperação de senha,
sem IR e sem IA. Não é compatível com os dados do backend Java.
