package main

// Adaptador para la API NATIVA de Gemini:
//
//	POST {GEMINI_URL}/models/{modelo}:generateContent
//	Header: x-goog-api-key: <tu key "AQ..." o "AIza...">
//
// El chat guarda el historial en formato OpenAI (system/user/assistant/tool).
// Aquí se traduce al formato de Gemini (systemInstruction + contents con
// parts: text, functionCall, functionResponse) y la respuesta se traduce de
// vuelta a un "mensaje" con tool_calls, para que el resto del chat no cambie.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/NiltonGarnica/microservicio-tareas/internal/config"
)

type parteGemini struct {
	Text             string        `json:"text,omitempty"`
	FunctionCall     *llamadaGem   `json:"functionCall,omitempty"`
	FunctionResponse *respuestaGem `json:"functionResponse,omitempty"`
	// Gemini adjunta una "firma" a cada functionCall; hay que devolverla tal cual.
	ThoughtSignature string `json:"thoughtSignature,omitempty"`
	Thought          bool   `json:"thought,omitempty"`
}

type llamadaGem struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

type respuestaGem struct {
	Name     string         `json:"name"`
	Response map[string]any `json:"response"`
}

type contenidoGemini struct {
	Role  string        `json:"role,omitempty"`
	Parts []parteGemini `json:"parts"`
}

type firmaGoogle struct {
	Google struct {
		ThoughtSignature string `json:"thought_signature"`
	} `json:"google"`
}

func preguntarGemini(ctx context.Context, p *proveedor, historial []mensaje, herramientas []herramienta) (mensaje, uso, error) {
	// --- 1) Traducir el historial al formato de Gemini ---
	var sistema *contenidoGemini
	var contents []contenidoGemini
	nombrePorID := map[string]string{} // tool_call_id -> nombre de la herramienta

	for _, m := range historial {
		switch m.Role {
		case "system":
			sistema = &contenidoGemini{Parts: []parteGemini{{Text: m.Content}}}
		case "user":
			contents = append(contents, contenidoGemini{Role: "user", Parts: []parteGemini{{Text: m.Content}}})
		case "assistant":
			c := contenidoGemini{Role: "model"}
			if m.Content != "" {
				c.Parts = append(c.Parts, parteGemini{Text: m.Content})
			}
			for _, ll := range m.ToolCalls {
				nombrePorID[ll.ID] = ll.Function.Name
				args := map[string]any{}
				_ = json.Unmarshal([]byte(ll.Function.Arguments), &args)
				parte := parteGemini{FunctionCall: &llamadaGem{Name: ll.Function.Name, Args: args}}
				var f firmaGoogle
				if json.Unmarshal(ll.ExtraContent, &f) == nil {
					parte.ThoughtSignature = f.Google.ThoughtSignature
				}
				c.Parts = append(c.Parts, parte)
			}
			if len(c.Parts) > 0 {
				contents = append(contents, c)
			}
		case "tool":
			parte := parteGemini{FunctionResponse: &respuestaGem{
				Name:     nombrePorID[m.ToolCallID],
				Response: map[string]any{"result": m.Content},
			}}
			// Las respuestas de varias herramientas seguidas van en un mismo turno.
			if n := len(contents); n > 0 && contents[n-1].Role == "user" && contents[n-1].Parts[0].FunctionResponse != nil {
				contents[n-1].Parts = append(contents[n-1].Parts, parte)
			} else {
				contents = append(contents, contenidoGemini{Role: "user", Parts: []parteGemini{parte}})
			}
		}
	}

	var declaraciones []map[string]any
	for _, h := range herramientas {
		declaraciones = append(declaraciones, map[string]any{
			"name":                 h.Function.Name,
			"description":          h.Function.Description,
			"parametersJsonSchema": h.Function.Parameters, // JSON Schema tal como lo da el MCP
		})
	}

	maxTokens, _ := strconv.Atoi(config.Obtener("LLM_MAX_TOKENS", "4096"))
	cuerpo, _ := json.Marshal(map[string]any{
		"systemInstruction": sistema,
		"contents":          contents,
		"tools":             []map[string]any{{"functionDeclarations": declaraciones}},
		"generationConfig":  map[string]any{"maxOutputTokens": maxTokens},
	})

	// --- 2) Llamar a la API nativa ---
	ctx, cancelar := context.WithTimeout(ctx, 120*time.Second)
	defer cancelar()
	url := fmt.Sprintf("%s/models/%s:generateContent", strings.TrimRight(p.URL, "/"), p.Modelo)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(cuerpo))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", p.Clave) // así Google la trata como API key (no como token OAuth)

	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return mensaje{}, uso{}, &errorLLM{Status: 0, Msg: fmt.Sprintf("no se pudo conectar con gemini: %v", err)}
	}
	defer r.Body.Close()
	datos, _ := io.ReadAll(r.Body)

	var resp struct {
		Candidates []struct {
			Content      contenidoGemini `json:"content"`
			FinishReason string          `json:"finishReason"`
		} `json:"candidates"`
		ModelVersion string `json:"modelVersion"`
		// Tokens que gastó esta llamada (formato nativo de Gemini).
		UsageMetadata *struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			ThoughtsTokenCount   int `json:"thoughtsTokenCount"` // "pensamiento" del modelo: también es salida
		} `json:"usageMetadata"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(datos, &resp); err != nil {
		return mensaje{}, uso{}, &errorLLM{Status: r.StatusCode, Msg: fmt.Sprintf("gemini respondió %d: %s", r.StatusCode, recortar(string(datos)))}
	}
	if resp.Error != nil || r.StatusCode >= 300 {
		msg := ""
		if resp.Error != nil {
			msg = resp.Error.Message
		}
		return mensaje{}, uso{}, &errorLLM{Status: r.StatusCode, Msg: fmt.Sprintf("gemini respondió %d: %s", r.StatusCode, msg)}
	}
	if len(resp.Candidates) == 0 {
		return mensaje{}, uso{}, &errorLLM{Status: 502, Msg: "gemini no devolvió respuesta: " + recortar(string(datos))}
	}

	// --- 3) Traducir la respuesta de vuelta al formato del chat ---
	m := mensaje{Role: "assistant"}
	var textos []string
	for i, parte := range resp.Candidates[0].Content.Parts {
		switch {
		case parte.FunctionCall != nil:
			ll := llamada{ID: fmt.Sprintf("gem_%d_%d", time.Now().UnixNano(), i), Type: "function"}
			ll.Function.Name = parte.FunctionCall.Name
			args, _ := json.Marshal(parte.FunctionCall.Args)
			ll.Function.Arguments = string(args)
			if parte.ThoughtSignature != "" {
				var f firmaGoogle
				f.Google.ThoughtSignature = parte.ThoughtSignature
				ll.ExtraContent, _ = json.Marshal(f)
			}
			m.ToolCalls = append(m.ToolCalls, ll)
		case parte.Text != "" && !parte.Thought:
			textos = append(textos, parte.Text)
		}
	}
	m.Content = strings.Join(textos, "")
	modelo := resp.ModelVersion
	if modelo == "" {
		modelo = p.Modelo
	}
	if len(m.ToolCalls) == 0 {
		fmt.Printf("[gemini · %s]\n", modelo)
	}
	u := uso{Modelo: modelo}
	if um := resp.UsageMetadata; um != nil {
		u.Entrada, u.Salida = um.PromptTokenCount, um.CandidatesTokenCount+um.ThoughtsTokenCount
	}
	return m, u, nil
}
