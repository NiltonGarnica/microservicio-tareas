-- =====================================================================
-- Búsquedas web con Lightpanda (POST /api/v1/search)
-- Cada fila es una página que Lightpanda abrió y de la que extrajo
-- título, texto y enlaces.
--
-- En una base nueva se ejecuta solo (después de 01 y 02).
-- En una base que ya existe, aplícalo con (PowerShell):
--   Get-Content db/init/03_busquedas.sql | docker exec -i tareas-db psql -U postgres -d tareas
-- =====================================================================

CREATE TABLE api.searches (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    url                text  NOT NULL,                 -- la URL que se pidió
    final_url          text,                           -- la URL después de redirecciones
    title              text,
    content            text,                           -- texto visible de la página (recortado)
    links              jsonb NOT NULL DEFAULT '[]',    -- [{"texto": "...", "url": "..."}]
    -- Calculado por PostgreSQL a partir del JSON.
    links_count        integer GENERATED ALWAYS AS (jsonb_array_length(links)) STORED,
    created_by_user_id bigint REFERENCES api.users (id) ON DELETE SET NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT searches_url_http   CHECK (url ~* '^https?://'),
    CONSTRAINT searches_links_lista CHECK (jsonb_typeof(links) = 'array')
);

CREATE INDEX searches_created_at_idx ON api.searches (created_at);

GRANT SELECT, INSERT, UPDATE, DELETE ON api.searches TO web_anon;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA api TO web_anon;

NOTIFY pgrst, 'reload schema';
