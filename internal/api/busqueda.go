package api

// POST /api/v1/search
//
//	{"url": "https://...", "created_by_user_id": 1}
//
// 1. Valida la URL.
// 2. Lightpanda (Docker) abre la página y extrae título, texto, Markdown y enlaces.
// 3. Guarda el resultado en la tabla searches (vía PostgREST).
// 4. Responde 201 con el registro guardado.
//
// GET, PATCH y DELETE de /search son los genéricos (handlers.go).

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/NiltonGarnica/microservicio-tareas/internal/lightpanda"
)

// Extractor es lo que necesita /search. En producción es el cliente de
// Lightpanda; en las pruebas, uno falso.
type Extractor interface {
	Extraer(ctx context.Context, url string) (*lightpanda.Pagina, error)
}

func (s *Servidor) buscar(rec Recurso) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var pedido struct {
			URL             string          `json:"url"`
			CreatedByUserID json.RawMessage `json:"created_by_user_id"`
		}
		cuerpo, _ := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<16))
		if err := json.Unmarshal(cuerpo, &pedido); err != nil {
			manejarError(w, invalido(`el cuerpo debe ser {"url": "https://..."}`))
			return
		}
		destino, err := validarURL(pedido.URL)
		if err != nil {
			manejarError(w, err)
			return
		}
		var usuario any
		if len(pedido.CreatedByUserID) > 0 && string(pedido.CreatedByUserID) != "null" {
			if usuario, err = validarValor(Campo{Nombre: "created_by_user_id", Tipo: Entero}, pedido.CreatedByUserID); err != nil {
				manejarError(w, err)
				return
			}
		}

		if s.lp == nil {
			responderError(w, http.StatusServiceUnavailable, "Lightpanda no está configurado", "")
			return
		}
		pagina, err := s.lp.Extraer(r.Context(), destino)
		if err != nil {
			if errors.Is(err, lightpanda.ErrNoDisponible) {
				responderError(w, http.StatusServiceUnavailable,
					"Lightpanda no está disponible. Revisa que esté corriendo con 'docker start lightpanda'.", err.Error())
			} else {
				responderError(w, http.StatusBadGateway, "Lightpanda no pudo cargar la página", err.Error())
			}
			return
		}

		datos := map[string]any{
			"url":                destino,
			"final_url":          pagina.URLFinal,
			"title":              pagina.Titulo,
			"content":            pagina.Texto,
			"markdown":           pagina.Markdown,
			"links":              pagina.Enlaces,
			"created_by_user_id": usuario,
		}
		fila, ok := s.unaFila(w, r, rec, http.MethodPost, url.Values{}, datos)
		if !ok {
			return
		}
		if fila == nil {
			responderError(w, http.StatusBadGateway, "PostgREST no devolvió la búsqueda guardada", "")
			return
		}
		responderJSON(w, http.StatusCreated, fila)
	}
}

// validarURL acepta solo http(s) con dominio.
func validarURL(texto string) (string, error) {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return "", invalido(`falta el campo "url"`)
	}
	u, err := url.Parse(texto)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", invalido("la url debe empezar con http:// o https://, por ejemplo https://example.com")
	}
	return u.String(), nil
}
