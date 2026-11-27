package api

// Correos con Brevo.
//
//	POST /api/v1/email              {"user_id":1, "subject":"...", "message":"...", "task_id":3, "to_email":"otro@correo.com"}
//	POST /api/v1/task/{id}/notify   avisa al usuario asignado (body opcional: {"to_email":"otro@correo.com"})
//	Automático: al crear o reasignar una tarea con usuario, se envía el aviso.
//
// Reglas:
//   - Solo se envía a usuarios ACTIVOS (users.is_active = true).
//   - Por defecto va al correo guardado del usuario; "to_email" permite elegir otro
//     destino solo para ese envío (el usuario igual debe existir y estar activo).
//   - Cada intento queda en la tabla emails (status enviado o fallido).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/NiltonGarnica/microservicio-tareas/internal/correo"
)

// Correo es lo que necesita la API para mandar emails (Brevo en producción).
type Correo interface {
	Configurado() bool
	Remitente() string
	Enviar(ctx context.Context, m correo.Mensaje) (string, error)
}

// Validación del cuerpo de POST /email.
var pedidoCorreo = Recurso{Ruta: "email", Un: "un correo", Campos: []Campo{
	{Nombre: "user_id", Tipo: Entero, Obligatorio: true},
	{Nombre: "subject", Tipo: Texto, Max: 255, Obligatorio: true},
	{Nombre: "message", Tipo: Texto, Max: 10000, Obligatorio: true},
	{Nombre: "task_id", Tipo: Entero, Nulable: true},
	{Nombre: "to_email", Tipo: Email, Max: 255, Nulable: true}, // opcional: otro destino
}}

// fallo es un error ya listo para responder al cliente.
type fallo struct {
	status       int
	msg, detalle string
}

// POST /api/v1/email
func (s *Servidor) enviarCorreo(rec Recurso) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		datos, err := leerCuerpo(r, pedidoCorreo, true)
		if err != nil {
			manejarError(w, err)
			return
		}
		texto := datos["message"].(string)
		// El mensaje puede venir en Markdown (tablas, listas, negritas): se convierte a HTML.
		cuerpoHTML := envolverHTML(correo.MarkdownAHTML(texto))
		var tarea any
		if v, ok := datos["task_id"]; ok {
			tarea = v
		}
		destino, _ := datos["to_email"].(string)
		fila, f := s.mandar(r.Context(), datos["user_id"].(int64), tarea, datos["subject"].(string), cuerpoHTML, texto, destino)
		responderEnvio(w, fila, f)
	}
}

// POST /api/v1/task/{id}/notify
func (s *Servidor) notificarTarea(w http.ResponseWriter, r *http.Request) {
	id, err := leerID(r, "id")
	if err != nil {
		manejarError(w, err)
		return
	}
	// Body opcional: {"to_email": "otro@correo.com"} para mandar el aviso a otro correo.
	destino := ""
	if cuerpo, _ := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<12)); len(strings.TrimSpace(string(cuerpo))) > 0 {
		var p struct {
			ToEmail json.RawMessage `json:"to_email"`
		}
		if json.Unmarshal(cuerpo, &p) != nil {
			manejarError(w, invalido(`el cuerpo debe ser {"to_email": "correo@ejemplo.com"} o vacío`))
			return
		}
		if len(p.ToEmail) > 0 && string(p.ToEmail) != "null" {
			v, err := validarValor(Campo{Nombre: "to_email", Tipo: Email, Max: 255}, p.ToEmail)
			if err != nil {
				manejarError(w, err)
				return
			}
			destino = v.(string)
		}
	}
	fila, f := s.avisarTarea(r.Context(), id, destino)
	responderEnvio(w, fila, f)
}

// avisarTarea arma el correo de "nueva tarea asignada" y lo manda.
func (s *Servidor) avisarTarea(ctx context.Context, tareaID int64, destino string) (map[string]any, *fallo) {
	tarea, f := s.buscarFila(ctx, "tasks", tareaID, "id,title,description,status,priority,due_date,project_id,assigned_to_user_id")
	if f != nil {
		return nil, f
	}
	if tarea == nil {
		return nil, &fallo{http.StatusNotFound, fmt.Sprintf("no existe una tarea con id %d", tareaID), ""}
	}
	usuarioID, ok := aEntero(tarea["assigned_to_user_id"])
	if !ok {
		return nil, &fallo{http.StatusConflict, "la tarea no tiene un usuario asignado", ""}
	}
	proyecto := "—"
	if pid, ok := aEntero(tarea["project_id"]); ok {
		if p, _ := s.buscarFila(ctx, "projects", pid, "id,name,code"); p != nil {
			proyecto = fmt.Sprintf("%v (%v)", p["name"], p["code"])
		}
	}
	asunto, cuerpoHTML, texto := plantillaTarea(tarea, proyecto)
	return s.mandar(ctx, usuarioID, tareaID, asunto, cuerpoHTML, texto, destino)
}

// avisarEnSegundoPlano se usa al crear/reasignar tareas: no hace esperar la
// respuesta y, si falla, el intento igual queda en la tabla emails.
func (s *Servidor) avisarEnSegundoPlano(fila map[string]any) {
	if s.mail == nil || !s.mail.Configurado() {
		return
	}
	id, ok1 := aEntero(fila["id"])
	_, ok2 := aEntero(fila["assigned_to_user_id"])
	if !ok1 || !ok2 {
		return
	}
	go func() {
		ctx, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelar()
		if _, f := s.avisarTarea(ctx, id, ""); f != nil {
			log.Printf("aviso por correo de la tarea %d: %s %s", id, f.msg, f.detalle)
		} else {
			log.Printf("aviso por correo de la tarea %d enviado", id)
		}
	}()
}

// mandar revisa el usuario, envía con Brevo y guarda el intento en emails.
// destino: si no está vacío, se usa en lugar del correo guardado del usuario.
func (s *Servidor) mandar(ctx context.Context, usuarioID int64, tareaID any, asunto, cuerpoHTML, texto, destino string) (map[string]any, *fallo) {
	if s.mail == nil || !s.mail.Configurado() {
		return nil, &fallo{http.StatusServiceUnavailable, "Brevo no está configurado: pon BREVO_API_KEY y BREVO_SENDER_EMAIL en el .env", ""}
	}
	u, f := s.buscarFila(ctx, "users", usuarioID, "id,email,first_name,last_name,is_active")
	if f != nil {
		return nil, f
	}
	if u == nil {
		return nil, &fallo{http.StatusNotFound, fmt.Sprintf("no existe un usuario con id %d", usuarioID), ""}
	}
	nombre := strings.TrimSpace(fmt.Sprintf("%v %v", u["first_name"], u["last_name"]))
	if activo, _ := u["is_active"].(bool); !activo {
		return nil, &fallo{http.StatusConflict,
			fmt.Sprintf("el usuario %s está inactivo: solo se envían correos a usuarios activos", nombre), ""}
	}
	para, _ := u["email"].(string)
	if destino != "" {
		para = destino
	}

	idMensaje, errEnvio := s.mail.Enviar(ctx, correo.Mensaje{
		Para: para, NombrePara: nombre, Asunto: asunto, HTML: cuerpoHTML, Texto: texto,
	})

	registro := map[string]any{
		"user_id": usuarioID, "task_id": tareaID, "from_email": s.mail.Remitente(),
		"to_email": para, "subject": asunto, "body": cuerpoHTML, "status": "enviado",
	}
	if errEnvio != nil {
		registro["status"], registro["error"] = "fallido", errEnvio.Error()
	} else {
		registro["provider_message_id"] = idMensaje
	}
	resp, err := s.pg.Hacer(ctx, http.MethodPost, "emails", url.Values{"select": {"*"}}, registro)
	var fila map[string]any
	if err == nil && resp.Status < 300 {
		fila, _ = primeraFilaJSON(resp.Cuerpo)
	} else {
		log.Printf("no se pudo guardar el correo en la tabla emails: %v", err)
	}

	if errEnvio != nil {
		status := http.StatusBadGateway
		var eb *correo.ErrorBrevo
		if errors.As(errEnvio, &eb) && eb.Status == http.StatusUnauthorized {
			status = http.StatusServiceUnavailable // la API key está mal: es un problema de configuración
		}
		return fila, &fallo{status, "Brevo no pudo enviar el correo (quedó registrado como fallido)", errEnvio.Error()}
	}
	return fila, nil
}

// buscarFila trae una fila por id (nil si no existe).
func (s *Servidor) buscarFila(ctx context.Context, tabla string, id int64, columnas string) (map[string]any, *fallo) {
	resp, err := s.pg.Hacer(ctx, http.MethodGet, tabla,
		url.Values{"id": {fmt.Sprintf("eq.%d", id)}, "select": {columnas}}, nil)
	if err != nil {
		return nil, &fallo{http.StatusServiceUnavailable, "PostgREST no está disponible", err.Error()}
	}
	if resp.Status >= 300 {
		return nil, &fallo{http.StatusBadGateway, "PostgREST devolvió un error", string(resp.Cuerpo)}
	}
	fila, _ := primeraFilaJSON(resp.Cuerpo)
	return fila, nil
}

func responderEnvio(w http.ResponseWriter, fila map[string]any, f *fallo) {
	if f == nil {
		responderJSON(w, http.StatusCreated, fila)
		return
	}
	if fila != nil { // se intentó y quedó registrado como fallido
		responderJSON(w, f.status, map[string]any{"error": f.msg, "detalle": f.detalle, "registro": fila})
		return
	}
	responderError(w, f.status, f.msg, f.detalle)
}

// plantillaTarea arma el asunto y el cuerpo del aviso de tarea asignada.
func plantillaTarea(t map[string]any, proyecto string) (asunto, cuerpoHTML, texto string) {
	titulo := fmt.Sprint(t["title"])
	valor := func(k string) string {
		if v, ok := t[k]; ok && v != nil && fmt.Sprint(v) != "" {
			return fmt.Sprint(v)
		}
		return "—"
	}
	asunto = "Nueva tarea asignada: " + titulo
	filas := [][2]string{
		{"Proyecto", proyecto}, {"Estado", valor("status")},
		{"Prioridad", valor("priority")}, {"Fecha límite", valor("due_date")},
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "<h2>Nueva tarea asignada</h2><p><b>%s</b></p>", html.EscapeString(titulo))
	if d := valor("description"); d != "—" {
		sb.WriteString(correo.MarkdownAHTML(d))
	}
	sb.WriteString("<table>")
	var tx strings.Builder
	fmt.Fprintf(&tx, "Nueva tarea asignada: %s\n", titulo)
	for _, f := range filas {
		fmt.Fprintf(&sb, "<tr><td><b>%s:</b></td><td>%s</td></tr>", f[0], html.EscapeString(f[1]))
		fmt.Fprintf(&tx, "%s: %s\n", f[0], f[1])
	}
	sb.WriteString("</table><p>— Microservicio de tareas</p>")
	return asunto, envolverHTML(sb.String()), tx.String()
}

func aEntero(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), n > 0
	case int64:
		return n, n > 0
	case json.Number:
		i, err := n.Int64()
		return i, err == nil && i > 0
	}
	return 0, false
}

func primeraFilaJSON(b []byte) (map[string]any, bool) {
	var filas []map[string]any
	if json.Unmarshal(b, &filas) != nil || len(filas) == 0 {
		return nil, false
	}
	return filas[0], true
}

// envolverHTML le da al correo una letra legible y un ancho cómodo.
func envolverHTML(cuerpo string) string {
	return `<div style="font-family:Segoe UI,Arial,sans-serif;font-size:15px;line-height:1.5;color:#1f2328;max-width:760px">` +
		cuerpo + `</div>`
}
