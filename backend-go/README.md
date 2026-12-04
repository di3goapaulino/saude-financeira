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

- Disponível por dia = (saldo − pendências) ÷ dias restantes no mês.
- Pendências: assinaturas ativas e parcelas sem pagamento no mês, mais o valor
  usado nos cartões.
- "Pagar" cria uma despesa com a data de hoje. Parcela reduz o saldo devedor e as
  parcelas restantes (sem separar juros); fatura libera o limite.
- Pagamento de fatura não entra nas despesas do mês (as compras já entram).
- Excluir o lançamento desfaz o pagamento. Pagamentos não são editáveis.
- Lançamento com conta atualiza o saldo: receita soma, despesa subtrai.
  Editar ou excluir o lançamento corrige o saldo.
- Lançamento sem conta (ex.: compra no cartão) não altera saldo.
- Lançamento com data futura não pode ser vinculado a uma conta.
- Editar o saldo de uma conta serve como ajuste manual.

## Limites do MVP

Arquivo JSON em vez de MongoDB (uma instância só); sem recuperação de senha,
sem IR e sem IA. Não é compatível com os dados do backend Java.
