// Cliente MCP de prueba: inicia el servidor MCP por stdio (igual que lo haría
// Claude Desktop u otro cliente), lista sus herramientas y ejecuta una.
//
// Uso (PowerShell):
//
//	go run ./cmd/mcp-prueba                       # lista y llama listar_tareas
//	go run ./cmd/mcp-prueba -proyecto 3 -estado pendiente
//	go run ./cmd/mcp-prueba -servidor .\bin\mcp-tareas.exe
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	servidor := flag.String("servidor", `bin\mcp-tareas.exe`, "ruta del ejecutable del servidor MCP")
	proyecto := flag.Int64("proyecto", 0, "proyecto_id para listar_tareas (0 = sin filtro)")
	estado := flag.String("estado", "pendiente", "estado para listar_tareas (vacío = sin filtro)")
	flag.Parse()

	ctx, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelar()

	cmd := exec.Command(*servidor)
	cmd.Stderr = os.Stderr // los logs del servidor se ven en esta consola
	cliente := mcp.NewClient(&mcp.Implementation{Name: "mcp-prueba", Version: "1.0.0"}, nil)

	sesion, err := cliente.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		log.Fatalf("no se pudo iniciar el servidor MCP %q: %v", *servidor, err)
	}
	defer sesion.Close()

	// 1) Listar herramientas
	herramientas, err := sesion.ListTools(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("== Herramientas disponibles ==")
	for _, h := range herramientas.Tools {
		fmt.Printf("- %s: %s\n", h.Name, h.Description)
	}

	// 2) Ejecutar listar_tareas
	args := map[string]any{}
	if *proyecto > 0 {
		args["proyecto_id"] = *proyecto
	}
	if *estado != "" {
		args["estado"] = *estado
	}
	fmt.Printf("\n== Llamando listar_tareas %v ==\n", args)
	res, err := sesion.CallTool(ctx, &mcp.CallToolParams{Name: "listar_tareas", Arguments: args})
	if err != nil {
		log.Fatal(err)
	}
	if res.IsError {
		fmt.Println("La herramienta informó un error:")
	}
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			fmt.Println(t.Text)
		}
	}
}
