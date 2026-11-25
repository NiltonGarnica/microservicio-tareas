package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/NiltonGarnica/microservicio-tareas/internal/postgrest"
)

// ErrorAPI es el JSON de error que ve el cliente:
//
//	{"error": "mensaje claro", "detalle": "texto original de PostgreSQL"}
type ErrorAPI struct {
	Error   string `json:"error"`
	Detalle string `json:"detalle,omitempty"`
}

func responderJSON(w http.ResponseWriter, status int, datos any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if datos != nil {
		_ = json.NewEncoder(w).Encode(datos)
	}
}

func responderError(w http.ResponseWriter, status int, msg, detalle string) {
	responderJSON(w, status, ErrorAPI{Error: msg, Detalle: detalle})
}

// manejarError decide el código HTTP de un error interno:
//   - validación propia      -> 400
//   - PostgREST apagado       -> 503
//   - cualquier otra cosa     -> 500
func manejarError(w http.ResponseWriter, err error) {
	var ev errValidacion
	switch {
	case errors.As(err, &ev):
		responderError(w, http.StatusBadRequest, ev.msg, "")
	case errors.Is(err, postgrest.ErrNoDisponible):
		log.Printf("ERROR: %v", err)
		responderError(w, http.StatusServiceUnavailable,
			"PostgREST no está disponible. Revisa que esté levantado con 'docker compose up -d'.",
			err.Error())
	default:
		log.Printf("ERROR inesperado: %v", err)
		responderError(w, http.StatusInternalServerError, "error interno del microservicio", err.Error())
	}
}

// traducirErrorPG convierte un error de PostgREST/PostgreSQL en una respuesta
// clara. El campo "code" es el SQLSTATE de PostgreSQL.
func traducirErrorPG(w http.ResponseWriter, resp *postgrest.Respuesta, metodo string, rec Recurso) {
	var pg postgrest.ErrorPG
	_ = json.Unmarshal(resp.Cuerpo, &pg)

	detalle := pg.Message
	if pg.Details != nil && *pg.Details != "" {
		detalle += " | " + *pg.Details
	}

	switch pg.Code {
	case "23505": // unique_violation
		responderError(w, http.StatusConflict,
			"conflicto: ya existe "+rec.Un+" con ese valor único", detalle)
	case "23503": // foreign_key_violation
		if metodo == http.MethodDelete {
			responderError(w, http.StatusConflict,
				"conflicto: no se puede eliminar "+rec.El+" porque tiene registros vinculados", detalle)
		} else {
			responderError(w, http.StatusConflict,
				"conflicto: la clave foránea apunta a un registro que no existe", detalle)
		}
	case "23514", "23502", "22P02", "22001", "22007", "22008": // check, not null, tipo/enum inválido, texto largo, fecha
		responderError(w, http.StatusBadRequest, "datos inválidos según las reglas de la base de datos", detalle)
	default:
		log.Printf("PostgREST respondió %d: %s", resp.Status, string(resp.Cuerpo))
		responderError(w, http.StatusBadGateway,
			"PostgREST devolvió un error inesperado", detalle)
	}
}
