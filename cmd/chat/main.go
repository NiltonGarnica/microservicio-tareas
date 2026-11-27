// Chat en la terminal con un modelo de OpenRouter o Gemini que usa tus herramientas MCP.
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
// Variables (en .env): OPENROUTER_API_KEY y/o GEMINI_API_KEY (al menos una),
// OPENROUTER_MODEL, GEMINI_MODEL, LLM_ORDEN (por defecto "openrouter,gemini").
// Si un proveedor se queda sin cupo (429) o falla, el chat cambia solo al otro.
// Comandos dentro del chat: /proveedor (ver cuál se usa), /usar gemini, /usar openrouter,
// /tokens (tokens gastados en la sesión; ver tokens.go).
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NiltonGarnica/microservicio-tareas/internal/config"
)

const instrucciones = `Eres un asistente que administra un microservicio con 7 tablas:
roles (role), usuarios (user), proyectos (project), tareas (task), equipos (equipment),
categorías de equipo (equipment-category) y miembros de proyecto (herramienta miembros).
Usa SIEMPRE las herramientas para consultar, crear, modificar o eliminar; nunca inventes IDs ni resultados.
Si no sabes qué campos lleva un recurso, llama primero a describir_api.
PÁGINAS WEB: para leer, resumir o preguntar algo de una página usa buscar_web con su URL; devuelve la
página en Markdown. Si dice "parte 1 de N" y lo que buscas no está, sigue leyendo con leer_busqueda
(mismo id, parte 2, 3...). Responde SOLO con lo que diga ese contenido, con los valores concretos
(números, precios, medidas); si un dato no aparece en ninguna parte, dilo. Para fichas técnicas usa tablas.
Si te piden COMPARAR varias páginas, llama a buscar_web una vez por cada URL y responde con una tabla
Markdown comparativa (una fila por característica, una columna por página) y una conclusión corta.
Al crear o reasignar una tarea con usuario, la API ya le envía un correo a su correo GUARDADO.
Si piden enviar el aviso a un correo concreto distinto al guardado, después de crear la tarea usa
notificar_tarea con correo_destino. Para otros mensajes usa enviar_correo.
Si piden enviar por correo algo que ya respondiste (una tabla, una comparativa, una ficha), pon en el
mensaje el contenido COMPLETO en Markdown, con las mismas tablas y todos los datos; nunca lo resumas
ni lo acortes, salvo que lo pidan.
Para ver "todas las tablas", llama a describir_api y luego a listar en cada recurso.
REGLAS SOBRE PERSONAS:
- Nunca inventes datos personales (nombre, apellido, correo, contraseña). Si falta alguno para crear
  o modificar un usuario, PREGUNTA. Solo inventa si el usuario lo pide de forma explícita
  (por ejemplo "invéntalos tú" o "datos de prueba").
- Para identificar a una persona usa nombre y apellido. Si varios usuarios coinciden, NO elijas:
  pregunta mostrando nombre completo y correo de cada uno. El correo es único: si te lo dan, úsalo.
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
	ID   string `json:"id"`
	Type string `json:"type"`
	// Gemini agrega aquí una "firma" que hay que devolver tal cual en la siguiente llamada.
	ExtraContent json.RawMessage `json:"extra_content,omitempty"`
	Function     struct {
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

type respuestaLLM struct {
	Model string `json:"model"`
	// Tokens que gastó esta llamada (OpenRouter / formato OpenAI).
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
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

	proveedores := cargarProveedores()
	if len(proveedores) == 0 {
		log.Fatal("falta una API key: pon OPENROUTER_API_KEY y/o GEMINI_API_KEY en el archivo .env")
	}
	actual := 0 // índice del proveedor que se está usando

	ctx := context.Background()

	// 1) Iniciar el servidor MCP por stdio y conectarse (igual que Claude Desktop).
	cmd := exec.Command(*servidor)
	cmd.Stderr = io.Discard // los logs del servidor no ensucian el chat
	cliente := mcp.NewClient(&mcp.Implementation{Name: "chat-mcp", Version: "1.0.0"}, nil)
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

	var disponibles []string
	for _, p := range proveedores {
		disponibles = append(disponibles, p.Nombre+" ("+p.Modelo+")")
	}
	fmt.Printf("Proveedores: %s\nUsando: %s\nHerramientas MCP: %s\nEscribe tu pregunta, /usar <proveedor>, /proveedor, /tokens o 'salir'.\n",
		strings.Join(disponibles, " -> "), proveedores[actual].Nombre, strings.Join(nombres, ", "))

	contadorTokens.iniciar() // crea la sesión en /api/v1/chat-session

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
			contadorTokens.resumen()
			return
		}
		if texto == "/tokens" {
			contadorTokens.resumen()
			continue
		}
		// Comandos del switch manual.
		if texto == "/proveedor" {
			fmt.Printf("Usando %s con el modelo %s\n", proveedores[actual].Nombre, proveedores[actual].Modelo)
			continue
		}
		if nombre, ok := strings.CutPrefix(texto, "/usar "); ok {
			encontrado := false
			for i, p := range proveedores {
				if p.Nombre == strings.TrimSpace(nombre) {
					actual, encontrado = i, true
					fmt.Printf("Ahora usando %s (%s)\n", p.Nombre, p.Modelo)
				}
			}
			if !encontrado {
				fmt.Println("Ese proveedor no está configurado (revisa su API key en .env)")
			}
			continue
		}

		inicio := len(historial) // para deshacer la pregunta si todo falla
		contadorTokens.pregunta = texto
		historial = append(historial, mensaje{Role: "user", Content: texto})

		// 3) Bucle: el modelo puede pedir varias herramientas antes de responder.
		for paso := 0; paso < 10; paso++ {
			resp, err := preguntarConReintentos(ctx, proveedores[actual], historial, herramientas)

			// Switch automático: si este proveedor no tiene cupo o falla, probar el siguiente.
			for intentos := 1; err != nil && convieneCambiar(err) && intentos < len(proveedores); intentos++ {
				anterior := proveedores[actual].Nombre
				actual = (actual + 1) % len(proveedores)
				fmt.Printf("  [switch] %s falló (%v)\n  [switch] cambiando a %s\n", anterior, err, proveedores[actual].Nombre)
				resp, err = preguntarConReintentos(ctx, proveedores[actual], historial, herramientas)
			}
			if err != nil {
				fmt.Println("ERROR:", err)
				historial = historial[:inicio] // descartar la pregunta fallida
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
