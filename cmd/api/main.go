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
	"github.com/NiltonGarnica/microservicio-tareas/internal/correo"
	"github.com/NiltonGarnica/microservicio-tareas/internal/lightpanda"
	"github.com/NiltonGarnica/microservicio-tareas/internal/postgrest"
)

func main() {
	config.CargarEnv(".env")

	puerto := config.Obtener("API_PORT", "8080")
	urlPostgrest := config.Obtener("POSTGREST_URL", "http://localhost:3000")

	urlLightpanda := config.Obtener("LIGHTPANDA_URL", "ws://127.0.0.1:9222/")

	brevo := correo.Nuevo(
		config.Obtener("BREVO_URL", "https://api.brevo.com/v3/smtp/email"),
		config.Obtener("BREVO_API_KEY", ""),
		config.Obtener("BREVO_SENDER_EMAIL", ""),
		config.Obtener("BREVO_SENDER_NAME", "Jhoel"),
	)
	if brevo.Configurado() {
		log.Printf("Correos con Brevo activados, remitente: %s", brevo.Remitente())
	} else {
		log.Printf("Brevo sin configurar: /email y los avisos de tareas responderán 503")
	}

	router := api.NuevoRouter(postgrest.Nuevo(urlPostgrest), lightpanda.Nuevo(urlLightpanda), brevo)

	srv := &http.Server{
		Addr:              ":" + puerto,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("API Go escuchando en http://localhost:%s/api/v1 (PostgREST: %s, Lightpanda: %s)", puerto, urlPostgrest, urlLightpanda)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
