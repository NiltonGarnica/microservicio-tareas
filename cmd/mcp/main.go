// Servidor MCP (stdio) que expone herramientas para un asistente de IA.
// Cada herramienta llama a la API Go por HTTP; nunca toca PostgREST ni
// PostgreSQL directamente.
//
// Flujo: cliente MCP -> este servidor -> API Go -> PostgREST -> PostgreSQL
//
// SDK usado: github.com/modelcontextprotocol/go-sdk (SDK oficial de MCP para Go).
//
// IMPORTANTE: por stdio, la salida estándar (stdout) la usa el protocolo MCP.
// Por eso los mensajes de diagnóstico van a stderr (el paquete log ya lo hace).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NiltonGarnica/microservicio-tareas/internal/config"
)

var (
	apiBase    string
	clienteAPI = &http.Client{Timeout: 10 * time.Second}
)

// ---------- Parámetros de cada herramienta ----------
// El SDK genera el JSON Schema a partir de estos structs.
// Campos sin "omitempty" son obligatorios; con "omitempty", opcionales.
// La etiqueta jsonschema es la descripción que ve el asistente.

type CrearProyectoArgs struct {
	Nombre        string `json:"nombre" jsonschema:"nombre del proyecto"`
	Codigo        string `json:"codigo" jsonschema:"código único del proyecto, máximo 20 caracteres (ej. PRJ-001)"`
	ResponsableID int64  `json:"responsable_id" jsonschema:"ID del usuario responsable (owner) del proyecto"`
	Descripcion   string `json:"descripcion,omitempty" jsonschema:"descripción del proyecto (opcional)"`
}

type CrearTareaArgs struct {
	Titulo      string `json:"titulo" jsonschema:"título de la tarea"`
	ProyectoID  int64  `json:"proyecto_id" jsonschema:"ID del proyecto al que pertenece la tarea"`
	CreadoPorID int64  `json:"creado_por_id" jsonschema:"ID del usuario que crea la tarea"`
	UsuarioID   *int64 `json:"usuario_id,omitempty" jsonschema:"ID del usuario asignado (opcional; si se omite queda sin asignar)"`
	Prioridad   string `json:"prioridad,omitempty" jsonschema:"prioridad: baja, media o alta (opcional; por defecto media)"`
}

type ListarTareasArgs struct {
	ProyectoID *int64 `json:"proyecto_id,omitempty" jsonschema:"filtrar por ID de proyecto (opcional)"`
	Estado     string `json:"estado,omitempty" jsonschema:"filtrar por estado: pendiente, en_progreso o completada (opcional)"`
}

func main() {
	config.CargarEnv(".env")
	apiBase = strings.TrimRight(config.Obtener("API_BASE_URL", "http://localhost:8080/api/v1"), "/")

	servidor := mcp.NewServer(&mcp.Implementation{Name: "tareas-mcp", Version: "1.0.0"}, nil)

	mcp.AddTool(servidor, &mcp.Tool{
		Name:        "crear_proyecto",
		Description: "Crea un proyecto nuevo con su código y su responsable. Llama a POST /api/v1/project.",
	}, crearProyecto)

	mcp.AddTool(servidor, &mcp.Tool{
		Name:        "crear_tarea",
		Description: "Crea una tarea en un proyecto, opcionalmente asignada a un usuario. Llama a POST /api/v1/task.",
	}, crearTarea)

	mcp.AddTool(servidor, &mcp.Tool{
		Name:        "listar_tareas",
		Description: "Lista tareas, con filtros opcionales por proyecto y estado. Llama a GET /api/v1/task.",
	}, listarTareas)

	// CRUD completo sobre los 7 recursos (ver genericas.go).
	registrarGenericas(servidor)

	// Leer páginas web con Lightpanda (ver busqueda.go).
	registrarBusqueda(servidor)

	// Correos con Brevo (ver correo.go).
	registrarCorreo(servidor)

	log.Printf("servidor MCP 'tareas-mcp' iniciado por stdio; API Go: %s", apiBase)
	if err := servidor.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}

// ---------- Herramientas ----------

// Los parámetros de las herramientas están en español (como en el enunciado);
// aquí se traducen a los campos de la API (en inglés, como las tablas).

func crearProyecto(ctx context.Context, _ *mcp.CallToolRequest, a CrearProyectoArgs) (*mcp.CallToolResult, any, error) {
	cuerpo := map[string]any{"name": a.Nombre, "code": a.Codigo, "owner_id": a.ResponsableID}
	if a.Descripcion != "" {
		cuerpo["description"] = a.Descripcion
	}
	return llamarAPI(ctx, http.MethodPost, "/project", cuerpo), nil, nil
}

func crearTarea(ctx context.Context, _ *mcp.CallToolRequest, a CrearTareaArgs) (*mcp.CallToolResult, any, error) {
	cuerpo := map[string]any{"title": a.Titulo, "project_id": a.ProyectoID, "created_by_user_id": a.CreadoPorID}
	if a.UsuarioID != nil {
		cuerpo["assigned_to_user_id"] = *a.UsuarioID
	}
	if a.Prioridad != "" {
		cuerpo["priority"] = a.Prioridad
	}
	return llamarAPI(ctx, http.MethodPost, "/task", cuerpo), nil, nil
}

func listarTareas(ctx context.Context, _ *mcp.CallToolRequest, a ListarTareasArgs) (*mcp.CallToolResult, any, error) {
	q := url.Values{}
	if a.ProyectoID != nil {
		q.Set("project_id", fmt.Sprint(*a.ProyectoID))
	}
	if a.Estado != "" {
		q.Set("status", a.Estado)
	}
	ruta := "/task"
	if len(q) > 0 {
		ruta += "?" + q.Encode()
	}
	return llamarAPI(ctx, http.MethodGet, ruta, nil), nil, nil
}

// ---------- Llamada HTTP a la API Go ----------

// llamarAPI hace la petición y SIEMPRE devuelve un resultado MCP.
// Si algo falla, el resultado lleva IsError=true y un texto explicativo,
// para que el asistente se lo cuente al usuario en vez de inventar datos.
func llamarAPI(ctx context.Context, metodo, ruta string, cuerpo any) *mcp.CallToolResult {
	var lector io.Reader
	if cuerpo != nil {
		b, _ := json.Marshal(cuerpo)
		lector = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, apiBase+ruta, lector)
	if err != nil {
		return resultadoError("no se pudo armar la petición: " + err.Error())
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := clienteAPI.Do(req)
	if err != nil {
		return resultadoError(fmt.Sprintf(
			"No se pudo conectar con la API Go en %s. ¿Está corriendo (air)? Detalle: %v", apiBase, err))
	}
	defer resp.Body.Close()
	datos, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 300 {
		var e struct {
			Error   string `json:"error"`
			Detalle string `json:"detalle"`
		}
		_ = json.Unmarshal(datos, &e)
		msg := fmt.Sprintf("La API Go respondió %d en %s %s: %s", resp.StatusCode, metodo, ruta, e.Error)
		if e.Detalle != "" {
			msg += " (" + e.Detalle + ")"
		}
		return resultadoError(msg)
	}

	// Éxito: devolvemos el JSON con sangría para que sea legible.
	var bonito bytes.Buffer
	if json.Indent(&bonito, datos, "", "  ") != nil {
		bonito.Reset()
		bonito.Write(datos)
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: bonito.String()}},
	}
}

func resultadoError(msg string) *mcp.CallToolResult {
	log.Print(msg)
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}
}
