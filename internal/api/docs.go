package api

// Documentación automática de la API:
//
//	GET /docs          -> página de Scalar para ver y probar los endpoints
//	GET /openapi.json  -> especificación OpenAPI 3.1 (también se importa en Postman)
//	GET /docs.md       -> la misma lista de endpoints en Markdown
//
// Nada se escribe a mano: todo se genera a partir de Recursos (recursos.go),
// la misma lista que crea las rutas. Si se agrega un recurso, la
// documentación se actualiza sola.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

func registrarDocs(mux *http.ServeMux) {
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		responderJSON(w, http.StatusOK, especificacionOpenAPI())
	})
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, paginaScalar)
	})
	mux.HandleFunc("GET /docs.md", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		fmt.Fprint(w, documentacionMarkdown())
	})
}

// Scalar se carga desde su CDN y lee /openapi.json de esta misma API.
const paginaScalar = `<!doctype html>
<html>
  <head>
    <title>API · Microservicio de tareas</title>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
  </head>
  <body>
    <div id="app"></div>
    <script type="module">
      import { createApiReference } from 'https://cdn.jsdelivr.net/npm/@scalar/api-reference/esm.js'
      createApiReference('#app', { url: '/openapi.json' })
    </script>
  </body>
</html>`

// ---------- Descripción de cada endpoint (compartida por OpenAPI y Markdown) ----------

type endpoint struct {
	Metodo, Ruta, Resumen string
	Tag                   string
	Filtros               []Campo
	Cuerpo                []Campo // campos del JSON de entrada
	CuerpoParcial         bool    // PATCH: ningún campo obligatorio
	Exito                 int     // código de éxito
	Errores               []int
}

// Campos de los POST propios (no salen de Recursos[i].Campos).
var (
	camposSearch = []Campo{
		{Nombre: "url", Tipo: Texto, Obligatorio: true},
		{Nombre: "created_by_user_id", Tipo: Entero, Nulable: true},
	}
	camposEmail = []Campo{
		{Nombre: "user_id", Tipo: Entero, Obligatorio: true},
		{Nombre: "subject", Tipo: Texto, Max: 255, Obligatorio: true},
		{Nombre: "message", Tipo: Texto, Max: 10000, Obligatorio: true},
		{Nombre: "task_id", Tipo: Entero, Nulable: true},
		{Nombre: "to_email", Tipo: Email},
	}
	camposNotify = []Campo{{Nombre: "to_email", Tipo: Email}}
)

func endpoints() []endpoint {
	var lista []endpoint
	for _, rec := range Recursos {
		base := "/api/v1/" + rec.Ruta
		post := endpoint{Metodo: "POST", Ruta: base, Tag: rec.Ruta, Resumen: "Crear " + rec.Un,
			Cuerpo: rec.Campos, Exito: 201, Errores: []int{400, 409, 503}}
		switch rec.PostPropio {
		case "search":
			post.Resumen = "Abrir una página con Lightpanda y guardarla (texto, Markdown y links)"
			post.Cuerpo, post.Errores = camposSearch, []int{400, 502, 503}
		case "email":
			post.Resumen = "Enviar un correo con Brevo y registrarlo (el mensaje admite Markdown)"
			post.Cuerpo, post.Errores = camposEmail, []int{400, 404, 409, 502, 503}
		}
		lista = append(lista,
			endpoint{Metodo: "GET", Ruta: base, Tag: rec.Ruta, Resumen: "Listar (" + rec.Tabla + ")",
				Filtros: rec.Filtros, Exito: 200, Errores: []int{400, 503}},
			post,
			endpoint{Metodo: "GET", Ruta: base + "/{id}", Tag: rec.Ruta, Resumen: "Ver " + rec.El + " por ID",
				Exito: 200, Errores: []int{400, 404, 503}},
			endpoint{Metodo: "PATCH", Ruta: base + "/{id}", Tag: rec.Ruta, Resumen: "Modificar " + rec.El,
				Cuerpo: rec.Campos, CuerpoParcial: true, Exito: 200, Errores: []int{400, 404, 409, 503}},
			endpoint{Metodo: "DELETE", Ruta: base + "/{id}", Tag: rec.Ruta, Resumen: "Eliminar " + rec.El,
				Exito: 204, Errores: []int{400, 404, 409, 503}},
		)
	}
	m := "/api/v1/project/{id}/member"
	lista = append(lista,
		endpoint{Metodo: "POST", Ruta: "/api/v1/task/{id}/notify", Tag: "task",
			Resumen: "Avisar por correo al usuario asignado (to_email opcional)", Cuerpo: camposNotify,
			CuerpoParcial: true, Exito: 201, Errores: []int{400, 404, 409, 502, 503}},
		endpoint{Metodo: "POST", Ruta: m, Tag: "project-member", Resumen: "Agregar un miembro al proyecto",
			Cuerpo: Miembros.Campos, Exito: 201, Errores: []int{400, 409, 503}},
		endpoint{Metodo: "GET", Ruta: m, Tag: "project-member", Resumen: "Listar los miembros del proyecto",
			Exito: 200, Errores: []int{400, 503}},
		endpoint{Metodo: "PATCH", Ruta: m + "/{user_id}", Tag: "project-member", Resumen: "Cambiar el rol de un miembro",
			Cuerpo: Miembros.Campos[1:], CuerpoParcial: true, Exito: 200, Errores: []int{400, 404, 503}},
		endpoint{Metodo: "DELETE", Ruta: m + "/{user_id}", Tag: "project-member", Resumen: "Quitar un miembro del proyecto",
			Exito: 204, Errores: []int{400, 404, 503}},
	)
	return lista
}

// ---------- OpenAPI 3.1 ----------

var textoError = map[int]string{
	400: "Datos inválidos", 404: "No existe", 409: "Conflicto (duplicado, relación o usuario inactivo)",
	502: "Falló el servicio externo (Lightpanda o Brevo)", 503: "Servicio no disponible (PostgREST, Lightpanda o Brevo)",
}

func especificacionOpenAPI() map[string]any {
	rutas := map[string]map[string]any{}
	for _, e := range endpoints() {
		op := map[string]any{
			"tags":        []string{e.Tag},
			"summary":     e.Resumen,
			"operationId": strings.ToLower(e.Metodo) + nombreOperacion(e.Ruta),
		}
		var params []any
		for _, p := range []string{"id", "user_id"} {
			if strings.Contains(e.Ruta, "{"+p+"}") {
				// example: 1 hace que Scalar llene el campo solo (si no, dice "Path parameters must have values").
				params = append(params, map[string]any{"name": p, "in": "path", "required": true, "example": 1,
					"description": "ID del registro", "schema": map[string]any{"type": "integer", "minimum": 1, "example": 1}})
			}
		}
		for _, f := range e.Filtros {
			params = append(params, map[string]any{"name": f.Nombre, "in": "query", "required": false,
				"description": "Filtro exacto", "schema": esquemaCampo(f)})
		}
		if len(params) > 0 {
			op["parameters"] = params
		}
		if len(e.Cuerpo) > 0 {
			op["requestBody"] = map[string]any{
				"required": !e.CuerpoParcial,
				"content":  map[string]any{"application/json": map[string]any{"schema": esquemaCuerpo(e)}},
			}
		}
		respuestas := map[string]any{}
		if e.Exito == 204 {
			respuestas["204"] = map[string]any{"description": "Eliminado"}
		} else {
			respuestas[fmt.Sprint(e.Exito)] = map[string]any{"description": "Correcto",
				"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{}}}}
		}
		for _, c := range e.Errores {
			respuestas[fmt.Sprint(c)] = map[string]any{"description": textoError[c],
				"content": map[string]any{"application/json": map[string]any{
					"schema": map[string]any{"$ref": "#/components/schemas/Error"}}}}
		}
		op["responses"] = respuestas
		if rutas[e.Ruta] == nil {
			rutas[e.Ruta] = map[string]any{}
		}
		rutas[e.Ruta][strings.ToLower(e.Metodo)] = op
	}

	var tags []any
	for _, rec := range Recursos {
		tags = append(tags, map[string]any{"name": rec.Ruta, "description": "Tabla `" + rec.Tabla + "`"})
	}
	tags = append(tags, map[string]any{"name": "project-member", "description": "Tabla puente `project_members`"})

	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":   "Microservicio de tareas",
			"version": "1.0.0",
			"description": "API REST en Go sobre PostgREST y PostgreSQL. Incluye búsqueda web con Lightpanda " +
				"y correos con Brevo. Documentación generada automáticamente desde `recursos.go`.",
		},
		"servers": []any{map[string]any{"url": "/", "description": "Esta API"}},
		"tags":    tags,
		"paths":   rutas,
		"components": map[string]any{"schemas": map[string]any{
			"Error": map[string]any{"type": "object", "properties": map[string]any{
				"error":   map[string]any{"type": "string"},
				"detalle": map[string]any{"type": "string"},
			}},
		}},
	}
}

func nombreOperacion(ruta string) string {
	r := strings.NewReplacer("/api/v1/", "", "{", "", "}", "", "/", "_", "-", "_").Replace(ruta)
	return "_" + r
}

func esquemaCuerpo(e endpoint) map[string]any {
	props := map[string]any{}
	var obligatorios []string
	ejemplo := map[string]any{}
	for _, c := range e.Cuerpo {
		props[c.Nombre] = esquemaCampo(c)
		if c.Obligatorio && !e.CuerpoParcial {
			obligatorios = append(obligatorios, c.Nombre)
		}
		if c.Obligatorio || e.CuerpoParcial && len(ejemplo) == 0 {
			ejemplo[c.Nombre] = valorEjemplo(c)
		}
	}
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false, "example": ejemplo}
	if len(obligatorios) > 0 {
		s["required"] = obligatorios
	}
	if e.CuerpoParcial && e.Metodo == "PATCH" {
		s["minProperties"] = 1
	}
	return s
}

func esquemaCampo(c Campo) map[string]any {
	s := map[string]any{}
	switch c.Tipo {
	case Texto:
		s["type"] = "string"
		if c.Max > 0 {
			s["maxLength"] = c.Max
		}
		if c.Nombre == "url" {
			s["format"] = "uri"
		}
	case Email:
		s["type"], s["format"] = "string", "email"
	case Password:
		s["type"], s["format"] = "string", "password"
	case Entero:
		s["type"], s["minimum"] = "integer", 1
	case Contador:
		s["type"], s["minimum"] = "integer", 0
	case Enum:
		s["type"], s["enum"] = "string", c.Valores
	case Fecha:
		s["type"], s["format"] = "string", "date"
	case Booleano:
		s["type"] = "boolean"
	case ObjetoJSON:
		s["type"] = "object"
	}
	if c.Nulable {
		s["type"] = []any{s["type"], "null"}
	}
	return s
}

func valorEjemplo(c Campo) any {
	switch c.Tipo {
	case Email:
		return "nilton@ejemplo.com"
	case Password:
		return "Secreta123"
	case Entero:
		return 1
	case Contador:
		return 0
	case Enum:
		return c.Valores[0]
	case Fecha:
		return "2026-12-31"
	case Booleano:
		return true
	case ObjetoJSON:
		return map[string]any{}
	}
	switch c.Nombre {
	case "url":
		return "https://es.wikipedia.org/wiki/Go_(lenguaje_de_programación)"
	case "subject":
		return "Hola desde la API"
	case "message":
		return "**Hola**, este correo admite *Markdown*."
	}
	return "ejemplo"
}

// ---------- Markdown ----------

var nombreTipo = map[Tipo]string{
	Texto: "texto", Email: "correo", Password: "contraseña", Entero: "ID (entero > 0)",
	Enum: "uno de", Fecha: "fecha AAAA-MM-DD", Booleano: "true/false", ObjetoJSON: "objeto JSON",
	Contador: "entero ≥ 0",
}

func documentacionMarkdown() string {
	lista := endpoints()
	var sb strings.Builder
	sb.WriteString("# API · Microservicio de tareas\n\n")
	fmt.Fprintf(&sb, "Base: `http://localhost:8080` · **%d endpoints** · generado desde `recursos.go`. "+
		"Versión visual: [/docs](/docs) · OpenAPI: [/openapi.json](/openapi.json)\n\n", len(lista))

	// Resumen: todas las rutas en una tabla.
	sb.WriteString("## Resumen\n\n| Método | Ruta | Qué hace |\n|---|---|---|\n")
	for _, e := range lista {
		fmt.Fprintf(&sb, "| `%s` | `%s` | %s |\n", e.Metodo, e.Ruta, e.Resumen)
	}

	// Detalle por recurso: campos y filtros.
	sb.WriteString("\n## Campos por recurso\n")
	vistos := map[string]bool{}
	for _, e := range lista {
		if vistos[e.Tag] || (len(e.Cuerpo) == 0 && len(e.Filtros) == 0) {
			continue
		}
		var cuerpo, filtros []Campo
		for _, x := range lista {
			if x.Tag != e.Tag {
				continue
			}
			if x.Metodo == "POST" && len(cuerpo) == 0 && !strings.HasSuffix(x.Ruta, "/notify") {
				cuerpo = x.Cuerpo
			}
			if len(x.Filtros) > 0 {
				filtros = x.Filtros
			}
		}
		if len(cuerpo) == 0 && len(filtros) == 0 {
			continue
		}
		vistos[e.Tag] = true
		fmt.Fprintf(&sb, "\n### %s\n\n", e.Tag)
		if len(cuerpo) > 0 {
			sb.WriteString("| Campo | Tipo | Obligatorio al crear |\n|---|---|---|\n")
			for _, c := range cuerpo {
				tipo := nombreTipo[c.Tipo]
				if c.Tipo == Enum {
					tipo += " `" + strings.Join(c.Valores, "`, `") + "`"
				}
				if c.Max > 0 {
					tipo += fmt.Sprintf(" (máx. %d)", c.Max)
				}
				if c.Nulable {
					tipo += " o null"
				}
				oblig := ""
				if c.Obligatorio {
					oblig = "sí"
				}
				fmt.Fprintf(&sb, "| `%s` | %s | %s |\n", c.Nombre, tipo, oblig)
			}
		}
		if len(filtros) > 0 {
			nombres := make([]string, 0, len(filtros))
			for _, f := range filtros {
				nombres = append(nombres, "`"+f.Nombre+"`")
			}
			sort.Strings(nombres)
			fmt.Fprintf(&sb, "\nFiltros en `GET /api/v1/%s`: %s\n", e.Tag, strings.Join(nombres, ", "))
		}
	}

	sb.WriteString("\n## Códigos de error\n\n| Código | Significado |\n|---|---|\n")
	codigos := make([]int, 0, len(textoError))
	for c := range textoError {
		codigos = append(codigos, c)
	}
	sort.Ints(codigos)
	for _, c := range codigos {
		fmt.Fprintf(&sb, "| `%d` | %s |\n", c, textoError[c])
	}
	return sb.String()
}
