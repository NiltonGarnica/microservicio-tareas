package main

// Herramientas genéricas: dan a la IA CRUD completo sobre los 7 recursos
// usando los MISMOS endpoints de la API Go (con sus mismas validaciones).
//
//	describir_api  -> qué recursos hay y qué campos aceptan (sale de recursos.go)
//	listar         -> GET    /api/v1/<recurso>?filtros
//	obtener        -> GET    /api/v1/<recurso>/{id}
//	crear          -> POST   /api/v1/<recurso>
//	actualizar     -> PATCH  /api/v1/<recurso>/{id}
//	eliminar       -> DELETE /api/v1/<recurso>/{id}
//	miembros       -> /api/v1/project/{id}/member[/{user_id}]

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NiltonGarnica/microservicio-tareas/internal/api"
)

const recursosValidos = "role, user, project, task, equipment, equipment-category, chat-session, llm-usage, search, email"

type ListarArgs struct {
	Recurso string            `json:"recurso" jsonschema:"recurso: role, user, project, task, equipment, equipment-category, chat-session, llm-usage (consumo de tokens), search (páginas leídas) o email (correos enviados)"`
	Filtros map[string]string `json:"filtros,omitempty" jsonschema:"filtros opcionales, por ejemplo {\"status\":\"pendiente\",\"project_id\":\"1\"} (ver describir_api)"`
}

type PorIDArgs struct {
	Recurso string `json:"recurso" jsonschema:"recurso: role, user, project, task, equipment, equipment-category, chat-session, llm-usage (consumo de tokens), search (páginas leídas) o email (correos enviados)"`
	ID      int64  `json:"id" jsonschema:"ID del registro"`
}

type CrearArgs struct {
	Recurso string         `json:"recurso" jsonschema:"recurso: role, user, project, task, equipment, equipment-category, chat-session, llm-usage (consumo de tokens), search (páginas leídas) o email (correos enviados)"`
	Datos   map[string]any `json:"datos" jsonschema:"campos del registro en JSON; los obligatorios están en describir_api"`
}

type ActualizarArgs struct {
	Recurso string         `json:"recurso" jsonschema:"recurso: role, user, project, task, equipment, equipment-category, chat-session, llm-usage (consumo de tokens), search (páginas leídas) o email (correos enviados)"`
	ID      int64          `json:"id" jsonschema:"ID del registro a modificar"`
	Datos   map[string]any `json:"datos" jsonschema:"solo los campos que cambian, por ejemplo {\"status\":\"completada\"}"`
}

type MiembrosArgs struct {
	ProyectoID int64  `json:"proyecto_id" jsonschema:"ID del proyecto"`
	Accion     string `json:"accion" jsonschema:"listar, agregar, cambiar_rol o quitar"`
	UsuarioID  int64  `json:"usuario_id,omitempty" jsonschema:"ID del usuario (para agregar, cambiar_rol o quitar)"`
	Rol        string `json:"rol,omitempty" jsonschema:"lider, miembro u observador (para agregar o cambiar_rol)"`
}

func registrarGenericas(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "describir_api",
		Description: "Describe los recursos (tablas) disponibles, sus campos, cuáles son obligatorios, valores válidos y filtros. Úsala primero si no sabes qué campos enviar."},
		describirAPI)
	mcp.AddTool(s, &mcp.Tool{Name: "listar",
		Description: "Lista los registros de un recurso, con filtros opcionales. GET /api/v1/<recurso>."}, listar)
	mcp.AddTool(s, &mcp.Tool{Name: "obtener",
		Description: "Obtiene un registro por su ID. GET /api/v1/<recurso>/{id}."}, obtener)
	mcp.AddTool(s, &mcp.Tool{Name: "crear",
		Description: "Crea un registro en cualquier recurso (usuarios, roles, proyectos, tareas, equipos, categorías). POST /api/v1/<recurso>."}, crear)
	mcp.AddTool(s, &mcp.Tool{Name: "actualizar",
		Description: "Modifica campos de un registro por ID. PATCH /api/v1/<recurso>/{id}."}, actualizar)
	mcp.AddTool(s, &mcp.Tool{Name: "eliminar",
		Description: "Elimina un registro por ID. DELETE /api/v1/<recurso>/{id}. Falla con 409 si otros registros dependen de él."}, eliminar)
	mcp.AddTool(s, &mcp.Tool{Name: "miembros",
		Description: "Gestiona los miembros de un proyecto (tabla project_members): listar, agregar, cambiar_rol o quitar."}, miembros)
}

// recursoValido evita que la IA invente rutas.
func recursoValido(r string) (string, *mcp.CallToolResult) {
	r = strings.TrimSpace(r)
	for _, rec := range api.Recursos {
		if rec.Ruta == r {
			return r, nil
		}
	}
	return "", resultadoError(fmt.Sprintf("recurso %q no existe; usa uno de: %s", r, recursosValidos))
}

func describirAPI(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	type campo struct {
		Nombre      string   `json:"nombre"`
		Tipo        string   `json:"tipo"`
		Obligatorio bool     `json:"obligatorio,omitempty"`
		Valores     []string `json:"valores,omitempty"`
	}
	type recurso struct {
		Recurso string   `json:"recurso"`
		Tabla   string   `json:"tabla"`
		Campos  []campo  `json:"campos"`
		Filtros []string `json:"filtros,omitempty"`
	}
	tipos := map[api.Tipo]string{api.Texto: "texto", api.Email: "correo", api.Password: "contraseña (mín. 8)",
		api.Entero: "ID numérico", api.Enum: "uno de valores", api.Fecha: "fecha AAAA-MM-DD",
		api.Booleano: "true/false", api.ObjetoJSON: "objeto JSON", api.Contador: "número >= 0"}

	var salida []recurso
	for _, r := range append(append([]api.Recurso{}, api.Recursos...), api.Miembros) {
		d := recurso{Recurso: r.Ruta, Tabla: r.Tabla}
		for _, c := range r.Campos {
			d.Campos = append(d.Campos, campo{Nombre: c.Nombre, Tipo: tipos[c.Tipo], Obligatorio: c.Obligatorio, Valores: c.Valores})
		}
		for _, f := range r.Filtros {
			d.Filtros = append(d.Filtros, f.Nombre)
		}
		salida = append(salida, d)
	}
	b, _ := json.MarshalIndent(salida, "", "  ")
	texto := string(b) + "\n\nNota: los miembros se gestionan con la herramienta 'miembros'."
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: texto}}}, nil, nil
}

func listar(ctx context.Context, _ *mcp.CallToolRequest, a ListarArgs) (*mcp.CallToolResult, any, error) {
	r, mal := recursoValido(a.Recurso)
	if mal != nil {
		return mal, nil, nil
	}
	ruta := "/" + r
	if len(a.Filtros) > 0 {
		q := url.Values{}
		for k, v := range a.Filtros {
			q.Set(k, v)
		}
		ruta += "?" + q.Encode()
	}
	return llamarAPI(ctx, http.MethodGet, ruta, nil), nil, nil
}

func obtener(ctx context.Context, _ *mcp.CallToolRequest, a PorIDArgs) (*mcp.CallToolResult, any, error) {
	r, mal := recursoValido(a.Recurso)
	if mal != nil {
		return mal, nil, nil
	}
	return llamarAPI(ctx, http.MethodGet, fmt.Sprintf("/%s/%d", r, a.ID), nil), nil, nil
}

func crear(ctx context.Context, _ *mcp.CallToolRequest, a CrearArgs) (*mcp.CallToolResult, any, error) {
	r, mal := recursoValido(a.Recurso)
	if mal != nil {
		return mal, nil, nil
	}
	return llamarAPI(ctx, http.MethodPost, "/"+r, a.Datos), nil, nil
}

func actualizar(ctx context.Context, _ *mcp.CallToolRequest, a ActualizarArgs) (*mcp.CallToolResult, any, error) {
	r, mal := recursoValido(a.Recurso)
	if mal != nil {
		return mal, nil, nil
	}
	return llamarAPI(ctx, http.MethodPatch, fmt.Sprintf("/%s/%d", r, a.ID), a.Datos), nil, nil
}

func eliminar(ctx context.Context, _ *mcp.CallToolRequest, a PorIDArgs) (*mcp.CallToolResult, any, error) {
	r, mal := recursoValido(a.Recurso)
	if mal != nil {
		return mal, nil, nil
	}
	return llamarAPI(ctx, http.MethodDelete, fmt.Sprintf("/%s/%d", r, a.ID), nil), nil, nil
}

func miembros(ctx context.Context, _ *mcp.CallToolRequest, a MiembrosArgs) (*mcp.CallToolResult, any, error) {
	base := fmt.Sprintf("/project/%d/member", a.ProyectoID)
	switch a.Accion {
	case "listar":
		return llamarAPI(ctx, http.MethodGet, base, nil), nil, nil
	case "agregar":
		datos := map[string]any{"user_id": a.UsuarioID}
		if a.Rol != "" {
			datos["role"] = a.Rol
		}
		return llamarAPI(ctx, http.MethodPost, base, datos), nil, nil
	case "cambiar_rol":
		return llamarAPI(ctx, http.MethodPatch, fmt.Sprintf("%s/%d", base, a.UsuarioID), map[string]any{"role": a.Rol}), nil, nil
	case "quitar":
		return llamarAPI(ctx, http.MethodDelete, fmt.Sprintf("%s/%d", base, a.UsuarioID), nil), nil, nil
	}
	return resultadoError("accion no válida; usa listar, agregar, cambiar_rol o quitar"), nil, nil
}
