# Uso: .\rodar-local.ps1          sobe o banco e o app
#      .\rodar-local.ps1 testar   roda os testes no PostgreSQL
param([string]$Acao = "")
Set-Location $PSScriptRoot

function Executar([scriptblock]$Comando) {
    & $Comando
    if ($LASTEXITCODE -ne 0) { throw "Falhou: $Comando" }
}

Executar { docker compose up -d --wait }

if (-not (Select-String -Path go.mod -Pattern "jackc/pgx" -Quiet)) {
    Write-Host "Baixando o driver do PostgreSQL..."
    Executar { go get github.com/jackc/pgx/v5@latest }
    Executar { go mod tidy }
}

if ($Acao -eq "testar") {
    $env:TEST_DATABASE_URL = "postgres://saude:saude_local@127.0.0.1:5433/saude_test?sslmode=disable"
    try { Executar { go test -count=1 ./... } } finally { Remove-Item Env:TEST_DATABASE_URL }
} else {
    $env:DATABASE_URL = "postgres://saude:saude_local@127.0.0.1:5433/saude?sslmode=disable"
    try { Executar { go run . } } finally { Remove-Item Env:DATABASE_URL }
}
