package api

// Este archivo es el "mapa" del microservicio: qué ruta pública corresponde
// a qué tabla de PostgreSQL y qué campos acepta cada recurso.
// Los CRUD comparten el mismo código (handlers.go); solo cambia esta tabla.

// Tipo de dato que se espera en un campo JSON.
type Tipo int

const (
	Texto      Tipo = iota // texto; con Max = longitud máxima (varchar)
	Email                  // texto con forma de correo
	Password               // contraseña en texto plano (la BD guarda el hash)
	Entero                 // ID numérico > 0 (clave foránea)
	Enum                   // uno de Valores
	Fecha                  // "AAAA-MM-DD"
	Booleano               // true / false
	ObjetoJSON             // objeto JSON libre (jsonb)
	Contador               // número entero >= 0 (tokens, milisegundos)
)

// Valores de los tipos enumerados (deben coincidir con 01_esquema.sql).
var (
	EstadosTarea    = []string{"pendiente", "en_progreso", "completada"}
	PrioridadTarea  = []string{"baja", "media", "alta"}
	EstadosEquipo   = []string{"disponible", "asignado", "en_mantenimiento", "de_baja"}
	RolesEnProyecto = []string{"lider", "miembro", "observador"}
)

// Campo describe una columna que el cliente puede enviar.
type Campo struct {
	Nombre      string // nombre en el JSON
	Columna     string // columna en la tabla, si es distinta del nombre
	Tipo        Tipo
	Max         int      // longitud máxima para Texto (0 = sin límite)
	Valores     []string // valores permitidos para Enum
	Obligatorio bool     // debe venir al crear (POST)
	Nulable     bool     // acepta null
}

func (c Campo) columna() string {
	if c.Columna != "" {
		return c.Columna
	}
	return c.Nombre
}

// Recurso une una ruta pública con una tabla.
type Recurso struct {
	Ruta    string  // segmento de la URL: /api/v1/<Ruta>
	Tabla   string  // tabla en el esquema api de PostgreSQL
	Un, El  string  // "un rol" / "el rol": para los mensajes
	Select  string  // columnas que se devuelven ("" = todas)
	Campos  []Campo // campos permitidos en POST/PATCH
	Filtros []Campo // filtros opcionales en GET de la lista
	// PostPropio: el POST no es el genérico sino uno propio:
	// "search" (Lightpanda, busqueda.go) o "email" (Brevo, correo.go).
	PostPropio string
}

func (r Recurso) seleccion() string {
	if r.Select == "" {
		return "*"
	}
	return r.Select
}

// Recursos con clave primaria simple "id". Cada uno tiene 5 rutas CRUD.
// Las 5 primeras son las de la práctica; equipment-category es la tabla de
// apoyo que exige equipments.category_id; chat-session y llm-usage guardan el
// contador de tokens del chat con IA; search guarda las páginas leídas con Lightpanda;
// email guarda los correos enviados con Brevo.
var Recursos = []Recurso{
	{
		Ruta: "role", Tabla: "roles", Un: "un rol", El: "el rol",
		Campos: []Campo{
			{Nombre: "name", Tipo: Texto, Max: 50, Obligatorio: true},
			{Nombre: "description", Tipo: Texto, Nulable: true},
		},
	},
	{
		Ruta: "user", Tabla: "users", Un: "un usuario", El: "el usuario",
		// password_hash nunca se devuelve al cliente.
		Select: "id,role_id,email,first_name,last_name,is_active,created_at,updated_at",
		Campos: []Campo{
			{Nombre: "role_id", Tipo: Entero, Obligatorio: true},
			{Nombre: "email", Tipo: Email, Max: 255, Obligatorio: true},
			{Nombre: "password", Columna: "password_hash", Tipo: Password, Obligatorio: true},
			{Nombre: "first_name", Tipo: Texto, Max: 100, Obligatorio: true},
			{Nombre: "last_name", Tipo: Texto, Max: 100, Obligatorio: true},
			{Nombre: "is_active", Tipo: Booleano},
		},
		Filtros: []Campo{
			{Nombre: "role_id", Tipo: Entero},
			{Nombre: "is_active", Tipo: Booleano},
		},
	},
	{
		Ruta: "project", Tabla: "projects", Un: "un proyecto", El: "el proyecto",
		Campos: []Campo{
			{Nombre: "name", Tipo: Texto, Max: 150, Obligatorio: true},
			{Nombre: "code", Tipo: Texto, Max: 20, Obligatorio: true},
			{Nombre: "description", Tipo: Texto, Nulable: true},
			{Nombre: "owner_id", Tipo: Entero, Obligatorio: true},
			{Nombre: "start_date", Tipo: Fecha, Nulable: true},
			{Nombre: "end_date", Tipo: Fecha, Nulable: true},
			{Nombre: "is_active", Tipo: Booleano},
		},
		Filtros: []Campo{
			{Nombre: "owner_id", Tipo: Entero},
			{Nombre: "is_active", Tipo: Booleano},
		},
	},
	{
		Ruta: "task", Tabla: "tasks", Un: "una tarea", El: "la tarea",
		Campos: []Campo{
			{Nombre: "project_id", Tipo: Entero, Obligatorio: true},
			{Nombre: "assigned_to_user_id", Tipo: Entero, Nulable: true}, // null = sin asignar
			{Nombre: "created_by_user_id", Tipo: Entero, Obligatorio: true},
			{Nombre: "title", Tipo: Texto, Max: 200, Obligatorio: true},
			{Nombre: "description", Tipo: Texto, Nulable: true},
			{Nombre: "status", Tipo: Enum, Valores: EstadosTarea},     // por defecto 'pendiente'
			{Nombre: "priority", Tipo: Enum, Valores: PrioridadTarea}, // por defecto 'media'
			{Nombre: "due_date", Tipo: Fecha, Nulable: true},
		},
		Filtros: []Campo{
			{Nombre: "project_id", Tipo: Entero},
			{Nombre: "status", Tipo: Enum, Valores: EstadosTarea},
			{Nombre: "priority", Tipo: Enum, Valores: PrioridadTarea},
			{Nombre: "assigned_to_user_id", Tipo: Entero},
		},
	},
	{
		Ruta: "equipment", Tabla: "equipments", Un: "un equipo", El: "el equipo",
		Campos: []Campo{
			{Nombre: "category_id", Tipo: Entero, Obligatorio: true},
			{Nombre: "current_user_id", Tipo: Entero, Nulable: true}, // null = nadie lo tiene
			{Nombre: "asset_tag", Tipo: Texto, Max: 50, Obligatorio: true},
			{Nombre: "serial_number", Tipo: Texto, Max: 100, Nulable: true},
			{Nombre: "brand", Tipo: Texto, Max: 100, Obligatorio: true},
			{Nombre: "model", Tipo: Texto, Max: 100, Obligatorio: true},
			{Nombre: "specs", Tipo: ObjetoJSON, Nulable: true},
			{Nombre: "status", Tipo: Enum, Valores: EstadosEquipo}, // por defecto 'disponible'
			{Nombre: "purchase_date", Tipo: Fecha, Nulable: true},
		},
		Filtros: []Campo{
			{Nombre: "category_id", Tipo: Entero},
			{Nombre: "current_user_id", Tipo: Entero},
			{Nombre: "status", Tipo: Enum, Valores: EstadosEquipo},
		},
	},
	{
		Ruta: "equipment-category", Tabla: "equipment_categories", Un: "una categoría", El: "la categoría",
		Campos: []Campo{
			{Nombre: "name", Tipo: Texto, Max: 100, Obligatorio: true},
			{Nombre: "description", Tipo: Texto, Nulable: true},
		},
	},
	{
		Ruta: "chat-session", Tabla: "chat_sessions", Un: "una sesión de chat", El: "la sesión de chat",
		Campos: []Campo{
			{Nombre: "user_id", Tipo: Entero, Nulable: true},
		},
		Filtros: []Campo{
			{Nombre: "user_id", Tipo: Entero},
		},
	},
	{
		Ruta: "llm-usage", Tabla: "llm_usage", Un: "un registro de uso", El: "el registro de uso",
		Campos: []Campo{
			{Nombre: "session_id", Tipo: Entero, Obligatorio: true},
			{Nombre: "provider", Tipo: Texto, Max: 30, Obligatorio: true},
			{Nombre: "model", Tipo: Texto, Max: 100, Obligatorio: true},
			{Nombre: "prompt_tokens", Tipo: Contador, Obligatorio: true},
			{Nombre: "completion_tokens", Tipo: Contador, Obligatorio: true},
			{Nombre: "tool_called", Tipo: Texto, Max: 50, Nulable: true},
			{Nombre: "user_message", Tipo: Texto, Nulable: true},
			{Nombre: "status", Tipo: Texto, Max: 20},
			{Nombre: "latency_ms", Tipo: Contador, Nulable: true},
		},
		Filtros: []Campo{
			{Nombre: "session_id", Tipo: Entero},
			{Nombre: "provider", Tipo: Texto},
			{Nombre: "status", Tipo: Texto},
		},
	},
	{
		// POST /search lo atiende busqueda.go (Lightpanda); el resto es genérico.
		Ruta: "search", Tabla: "searches", Un: "una búsqueda", El: "la búsqueda",
		PostPropio: "search",
		Campos: []Campo{ // solo para PATCH
			{Nombre: "title", Tipo: Texto, Nulable: true},
			{Nombre: "created_by_user_id", Tipo: Entero, Nulable: true},
		},
		Filtros: []Campo{
			{Nombre: "created_by_user_id", Tipo: Entero},
		},
	},
	{
		// POST /email envía con Brevo (correo.go); GET y DELETE son genéricos.
		Ruta: "email", Tabla: "emails", Un: "un correo", El: "el correo",
		PostPropio: "email",
		Filtros: []Campo{
			{Nombre: "user_id", Tipo: Entero},
			{Nombre: "task_id", Tipo: Entero},
			{Nombre: "status", Tipo: Texto},
		},
	},
}

// Miembros es la tabla puente project_members. No tiene "id": su clave es
// (project_id, user_id), por eso usa rutas anidadas (ver miembros.go).
var Miembros = Recurso{
	Ruta: "project/{id}/member", Tabla: "project_members", Un: "un miembro", El: "el miembro",
	Campos: []Campo{
		{Nombre: "user_id", Tipo: Entero, Obligatorio: true},
		{Nombre: "role", Tipo: Enum, Valores: RolesEnProyecto}, // por defecto 'miembro'
	},
}
