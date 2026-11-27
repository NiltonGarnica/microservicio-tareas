package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NiltonGarnica/microservicio-tareas/internal/postgrest"
)

func pedirDoc(t *testing.T, ruta string) *httptest.ResponseRecorder {
	t.Helper()
	router := NuevoRouter(postgrest.Nuevo("http://127.0.0.1:1"), extractorFalso{}, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", ruta, nil))
	if rec.Code != 200 {
		t.Fatalf("%s respondió %d", ruta, rec.Code)
	}
	return rec
}

// La especificación OpenAPI documenta exactamente las 55 rutas de la API.
func TestOpenAPIDocumentaLas55Rutas(t *testing.T) {
	var spec struct {
		OpenAPI string                               `json:"openapi"`
		Paths   map[string]map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(pedirDoc(t, "/openapi.json").Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, ops := range spec.Paths {
		total += len(ops)
	}
	if spec.OpenAPI != "3.1.0" || total != len(Recursos)*5+4+1 {
		t.Fatalf("openapi %q con %d operaciones; esperaba %d", spec.OpenAPI, total, len(Recursos)*5+4+1)
	}
	if _, ok := spec.Paths["/api/v1/project/{id}/member/{user_id}"]["patch"]; !ok {
		t.Fatal("falta PATCH de miembros")
	}
}

func TestDocsScalarYMarkdown(t *testing.T) {
	if b := pedirDoc(t, "/docs").Body.String(); !strings.Contains(b, "createApiReference") || !strings.Contains(b, "/openapi.json") {
		t.Fatal("/docs no carga Scalar")
	}
	md := pedirDoc(t, "/docs.md").Body.String()
	for _, esperado := range []string{"| `POST` | `/api/v1/email` |", "| `DELETE` | `/api/v1/task/{id}` |", "### task", "`pendiente`"} {
		if !strings.Contains(md, esperado) {
			t.Fatalf("falta %q en /docs.md", esperado)
		}
	}
}
