-- =====================================================================
-- Contador de tokens del chat con IA (cmd/chat)
--   chat_sessions: una fila cada vez que se abre el chat
--   llm_usage:     una fila por CADA llamada al modelo (una pregunta puede
--                  provocar varias llamadas si el modelo usa herramientas)
--
-- En una base nueva se ejecuta solo (después de 01_esquema.sql).
-- En una base que ya existe, aplícalo con (PowerShell):
--   Get-Content db/init/02_tokens.sql | docker exec -i tareas-db psql -U postgres -d tareas
-- =====================================================================

CREATE TABLE api.chat_sessions (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- Si se borra el usuario, la sesión se conserva (para no perder estadísticas).
    user_id    bigint REFERENCES api.users (id) ON DELETE SET NULL,
    started_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE api.llm_usage (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- Si se borra la sesión, se borra su detalle (no tiene sentido sin ella).
    session_id        bigint NOT NULL REFERENCES api.chat_sessions (id) ON DELETE CASCADE,
    provider          varchar(30)  NOT NULL,
    model             varchar(100) NOT NULL,
    prompt_tokens     integer NOT NULL DEFAULT 0 CHECK (prompt_tokens >= 0),     -- entrada
    completion_tokens integer NOT NULL DEFAULT 0 CHECK (completion_tokens >= 0), -- salida
    -- Columna calculada por PostgreSQL: nunca puede quedar mal sumada.
    total_tokens      integer GENERATED ALWAYS AS (prompt_tokens + completion_tokens) STORED,
    tool_called       varchar(50),          -- herramienta que pidió el modelo (null = respuesta final)
    user_message      text,                 -- pregunta que originó la llamada
    status            varchar(20) NOT NULL DEFAULT 'ok', -- ok, error_429, error_503...
    latency_ms        integer CHECK (latency_ms IS NULL OR latency_ms >= 0),
    created_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT llm_usage_provider_no_vacio CHECK (btrim(provider) <> ''),
    CONSTRAINT llm_usage_model_no_vacio    CHECK (btrim(model) <> '')
);

CREATE INDEX chat_sessions_user_id_idx  ON api.chat_sessions (user_id);
CREATE INDEX llm_usage_session_id_idx   ON api.llm_usage (session_id);
CREATE INDEX llm_usage_created_at_idx   ON api.llm_usage (created_at);

-- Permisos para PostgREST (mismo rol que el resto de tablas).
GRANT SELECT, INSERT, UPDATE, DELETE ON api.chat_sessions, api.llm_usage TO web_anon;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA api TO web_anon;

-- Avisa a PostgREST que recargue su caché de tablas (si está corriendo).
NOTIFY pgrst, 'reload schema';
