# Guía para la defensa oral

Respuestas cortas para decir con tus palabras. Entre paréntesis, dónde mostrarlo en el código.

## ¿Cuántos CRUD hice?

**Siete**, uno por tabla del diagrama:

- Los **5 de la práctica**, con sus rutas originales: roles (`/role`), usuarios (`/user`),
  proyectos (`/project`), tareas (`/task`) y equipamiento (`/equipment`).
- **2 de apoyo** que el modelo necesita: categorías de equipo (`/equipment-category`), porque
  cada equipo debe tener categoría, y miembros de proyecto (`/project/{id}/member`).

Los 6 que tienen `id` usan 5 rutas cada uno (crear, listar, consultar por ID, modificar, eliminar)
= 30 (más 10 de las 2 tablas del contador de tokens = 40). Miembros no tiene `id` propio (su clave es `project_id + user_id`), así que usa 4 rutas
anidadas. **Total: 44 combinaciones de método y ruta.** Listar y consultar por ID son las dos formas
de la "R" (Read) de CRUD.
(`internal/api/handlers.go`, función `NuevoRouter`.)

Analogía: es como un formulario genérico con 5 botones; `recursos.go` dice qué campos tiene
cada formulario y `handlers.go` es el código de los botones, que se reutiliza para todos.

## ¿Dónde está la relación N a 1?

En la **clave foránea**, que siempre va en el lado "muchos":

- `users.role_id → roles.id`: muchos usuarios, un rol.
- `projects.owner_id → users.id`: muchos proyectos, un responsable.
- `tasks.project_id → projects.id`: muchas tareas, un proyecto.
- `tasks.created_by_user_id → users.id` (obligatoria) y `tasks.assigned_to_user_id → users.id`
  (opcional, `NULL` = sin asignar): **dos** relaciones N a 1 hacia la misma tabla, con distinto significado.
- `equipments.category_id → equipment_categories.id`: muchos equipos, una categoría.
- `equipments.current_user_id → users.id` (opcional): como es **una sola columna**, un equipo
  solo puede estar con un usuario a la vez.

Y hay una **N a N**: proyectos ↔ usuarios, resuelta con la tabla puente `project_members`, que
son **dos relaciones N a 1** (una a `projects` y otra a `users`) más una clave primaria compuesta
que impide repetir el mismo miembro.

`ON DELETE RESTRICT` hace que PostgreSQL no deje borrar un proyecto con tareas o miembros: la API
devuelve **409**. (`db/init/01_esquema.sql`, `docs/modelo-er.md`)

## ¿Cómo muestro mis endpoints?

Abriendo **<http://localhost:8080/docs>**: es **Scalar**, una página como Swagger donde se ven las 55
rutas agrupadas por tabla, con sus campos, filtros y ejemplos, y se pueden probar desde ahí.
Scalar lee **`/openapi.json`**, la especificación estándar OpenAPI 3.1, y **`/docs.md`** da la misma
lista en Markdown.

**¿Lo escribiste a mano?** No. `internal/api/docs.go` lo genera desde `recursos.go`, la misma lista
con la que el `for` de `handlers.go` crea las rutas. Si agrego una tabla, aparece sola en la
documentación. Una prueba automática verifica que el OpenAPI tenga exactamente las 55 rutas.

## ¿Qué hace Go si ya tengo PostgREST?

PostgREST expone las tablas "en crudo" (`/tasks?project_id=eq.1`). Go pone la **capa de la API**:

1. **Contrato propio:** las rutas que pide la práctica (`/api/v1/task`), independientes del nombre de las tablas.
2. **Validación:** IDs numéricos, campos permitidos, campos obligatorios, estados válidos.
3. **Seguridad:** `PATCH` y `DELETE` siempre llevan `id=eq.N`; un cliente no puede modificar toda la tabla, y `password_hash` nunca sale de la API.
4. **Errores claros:** traduce códigos de PostgreSQL (`23505`, `23503`) a 400/404/409/503 con mensajes en español.
5. **Punto único de entrada:** el servidor MCP y cualquier otro cliente usan la misma API y las mismas reglas.

PostgREST es el "traductor HTTP → SQL"; Go es la "ventanilla de atención" que decide qué se acepta.

## ¿Para qué sirve Air?

Es una herramienta de **desarrollo**: vigila los archivos `.go`, y al guardar un cambio recompila
`cmd/api` y reinicia el servidor solo. Ahorra hacer `Ctrl+C` → `go run` cada vez.
En producción no se usa: se compila un `.exe` una vez. (`.air.toml`)

## ¿Cómo usa MCP los mismos endpoints?

El servidor MCP **no** se conecta a la base de datos ni a PostgREST. Cada herramienta es una
función Go que hace una petición HTTP a la API Go, igual que haría PowerShell:

- `crear_proyecto` → `POST /api/v1/project`
- `crear_tarea` → `POST /api/v1/task`
- `listar_tareas` → `GET /api/v1/task?project_id=...&status=...`

Los parámetros de las herramientas están en español y el servidor MCP los traduce a los campos de la API.

Por eso las validaciones y los errores (404, 409...) son los mismos. El cliente MCP (Claude Desktop)
inicia el servidor como un proceso y habla con él por **stdio** usando JSON-RPC. (`cmd/mcp/main.go`)

## Preguntas que te pueden hacer además

- **¿Por qué PATCH y no PUT?** PATCH modifica solo los campos enviados; PUT reemplazaría el registro entero.
- **¿Quién genera los IDs?** PostgreSQL, con `GENERATED ALWAYS AS IDENTITY`. El cliente no puede enviarlos.
- **¿Dónde se valida que el nombre no esté vacío?** En los dos lados: Go (mensaje claro) y PostgreSQL con `CHECK (btrim(name) <> '')` (la última defensa).
- **¿Cómo guardas las contraseñas?** La API recibe `password`, y un trigger de PostgreSQL con `pgcrypto` la convierte en hash bcrypt antes de guardarla en `password_hash`. `web_anon` ni siquiera tiene permiso para leer esa columna, y la API nunca la devuelve.
- **¿Quién llena `updated_at` y `completed_at`?** Triggers en la base de datos, así no dependen de que el cliente se acuerde.
- **¿Por qué enums?** `status`, `priority` y `role` solo aceptan valores de una lista fija; PostgreSQL rechaza cualquier otro valor.
- **¿Qué pasa si PostgREST se cae?** La API responde 503 con un mensaje que lo explica; si se cae la API, el MCP devuelve un error que el asistente comunica.
- **¿Qué son `authenticator` y `web_anon`?** PostgREST se conecta como `authenticator` y en cada petición cambia a `web_anon`, que solo tiene permisos de SELECT/INSERT/UPDATE/DELETE sobre las tablas del esquema `api` (y en `users` no puede leer `password_hash`).
- **¿Productos y planillas?** Están fuera del alcance hasta definir qué representan; están anotados como preguntas pendientes en el README.

## ¿Cómo cuentas los tokens?

Cada respuesta del modelo trae su consumo (`usage` en OpenRouter, `usageMetadata` en Gemini).
El chat lo muestra en la terminal y lo guarda con **mi propia API** (`POST /api/v1/llm-usage`):
una fila por cada llamada al modelo, porque una pregunta puede provocar varias llamadas cuando el
modelo usa herramientas. `total_tokens` es una **columna generada** por PostgreSQL
(`prompt_tokens + completion_tokens`), así nunca queda mal sumada. También se guardan las llamadas
fallidas (`error_429`), lo que permite ver cuándo se activó el switch de proveedor.

## ¿Cómo envías los correos?

Con **Brevo**, usando su **API HTTP** con una API key (`POST https://api.brevo.com/v3/smtp/email`,
header `api-key`). Aunque la ruta dice "smtp", yo hablo HTTP/JSON; Brevo entrega el correo por SMTP.
Cuando se crea o reasigna una tarea con un usuario, la API le avisa sola; también hay
`POST /api/v1/email` y `POST /api/v1/task/{id}/notify`. Solo se envía a usuarios **activos**
(`is_active`), y cada intento queda en la tabla `emails` como `enviado` (con el ID de Brevo) o
`fallido` (con el motivo).

## ¿Cómo lees páginas web?

Con **Lightpanda**, un navegador headless en Docker que expone el protocolo **CDP** en el puerto
9222. Mi API Go lo controla con la librería **chromedp**: abre la página, ejecuta su JavaScript y
extrae título, texto, enlaces y **la página en Markdown** (`POST /api/v1/search`), y lo guarda en la
tabla `searches`.

**¿Por qué Markdown y no texto plano?** Porque el texto plano pierde la estructura: no sabes qué es
un título, qué es un elemento de una lista o qué columna de una tabla es cada dato. El Markdown la
conserva (`## Características`, `- 24 núcleos`, `| TDP | 125 W |`) y además es el formato que mejor
entiende un LLM, gastando muchos menos tokens que el HTML. Por eso la IA puede responder
«¿qué características tiene?» o hacer una **tabla comparativa** de dos links: llama a `buscar_web`
una vez por cada URL y compara los dos Markdown.

**¿Dónde se hace la conversión?** Dentro del propio Lightpanda: `chromedp.Evaluate` ejecuta un
script (`internal/lightpanda/markdown.go`) que recorre el DOM nodo por nodo (`<h2>` → `##`,
`<li>` → `-`, `<table>` → `| |`, `<a>` → `[texto](url)`) e ignora scripts, menús y formularios.

**¿Y si la página es enorme?** No se le manda todo a la IA de golpe: `buscar_web` entrega la parte 1
(15 000 caracteres) y avisa cuántas partes hay; la IA pide las siguientes con `leer_busqueda`.
La página completa siempre queda guardada en `searches.markdown`.

**¿Y los desplegables?** Muchas fichas técnicas esconden los datos en secciones que se abren con un
clic. En el DOM los datos están, solo marcados como ocultos; por eso el convertidor no se salta lo
oculto, y convierte las filas «etiqueta / valor» en `Cantidad de núcleos: 24`.
