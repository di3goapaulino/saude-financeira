# Saúde Financeira — MVP em Go

Cadastro e login, CRUD (lançamentos, contas, cartões, empréstimos, assinaturas,
orçamentos e categorias) e dashboard como página inicial. Requer Go 1.24+.

    cd backend-go
    go test ./...
    go run .          # abra http://127.0.0.1:8083

Os dados ficam em `data/banco.json` (fora do git).

Variáveis opcionais: `ADDR`, `DATA_DIR`, `JWT_SECRET` (32+ caracteres),
`COOKIE_SECURE=1` (publicação com HTTPS fora do Heroku).

## Login com Google e Facebook

Cada botão aparece só quando a rede tem credenciais nas variáveis de ambiente.
Crie um app no painel de desenvolvedor de cada uma e cadastre o endereço de retorno
`BASE_URL/api/auth/REDE/callback` (`google` ou `facebook`).

| Rede | Painel | Variáveis |
|---|---|---|
| Google | console.cloud.google.com (cliente OAuth, aplicativo web) | `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` |
| Facebook | developers.facebook.com (Facebook Login) | `FACEBOOK_CLIENT_ID`, `FACEBOOK_CLIENT_SECRET` |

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

## Rodar localmente com PostgreSQL

Requer Go 1.24+, Docker (com o Docker Desktop aberto) e internet na primeira vez.

    # Windows (PowerShell)
    powershell -ExecutionPolicy Bypass -File .\rodar-local.ps1
    powershell -ExecutionPolicy Bypass -File .\rodar-local.ps1 testar

    # Linux / macOS
    ./rodar-local.sh
    ./rodar-local.sh testar

Abra http://127.0.0.1:8083. Na primeira execução o script baixa o driver (pgx)
e altera `go.mod`/`go.sum`: **faça o commit dos dois**, sem isso o deploy falha.

- Banco: `127.0.0.1:5433`, usuário `saude`, senha `saude_local` (só para uso local).
- As tabelas (`sql/001_schema.sql`) são criadas quando o app inicia.
- Sem `DATABASE_URL`, os dados continuam em `data/banco.json`.
  Dados desse arquivo **não são migrados** para o banco.
- Parar o banco: `docker compose down`. Apagar os dados: `docker compose down -v`.
- Sem Docker: crie os bancos `saude` e `saude_test` no seu PostgreSQL e defina `DATABASE_URL`.
- O esquema não tem migrações: mudanças futuras em tabelas existentes pedirão um novo script.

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

PostgreSQL ou arquivo JSON, sem MongoDB; o limite de tentativas de login vale por instância; sem recuperação de senha,
sem IR e sem IA. Não é compatível com os dados do backend Java.
