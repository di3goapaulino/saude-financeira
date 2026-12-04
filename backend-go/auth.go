package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var errToken = errors.New("token inválido")

var b64 = base64.RawURLEncoding

const iteracoes = 600_000

func hashSenha(senha string, sal []byte) []byte {
	h, err := pbkdf2.Key(sha256.New, senha, sal, iteracoes, 32)
	if err != nil {
		panic(err)
	}
	return h
}

func novaSenha(senha string) (sal, hash []byte) {
	sal = make([]byte, 16)
	rand.Read(sal)
	return sal, hashSenha(senha, sal)
}

func assinar(msg string, chave []byte) []byte {
	h := hmac.New(sha256.New, chave)
	h.Write([]byte(msg))
	return h.Sum(nil)
}

func gerarToken(userID string, chave []byte, exp time.Time) string {
	claims, _ := json.Marshal(map[string]any{"sub": userID, "exp": exp.Unix()})
	msg := b64.EncodeToString([]byte(`{"alg":"HS256"}`)) + "." + b64.EncodeToString(claims)
	return msg + "." + b64.EncodeToString(assinar(msg, chave))
}

// validarToken aceita somente HS256 e exige assinatura e expiração válidas.
func validarToken(token string, chave []byte, agora time.Time) (string, error) {
	p := strings.Split(token, ".")
	if len(p) != 3 {
		return "", errToken
	}
	var header struct{ Alg string }
	var claims struct {
		Sub string
		Exp int64
	}
	h, err1 := b64.DecodeString(p[0])
	c, err2 := b64.DecodeString(p[1])
	s, err3 := b64.DecodeString(p[2])
	if errors.Join(err1, err2, err3) != nil ||
		json.Unmarshal(h, &header) != nil || header.Alg != "HS256" ||
		!hmac.Equal(s, assinar(p[0]+"."+p[1], chave)) ||
		json.Unmarshal(c, &claims) != nil ||
		claims.Sub == "" || agora.Unix() >= claims.Exp {
		return "", errToken
	}
	return claims.Sub, nil
}
