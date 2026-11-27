package main

// Contador de tokens.
//
// Cada respuesta del modelo trae cuántos tokens gastó:
//   - OpenRouter: "usage": {"prompt_tokens", "completion_tokens"}
//   - Gemini:     "usageMetadata": {"promptTokenCount", "candidatesTokenCount", ...}
//
// Este archivo:
//  1. muestra en la terminal los tokens de cada llamada y el total de la sesión,
//  2. los guarda en la base de datos usando TU PROPIA API:
//     POST /api/v1/chat-session  (al abrir el chat)
//     POST /api/v1/llm-usage     (por cada llamada al modelo)
//
// Si la API no responde, el chat sigue funcionando: solo deja de guardar.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/NiltonGarnica/microservicio-tareas/internal/config"
)

// uso son los tokens de UNA llamada al modelo.
type uso struct {
	Modelo  string
	Entrada int // prompt: instrucciones + herramientas + historial
	Salida  int // respuesta del modelo
}

type contador struct {
	api      string
	sesionID int64
	guardar  bool // false si la API no respondió al iniciar
	pregunta string

	llamadas, entrada, salida int
}

// contadorTokens es único para todo el chat (se usa desde proveedores.go).
var contadorTokens = &contador{}

var clienteContador = &http.Client{Timeout: 5 * time.Second}

// iniciar crea la sesión de chat en la base de datos.
func (c *contador) iniciar() {
	c.api = strings.TrimRight(config.Obtener("API_BASE_URL", "http://localhost:8080/api/v1"), "/")
	cuerpo := map[string]any{}
	if uid := config.Obtener("CHAT_USER_ID", ""); uid != "" { // opcional: quién está chateando
		var n int64
		if _, err := fmt.Sscan(uid, &n); err == nil {
			cuerpo["user_id"] = n
		}
	}
	var sesion struct {
		ID int64 `json:"id"`
	}
	if err := c.post("/chat-session", cuerpo, &sesion); err != nil {
		fmt.Printf("[tokens] no se guardarán en la base (%v); solo se mostrarán aquí\n", err)
		return
	}
	c.sesionID, c.guardar = sesion.ID, true
	fmt.Printf("[tokens] sesión de chat %d (se guarda en /api/v1/llm-usage)\n", c.sesionID)
}

// registrar muestra y guarda una llamada al modelo (exitosa o fallida).
func (c *contador) registrar(p *proveedor, u uso, m mensaje, err error, latencia time.Duration) {
	estado := "ok"
	if err != nil {
		var e *errorLLM
		if errors.As(err, &e) && e.Status > 0 {
			estado = fmt.Sprintf("error_%d", e.Status)
		} else {
			estado = "error_conexion"
		}
	}
	modelo := u.Modelo
	if modelo == "" {
		modelo = p.Modelo
	}

	if err == nil {
		c.llamadas++
		c.entrada += u.Entrada
		c.salida += u.Salida
		fmt.Printf("  [tokens] entrada %d · salida %d · total sesión %d (%d llamadas)\n",
			u.Entrada, u.Salida, c.entrada+c.salida, c.llamadas)
	}

	if !c.guardar {
		return
	}
	var herramienta any // null = respuesta final
	if len(m.ToolCalls) > 0 {
		nombres := make([]string, len(m.ToolCalls))
		for i, ll := range m.ToolCalls {
			nombres[i] = ll.Function.Name
		}
		h := strings.Join(nombres, ",")
		if len(h) > 50 {
			h = h[:50]
		}
		herramienta = h
	}
	registro := map[string]any{
		"session_id":        c.sesionID,
		"provider":          p.Nombre,
		"model":             recortarA(modelo, 100),
		"prompt_tokens":     u.Entrada,
		"completion_tokens": u.Salida,
		"tool_called":       herramienta,
		"user_message":      c.pregunta,
		"status":            estado,
		"latency_ms":        latencia.Milliseconds(),
	}
	if err := c.post("/llm-usage", registro, nil); err != nil {
		fmt.Printf("  [tokens] no se pudo guardar el registro: %v\n", err)
	}
}

// resumen para el comando /tokens.
func (c *contador) resumen() {
	fmt.Printf("Sesión %d: %d llamadas · entrada %d · salida %d · total %d tokens\n",
		c.sesionID, c.llamadas, c.entrada, c.salida, c.entrada+c.salida)
	if c.guardar {
		fmt.Printf("Detalle: GET %s/llm-usage?session_id=%d\n", c.api, c.sesionID)
	}
}

func (c *contador) post(ruta string, cuerpo any, destino any) error {
	b, _ := json.Marshal(cuerpo)
	resp, err := clienteContador.Post(c.api+ruta, "application/json", bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("API Go no disponible")
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("la API respondió %d: %s", resp.StatusCode, e.Error)
	}
	if destino != nil {
		return json.NewDecoder(resp.Body).Decode(destino)
	}
	return nil
}

func recortarA(s string, n int) string {
	if len([]rune(s)) > n {
		return string([]rune(s)[:n])
	}
	return s
}
