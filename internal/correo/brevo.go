// Package correo envía emails con la API HTTP de Brevo.
//
//	POST https://api.brevo.com/v3/smtp/email
//	Header: api-key: xkeysib-...
//
// Aunque la ruta se llama "smtp", es una API HTTP normal (JSON): Brevo se
// encarga de entregar el correo por SMTP a Gmail/Outlook/etc.
package correo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrNoConfigurado: falta BREVO_API_KEY o BREVO_SENDER_EMAIL en el .env.
var ErrNoConfigurado = errors.New("Brevo no está configurado (falta BREVO_API_KEY o BREVO_SENDER_EMAIL)")

// Cliente guarda la API key y el remitente ("from").
type Cliente struct {
	url            string
	clave          string
	remitente      string // correo verificado en Brevo
	nombreRemitent string // ej. "Jhoel"
	http           *http.Client
}

func Nuevo(url, clave, remitente, nombre string) *Cliente {
	return &Cliente{url: url, clave: strings.TrimSpace(clave), remitente: strings.TrimSpace(remitente),
		nombreRemitent: nombre, http: &http.Client{Timeout: 20 * time.Second}}
}

// Configurado indica si hay API key y remitente.
func (c *Cliente) Configurado() bool { return c != nil && c.clave != "" && c.remitente != "" }

// Remitente devuelve "Nombre <correo>" (para guardarlo en la base).
func (c *Cliente) Remitente() string { return fmt.Sprintf("%s <%s>", c.nombreRemitent, c.remitente) }

// Mensaje es un correo a una persona.
type Mensaje struct {
	Para       string
	NombrePara string
	Asunto     string
	HTML       string
	Texto      string
}

// ErrorBrevo guarda el código HTTP que devolvió Brevo.
type ErrorBrevo struct {
	Status int
	Msg    string
}

func (e *ErrorBrevo) Error() string { return e.Msg }

// Enviar manda el correo y devuelve el messageId que asigna Brevo.
func (c *Cliente) Enviar(ctx context.Context, m Mensaje) (string, error) {
	if !c.Configurado() {
		return "", ErrNoConfigurado
	}
	cuerpo, _ := json.Marshal(map[string]any{
		"sender":      map[string]string{"name": c.nombreRemitent, "email": c.remitente},
		"to":          []map[string]string{{"email": m.Para, "name": m.NombrePara}},
		"subject":     m.Asunto,
		"htmlContent": m.HTML,
		"textContent": m.Texto,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(cuerpo))
	req.Header.Set("api-key", c.clave)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", &ErrorBrevo{Status: 0, Msg: "no se pudo conectar con Brevo: " + err.Error()}
	}
	defer resp.Body.Close()
	datos, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))

	var r struct {
		MessageID string `json:"messageId"`
		Code      string `json:"code"`
		Message   string `json:"message"`
	}
	_ = json.Unmarshal(datos, &r)
	if resp.StatusCode >= 300 {
		msg := r.Message
		if msg == "" {
			msg = strings.TrimSpace(string(datos))
		}
		return "", &ErrorBrevo{Status: resp.StatusCode, Msg: fmt.Sprintf("Brevo respondió %d (%s): %s", resp.StatusCode, r.Code, msg)}
	}
	return r.MessageID, nil
}
