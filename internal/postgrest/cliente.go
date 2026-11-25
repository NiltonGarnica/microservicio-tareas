// Package postgrest es un cliente HTTP mínimo para hablar con PostgREST.
// El microservicio Go nunca abre una conexión SQL: todo pasa por aquí.
package postgrest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNoDisponible indica que PostgREST no respondió (apagado, puerto equivocado...).
var ErrNoDisponible = errors.New("PostgREST no está disponible")

// Cliente guarda la URL base de PostgREST, por ejemplo http://localhost:3000.
type Cliente struct {
	base string
	http *http.Client
}

// Nuevo crea un cliente con un timeout razonable.
func Nuevo(base string) *Cliente {
	return &Cliente{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

// Base devuelve la URL de PostgREST (se usa en los mensajes de error).
func (c *Cliente) Base() string { return c.base }

// Respuesta es lo que devolvió PostgREST: código HTTP y cuerpo JSON.
type Respuesta struct {
	Status int
	Cuerpo []byte
}

// ErrorPG es el formato de error que devuelve PostgREST. Code suele ser el
// código SQLSTATE de PostgreSQL (23505 = duplicado, 23503 = clave foránea...).
type ErrorPG struct {
	Code    string  `json:"code"`
	Message string  `json:"message"`
	Details *string `json:"details"`
	Hint    *string `json:"hint"`
}

// Hacer envía una petición a /<tabla>?<consulta>.
//   - metodo: GET, POST, PATCH o DELETE.
//   - consulta: filtros de PostgREST, por ejemplo id=eq.5.
//   - cuerpo: datos a enviar como JSON (nil si no hay).
//
// Para POST, PATCH y DELETE pide "Prefer: return=representation" para que
// PostgREST devuelva las filas afectadas; así sabemos el ID generado o si
// el registro no existía (lista vacía).
func (c *Cliente) Hacer(ctx context.Context, metodo, tabla string, consulta url.Values, cuerpo any) (*Respuesta, error) {
	u := c.base + "/" + tabla
	if len(consulta) > 0 {
		u += "?" + consulta.Encode()
	}

	var lector io.Reader
	if cuerpo != nil {
		b, err := json.Marshal(cuerpo)
		if err != nil {
			return nil, err
		}
		lector = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, metodo, u, lector)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if metodo != http.MethodGet {
		req.Header.Set("Prefer", "return=representation")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w en %s: %v", ErrNoDisponible, c.base, err)
	}
	defer resp.Body.Close()

	datos, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: respuesta incompleta: %v", ErrNoDisponible, err)
	}
	return &Respuesta{Status: resp.StatusCode, Cuerpo: datos}, nil
}
