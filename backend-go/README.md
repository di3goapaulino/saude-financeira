# Piloto em Go

Experimento ao lado do backend Java. Usa só a biblioteca padrão e dados em memória.

    cd backend-go
    go test ./...
    go run .          # mostra um token e sobe em http://localhost:8083

    curl -H "Authorization: Bearer TOKEN" http://localhost:8083/api/dashboard/summary
    curl -H "Authorization: Bearer TOKEN" http://localhost:8083/api/accounts/1

Coberto: resumo do dashboard e consulta de conta por ID.
Falta: MongoDB, cadastro/login (bcrypt) e os demais endpoints.

Diferenças em relação ao Java:
- dinheiro em centavos (inteiro);
- só despesas (EXPENSE) entram nos gastos do mês;
- conta só é visível ao dono;
- sem segredo JWT padrão no código;
- datas no fuso America/Sao_Paulo.

Os tokens deste piloto ainda não são intercambiáveis com os do Java
(o Java trata o segredo como Base64).
