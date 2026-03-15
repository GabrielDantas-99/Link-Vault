package handler

import (
	"crypto/rand"
	"encoding/json"
	"log"
	"math/big"
	"net/http"
	"net/url"
)

const slugChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// writeJSON serializa v como JSON e escreve na resposta com o status informado.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("writeJSON encode error: %v", err)
	}
}

// writeError escreve uma resposta de erro padronizada.
//
// Formato: {"error": "mensagem"}
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// decodeJSON lê e decodifica o body da requisição em dst.
// Retorna false e já escreve a resposta de erro se falhar.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "body JSON inválido")
		return false
	}
	return true
}

// generateSlug gera um slug aleatório com o comprimento informado
// usando crypto/rand para garantir aleatoriedade segura.
func generateSlug(length int) (string, error) {
	result := make([]byte, length)
	max := big.NewInt(int64(len(slugChars)))

	for i := range result {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		result[i] = slugChars[n.Int64()]
	}

	return string(result), nil
}

// isValidURL verifica se a string é uma URL válida com esquema http ou https.
func isValidURL(raw string) bool {
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}