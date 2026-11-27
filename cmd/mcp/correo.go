package main

// Herramientas de correo (Brevo) para la IA. Llaman a la API Go, que solo
// envía a usuarios ACTIVOS y guarda cada envío en la tabla emails.

import (
	"context"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type EnviarCorreoArgs struct {
	UsuarioID int64  `json:"usuario_id" jsonschema:"ID del usuario destinatario (debe estar activo)"`
	Asunto    string `json:"asunto" jsonschema:"asunto del correo"`
	Mensaje   string `json:"mensaje" jsonschema:"texto COMPLETO del correo; puede usar Markdown (tablas, listas, títulos, negritas), que se convierte a HTML"`
	TareaID   *int64 `json:"tarea_id,omitempty" jsonschema:"ID de la tarea relacionada (opcional)"`
	Correo    string `json:"correo_destino,omitempty" jsonschema:"correo al que enviar si el usuario pide uno distinto al guardado (opcional)"`
}

type NotificarTareaArgs struct {
	TareaID int64  `json:"tarea_id" jsonschema:"ID de la tarea; se avisa al usuario asignado"`
	Correo  string `json:"correo_destino,omitempty" jsonschema:"correo al que enviar el aviso si es distinto al guardado del usuario (opcional)"`
}

func registrarCorreo(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{
		Name: "enviar_correo",
		Description: "Envía un correo (Brevo) a un usuario activo y lo registra. Llama a POST /api/v1/email. " +
			"El mensaje admite Markdown: las tablas, listas y negritas llegan con formato. " +
			"Si te piden mandar un resultado (una tabla, una comparativa), copia el contenido COMPLETO, no un resumen.",
	}, enviarCorreo)
	mcp.AddTool(s, &mcp.Tool{
		Name: "notificar_tarea",
		Description: "Envía por correo al usuario asignado los datos de una tarea. Llama a POST /api/v1/task/{id}/notify. " +
			"Al crear o reasignar una tarea la API ya avisa sola al correo GUARDADO del usuario; usa esta herramienta " +
			"con correo_destino cuando el usuario pida enviarlo a otro correo.",
	}, notificarTarea)
}

func enviarCorreo(ctx context.Context, _ *mcp.CallToolRequest, a EnviarCorreoArgs) (*mcp.CallToolResult, any, error) {
	cuerpo := map[string]any{"user_id": a.UsuarioID, "subject": a.Asunto, "message": a.Mensaje}
	if a.TareaID != nil {
		cuerpo["task_id"] = *a.TareaID
	}
	if a.Correo != "" {
		cuerpo["to_email"] = a.Correo
	}
	return llamarAPI(ctx, http.MethodPost, "/email", cuerpo), nil, nil
}

func notificarTarea(ctx context.Context, _ *mcp.CallToolRequest, a NotificarTareaArgs) (*mcp.CallToolResult, any, error) {
	var cuerpo any
	if a.Correo != "" {
		cuerpo = map[string]any{"to_email": a.Correo}
	}
	return llamarAPI(ctx, http.MethodPost, fmt.Sprintf("/task/%d/notify", a.TareaID), cuerpo), nil, nil
}
