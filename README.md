# Microservicio de tareas (Go + PostgREST + PostgreSQL + MCP)

Práctica universitaria: un microservicio en Go que gestiona **usuarios, roles, proyectos,
tareas y equipamiento** sobre un modelo de **7 tablas**, con un CRUD por tabla y un
**servidor MCP** que permite a un asistente de IA usar los mismos endpoints.

## 1. Arquitectura

```mermaid
flowchart LR
    C[Cliente HTTP<br/>PowerShell / Postman] -->|JSON /api/v1| G[Microservicio Go<br/>:8080]
    A[Cliente MCP<br/>Claude Desktop] -->|stdio| M[Servidor MCP<br/>mcp-tareas.exe]
    M -->|HTTP /api/v1| G
    G -->|HTTP /tabla?id=eq.N| P[PostgREST<br/>:3000]
    P -->|SQL| D[(PostgreSQL<br/>:5432<br/>esquema api)]
```

| Pieza | Qué hace |
|---|---|
| **PostgreSQL** | Guarda los datos y hace cumplir las reglas: claves primarias, foráneas, `UNIQUE`, `CHECK`, `ON DELETE RESTRICT`. |
| **PostgREST** | Convierte cada tabla del esquema `api` en un endpoint HTTP (`/tasks`, `/roles`...). No tiene reglas de negocio. |
| **Microservicio Go** | Publica la API oficial bajo `/api/v1` con los nombres de la práctica (`/task`, `/user`...), valida la entrada, traduce errores de PostgreSQL a códigos HTTP claros y llama a PostgREST. |
| **Air** | En desarrollo, recompila y reinicia el microservicio Go cada vez que guardas un `.go`. |
| **Servidor MCP** | Ofrece herramientas (`crear_proyecto`, `crear_tarea`, `listar_tareas`) a un asistente. Cada herramienta llama a la API Go. |

- Petición normal: **cliente → API Go → PostgREST → PostgreSQL**
- Desde un asistente: **cliente MCP → servidor MCP → API Go → PostgREST → PostgreSQL**

El modelo de datos y sus cardinalidades están en [docs/modelo-er.md](docs/modelo-er.md).

### Alcance y preguntas pendientes

El alcance implementado son las **7 tablas del diagrama**: `roles`, `users`, `projects`,
`project_members`, `tasks`, `equipment_categories` y `equipments`. Las cinco entidades de la
práctica (usuarios, roles, proyectos, tareas y equipamiento) tienen sus rutas originales; las
dos tablas de apoyo (categorías de equipo y miembros de proyecto) tienen rutas propias.

En los apuntes también aparecen **productos** y **planillas**, pero todavía falta definir qué representan.
Preguntas pendientes para el ingeniero:

- **Productos:** ¿son entregables de un proyecto, artículos de inventario (como el equipamiento) o algo que se vende? ¿Con qué entidad se relacionan y con qué cardinalidad?
- **Planillas:** ¿son planillas de sueldos de usuarios, hojas de horas por tarea o formularios? ¿Qué campos tienen y quién las crea?
- ¿Deben ser CRUD nuevos (6.º y 7.º) o atributos/relaciones de las entidades actuales?

## 2. Requisitos (Windows)

| Herramienta | Versión | Comprobar |
|---|---|---|
| Go | 1.24 o superior | `go version` |
| Docker Desktop (con Docker Compose) | reciente | `docker compose version` |
| Air | última | `air -v` |
| Node.js (opcional, solo para MCP Inspector) | 18+ | `node -v` |

Instalar Air (una sola vez):

```powershell
go install github.com/air-verse/air@latest
# Si "air" no se reconoce, agrega la carpeta de binarios de Go al PATH de esta sesión:
$env:Path += ";$(go env GOPATH)\bin"
```

## 3. Estructura de carpetas

```
microservicio-tareas/
├── cmd/
│   ├── api/main.go           # arranca el microservicio REST (lo ejecuta Air)
│   ├── mcp/main.go           # servidor MCP por stdio (3 herramientas)
│   ├── chat/                 # cliente MCP + OpenRouter/Gemini con switch y contador de tokens
│   └── mcp-prueba/main.go    # cliente MCP de prueba: lista herramientas y llama una
├── internal/
│   ├── api/
│   │   ├── recursos.go       # mapa ruta -> tabla y campos de cada recurso
│   │   ├── handlers.go       # operaciones CRUD (55 rutas), miembros y avisos
│   │   ├── validacion.go     # validación de IDs, JSON y filtros
│   │   ├── errores.go        # traducción de errores de PostgreSQL a HTTP
│   │   └── handlers_test.go  # pruebas automáticas
│   ├── postgrest/cliente.go  # cliente HTTP hacia PostgREST
│   ├── api/docs.go           # /docs (Scalar), /openapi.json y /docs.md generados desde recursos.go
│   ├── lightpanda/cliente.go # navegador Lightpanda por CDP (chromedp)
│   ├── lightpanda/markdown.go # convierte el DOM de la página a Markdown
│   ├── correo/brevo.go       # envío de correos con la API de Brevo
│   └── config/config.go      # lectura de .env y variables de entorno
├── db/init/01_esquema.sql    # 7 tablas, enums, triggers y permisos de PostgREST
├── db/init/02_tokens.sql     # tablas del contador de tokens (chat_sessions, llm_usage)
├── db/init/03_busquedas.sql  # tabla searches (páginas leídas con Lightpanda)
├── db/init/04_correos.sql    # tabla emails (correos enviados con Brevo)
├── db/init/05_markdown.sql   # columna markdown de searches
├── docs/
│   ├── modelo-er.md          # diagrama entidad-relación (Mermaid)
│   ├── defensa.md            # guía para la defensa oral
│   └── claude_desktop_config.ejemplo.json
├── scripts/demo.ps1          # demostración guiada de extremo a extremo
├── compose.yaml              # PostgreSQL + PostgREST
├── .air.toml                 # configuración de Air para Windows
├── .env.example              # variables de entorno de ejemplo
├── go.mod
└── README.md
```

## 4. Puertos

| Proceso | Puerto | URL |
|---|---|---|
| PostgreSQL (contenedor `tareas-db`) | 5432 | `postgres://postgres:postgres_dev@localhost:5432/tareas` |
| PostgREST (contenedor `tareas-postgrest`) | 3000 | http://localhost:3000 |
| Microservicio Go (Air) | 8080 | http://localhost:8080/api/v1 |
| Servidor MCP | — (stdio, sin puerto) | lo inicia el cliente MCP |

Si ya tienes PostgreSQL instalado en Windows usando el 5432, cambia `POSTGRES_PORT=5433` en `.env`.

## 5. Instalación (una sola vez)

En PowerShell, dentro de la carpeta del proyecto:

```powershell
Copy-Item .env.example .env
go mod tidy                  # descarga el SDK de MCP y genera go.sum
go build ./...               # comprueba que todo compila
```

## 6. Ejecución: qué corre en cada terminal

**Terminal 1 — base de datos y PostgREST**

```powershell
docker compose up -d
docker compose ps            # ambos servicios deben estar "running" / "healthy"
Invoke-RestMethod http://localhost:3000/roles   # debe devolver una lista vacía
```

Para ver los registros: `docker compose logs -f postgrest`.

**Terminal 2 — microservicio Go con Air**

```powershell
air
```

Verás `API Go escuchando en http://localhost:8080/api/v1` y una línea por cada petición.
Si editas un `.go` y guardas, Air recompila y reinicia solo.

**Terminal 3 — pruebas y demostración**

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\demo.ps1
```

**Servidor MCP:** no necesita terminal propia; lo inicia el cliente MCP (ver sección 9).

Detener todo: `Ctrl+C` en la terminal de Air y `docker compose down` (los datos se conservan
en el volumen `pgdata`). Para **borrar los datos** y volver a ejecutar el SQL de inicialización:
`docker compose down -v`.

## 7. API REST

Base: `http://localhost:8080/api/v1`

| Recurso | Ruta | Tabla | Campos que acepta (\* = obligatorio al crear) |
|---|---|---|---|
| Roles | `/role` | `roles` | `name`\*, `description` |
| Usuarios | `/user` | `users` | `role_id`\*, `email`\*, `password`\*, `first_name`\*, `last_name`\*, `is_active` |
| Proyectos | `/project` | `projects` | `name`\*, `code`\*, `owner_id`\*, `description`, `start_date`, `end_date`, `is_active` |
| Tareas | `/task` | `tasks` | `title`\*, `project_id`\*, `created_by_user_id`\*, `assigned_to_user_id`, `description`, `status`, `priority`, `due_date` |
| Equipamiento | `/equipment` | `equipments` | `category_id`\*, `asset_tag`\*, `brand`\*, `model`\*, `current_user_id`, `serial_number`, `specs` (objeto JSON), `status`, `purchase_date` |
| Categorías de equipo | `/equipment-category` | `equipment_categories` | `name`\*, `description` |
| Miembros de proyecto | `/project/{id}/member` | `project_members` | `user_id`\*, `role` |
| Sesiones de chat | `/chat-session` | `chat_sessions` | `user_id` |
| Búsquedas web (Lightpanda) | `/search` | `searches` | `url`\* (POST abre la página con Lightpanda); PATCH: `title`, `created_by_user_id` |
| Correos (Brevo) | `/email` | `emails` | `user_id`\*, `subject`\*, `message`\*, `task_id` (POST envía el correo) |
| Uso de tokens | `/llm-usage` | `llm_usage` | `session_id`\*, `provider`\*, `model`\*, `prompt_tokens`\*, `completion_tokens`\*, `tool_called`, `user_message`, `status`, `latency_ms` |

- Fechas en formato `AAAA-MM-DD`. Los campos `id`, `created_at`, `updated_at`, `completed_at` y `joined_at` los pone la base de datos.
- `password` se envía en texto plano; PostgreSQL guarda el hash bcrypt en `password_hash` y **la API nunca lo devuelve**.
- Valores válidos: `status` de tarea `pendiente | en_progreso | completada`; `priority` `baja | media | alta`;
  `status` de equipo `disponible | asignado | en_mantenimiento | de_baja`; `role` de miembro `lider | miembro | observador`.

Los 10 recursos con `id` simple tienen estas 5 rutas cada uno → **10 × 5 = 50**:

| Operación CRUD | Método y ruta | Respuesta correcta |
|---|---|---|
| **C**reate | `POST /api/v1/<recurso>` | `201` + registro con su `id` generado |
| **R**ead (lista) | `GET /api/v1/<recurso>` | `200` + lista ordenada por `id` |
| **R**ead (uno) | `GET /api/v1/<recurso>/{id}` | `200` + registro |
| **U**pdate | `PATCH /api/v1/<recurso>/{id}` | `200` + registro modificado |
| **D**elete | `DELETE /api/v1/<recurso>/{id}` | `200` + registro eliminado |

`project_members` no tiene `id` (su clave es `project_id + user_id`), así que usa 4 rutas anidadas. Con `POST /task/{id}/notify` (aviso por correo) el **total es 55**:

| Operación | Método y ruta |
|---|---|
| Agregar miembro | `POST /api/v1/project/{id}/member` |
| Listar miembros | `GET /api/v1/project/{id}/member` |
| Cambiar su rol | `PATCH /api/v1/project/{id}/member/{user_id}` |
| Quitarlo | `DELETE /api/v1/project/{id}/member/{user_id}` |

Listar y consultar por ID **son la misma operación de CRUD (Read)** en dos formas: una devuelve
todos los registros y la otra uno solo. Por eso hay 5 rutas pero 4 letras en CRUD.

Filtros opcionales en las listas:

| Ruta | Filtros |
|---|---|
| `GET /api/v1/task` | `project_id`, `status`, `priority`, `assigned_to_user_id` |
| `GET /api/v1/equipment` | `category_id`, `current_user_id`, `status` |
| `GET /api/v1/user` | `role_id`, `is_active` |
| `GET /api/v1/project` | `owner_id`, `is_active` |
| `GET /api/v1/llm-usage` | `session_id`, `provider`, `status` |
| `GET /api/v1/search` | `created_by_user_id` |
| `GET /api/v1/email` | `user_id`, `task_id`, `status` |

Ejemplo: `GET /api/v1/task?project_id=3&status=pendiente`.

### Documentación de los endpoints (Scalar)

Con la API corriendo (`air`), abre en el navegador:

| URL | Qué muestra |
|---|---|
| <http://localhost:8080/docs> | **Scalar**: todos los endpoints agrupados por tabla, con sus campos, filtros, ejemplos y un botón para **probarlos** desde el navegador |
| <http://localhost:8080/openapi.json> | La especificación **OpenAPI 3.1** (se puede importar en Postman, Insomnia o Bruno) |
| <http://localhost:8080/docs.md> | La misma lista **en Markdown**: tabla de las 55 rutas, campos por recurso y códigos de error |

`http://localhost:8080/` redirige a `/docs`. Nada de esto se escribe a mano: `internal/api/docs.go`
lo genera desde `Recursos` (`recursos.go`), la misma lista que crea las rutas, así que la
documentación nunca queda desactualizada. Para guardar el Markdown en un archivo:

```powershell
Invoke-WebRequest http://localhost:8080/docs.md -OutFile docs\endpoints.md
```

### Códigos de error

Todas las respuestas de error tienen la forma `{"error": "...", "detalle": "..."}`.

| Código | Cuándo |
|---|---|
| `400` Datos inválidos | ID no numérico o ≤ 0, JSON mal formado, campo desconocido, campo obligatorio ausente o vacío, texto más largo que el `varchar`, valor de enum no válido, fecha mal escrita, contraseña de menos de 8 caracteres, `end_date` anterior a `start_date`, `PATCH` sin campos |
| `404` No encontrado | No existe un registro con ese ID |
| `409` Conflicto | Valor duplicado (`email`, `code`, `asset_tag`, `serial_number`, nombre de rol o categoría, mismo miembro dos veces) o clave foránea: referencia a un registro que no existe, o borrado de un registro que todavía está referenciado |
| `503` Servicio no disponible | PostgREST está apagado o no responde |
| `405` Método no permitido | Por ejemplo `PUT` (la API usa `PATCH`) |

`PATCH` y `DELETE` siempre envían a PostgREST el filtro `id=eq.<id>`, así que solo pueden
afectar al registro indicado.

### Ejemplos rápidos en PowerShell

```powershell
$api = "http://localhost:8080/api/v1"
$json = "application/json; charset=utf-8"

$rol = Invoke-RestMethod -Method Post -Uri "$api/role" -ContentType $json -Body '{"name":"admin"}'
$rol.id

$cuerpo = @{ role_id = $rol.id; email = "ana@usfa.edu.bo"; password = "secreto123"; first_name = "Ana"; last_name = "Lopez" } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri "$api/user" -ContentType $json -Body $cuerpo

Invoke-RestMethod "$api/task?project_id=1&status=pendiente"
Invoke-RestMethod -Method Patch -Uri "$api/task/1" -ContentType $json -Body '{"status":"completada"}'
Invoke-RestMethod -Method Delete -Uri "$api/task/1"
```

### Búsqueda web con Lightpanda (`POST /api/v1/search`)

[Lightpanda](https://lightpanda.io) es un navegador *headless* (sin ventana) que corre en
**Docker Desktop** como servidor **CDP** (Chrome DevTools Protocol) en el puerto 9222. La API Go se
conecta con la librería [`chromedp`](https://github.com/chromedp/chromedp)
(`internal/lightpanda/cliente.go`), abre la página (ejecutando su JavaScript) y extrae:

- el **título**,
- el **texto visible** (sin scripts ni estilos, hasta 20 000 caracteres),
- la **página en Markdown** (hasta 150 000 caracteres): el DOM se convierte dentro de Lightpanda
  (`internal/lightpanda/markdown.go`) conservando la estructura —títulos `#`, listas `-`,
  tablas `| |`, filas «etiqueta: valor», links `[texto](url)`, negritas—. Empieza por el
  contenido principal (`<main>`) para no gastar espacio en menús; omite scripts, estilos,
  formularios, menús y ventanas emergentes, pero **sí incluye el contenido de desplegables y
  pestañas** (aunque esté marcado como oculto), que es donde suelen estar los datos,
- los **enlaces** únicos (`[{"texto": "...", "url": "..."}]`, hasta 200).

Antes de extraer, espera a que el contenido deje de cambiar (máx. ~4 s) para las páginas que
cargan datos con JavaScript. Todo se guarda en la tabla `searches` (columna `markdown` en
`db/init/05_markdown.sql`); `links_count` lo calcula PostgreSQL.

```
Cliente ──POST /api/v1/search──► API Go ──CDP (ws://127.0.0.1:9222)──► Lightpanda ──HTTP──► la página
                                    └──────────────► PostgREST ──► PostgreSQL (tabla searches)
```

Levantar Lightpanda (una sola vez crea el contenedor; luego basta `docker start lightpanda`):

```powershell
docker run -d --name lightpanda -p 127.0.0.1:9222:9222 lightpanda/browser:nightly serve --host 0.0.0.0 --port 9222
Invoke-RestMethod http://localhost:9222/json/version   # debe mostrar webSocketDebuggerUrl
```

Ejemplo:

```powershell
$cuerpo = '{"url":"https://niltongarnica.github.io/api-specs/","created_by_user_id":1}'
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/v1/search -ContentType "application/json" -Body $cuerpo
```

| Código | Cuándo |
|---|---|
| `201` | Página leída y guardada |
| `400` | Falta `url` o no empieza con `http://` / `https://` |
| `502` | Lightpanda no pudo cargar la página (no existe, puerto bloqueado...) |
| `503` | El contenedor de Lightpanda está apagado |

La herramienta MCP **`buscar_web(url)`** usa este endpoint y le devuelve a la IA la página **en
Markdown**, por partes de 15 000 caracteres (~4000 tokens). Si la página es más larga, le avisa
«parte 1 de N» y la IA sigue leyendo con **`leer_busqueda(id, parte)`**, así puede leer páginas
completas sin pasarse del límite de tokens. Con eso, en el chat se puede:

- preguntar por una página: *«¿qué características tiene https://...?»*;
- comparar páginas: *«compárame https://... y https://...»* → la IA llama a `buscar_web` una vez
  por URL y responde con una **tabla comparativa** en Markdown.

Ver el Markdown guardado de una búsqueda:

```powershell
(Invoke-RestMethod http://localhost:8080/api/v1/search/1).markdown
```

### Correos con Brevo

[Brevo](https://www.brevo.com) envía los correos. La API Go usa su **API HTTP** con una API key
(`internal/correo/brevo.go`):

```
API Go ──POST https://api.brevo.com/v3/smtp/email (header api-key)──► Brevo ──SMTP──► bandeja del usuario
```

Aunque la ruta de Brevo se llama `smtp`, es una API HTTP con JSON: Brevo se encarga del SMTP.

| Endpoint | Qué hace |
|---|---|
| `POST /api/v1/email` `{"user_id":1,"subject":"...","message":"...","task_id":5}` | Envía un correo a un usuario (a su correo guardado) |
| `POST /api/v1/task/{id}/notify` | Envía al usuario asignado los datos de la tarea |
| `"to_email": "otro@correo.com"` (opcional en los dos) | Envía a **otro correo** solo esa vez (el usuario igual debe existir y estar activo) |
| **Automático** | Al **crear** una tarea con `assigned_to_user_id`, o al **reasignarla** con `PATCH`, se envía el aviso «Nueva tarea asignada» en segundo plano |
| `GET /api/v1/email` | Historial de envíos (filtros `user_id`, `task_id`, `status`) |

Reglas:

- **Solo se envía a usuarios activos** (`users.is_active = true`); si está inactivo → `409`.
- **Cada intento queda en la tabla `emails`** con `status = enviado` (y el `messageId` de Brevo)
  o `fallido` (y el motivo).
- Sin `BREVO_API_KEY`/`BREVO_SENDER_EMAIL` → `503`; API key incorrecta → `503`; otro error de Brevo → `502`.

Configuración en `.env`:

```
BREVO_API_KEY=xkeysib-...
BREVO_SENDER_EMAIL=correo-verificado@dominio.com
BREVO_SENDER_NAME=Jhoel
```

El `BREVO_SENDER_EMAIL` tiene que estar **verificado como remitente** en Brevo
(*Senders, Domains & Dedicated IPs*); si no, Brevo rechaza el envío.

Herramientas MCP: **`enviar_correo(usuario_id, asunto, mensaje, tarea_id?)`** y
**`notificar_tarea(tarea_id)`**.

## 8. Pruebas automáticas

```powershell
go test ./...
```

Las pruebas usan un PostgREST simulado y verifican: creación con ID, filtro `id=eq.N` en `PATCH`,
`404`, `409`, `400`, filtros de tareas, que `password` viaja a `password_hash` y nunca se pide de
vuelta, la clave compuesta de miembros y `503` con PostgREST apagado.

## 9. Servidor MCP

**SDK elegido:** [`github.com/modelcontextprotocol/go-sdk`](https://github.com/modelcontextprotocol/go-sdk),
el SDK oficial de MCP para Go (`go.mod` fija la v1.2.0, que funciona con Go 1.24). Permite declarar cada
herramienta como una función Go normal; el SDK genera el JSON Schema de los parámetros a partir del struct.

Herramientas:

| Herramienta | Parámetros | Endpoint que llama |
|---|---|---|
| `crear_proyecto` | `nombre`, `codigo`, `responsable_id`, `descripcion` (opcional) | `POST /api/v1/project` |
| `crear_tarea` | `titulo`, `proyecto_id`, `creado_por_id`, `usuario_id` (opcional), `prioridad` (opcional) | `POST /api/v1/task` |
| `listar_tareas` | `proyecto_id` (opcional), `estado` (opcional) | `GET /api/v1/task` |

Los parámetros están en español (como en el enunciado) y el servidor MCP los traduce a los
campos de la API: `nombre → name`, `codigo → code`, `responsable_id → owner_id`,
`creado_por_id → created_by_user_id`, `usuario_id → assigned_to_user_id`, `estado → status`.
`codigo`, `responsable_id` y `creado_por_id` se agregaron porque en el modelo de 7 tablas son
obligatorios.

Además, para que la IA tenga **CRUD completo sobre las 7 tablas**, hay herramientas genéricas
(`cmd/mcp/genericas.go`):

| Herramienta | Parámetros | Endpoint |
|---|---|---|
| `describir_api` | — | (lista recursos, campos, obligatorios y filtros, sacados de `recursos.go`) |
| `listar` | `recurso`, `filtros` (opcional) | `GET /api/v1/<recurso>` |
| `obtener` | `recurso`, `id` | `GET /api/v1/<recurso>/{id}` |
| `crear` | `recurso`, `datos` | `POST /api/v1/<recurso>` |
| `actualizar` | `recurso`, `id`, `datos` | `PATCH /api/v1/<recurso>/{id}` |
| `eliminar` | `recurso`, `id` | `DELETE /api/v1/<recurso>/{id}` |
| `miembros` | `proyecto_id`, `accion` (listar/agregar/cambiar_rol/quitar), `usuario_id`, `rol` | `/api/v1/project/{id}/member` |

`recurso` es uno de: `role`, `user`, `project`, `task`, `equipment`, `equipment-category`.
Son pocas herramientas genéricas (y no 55) porque los modelos pequeños se confunden con listas largas.
En `cmd/chat`, `eliminar` y `miembros → quitar` **piden confirmación (s/n)** antes de ejecutarse.

Si la API Go está apagada o devuelve un error (404, 409...), la herramienta responde con
`isError: true` y el mensaje de la API, para que el asistente se lo explique al usuario.

### Compilar

```powershell
go build -o bin\mcp-tareas.exe .\cmd\mcp
```

### Probar sin un asistente (con la API Go corriendo)

```powershell
go run .\cmd\mcp-prueba -servidor bin\mcp-tareas.exe -proyecto 1 -estado pendiente
```

Inicia el servidor por stdio, lista las 3 herramientas y ejecuta `listar_tareas`.

Alternativa visual (requiere Node.js): `npx @modelcontextprotocol/inspector .\bin\mcp-tareas.exe`

### Conectar Claude Desktop (Windows)

1. Abre `%APPDATA%\Claude\claude_desktop_config.json` (o en Claude Desktop: *Settings → Developer → Edit Config*).
2. Copia el contenido de [docs/claude_desktop_config.ejemplo.json](docs/claude_desktop_config.ejemplo.json)
   y cambia la ruta por la **ruta absoluta** de tu `bin\mcp-tareas.exe` (con `\\` en JSON).
3. Reinicia Claude Desktop. Las herramientas aparecen en el menú de herramientas del chat.

Con Claude Code (CLI) el equivalente es:

```powershell
claude mcp add tareas -e API_BASE_URL=http://localhost:8080/api/v1 -- "C:\ruta\al\proyecto\bin\mcp-tareas.exe"
```

### ¿Qué pasa con «Muéstrame las tareas pendientes del proyecto 1»?

1. El cliente MCP (Claude Desktop) ya inició `mcp-tareas.exe` al arrancar y le pidió la lista de herramientas (`tools/list`).
2. El modelo lee la petición y las descripciones de las herramientas, y decide llamar a
   `listar_tareas` con `{"proyecto_id": 1, "estado": "pendiente"}`.
3. El cliente envía un mensaje JSON-RPC `tools/call` por la entrada estándar (stdio) del proceso MCP.
4. El SDK valida los argumentos contra el esquema y ejecuta la función `listarTareas` en Go.
5. Esa función hace `GET http://localhost:8080/api/v1/task?project_id=1&status=pendiente`.
6. La API Go valida los filtros y llama a PostgREST: `GET /tasks?project_id=eq.1&status=eq.pendiente&order=id.asc&select=*`.
7. PostgREST ejecuta el `SELECT` en PostgreSQL con el rol `web_anon` y devuelve JSON.
8. La respuesta vuelve por el mismo camino; el servidor MCP la envía como texto por la salida estándar.
9. El modelo lee el resultado y responde en lenguaje natural («El proyecto 1 tiene 2 tareas pendientes: …»).

### Usar OpenRouter o Gemini en vez de Claude (con switch automático)

`cmd/chat` es un **cliente MCP propio**: hace lo mismo que Claude Desktop, pero el «cerebro»
es un modelo de **OpenRouter** o de **Gemini**. Lanza `mcp-tareas.exe`, le pide sus herramientas,
se las pasa al modelo y ejecuta las que el modelo pida.

Configuración en `.env` (al menos una clave):

```
OPENROUTER_API_KEY=sk-or-...
OPENROUTER_MODEL=openrouter/free
GEMINI_API_KEY=...
GEMINI_MODEL=gemini-flash-latest
LLM_ORDEN=openrouter,gemini
```

**Switch automático:** si el proveedor actual responde 429 (sin cupo), 402, 5xx o no se puede
conectar, el chat pasa al siguiente de `LLM_ORDEN` y lo avisa:

```
> muéstrame los roles
  [switch] openrouter falló (openrouter respondió 429: Rate limit exceeded: free-models-per-day)
  [switch] cambiando a gemini
  [MCP] listar {"recurso":"role"}
[gemini · gemini-flash-latest]
Hay 2 roles: ...
```

Comandos dentro del chat: `/proveedor` (cuál se usa), `/usar gemini`, `/usar openrouter`.

OpenRouter usa el formato de OpenAI (`/chat/completions` con `tools`, en `cmd/chat/proveedores.go`).
Gemini usa su **API nativa** (`models/<modelo>:generateContent` con la key en el header
`x-goog-api-key`, en `cmd/chat/gemini.go`), porque las keys nuevas de AI Studio (formato `AQ.`)
no funcionan en su endpoint compatible con OpenAI. El chat guarda el historial en formato OpenAI
y `gemini.go` lo traduce (`functionCall` / `functionResponse`) y devuelve la «firma»
(`thoughtSignature`) que Gemini adjunta a cada llamada de herramienta.

```powershell
go build -o bin\mcp-tareas.exe .\cmd\mcp
go run .\cmd\chat
```

Las líneas `[MCP]` muestran qué herramienta eligió el modelo y con qué argumentos.

### Contador de tokens

Cada respuesta del modelo trae cuántos **tokens** gastó (OpenRouter: `usage`; Gemini:
`usageMetadata`). El chat (`cmd/chat/tokens.go`):

1. Al abrir, crea una sesión con `POST /api/v1/chat-session` (opcional: `CHAT_USER_ID` en `.env`).
2. Después de **cada** llamada al modelo muestra y guarda el consumo con `POST /api/v1/llm-usage`:
   ```
     [tokens] entrada 2840 · salida 65 · total sesión 2905 (1 llamadas)
   ```
   También guarda las llamadas fallidas (`status = error_429`, `error_503`…), así se ve cuándo saltó el switch.
3. `/tokens` muestra el total de la sesión; al escribir `salir` también se muestra.

Tablas (`db/init/02_tokens.sql`):

| Tabla | Una fila por… | Campos clave |
|---|---|---|
| `chat_sessions` | cada vez que se abre el chat | `user_id` (FK → users, `ON DELETE SET NULL`), `started_at` |
| `llm_usage` | cada llamada al modelo | `session_id` (FK, `ON DELETE CASCADE`), `provider`, `model`, `prompt_tokens`, `completion_tokens`, **`total_tokens` (columna generada)**, `tool_called`, `status`, `latency_ms` |

Si tu base ya existía, aplica las tablas nuevas sin borrar nada:

```powershell
Get-Content db/init/02_tokens.sql | docker exec -i tareas-db psql -U postgres -d tareas
```

Consultas útiles:

```sql
-- Tokens por proveedor y modelo
SELECT provider, model, COUNT(*) AS llamadas, SUM(total_tokens) AS tokens
FROM api.llm_usage WHERE status = 'ok' GROUP BY provider, model;

-- ¿Qué herramienta provoca llamadas más caras?
SELECT tool_called, ROUND(AVG(prompt_tokens)) AS entrada_promedio
FROM api.llm_usage WHERE status = 'ok' GROUP BY tool_called;
```

## 10. Demostración guiada

Con la Terminal 1 (`docker compose up -d`) y la Terminal 2 (`air`) en marcha:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\demo.ps1
```

El script ejecuta los pasos 3 a 11 usando **los IDs reales** que devuelve la API (no asume que
empiezan en 1) y marca cada comprobación como OK o FALLO:

3. Crea un rol y guarda su ID.
4. Crea un usuario con ese rol.
5. Crea un proyecto (con el usuario como responsable), guarda su ID y agrega al usuario como miembro `lider`.
6. Crea dos tareas en el proyecto; asigna una al usuario.
7. Crea una categoría y registra un equipo. En el modelo de 7 tablas el equipo se asigna a un
   **usuario** (`current_user_id`), no a un proyecto, así que se asigna al usuario del paso 4.
8. Lista las tareas del proyecto, pasa una a `completada` (la BD llena `completed_at`) y consulta las pendientes.
9. Intenta borrar el proyecto → `409 Conflict`.
10. Elimina una tarea por ID → la otra sigue existiendo.
11. Compila el servidor MCP y lo consulta con el cliente de prueba (`listar_tareas` pendientes del proyecto).

Usa `-SinMcp` para saltar el paso 11. Para conectar después un asistente real, sigue la sección 9.

## 11. Problemas comunes

| Síntoma | Solución |
|---|---|
| `503 PostgREST no está disponible` | `docker compose up -d` y revisa `docker compose logs postgrest`. |
| PostgREST no arranca: `password authentication failed` | El volumen se creó con otro SQL. `docker compose down -v` y vuelve a levantar. |
| Cambié `01_esquema.sql` y no se aplica | El SQL solo corre con el volumen vacío: `docker compose down -v`. |
| `air` no se reconoce | `$env:Path += ";$(go env GOPATH)\bin"` |
| `missing go.sum entry` | `go mod tidy` |
| El script no se ejecuta por la política | `powershell -ExecutionPolicy Bypass -File .\scripts\demo.ps1` |
| Puerto 5432 ocupado | `POSTGRES_PORT=5433` en `.env` (Go no se conecta a PostgreSQL directamente, solo PostgREST). |
| Claude Desktop no muestra las herramientas | Ruta absoluta correcta con `\\`, reinicia Claude Desktop y revisa sus registros MCP. |
