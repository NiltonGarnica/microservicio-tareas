package main

// Herramienta buscar_web: la IA le pasa una URL, la API Go la abre con
// Lightpanda (POST /api/v1/search) y aquí se devuelve la página EN MARKDOWN
// (títulos, listas, tablas y links). Con eso la IA puede responder preguntas
// sobre la página o comparar varias páginas (una llamada por URL).
// Se recorta a maxMarkdownIA caracteres para no gastar demasiados tokens.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type BuscarWebArgs struct {
	URL       string `json:"url" jsonschema:"dirección de la página a leer, con http:// o https://"`
	UsuarioID *int64 `json:"usuario_id,omitempty" jsonschema:"ID del usuario que pide la búsqueda (opcional)"`
}

func registrarBusqueda(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{
		Name: "leer_busqueda",
		Description: "Lee otra parte del contenido de una página que ya se abrió con buscar_web. " +
			"Las páginas largas se entregan por partes: si buscar_web dice 'parte 1 de N', usa esta herramienta " +
			"con el ID de la búsqueda y parte=2, 3... para seguir leyendo. Lee las partes que necesites para responder.",
	}, leerBusqueda)
	mcp.AddTool(s, &mcp.Tool{
		Name: "buscar_web",
		Description: "Abre una página web con el navegador Lightpanda y devuelve su contenido convertido a Markdown " +
			"(títulos, listas, tablas y links). Úsala para responder preguntas sobre una página (características, precios, datos) " +
			"y para comparar páginas: llámala una vez por cada URL. La búsqueda queda guardada (recurso 'search'). " +
			"Llama a POST /api/v1/search.",
	}, buscarWeb)
}

func buscarWeb(ctx context.Context, _ *mcp.CallToolRequest, a BuscarWebArgs) (*mcp.CallToolResult, any, error) {
	pedido := map[string]any{"url": a.URL}
	if a.UsuarioID != nil {
		pedido["created_by_user_id"] = *a.UsuarioID
	}
	b, _ := json.Marshal(pedido)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+"/search", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	resp, err := clienteBusqueda.Do(req)
	if err != nil {
		return resultadoError("No se pudo conectar con la API Go: " + err.Error()), nil, nil
	}
	defer resp.Body.Close()
	datos, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct{ Error, Detalle string }
		_ = json.Unmarshal(datos, &e)
		return resultadoError(fmt.Sprintf("La API Go respondió %d: %s (%s)", resp.StatusCode, e.Error, e.Detalle)), nil, nil
	}

	var s struct {
		ID       int64  `json:"id"`
		URL      string `json:"final_url"`
		Title    string `json:"title"`
		Content  string `json:"content"`
		Markdown string `json:"markdown"`
		Total    int    `json:"links_count"`
	}
	_ = json.Unmarshal(datos, &s)

	contenido := s.Markdown
	if strings.TrimSpace(contenido) == "" { // páginas raras o base sin la columna markdown
		contenido = s.Content
	}
	return textoResultado(parteBusqueda(s.ID, s.Title, s.URL, s.Total, contenido, 1)), nil, nil
}

// Cuánto Markdown recibe la IA en cada parte (~4000 tokens). Lo completo
// queda en la base; las páginas largas se leen por partes con leer_busqueda.
const maxMarkdownIA = 15000

type LeerBusquedaArgs struct {
	ID    int64 `json:"id" jsonschema:"ID de la búsqueda (lo devuelve buscar_web)"`
	Parte int   `json:"parte" jsonschema:"número de parte a leer, empezando en 1"`
}

func leerBusqueda(ctx context.Context, _ *mcp.CallToolRequest, a LeerBusquedaArgs) (*mcp.CallToolResult, any, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/search/%d", apiBase, a.ID), nil)
	resp, err := clienteBusqueda.Do(req)
	if err != nil {
		return resultadoError("No se pudo conectar con la API Go: " + err.Error()), nil, nil
	}
	defer resp.Body.Close()
	datos, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusNotFound {
		return resultadoError(fmt.Sprintf("No existe la búsqueda %d.", a.ID)), nil, nil
	}
	if resp.StatusCode >= 300 {
		return resultadoError(fmt.Sprintf("La API Go respondió %d: %s", resp.StatusCode, datos)), nil, nil
	}
	var s struct {
		ID       int64  `json:"id"`
		URL      string `json:"final_url"`
		Title    string `json:"title"`
		Content  string `json:"content"`
		Markdown string `json:"markdown"`
		Total    int    `json:"links_count"`
	}
	_ = json.Unmarshal(datos, &s)
	contenido := s.Markdown
	if strings.TrimSpace(contenido) == "" {
		contenido = s.Content
	}
	return textoResultado(parteBusqueda(s.ID, s.Title, s.URL, s.Total, contenido, a.Parte)), nil, nil
}

// parteBusqueda corta el contenido en partes de maxMarkdownIA caracteres y
// devuelve la parte pedida, avisando a la IA si quedan más.
func parteBusqueda(id int64, titulo, url string, enlaces int, contenido string, parte int) string {
	r := []rune(contenido)
	total := (len(r) + maxMarkdownIA - 1) / maxMarkdownIA
	if total == 0 {
		total = 1
	}
	if parte < 1 {
		parte = 1
	}
	if parte > total {
		return fmt.Sprintf("La búsqueda %d solo tiene %d parte(s).", id, total)
	}
	desde, hasta := (parte-1)*maxMarkdownIA, parte*maxMarkdownIA
	if hasta > len(r) {
		hasta = len(r)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Búsqueda %d guardada.\nTítulo: %s\nURL: %s\nEnlaces encontrados: %d\n", id, titulo, url, enlaces)
	fmt.Fprintf(&sb, "Contenido en Markdown: parte %d de %d (%d caracteres en total).\n\n", parte, total, len(r))
	sb.WriteString(string(r[desde:hasta]))
	if parte < total {
		fmt.Fprintf(&sb, "\n\n[La página continúa. Si la información que necesitas no está aquí, "+
			"llama a leer_busqueda con id=%d y parte=%d.]", id, parte+1)
	}
	return sb.String()
}

func textoResultado(t string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: t}}}
}

// Lightpanda puede tardar en cargar una página: más tiempo que las demás herramientas.
var clienteBusqueda = &http.Client{Timeout: 45 * time.Second}

func recortarTexto(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
