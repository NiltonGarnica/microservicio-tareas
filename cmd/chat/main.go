// Chat en la terminal con un modelo de OpenRouter que usa tus herramientas MCP.
//
// Este programa ES un cliente MCP (hace el papel de Claude Desktop):
//
//	tú -> cmd/chat -> OpenRouter (el modelo decide qué herramienta usar)
//	                -> servidor MCP (mcp-tareas.exe) -> API Go -> PostgREST -> PostgreSQL
//
// Uso (PowerShell, con air y Docker corriendo):
//
//	go build -o bin\mcp-tareas.exe .\cmd\mcp
//	$env:OPENROUTER_API_KEY = "sk-or-..."
//	go run .\cmd\chat
//
// Variables: OPENROUTER_API_KEY (obligatoria), OPENROUTER_MODEL (por defecto
// openrouter/free), API_BASE_URL (la usa el servidor MCP).
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NiltonGarnica/microservicio-tareas/internal/config"
)

const instrucciones = `Eres un asistente que administra un microservicio con 7 tablas:
roles (role), usuarios (user), proyectos (project), tareas (task), equipos (equipment),
categorías de equipo (equipment-category) y miembros de proyecto (herramienta miembros).
Usa SIEMPRE las herramientas para consultar, crear, modificar o eliminar; nunca inventes IDs ni resultados.
Si no sabes qué campos lleva un recurso, llama primero a describir_api.
Para ver "todas las tablas", llama a describir_api y luego a listar en cada recurso.
Si una herramienta devuelve un error, explícalo al usuario con claridad.
Responde en español y de forma breve.`

// ---------- Formato de mensajes de la API de OpenRouter (compatible con OpenAI) ----------

type mensaje struct {
	Role       string    `json:"role"`
	Content    string    `json:"content"`
	ToolCalls  []llamada `json:"tool_calls,omitempty"`
	ToolCallID string    `json:"tool_call_id,omitempty"`
}

type llamada struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"` // JSON en forma de texto
	} `json:"function"`
}

type herramienta struct {
	Type     string `json:"type"` // siempre "function"
	Function struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Parameters  any    `json:"parameters"` // el JSON Schema que da el servidor MCP
	} `json:"function"`
}

type respuestaOR struct {
	Model   string `json:"model"`
	Choices []struct {
		Message mensaje `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func main() {
	config.CargarEnv(".env")
	servidor := flag.String("servidor", `bin\mcp-tareas.exe`, "ruta del ejecutable del servidor MCP")
	flag.Parse()

	clave := config.Obtener("OPENROUTER_API_KEY", "")
	if clave == "" {
		log.Fatal(`falta OPENROUTER_API_KEY. En PowerShell: $env:OPENROUTER_API_KEY = "sk-or-..."`)
	}
	modelo := config.Obtener("OPENROUTER_MODEL", "openrouter/free")
	urlOR := config.Obtener("OPENROUTER_URL", "https://openrouter.ai/api/v1/chat/completions")

	ctx := context.Background()

	// 1) Iniciar el servidor MCP por stdio y conectarse (igual que Claude Desktop).
	cmd := exec.Command(*servidor)
	cmd.Stderr = io.Discard // los logs del servidor no ensucian el chat
	cliente := mcp.NewClient(&mcp.Implementation{Name: "chat-openrouter", Version: "1.0.0"}, nil)
	sesion, err := cliente.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		log.Fatalf("no se pudo iniciar el servidor MCP %q (¿lo compilaste con go build -o bin\\mcp-tareas.exe .\\cmd\\mcp?): %v", *servidor, err)
	}
	defer sesion.Close()

	// 2) Pedirle sus herramientas y traducirlas al formato de OpenRouter.
	lista, err := sesion.ListTools(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}
	var herramientas []herramienta
	var nombres []string
	for _, t := range lista.Tools {
		var h herramienta
		h.Type = "function"
		h.Function.Name = t.Name
		h.Function.Description = t.Description
		h.Function.Parameters = t.InputSchema
		herramientas = append(herramientas, h)
		nombres = append(nombres, t.Name)
	}

	fmt.Printf("Modelo: %s\nHerramientas MCP: %s\nEscribe tu pregunta (o 'salir').\n", modelo, strings.Join(nombres, ", "))

	historial := []mensaje{{Role: "system", Content: instrucciones}}
	entrada := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("\n> ")
		if !entrada.Scan() {
			return
		}
		texto := strings.TrimSpace(entrada.Text())
		if texto == "" {
			continue
		}
		if texto == "salir" {
			return
		}
		historial = append(historial, mensaje{Role: "user", Content: texto})

		// 3) Bucle: el modelo puede pedir varias herramientas antes de responder.
		for paso := 0; paso < 6; paso++ {
			resp, err := preguntar(ctx, urlOR, clave, modelo, historial, herramientas)
			if err != nil {
				fmt.Println("ERROR:", err)
				historial = historial[:len(historial)-1] // descartar la pregunta fallida
				break
			}
			historial = append(historial, resp)

			if len(resp.ToolCalls) == 0 { // respuesta final
				fmt.Println(resp.Content)
				break
			}

			// 4) Ejecutar en el servidor MCP cada herramienta que pidió el modelo.
			for _, ll := range resp.ToolCalls {
				resultado := ejecutar(ctx, sesion, ll, entrada)
				historial = append(historial, mensaje{Role: "tool", ToolCallID: ll.ID, Content: resultado})
			}
		}
	}
}

// preguntar envía el historial y las herramientas a OpenRouter.
func preguntar(ctx context.Context, urlOR, clave, modelo string, historial []mensaje, herramientas []herramienta) (mensaje, error) {
	cuerpo, _ := json.Marshal(map[string]any{
		"model":    modelo,
		"messages": historial,
		"tools":    herramientas,
	})
	ctx, cancelar := context.WithTimeout(ctx, 90*time.Second)
	defer cancelar()

	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, urlOR, bytes.NewReader(cuerpo))
	req.Header.Set("Authorization", "Bearer "+clave)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Title", "microservicio-tareas")

	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return mensaje{}, fmt.Errorf("no se pudo conectar con OpenRouter: %w", err)
	}
	defer r.Body.Close()
	datos, _ := io.ReadAll(r.Body)

	var resp respuestaOR
	if err := json.Unmarshal(datos, &resp); err != nil {
		return mensaje{}, fmt.Errorf("OpenRouter respondió %d: %s", r.StatusCode, string(datos))
	}
	if resp.Error != nil {
		return mensaje{}, fmt.Errorf("OpenRouter respondió %d: %s", r.StatusCode, resp.Error.Message)
	}
	if len(resp.Choices) == 0 {
		return mensaje{}, fmt.Errorf("OpenRouter no devolvió respuesta: %s", string(datos))
	}
	m := resp.Choices[0].Message
	m.Role = "assistant"
	if resp.Model != "" && len(m.ToolCalls) == 0 {
		fmt.Printf("[modelo usado: %s]\n", resp.Model)
	}
	return m, nil
}

// ejecutar llama a la herramienta en el servidor MCP y devuelve el texto resultante.
func ejecutar(ctx context.Context, sesion *mcp.ClientSession, ll llamada, entrada *bufio.Scanner) string {
	args := map[string]any{}
	if strings.TrimSpace(ll.Function.Arguments) != "" {
		if err := json.Unmarshal([]byte(ll.Function.Arguments), &args); err != nil {
			return "argumentos inválidos (no es JSON): " + ll.Function.Arguments
		}
	}
	fmt.Printf("  [MCP] %s %s\n", ll.Function.Name, ll.Function.Arguments)

	// Las acciones que borran datos piden confirmación a la persona.
	if ll.Function.Name == "eliminar" || (ll.Function.Name == "miembros" && args["accion"] == "quitar") {
		fmt.Print("  ¿Confirmas esta eliminación? (s/n): ")
		if !entrada.Scan() || strings.ToLower(strings.TrimSpace(entrada.Text())) != "s" {
			return "El usuario CANCELÓ la eliminación; no se borró nada."
		}
	}

	res, err := sesion.CallTool(ctx, &mcp.CallToolParams{Name: ll.Function.Name, Arguments: args})
	if err != nil {
		return "error al llamar la herramienta: " + err.Error()
	}
	var sb strings.Builder
	if res.IsError {
		sb.WriteString("ERROR: ")
	}
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(t.Text)
		}
	}
	return sb.String()
}
