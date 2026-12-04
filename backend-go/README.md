# Saúde Financeira — MVP em Go

Cadastro e login, CRUD (lançamentos, contas, cartões, empréstimos, assinaturas,
orçamentos e categorias) e dashboard como página inicial. Requer Go 1.24+.

    cd backend-go
    go test ./...
    go run .          # abra http://127.0.0.1:8083

Os dados ficam em `data/banco.json` (fora do git).

Variáveis opcionais: `ADDR`, `DATA_DIR`, `JWT_SECRET` (32+ caracteres),
`COOKIE_SECURE=1` (publicação com HTTPS fora do Heroku).

## Login com Google, Facebook e X

Cada botão aparece só quando a rede tem credenciais nas variáveis de ambiente.
Crie um app no painel de desenvolvedor de cada uma e cadastre o endereço de retorno
`BASE_URL/api/auth/REDE/callback` (`google`, `facebook` ou `x`).

| Rede | Painel | Variáveis |
|---|---|---|
| Google | console.cloud.google.com (cliente OAuth, aplicativo web) | `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` |
| Facebook | developers.facebook.com (Facebook Login) | `FACEBOOK_CLIENT_ID`, `FACEBOOK_CLIENT_SECRET` |
| X | developer.x.com (OAuth 2.0, cliente confidencial) | `X_CLIENT_ID`, `X_CLIENT_SECRET` |

`BASE_URL` é `http://127.0.0.1:8083` por padrão. No Heroku, use a URL `https://` do app.
Se o painel recusar o endereço local, tente `BASE_URL=http://localhost:8083`.
Nunca grave segredos no repositório.

Contas de redes diferentes, ou com senha, não são unidas automaticamente.

## Publicar no Heroku (somente demonstração)

**Os dados são apagados a cada reinício ou deploy do dyno**, porque ficam em
arquivo. Não use dados reais. O cadastro é aberto a quem tiver o endereço.

Na raiz do repositório, na branch `mvp/go`:

    heroku login
    heroku create NOME-DO-APP
    heroku buildpacks:set heroku/go
    heroku config:set JWT_SECRET="$(openssl rand -hex 32)" GOVERSION=go1.26
    git subtree push --prefix backend-go heroku main
    heroku open

O `subtree push` envia só a pasta `backend-go`, que vira a raiz do app.
Use um app novo; o app do backend Java não deve ser reaproveitado.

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
