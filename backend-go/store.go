package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// Item é um registro de qualquer cadastro. Valores em dinheiro ficam em centavos.
type Item map[string]any

type Usuario struct {
	ID, Nome, Email string
	Sal, Hash       []byte
	Identidades     []string // "rede:id" de quem entra por rede social
}

type Banco struct {
	Usuarios []Usuario
	Itens    map[string][]Item // por recurso
}

// Store guarda tudo em um arquivo JSON. Serve ao MVP em uma única instância.
type Store struct {
	mu      sync.Mutex
	caminho string
	banco   Banco
}

func abrirStore(caminho string) (*Store, error) {
	s := &Store{caminho: caminho, banco: Banco{Itens: map[string][]Item{}}}
	b, err := os.ReadFile(caminho)
	if errors.Is(err, fs.ErrNotExist) {
		return s, os.MkdirAll(filepath.Dir(caminho), 0o700)
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.banco); err != nil {
		return nil, err
	}
	if s.banco.Itens == nil {
		s.banco.Itens = map[string][]Item{}
	}
	return s, nil
}

// alterar aplica f numa cópia e só a adota se for gravada com sucesso.
func (s *Store) alterar(f func(*Banco) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	atual, err := json.Marshal(s.banco)
	if err != nil {
		return err
	}
	var copia Banco
	if err := json.Unmarshal(atual, &copia); err != nil {
		return err
	}
	if err := f(&copia); err != nil {
		return err
	}
	novo, err := json.Marshal(copia)
	if err != nil {
		return err
	}
	tmp := s.caminho + ".tmp"
	if err := os.WriteFile(tmp, novo, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.caminho); err != nil {
		return err
	}
	s.banco = copia
	return nil
}

// ler entrega o banco atual; f não deve modificá-lo.
func (s *Store) ler(f func(Banco)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s.banco)
}

func (s *Store) buscar(achou func(Usuario) bool) (Usuario, error) {
	var u Usuario
	s.ler(func(b Banco) {
		if i := slices.IndexFunc(b.Usuarios, achou); i >= 0 {
			u = b.Usuarios[i]
		}
	})
	return u, nil
}

func (s *Store) usuarioPorID(id string) (Usuario, error) {
	return s.buscar(func(u Usuario) bool { return u.ID == id })
}

func (s *Store) usuarioPorEmail(email string) (Usuario, error) {
	return s.buscar(func(u Usuario) bool { return email != "" && u.Email == email })
}

func (s *Store) usuarioPorIdentidade(identidade string) (Usuario, error) {
	return s.buscar(func(u Usuario) bool { return slices.Contains(u.Identidades, identidade) })
}

func (s *Store) criarUsuario(u Usuario, categorias []Item) error {
	return s.alterar(func(b *Banco) error {
		for _, x := range b.Usuarios {
			if (u.Email != "" && x.Email == u.Email) ||
				slices.ContainsFunc(u.Identidades, func(i string) bool { return slices.Contains(x.Identidades, i) }) {
				return errJaExiste
			}
		}
		b.Usuarios = append(b.Usuarios, u)
		b.Itens["categories"] = append(b.Itens["categories"], categorias...)
		return nil
	})
}

// No arquivo, o filtro por usuário é feito pelas próprias regras (doUsuario).
func (s *Store) lerDe(_ string, f func(Banco)) error {
	s.ler(f)
	return nil
}

func (s *Store) alterarDe(_ string, f func(*Banco) error) error { return s.alterar(f) }

func (b Banco) doUsuario(recurso, userID string) []Item {
	out := []Item{}
	for _, it := range b.Itens[recurso] {
		if it["userId"] == userID {
			out = append(out, it)
		}
	}
	return out
}

// centavos lê um valor numérico tanto recém-criado (int64) quanto vindo do JSON (float64).
func centavos(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case float64:
		return int64(n)
	}
	return 0
}
