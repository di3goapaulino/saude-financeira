package main

import "errors"

// Armazem é o que a aplicação precisa da persistência. Há duas implementações:
// arquivo JSON (padrão) e PostgreSQL (quando DATABASE_URL está definida).
type Armazem interface {
	// As buscas devolvem um Usuario vazio quando não encontram.
	usuarioPorID(id string) (Usuario, error)
	usuarioPorEmail(email string) (Usuario, error)
	usuarioPorIdentidade(identidade string) (Usuario, error)
	// criarUsuario devolve errJaExiste se o e-mail ou a identidade já existirem.
	criarUsuario(u Usuario, categorias []Item) error
	// lerDe e alterarDe trabalham só com os dados de um usuário.
	// alterarDe grava tudo ou nada.
	lerDe(userID string, f func(Banco)) error
	alterarDe(userID string, f func(*Banco) error) error
}

var errJaExiste = errors.New("usuário já existe")
