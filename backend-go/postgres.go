package main

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

//go:embed sql/001_schema.sql
var esquema string

type tipoColuna int

const (
	colTexto    tipoColuna = iota
	colInteiro             // BIGINT
	colBool                //
	colData                // DATE, tratada como "AAAA-MM-DD"
	colRef                 // texto opcional: "" vira NULL
	colOpcTexto            // ausente vira NULL
	colOpcInt              // ausente vira NULL
)

type coluna struct {
	chave, nome string
	tipo        tipoColuna
}

type tabela struct {
	nome    string // igual ao nome do recurso
	colunas []coluna
}

// tabelas está na ordem de gravação: quem é referenciado vem primeiro.
var tabelas = []tabela{
	{"categories", []coluna{{"name", "name", colTexto}}},
	{"accounts", []coluna{{"name", "name", colTexto}, {"bank", "bank", colTexto}, {"currentBalance", "current_balance", colInteiro}}},
	{"cards", []coluna{{"name", "name", colTexto}, {"brand", "brand", colTexto}, {"limitAmount", "limit_amount", colInteiro},
		{"availableLimit", "available_limit", colInteiro}, {"closingDay", "closing_day", colInteiro}, {"dueDay", "due_day", colInteiro}}},
	{"loans", []coluna{{"name", "name", colTexto}, {"institution", "institution", colTexto}, {"remainingBalance", "remaining_balance", colInteiro},
		{"monthlyInstallment", "monthly_installment", colInteiro}, {"remainingInstallments", "remaining_installments", colInteiro}}},
	{"subscriptions", []coluna{{"name", "name", colTexto}, {"amount", "amount", colInteiro}, {"billingDay", "billing_day", colInteiro}, {"active", "active", colBool}}},
	{"budgets", []coluna{{"month", "month", colInteiro}, {"year", "year", colInteiro}, {"plannedIncome", "planned_income", colInteiro}, {"plannedExpense", "planned_expense", colInteiro}}},
	{"transactions", []coluna{{"description", "description", colTexto}, {"amount", "amount", colInteiro}, {"type", "type", colTexto},
		{"categoryId", "category_id", colTexto}, {"date", "date", colData}, {"accountId", "account_id", colRef},
		{"paidKind", "paid_kind", colOpcTexto}, {"paidId", "paid_id", colOpcTexto}, {"debtReduced", "debt_reduced", colOpcInt},
		{"installmentsReduced", "installments_reduced", colOpcInt}, {"limitRestored", "limit_restored", colOpcInt}}},
}

// valores converte o item para os parâmetros SQL, na ordem das colunas.
func (t tabela) valores(it Item) []any {
	out := make([]any, len(t.colunas))
	for i, c := range t.colunas {
		v := it[c.chave]
		switch {
		case c.tipo == colRef && v == "":
			v = nil
		case v != nil && (c.tipo == colInteiro || c.tipo == colOpcInt):
			v = centavos(v)
		}
		out[i] = v
	}
	return out
}

type Postgres struct{ db *sql.DB }

const prazo = 15 * time.Second

// abrirPostgres conecta e cria as tabelas que faltarem.
func abrirPostgres(url string) (*Postgres, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, errors.New("DATABASE_URL inválida")
	}
	db.SetMaxOpenConns(5)
	db.SetConnMaxIdleTime(time.Minute)
	ctx, cancelar := context.WithTimeout(context.Background(), prazo)
	defer cancelar()
	var semComentarios []string
	for _, linha := range strings.Split(esquema, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(linha), "--") {
			semComentarios = append(semComentarios, linha)
		}
	}
	for _, comando := range strings.Split(strings.Join(semComentarios, "\n"), ";") {
		if strings.TrimSpace(comando) == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, comando); err != nil {
			db.Close()
			return nil, fmt.Errorf("preparando o banco: %w", err)
		}
	}
	return &Postgres{db}, nil
}

func (p *Postgres) transacao(f func(context.Context, *sql.Tx) error) error {
	ctx, cancelar := context.WithTimeout(context.Background(), prazo)
	defer cancelar()
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *Postgres) buscarUsuario(condicao, valor string) (Usuario, error) {
	ctx, cancelar := context.WithTimeout(context.Background(), prazo)
	defer cancelar()
	var u Usuario
	err := p.db.QueryRowContext(ctx,
		"SELECT id, name, email, password_salt, password_hash FROM users WHERE "+condicao, valor).
		Scan(&u.ID, &u.Nome, &u.Email, &u.Sal, &u.Hash)
	if errors.Is(err, sql.ErrNoRows) {
		return Usuario{}, nil
	}
	return u, err
}

func (p *Postgres) usuarioPorID(id string) (Usuario, error) { return p.buscarUsuario("id = $1", id) }

func (p *Postgres) usuarioPorEmail(email string) (Usuario, error) {
	if email == "" {
		return Usuario{}, nil
	}
	return p.buscarUsuario("email = $1", email)
}

func (p *Postgres) usuarioPorIdentidade(identidade string) (Usuario, error) {
	return p.buscarUsuario("id = (SELECT user_id FROM user_identities WHERE identity = $1)", identidade)
}

// inserirUnico devolve errJaExiste quando uma restrição de unicidade barra a linha.
func inserirUnico(ctx context.Context, tx *sql.Tx, comando string, args ...any) error {
	r, err := tx.ExecContext(ctx, comando+" ON CONFLICT DO NOTHING", args...)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err == nil && n == 0 {
		return errJaExiste
	}
	return err
}

func (p *Postgres) criarUsuario(u Usuario, categorias []Item) error {
	return p.transacao(func(ctx context.Context, tx *sql.Tx) error {
		err := inserirUnico(ctx, tx,
			"INSERT INTO users (id, name, email, password_salt, password_hash) VALUES ($1, $2, $3, $4, $5)",
			u.ID, u.Nome, u.Email, u.Sal, u.Hash)
		if err != nil {
			return err
		}
		for _, identidade := range u.Identidades {
			if err := inserirUnico(ctx, tx, "INSERT INTO user_identities (identity, user_id) VALUES ($1, $2)", identidade, u.ID); err != nil {
				return err
			}
		}
		return gravar(ctx, tx, u.ID, Banco{}, Banco{Itens: map[string][]Item{"categories": categorias}})
	})
}

func carregar(ctx context.Context, tx *sql.Tx, userID string) (Banco, error) {
	b := Banco{Itens: map[string][]Item{}}
	for _, t := range tabelas {
		nomes := []string{"id"}
		for _, c := range t.colunas {
			if c.tipo == colData {
				nomes = append(nomes, "to_char("+c.nome+", 'YYYY-MM-DD')")
			} else {
				nomes = append(nomes, c.nome)
			}
		}
		linhas, err := tx.QueryContext(ctx,
			"SELECT "+strings.Join(nomes, ", ")+" FROM "+t.nome+" WHERE user_id = $1 ORDER BY seq", userID)
		if err != nil {
			return b, err
		}
		defer linhas.Close()
		for linhas.Next() {
			var id string
			destinos := []any{&id}
			for _, c := range t.colunas {
				switch c.tipo {
				case colInteiro, colOpcInt:
					destinos = append(destinos, new(sql.NullInt64))
				case colBool:
					destinos = append(destinos, new(sql.NullBool))
				default:
					destinos = append(destinos, new(sql.NullString))
				}
			}
			if err := linhas.Scan(destinos...); err != nil {
				return b, err
			}
			it := Item{"id": id, "userId": userID}
			for i, c := range t.colunas {
				switch v := destinos[i+1].(type) {
				case *sql.NullInt64:
					if v.Valid {
						it[c.chave] = v.Int64
					}
				case *sql.NullBool:
					it[c.chave] = v.Bool
				case *sql.NullString:
					if v.Valid || c.tipo == colRef {
						it[c.chave] = v.String
					}
				}
			}
			b.Itens[t.nome] = append(b.Itens[t.nome], it)
		}
		if err := linhas.Err(); err != nil {
			return b, err
		}
	}
	return b, nil
}

func porID(itens []Item) map[any]Item {
	m := map[any]Item{}
	for _, it := range itens {
		m[it["id"]] = it
	}
	return m
}

// gravar leva ao banco apenas a diferença entre antes e depois.
func gravar(ctx context.Context, tx *sql.Tx, userID string, antes, depois Banco) error {
	// Exclusões primeiro, começando por quem referencia os outros.
	for i := len(tabelas) - 1; i >= 0; i-- {
		nome := tabelas[i].nome
		ficam := porID(depois.Itens[nome])
		for _, it := range antes.Itens[nome] {
			if _, ok := ficam[it["id"]]; !ok {
				if _, err := tx.ExecContext(ctx, "DELETE FROM "+nome+" WHERE id = $1 AND user_id = $2", it["id"], userID); err != nil {
					return err
				}
			}
		}
	}
	for _, t := range tabelas {
		existiam := porID(antes.Itens[t.nome])
		for _, it := range depois.Itens[t.nome] {
			valores := t.valores(it)
			anterior, existia := existiam[it["id"]]
			if existia && slices.Equal(valores, t.valores(anterior)) {
				continue
			}
			nomes, marcas := []string{}, []string{}
			for i, c := range t.colunas {
				marca := fmt.Sprintf("$%d", i+1)
				if c.tipo == colData {
					marca += "::text::date"
				}
				nomes, marcas = append(nomes, c.nome), append(marcas, marca)
			}
			n := len(t.colunas)
			var comando string
			if existia {
				pares := make([]string, n)
				for i := range pares {
					pares[i] = nomes[i] + " = " + marcas[i]
				}
				comando = fmt.Sprintf("UPDATE %s SET %s WHERE id = $%d AND user_id = $%d", t.nome, strings.Join(pares, ", "), n+1, n+2)
			} else {
				comando = fmt.Sprintf("INSERT INTO %s (%s, id, user_id) VALUES (%s, $%d, $%d)",
					t.nome, strings.Join(nomes, ", "), strings.Join(marcas, ", "), n+1, n+2)
			}
			if _, err := tx.ExecContext(ctx, comando, append(valores, it["id"], userID)...); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *Postgres) lerDe(userID string, f func(Banco)) error {
	return p.transacao(func(ctx context.Context, tx *sql.Tx) error {
		// Todas as tabelas são lidas no mesmo instante.
		if _, err := tx.ExecContext(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY"); err != nil {
			return err
		}
		b, err := carregar(ctx, tx, userID)
		if err == nil {
			f(b)
		}
		return err
	})
}

func (p *Postgres) alterarDe(userID string, f func(*Banco) error) error {
	return p.transacao(func(ctx context.Context, tx *sql.Tx) error {
		// O bloqueio do usuário enfileira gravações simultâneas dele.
		var id string
		if err := tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id = $1 FOR UPDATE", userID).Scan(&id); err != nil {
			return err
		}
		antes, err := carregar(ctx, tx, userID)
		if err != nil {
			return err
		}
		depois := Banco{Itens: map[string][]Item{}}
		for nome, itens := range antes.Itens {
			for _, it := range itens {
				depois.Itens[nome] = append(depois.Itens[nome], maps.Clone(it))
			}
		}
		if err := f(&depois); err != nil {
			return err
		}
		return gravar(ctx, tx, userID, antes, depois)
	})
}
