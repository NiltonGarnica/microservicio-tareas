package main

// Proveedores de LLM y el "switch" automático entre ellos.
//
// OpenRouter usa el formato de OpenAI (/chat/completions con "tools").
// Gemini usa su API NATIVA (models/<modelo>:generateContent), porque las keys
// nuevas de AI Studio ("AQ.") no funcionan en su endpoint compatible con OpenAI.
// El historial se guarda siempre en formato OpenAI y se traduce para Gemini
// (ver gemini.go).
//
// Si el proveedor actual responde 429 (sin cupo), 5xx o no se puede conectar,
// el chat pasa al siguiente proveedor que tenga clave y te avisa.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/NiltonGarnica/microservicio-tareas/internal/config"
)

type proveedor struct {
	Nombre string
	URL    string
	Clave  string
	Modelo string
}

// errorLLM guarda el código HTTP para decidir si conviene cambiar de proveedor.
type errorLLM struct {
	Status int
	Msg    string
}

func (e *errorLLM) Error() string { return e.Msg }

// cargarProveedores lee del entorno (.env) los proveedores que tengan clave,
// en el orden de LLM_ORDEN (por defecto: openrouter,gemini).
func cargarProveedores() []*proveedor {
	todos := map[string]*proveedor{
		"openrouter": {
			Nombre: "openrouter",
			URL:    config.Obtener("OPENROUTER_URL", "https://openrouter.ai/api/v1/chat/completions"),
			Clave:  config.Obtener("OPENROUTER_API_KEY", ""),
			Modelo: config.Obtener("OPENROUTER_MODEL", "openrouter/free"),
		},
		"gemini": {
			Nombre: "gemini",
			URL:    config.Obtener("GEMINI_URL", "https://generativelanguage.googleapis.com/v1beta"),
			Clave:  config.Obtener("GEMINI_API_KEY", ""),
			Modelo: config.Obtener("GEMINI_MODEL", "gemini-flash-latest"),
		},
	}
	var lista []*proveedor
	for _, nombre := range strings.Split(config.Obtener("LLM_ORDEN", "openrouter,gemini"), ",") {
		if p, ok := todos[strings.TrimSpace(strings.ToLower(nombre))]; ok && p.Clave != "" {
			lista = append(lista, p)
		}
	}
	return lista
}

// conviene cambiar si el proveedor no tiene cupo, falla por su lado o no responde.
func convieneCambiar(err error) bool {
	var e *errorLLM
	if errors.As(err, &e) {
		return e.Status == 0 || e.Status == http.StatusTooManyRequests || e.Status >= 500 ||
			e.Status == http.StatusPaymentRequired
	}
	return false
}

// preguntarConReintentos reintenta en el MISMO proveedor cuando está saturado
// (503) o no responde, esperando 3 y 6 segundos. Si sigue fallando, devuelve el
// error y el switch decide si cambiar de proveedor.
func preguntarConReintentos(ctx context.Context, p *proveedor, historial []mensaje, herramientas []herramienta) (mensaje, error) {
	espera := 3 * time.Second
	for intento := 1; ; intento++ {
		inicio := time.Now()
		m, u, err := preguntar(ctx, p, historial, herramientas)
		contadorTokens.registrar(p, u, m, err, time.Since(inicio)) // contador de tokens (tokens.go)

		var e *errorLLM
		saturado := errors.As(err, &e) && (e.Status == http.StatusServiceUnavailable || e.Status == 0)
		if !saturado || intento == 3 {
			return m, err
		}
		fmt.Printf("  [reintento] %s saturado, nuevo intento en %v...\n", p.Nombre, espera)
		select {
		case <-time.After(espera):
		case <-ctx.Done():
			return m, err
		}
		espera *= 2
	}
}

// preguntar envía el historial y las herramientas al proveedor.
func preguntar(ctx context.Context, p *proveedor, historial []mensaje, herramientas []herramienta) (mensaje, uso, error) {
	if p.Nombre == "gemini" {
		return preguntarGemini(ctx, p, historial, herramientas)
	}
	tools := herramientas
	// max_tokens limita el largo de la respuesta. Sin él, OpenRouter reserva el
	// máximo del modelo (ej. 65536) y con poco crédito responde 402.
	maxTokens, _ := strconv.Atoi(config.Obtener("LLM_MAX_TOKENS", "4096"))
	cuerpo, _ := json.Marshal(map[string]any{
		"model":      p.Modelo,
		"messages":   historial,
		"tools":      tools,
		"max_tokens": maxTokens,
	})
	ctx, cancelar := context.WithTimeout(ctx, 120*time.Second)
	defer cancelar()

	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, p.URL, bytes.NewReader(cuerpo))
	req.Header.Set("Authorization", "Bearer "+p.Clave)
	req.Header.Set("Content-Type", "application/json")
	if p.Nombre == "openrouter" {
		req.Header.Set("X-Title", "microservicio-tareas")
	}

	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return mensaje{}, uso{}, &errorLLM{Status: 0, Msg: fmt.Sprintf("no se pudo conectar con %s: %v", p.Nombre, err)}
	}
	defer r.Body.Close()
	datos, _ := io.ReadAll(r.Body)

	var resp respuestaLLM
	if err := json.Unmarshal(datos, &resp); err != nil {
		return mensaje{}, uso{}, &errorLLM{Status: r.StatusCode, Msg: fmt.Sprintf("%s respondió %d: %s", p.Nombre, r.StatusCode, recortar(string(datos)))}
	}
	if resp.Error != nil || r.StatusCode >= 300 {
		msg := ""
		if resp.Error != nil {
			msg = resp.Error.Message
		}
		return mensaje{}, uso{}, &errorLLM{Status: r.StatusCode, Msg: fmt.Sprintf("%s respondió %d: %s", p.Nombre, r.StatusCode, msg)}
	}
	if len(resp.Choices) == 0 {
		return mensaje{}, uso{}, &errorLLM{Status: 502, Msg: fmt.Sprintf("%s no devolvió respuesta: %s", p.Nombre, recortar(string(datos)))}
	}
	m := resp.Choices[0].Message
	m.Role = "assistant"
	modelo := resp.Model
	if modelo == "" {
		modelo = p.Modelo
	}
	if len(m.ToolCalls) == 0 {
		fmt.Printf("[%s · %s]\n", p.Nombre, modelo)
	}
	u := uso{Modelo: modelo}
	if resp.Usage != nil {
		u.Entrada, u.Salida = resp.Usage.PromptTokens, resp.Usage.CompletionTokens
	}
	return m, u, nil
}

func recortar(s string) string {
	if len(s) > 300 {
		return s[:300] + "..."
	}
	return s
}
