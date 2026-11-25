package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NiltonGarnica/microservicio-tareas/internal/postgrest"
)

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
	router := NuevoRouter(postgrest.Nuevo(pg.URL))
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
	router := NuevoRouter(postgrest.Nuevo("http://127.0.0.1:1")) // nadie escucha ahí
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/role", nil))
	if rec.Code != 503 {
		t.Fatalf("esperaba 503, obtuve %d", rec.Code)
	}
}

func TestHay34Rutas(t *testing.T) {
	if n := len(Recursos)*5 + 4; n != 34 {
		t.Fatalf("esperaba 34 combinaciones método+ruta, hay %d", n)
	}
}
