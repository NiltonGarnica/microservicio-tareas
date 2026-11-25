// Microservicio REST: publica /api/v1/... y reenvía cada operación a PostgREST.
//
// Flujo: cliente -> esta API Go -> PostgREST -> PostgreSQL
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/NiltonGarnica/microservicio-tareas/internal/api"
	"github.com/NiltonGarnica/microservicio-tareas/internal/config"
	"github.com/NiltonGarnica/microservicio-tareas/internal/postgrest"
)

func main() {
	config.CargarEnv(".env")

	puerto := config.Obtener("API_PORT", "8080")
	urlPostgrest := config.Obtener("POSTGREST_URL", "http://localhost:3000")

	router := api.NuevoRouter(postgrest.Nuevo(urlPostgrest))

	srv := &http.Server{
		Addr:              ":" + puerto,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("API Go escuchando en http://localhost:%s/api/v1 (PostgREST: %s)", puerto, urlPostgrest)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
