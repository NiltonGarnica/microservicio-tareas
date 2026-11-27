-- =====================================================================
-- La página en Markdown (POST /api/v1/search)
-- Además del texto plano, se guarda la página convertida a Markdown:
-- títulos (#), listas (-), tablas (| |) y links ([texto](url)).
-- Con esa estructura la IA puede responder preguntas sobre la página
-- ("¿qué características tiene?") y comparar varias páginas.
--
-- En una base nueva se ejecuta solo (después de 01 a 04).
-- En una base que ya existe, aplícalo con (PowerShell):
--   Get-Content db/init/05_markdown.sql | docker exec -i tareas-db psql -U postgres -d tareas
-- =====================================================================

ALTER TABLE api.searches ADD COLUMN IF NOT EXISTS markdown text;

COMMENT ON COLUMN api.searches.markdown IS 'Página convertida a Markdown por Lightpanda (recortada a 30000 caracteres)';

NOTIFY pgrst, 'reload schema';
