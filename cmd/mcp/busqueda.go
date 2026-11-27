package main

// Herramienta buscar_web: la IA le pasa una URL, la API Go la abre con
// Lightpanda (POST /api/v1/search) y aquí se devuelve un RESUMEN corto.
// No se manda todo el texto de la página para no gastar demasiados tokens.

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
		Name: "buscar_web",
		Description: "Abre una página web con el navegador Lightpanda y devuelve su título, un extracto del texto y sus enlaces. " +
			"La búsqueda queda guardada (recurso 'search'). Llama a POST /api/v1/search.",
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
		ID      int64                         `json:"id"`
		URL     string                        `json:"final_url"`
		Title   string                        `json:"title"`
		Content string                        `json:"content"`
		Total   int                           `json:"links_count"`
		Enlaces []struct{ Texto, URL string } `json:"links"`
	}
	_ = json.Unmarshal(datos, &s)

	var sb strings.Builder
	fmt.Fprintf(&sb, "Búsqueda %d guardada.\nTítulo: %s\nURL: %s\n\nExtracto del texto:\n%s\n\nEnlaces (%d en total, se muestran hasta 30):\n",
		s.ID, s.Title, s.URL, recortarTexto(s.Content, 3000), s.Total)
	for i, e := range s.Enlaces {
		if i == 30 {
			break
		}
		fmt.Fprintf(&sb, "- %s → %s\n", e.Texto, e.URL)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: sb.String()}}}, nil, nil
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
