package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NiltonGarnica/microservicio-tareas/internal/lightpanda"
	"github.com/NiltonGarnica/microservicio-tareas/internal/postgrest"
)

// extractorFalso simula Lightpanda en las pruebas.
type extractorFalso struct{ err error }

func (e extractorFalso) Extraer(_ context.Context, u string) (*lightpanda.Pagina, error) {
	if e.err != nil {
		return nil, e.err
	}
	return &lightpanda.Pagina{URLFinal: u, Titulo: "Ejemplo", Texto: "hola", Markdown: "# Ejemplo\n\nhola",
		Enlaces: []lightpanda.Enlace{{Texto: "Inicio", URL: u + "/"}}}, nil
}

// falsoPostgrest simula PostgREST: guarda la última petición recibida y
// responde lo que le indiquemos.
type falsoPostgrest struct {
	metodo, ruta, consulta, cuerpo string
	status                         int
	respuesta                      string
}

func (f *falsoPostgrest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.metodo, f.ruta, f.consulta, f.cuerpo = r.Method, r.URL.Path, r.URL.RawQuery, string(b)
	w.WriteHeader(f.status)
	io.WriteString(w, f.respuesta)
}

func probar(t *testing.T, f *falsoPostgrest, metodo, ruta, cuerpo string) *httptest.ResponseRecorder {
	t.Helper()
	pg := httptest.NewServer(f)
	defer pg.Close()
	router := NuevoRouter(postgrest.Nuevo(pg.URL), extractorFalso{}, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo)))
	return rec
}

func TestCrearDevuelve201ConID(t *testing.T) {
	f := &falsoPostgrest{status: 201, respuesta: `[{"id":7,"name":"admin"}]`}
	r := probar(t, f, "POST", "/api/v1/role", `{"name":"  admin "}`)
	if r.Code != 201 || !strings.Contains(r.Body.String(), `"id":7`) {
		t.Fatalf("esperaba 201 con id, obtuve %d %s", r.Code, r.Body)
	}
	if f.ruta != "/roles" || f.cuerpo != `{"name":"admin"}` {
		t.Fatalf("petición a PostgREST incorrecta: %s %s", f.ruta, f.cuerpo)
	}
}

func TestModificarSoloAfectaAlID(t *testing.T) {
	f := &falsoPostgrest{status: 200, respuesta: `[{"id":5,"status":"completada"}]`}
	r := probar(t, f, "PATCH", "/api/v1/task/5", `{"status":"completada"}`)
	if r.Code != 200 || !strings.Contains(f.consulta, "id=eq.5") {
		t.Fatalf("PATCH debe filtrar id=eq.5; obtuve %d, consulta %q", r.Code, f.consulta)
	}
}

func TestInexistenteDevuelve404(t *testing.T) {
	f := &falsoPostgrest{status: 200, respuesta: `[]`}
	if r := probar(t, f, "DELETE", "/api/v1/project/99", ""); r.Code != 404 {
		t.Fatalf("esperaba 404, obtuve %d", r.Code)
	}
}

func TestConflictos409(t *testing.T) {
	for _, code := range []string{"23505", "23503"} {
		f := &falsoPostgrest{status: 409, respuesta: `{"code":"` + code + `","message":"x"}`}
		if r := probar(t, f, "DELETE", "/api/v1/project/1", ""); r.Code != 409 {
			t.Fatalf("SQLSTATE %s: esperaba 409, obtuve %d", code, r.Code)
		}
	}
}

func TestFiltrosDeTareas(t *testing.T) {
	f := &falsoPostgrest{status: 200, respuesta: `[]`}
	probar(t, f, "GET", "/api/v1/task?project_id=3&status=pendiente", "")
	for _, parte := range []string{"project_id=eq.3", "status=eq.pendiente", "order=id.asc"} {
		if !strings.Contains(f.consulta, parte) {
			t.Fatalf("falta %q en la consulta %q", parte, f.consulta)
		}
	}
}

func TestValidaciones400(t *testing.T) {
	casos := []struct{ metodo, ruta, cuerpo string }{
		{"GET", "/api/v1/user/abc", ""},
		{"POST", "/api/v1/user", `{"first_name":"Ana"}`}, // faltan campos
		{"POST", "/api/v1/role", `{"name":""}`},          // vacío
		{"POST", "/api/v1/task", `{"title":"x","project_id":1,"created_by_user_id":1,"status":"hecho"}`},
		{"POST", "/api/v1/user", `{"role_id":1,"email":"a@b.co","password":"123","first_name":"A","last_name":"B"}`},
		{"POST", "/api/v1/project", `{"name":"P","code":"P1","owner_id":1,"start_date":"25/11/2026"}`},
		{"POST", "/api/v1/equipment", `{"category_id":1,"asset_tag":"A","brand":"B","model":"M","specs":[1]}`},
		{"PATCH", "/api/v1/role/1", `{}`},
		{"PATCH", "/api/v1/project/1/member/2", `{"user_id":3}`},
		{"GET", "/api/v1/task?status=otro", ""},
		{"GET", "/api/v1/role?status=x", ""},
	}
	for _, c := range casos {
		f := &falsoPostgrest{status: 200, respuesta: `[]`}
		if r := probar(t, f, c.metodo, c.ruta, c.cuerpo); r.Code != 400 {
			t.Errorf("%s %s: esperaba 400, obtuve %d", c.metodo, c.ruta, r.Code)
		}
	}
}

func TestPasswordSeGuardaEnSuColumnaYNoSeDevuelve(t *testing.T) {
	f := &falsoPostgrest{status: 201, respuesta: `[{"id":1}]`}
	probar(t, f, "POST", "/api/v1/user",
		`{"role_id":1,"email":"a@b.co","password":"secreto123","first_name":"A","last_name":"B"}`)
	if !strings.Contains(f.cuerpo, `"password_hash":"secreto123"`) {
		t.Fatalf("password debe enviarse en la columna password_hash: %s", f.cuerpo)
	}
	if strings.Contains(f.consulta, "password_hash") || !strings.Contains(f.consulta, "select=") {
		t.Fatalf("el select no debe pedir password_hash: %s", f.consulta)
	}
}

func TestMiembroUsaClaveCompuesta(t *testing.T) {
	f := &falsoPostgrest{status: 200, respuesta: `[{"project_id":4,"user_id":9,"role":"lider"}]`}
	r := probar(t, f, "PATCH", "/api/v1/project/4/member/9", `{"role":"lider"}`)
	if r.Code != 200 || !strings.Contains(f.consulta, "project_id=eq.4") || !strings.Contains(f.consulta, "user_id=eq.9") {
		t.Fatalf("esperaba filtro por project_id y user_id; obtuve %d %q", r.Code, f.consulta)
	}
}

func TestPostgrestCaido503(t *testing.T) {
	router := NuevoRouter(postgrest.Nuevo("http://127.0.0.1:1"), nil, nil) // nadie escucha ahí
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/role", nil))
	if rec.Code != 503 {
		t.Fatalf("esperaba 503, obtuve %d", rec.Code)
	}
}

func TestHay55Rutas(t *testing.T) {
	// 10 recursos x 5 + 4 de miembros + 1 de aviso (/task/{id}/notify)
	if n := len(Recursos)*5 + 4 + 1; n != 55 {
		t.Fatalf("esperaba 55 combinaciones método+ruta, hay %d", n)
	}
}

func TestEmailSinBrevo503(t *testing.T) {
	f := &falsoPostgrest{status: 200, respuesta: `[]`}
	r := probar(t, f, "POST", "/api/v1/email", `{"user_id":1,"subject":"Hola","message":"prueba"}`)
	if r.Code != 503 {
		t.Fatalf("sin Brevo configurado esperaba 503, obtuve %d", r.Code)
	}
	if r := probar(t, f, "POST", "/api/v1/email", `{"subject":"Hola"}`); r.Code != 400 {
		t.Fatalf("faltan campos: esperaba 400, obtuve %d", r.Code)
	}
}

func TestContadorAceptaCeroYRechazaNegativos(t *testing.T) {
	f := &falsoPostgrest{status: 201, respuesta: `[{"id":1}]`}
	ok := probar(t, f, "POST", "/api/v1/llm-usage",
		`{"session_id":1,"provider":"gemini","model":"m","prompt_tokens":120,"completion_tokens":0}`)
	if ok.Code != 201 {
		t.Fatalf("0 tokens de salida debe ser válido; obtuve %d %s", ok.Code, ok.Body)
	}
	mal := probar(t, f, "POST", "/api/v1/llm-usage",
		`{"session_id":1,"provider":"gemini","model":"m","prompt_tokens":-5,"completion_tokens":1}`)
	if mal.Code != 400 {
		t.Fatalf("tokens negativos deben dar 400; obtuve %d", mal.Code)
	}
}

func TestSearchGuardaLoQueExtraeLightpanda(t *testing.T) {
	f := &falsoPostgrest{status: 201, respuesta: `[{"id":1,"title":"Ejemplo","links_count":1}]`}
	r := probar(t, f, "POST", "/api/v1/search", `{"url":"https://example.com"}`)
	if r.Code != 201 || f.ruta != "/searches" {
		t.Fatalf("esperaba 201 y guardar en /searches; obtuve %d %s", r.Code, f.ruta)
	}
	if !strings.Contains(f.cuerpo, `"title":"Ejemplo"`) || !strings.Contains(f.cuerpo, `"links":[{"texto":"Inicio"`) ||
		!strings.Contains(f.cuerpo, `"markdown":"# Ejemplo\n\nhola"`) {
		t.Fatalf("no se guardó lo extraído: %s", f.cuerpo)
	}
}

func TestSearchValidaURL(t *testing.T) {
	for _, c := range []string{`{}`, `{"url":"ftp://x.com"}`, `{"url":"example.com"}`, `no json`} {
		f := &falsoPostgrest{status: 201, respuesta: `[]`}
		if r := probar(t, f, "POST", "/api/v1/search", c); r.Code != 400 {
			t.Errorf("%s: esperaba 400, obtuve %d", c, r.Code)
		}
	}
}

func TestSearchLightpandaApagado503(t *testing.T) {
	pg := httptest.NewServer(&falsoPostgrest{status: 201, respuesta: `[]`})
	defer pg.Close()
	router := NuevoRouter(postgrest.Nuevo(pg.URL), extractorFalso{err: fmt.Errorf("%w: dial tcp", lightpanda.ErrNoDisponible)}, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/search", strings.NewReader(`{"url":"https://example.com"}`)))
	if rec.Code != 503 {
		t.Fatalf("esperaba 503, obtuve %d", rec.Code)
	}
}

// Scalar y Postman a veces mandan una fila vacía ("&="): se ignora.
func TestFiltroVacioSeIgnora(t *testing.T) {
	f := &falsoPostgrest{status: 200, respuesta: `[]`}
	r := probar(t, f, "GET", "/api/v1/chat-session?user_id=2&=&status=", "")
	if r.Code != 200 || !strings.Contains(f.consulta, "user_id=eq.2") {
		t.Fatalf("esperaba 200 filtrando por user_id; obtuve %d, consulta %q", r.Code, f.consulta)
	}
}
