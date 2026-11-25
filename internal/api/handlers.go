package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/NiltonGarnica/microservicio-tareas/internal/postgrest"
)

// Servidor guarda el cliente de PostgREST que usan todos los handlers.
type Servidor struct {
	pg *postgrest.Cliente
}

// NuevoRouter registra las rutas:
//   - 6 recursos con id simple x 5 operaciones = 30 rutas
//   - 4 rutas de miembros de proyecto (tabla puente)
func NuevoRouter(pg *postgrest.Cliente) http.Handler {
	s := &Servidor{pg: pg}
	mux := http.NewServeMux()

	for _, rec := range Recursos {
		base := "/api/v1/" + rec.Ruta
		mux.HandleFunc("POST "+base, s.crear(rec))                                  // C
		mux.HandleFunc("GET "+base, s.listar(rec))                                  // R (lista)
		mux.HandleFunc("GET "+base+"/{id}", s.porID(rec, http.MethodGet, false))    // R (uno)
		mux.HandleFunc("PATCH "+base+"/{id}", s.porID(rec, http.MethodPatch, true)) // U
		mux.HandleFunc("DELETE "+base+"/{id}", s.porID(rec, http.MethodDelete, false))
	}

	// Miembros de un proyecto: /api/v1/project/{id}/member[/{user_id}]
	mux.HandleFunc("POST /api/v1/project/{id}/member", s.agregarMiembro)
	mux.HandleFunc("GET /api/v1/project/{id}/member", s.listarMiembros)
	mux.HandleFunc("PATCH /api/v1/project/{id}/member/{user_id}", s.miembro(http.MethodPatch))
	mux.HandleFunc("DELETE /api/v1/project/{id}/member/{user_id}", s.miembro(http.MethodDelete))

	return registrarPeticiones(mux)
}

// POST /api/v1/<recurso>  -> 201 + registro creado con su id
func (s *Servidor) crear(rec Recurso) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		datos, err := leerCuerpo(r, rec, true)
		if err != nil {
			manejarError(w, err)
			return
		}
		fila, ok := s.unaFila(w, r, rec, http.MethodPost, url.Values{}, datos)
		if !ok {
			return
		}
		if fila == nil {
			responderError(w, http.StatusBadGateway, "PostgREST no devolvió el registro creado", "")
			return
		}
		if id, ok := fila["id"]; ok {
			w.Header().Set("Location", fmt.Sprintf("/api/v1/%s/%v", rec.Ruta, id))
		}
		responderJSON(w, http.StatusCreated, fila)
	}
}

// GET /api/v1/<recurso>  -> 200 + lista (con filtros opcionales)
func (s *Servidor) listar(rec Recurso) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		consulta, err := filtrosLista(r, rec)
		if err != nil {
			manejarError(w, err)
			return
		}
		consulta.Set("order", "id.asc")
		if filas, ok := s.filas(w, r, rec, http.MethodGet, consulta, nil); ok {
			responderJSON(w, http.StatusOK, filas)
		}
	}
}

// GET / PATCH / DELETE /api/v1/<recurso>/{id}
// Siempre envía el filtro id=eq.<id> a PostgREST, de modo que PATCH y DELETE
// solo pueden afectar a ESE registro (nunca a toda la tabla).
func (s *Servidor) porID(rec Recurso, metodo string, conCuerpo bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := leerID(r, "id")
		if err != nil {
			manejarError(w, err)
			return
		}
		var datos map[string]any
		if conCuerpo {
			if datos, err = leerCuerpo(r, rec, false); err != nil {
				manejarError(w, err)
				return
			}
		}
		consulta := url.Values{"id": {fmt.Sprintf("eq.%d", id)}}
		fila, ok := s.unaFila(w, r, rec, metodo, consulta, datos)
		if !ok {
			return
		}
		if fila == nil { // PostgREST devolvió [] -> no hay fila con ese id
			responderError(w, http.StatusNotFound, fmt.Sprintf("no existe %s con id %d", rec.Un, id), "")
			return
		}
		responderJSON(w, http.StatusOK, fila)
	}
}

// ---------- Miembros de proyecto (clave compuesta) ----------

// POST /api/v1/project/{id}/member  {"user_id": 3, "role": "lider"}
func (s *Servidor) agregarMiembro(w http.ResponseWriter, r *http.Request) {
	proyecto, err := leerID(r, "id")
	if err != nil {
		manejarError(w, err)
		return
	}
	datos, err := leerCuerpo(r, Miembros, true)
	if err != nil {
		manejarError(w, err)
		return
	}
	datos["project_id"] = proyecto
	fila, ok := s.unaFila(w, r, Miembros, http.MethodPost, url.Values{}, datos)
	if ok && fila != nil {
		responderJSON(w, http.StatusCreated, fila)
	}
}

// GET /api/v1/project/{id}/member
func (s *Servidor) listarMiembros(w http.ResponseWriter, r *http.Request) {
	proyecto, err := leerID(r, "id")
	if err != nil {
		manejarError(w, err)
		return
	}
	consulta := url.Values{"project_id": {fmt.Sprintf("eq.%d", proyecto)}, "order": {"user_id.asc"}}
	if filas, ok := s.filas(w, r, Miembros, http.MethodGet, consulta, nil); ok {
		responderJSON(w, http.StatusOK, filas)
	}
}

// PATCH / DELETE /api/v1/project/{id}/member/{user_id}
func (s *Servidor) miembro(metodo string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		proyecto, err := leerID(r, "id")
		if err != nil {
			manejarError(w, err)
			return
		}
		usuario, err := leerID(r, "user_id")
		if err != nil {
			manejarError(w, err)
			return
		}
		var datos map[string]any
		if metodo == http.MethodPatch {
			if datos, err = leerCuerpo(r, Miembros, false); err != nil {
				manejarError(w, err)
				return
			}
			if _, cambiaUsuario := datos["user_id"]; cambiaUsuario || len(datos) != 1 {
				manejarError(w, invalido("solo se puede modificar el campo \"role\" de un miembro"))
				return
			}
		}
		consulta := url.Values{
			"project_id": {fmt.Sprintf("eq.%d", proyecto)},
			"user_id":    {fmt.Sprintf("eq.%d", usuario)},
		}
		fila, ok := s.unaFila(w, r, Miembros, metodo, consulta, datos)
		if !ok {
			return
		}
		if fila == nil {
			responderError(w, http.StatusNotFound,
				fmt.Sprintf("el usuario %d no es miembro del proyecto %d", usuario, proyecto), "")
			return
		}
		responderJSON(w, http.StatusOK, fila)
	}
}

// ---------- Llamadas a PostgREST compartidas ----------

// filas llama a PostgREST y devuelve las filas. Si algo falla, ya respondió
// al cliente y devuelve ok=false.
func (s *Servidor) filas(w http.ResponseWriter, r *http.Request, rec Recurso, metodo string,
	consulta url.Values, datos map[string]any) ([]map[string]any, bool) {

	consulta.Set("select", rec.seleccion())
	var cuerpo any
	if datos != nil {
		cuerpo = datos
	}
	resp, err := s.pg.Hacer(r.Context(), metodo, rec.Tabla, consulta, cuerpo)
	if err != nil {
		manejarError(w, err)
		return nil, false
	}
	if resp.Status >= 300 {
		traducirErrorPG(w, resp, metodo, rec)
		return nil, false
	}
	var filas []map[string]any
	if err := json.Unmarshal(resp.Cuerpo, &filas); err != nil {
		responderError(w, http.StatusBadGateway, "respuesta de PostgREST no válida", err.Error())
		return nil, false
	}
	if filas == nil {
		filas = []map[string]any{}
	}
	return filas, true
}

// unaFila es como filas pero devuelve solo la primera (nil si no hay ninguna).
func (s *Servidor) unaFila(w http.ResponseWriter, r *http.Request, rec Recurso, metodo string,
	consulta url.Values, datos map[string]any) (map[string]any, bool) {

	filas, ok := s.filas(w, r, rec, metodo, consulta, datos)
	if !ok || len(filas) == 0 {
		return nil, ok
	}
	return filas[0], true
}

// registrarPeticiones escribe en consola cada petición: método, ruta,
// código de respuesta y duración. Útil para ver el flujo en la terminal de Air.
func registrarPeticiones(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		rw := &grabador{ResponseWriter: w, status: http.StatusOK}
		siguiente.ServeHTTP(rw, r)
		log.Printf("%-6s %-45s %d  %v", r.Method, r.URL.RequestURI(), rw.status, time.Since(inicio).Round(time.Millisecond))
	})
}

type grabador struct {
	http.ResponseWriter
	status int
}

func (g *grabador) WriteHeader(code int) {
	g.status = code
	g.ResponseWriter.WriteHeader(code)
}
