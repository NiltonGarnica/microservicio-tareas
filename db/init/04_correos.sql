-- =====================================================================
-- Correos enviados con Brevo
-- Una fila por cada intento de envío (enviado o fallido).
--
-- En una base nueva se ejecuta solo (después de 01, 02 y 03).
-- En una base que ya existe, aplícalo con (PowerShell):
--   Get-Content db/init/04_correos.sql | docker exec -i tareas-db psql -U postgres -d tareas
-- =====================================================================

CREATE TABLE api.emails (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- Si se borra el usuario o la tarea, el historial del correo se conserva.
    user_id             bigint REFERENCES api.users (id) ON DELETE SET NULL,
    task_id             bigint REFERENCES api.tasks (id) ON DELETE SET NULL,
    from_email          varchar(255) NOT NULL,   -- "Jhoel <correo@...>"
    to_email            varchar(255) NOT NULL,
    subject             varchar(255) NOT NULL,
    body                text NOT NULL,           -- contenido HTML enviado
    status              varchar(20)  NOT NULL,   -- enviado | fallido
    provider_message_id varchar(255),            -- ID que devuelve Brevo
    error               text,                    -- motivo si falló
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT emails_status_valido CHECK (status IN ('enviado', 'fallido'))
);

CREATE INDEX emails_user_id_idx ON api.emails (user_id);
CREATE INDEX emails_task_id_idx ON api.emails (task_id);

GRANT SELECT, INSERT, UPDATE, DELETE ON api.emails TO web_anon;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA api TO web_anon;

NOTIFY pgrst, 'reload schema';
