-- =====================================================================
-- Inicialización de la base de datos del microservicio de tareas
-- Modelo de 7 tablas (diagrama del proyecto):
--   roles, users, projects, project_members, tasks,
--   equipment_categories, equipments
-- Se ejecuta automáticamente la PRIMERA vez que arranca el contenedor de
-- PostgreSQL (cuando el volumen pgdata está vacío).
-- =====================================================================

-- pgcrypto: para guardar las contraseñas como hash bcrypt.
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Esquema que PostgREST publica por HTTP.
CREATE SCHEMA IF NOT EXISTS api;
-- Esquema privado para funciones internas (PostgREST NO lo publica).
CREATE SCHEMA IF NOT EXISTS interno;

-- ---------------------------------------------------------------------
-- Tipos enumerados (columnas marcadas con "E" en el diagrama)
-- ---------------------------------------------------------------------
CREATE TYPE api.task_status      AS ENUM ('pendiente', 'en_progreso', 'completada');
CREATE TYPE api.task_priority    AS ENUM ('baja', 'media', 'alta');
CREATE TYPE api.equipment_status AS ENUM ('disponible', 'asignado', 'en_mantenimiento', 'de_baja');
CREATE TYPE api.project_role     AS ENUM ('lider', 'miembro', 'observador');

-- ---------------------------------------------------------------------
-- 1. roles
-- ---------------------------------------------------------------------
CREATE TABLE api.roles (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        varchar(50) NOT NULL UNIQUE,
    description text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT roles_name_no_vacio CHECK (btrim(name) <> '')
);

-- ---------------------------------------------------------------------
-- 2. users  (N users -> 1 role)
-- ---------------------------------------------------------------------
CREATE TABLE api.users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    role_id       bigint NOT NULL REFERENCES api.roles (id) ON DELETE RESTRICT,
    email         varchar(255) NOT NULL UNIQUE,
    password_hash varchar(255) NOT NULL,
    first_name    varchar(100) NOT NULL,
    last_name     varchar(100) NOT NULL,
    is_active     boolean NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_valido      CHECK (email ~ '^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$'),
    CONSTRAINT users_first_name_no_vacio CHECK (btrim(first_name) <> ''),
    CONSTRAINT users_last_name_no_vacio  CHECK (btrim(last_name) <> '')
);

-- ---------------------------------------------------------------------
-- 3. projects  (N projects -> 1 user como responsable/owner)
-- ---------------------------------------------------------------------
CREATE TABLE api.projects (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        varchar(150) NOT NULL,
    code        varchar(20)  NOT NULL UNIQUE,
    description text,
    owner_id    bigint NOT NULL REFERENCES api.users (id) ON DELETE RESTRICT,
    start_date  date,
    end_date    date,
    is_active   boolean NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT projects_name_no_vacio CHECK (btrim(name) <> ''),
    CONSTRAINT projects_code_no_vacio CHECK (btrim(code) <> ''),
    CONSTRAINT projects_fechas        CHECK (end_date IS NULL OR start_date IS NULL OR end_date >= start_date)
);

-- ---------------------------------------------------------------------
-- 4. project_members  (tabla puente: N users <-> N projects)
--    Clave primaria compuesta: un usuario no puede estar dos veces
--    en el mismo proyecto.
-- ---------------------------------------------------------------------
CREATE TABLE api.project_members (
    project_id bigint NOT NULL REFERENCES api.projects (id) ON DELETE RESTRICT,
    user_id    bigint NOT NULL REFERENCES api.users (id) ON DELETE RESTRICT,
    role       api.project_role NOT NULL DEFAULT 'miembro',
    joined_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, user_id)
);

-- ---------------------------------------------------------------------
-- 5. tasks  (N tasks -> 1 project, obligatorio)
--           (N tasks -> 0..1 user asignado, opcional)
--           (N tasks -> 1 user creador, obligatorio)
-- ---------------------------------------------------------------------
CREATE TABLE api.tasks (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id          bigint NOT NULL REFERENCES api.projects (id) ON DELETE RESTRICT,
    assigned_to_user_id bigint NULL     REFERENCES api.users (id) ON DELETE RESTRICT,
    created_by_user_id  bigint NOT NULL REFERENCES api.users (id) ON DELETE RESTRICT,
    title               varchar(200) NOT NULL,
    description         text,
    status              api.task_status   NOT NULL DEFAULT 'pendiente',
    priority            api.task_priority NOT NULL DEFAULT 'media',
    due_date            date,
    completed_at        timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT tasks_title_no_vacio CHECK (btrim(title) <> '')
);

-- ---------------------------------------------------------------------
-- 6. equipment_categories
-- ---------------------------------------------------------------------
CREATE TABLE api.equipment_categories (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        varchar(100) NOT NULL UNIQUE,
    description text,
    CONSTRAINT equipment_categories_name_no_vacio CHECK (btrim(name) <> '')
);

-- ---------------------------------------------------------------------
-- 7. equipments  (N equipments -> 1 category, obligatorio)
--                (N equipments -> 0..1 user que lo tiene ahora, opcional)
-- ---------------------------------------------------------------------
CREATE TABLE api.equipments (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    category_id     bigint NOT NULL REFERENCES api.equipment_categories (id) ON DELETE RESTRICT,
    current_user_id bigint NULL     REFERENCES api.users (id) ON DELETE RESTRICT,
    asset_tag       varchar(50)  NOT NULL UNIQUE,
    serial_number   varchar(100) UNIQUE,
    brand           varchar(100) NOT NULL,
    model           varchar(100) NOT NULL,
    specs           jsonb,
    status          api.equipment_status NOT NULL DEFAULT 'disponible',
    purchase_date   date,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT equipments_asset_tag_no_vacio CHECK (btrim(asset_tag) <> ''),
    CONSTRAINT equipments_brand_no_vacio     CHECK (btrim(brand) <> ''),
    CONSTRAINT equipments_model_no_vacio     CHECK (btrim(model) <> ''),
    CONSTRAINT equipments_specs_objeto       CHECK (specs IS NULL OR jsonb_typeof(specs) = 'object')
);

-- Índices sobre las claves foráneas (filtros y comprobación de RESTRICT).
CREATE INDEX users_role_id_idx              ON api.users (role_id);
CREATE INDEX projects_owner_id_idx          ON api.projects (owner_id);
CREATE INDEX project_members_user_id_idx    ON api.project_members (user_id);
CREATE INDEX tasks_project_id_idx           ON api.tasks (project_id);
CREATE INDEX tasks_assigned_to_user_id_idx  ON api.tasks (assigned_to_user_id);
CREATE INDEX tasks_created_by_user_id_idx   ON api.tasks (created_by_user_id);
CREATE INDEX equipments_category_id_idx     ON api.equipments (category_id);
CREATE INDEX equipments_current_user_id_idx ON api.equipments (current_user_id);

-- =====================================================================
-- Triggers (lógica automática en la base de datos)
-- =====================================================================

-- updated_at se actualiza solo en cada UPDATE.
CREATE FUNCTION interno.tocar_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END $$;

CREATE TRIGGER roles_updated_at      BEFORE UPDATE ON api.roles      FOR EACH ROW EXECUTE FUNCTION interno.tocar_updated_at();
CREATE TRIGGER users_updated_at      BEFORE UPDATE ON api.users      FOR EACH ROW EXECUTE FUNCTION interno.tocar_updated_at();
CREATE TRIGGER projects_updated_at   BEFORE UPDATE ON api.projects   FOR EACH ROW EXECUTE FUNCTION interno.tocar_updated_at();
CREATE TRIGGER tasks_updated_at      BEFORE UPDATE ON api.tasks      FOR EACH ROW EXECUTE FUNCTION interno.tocar_updated_at();
CREATE TRIGGER equipments_updated_at BEFORE UPDATE ON api.equipments FOR EACH ROW EXECUTE FUNCTION interno.tocar_updated_at();

-- La contraseña llega en texto plano desde la API y aquí se guarda como
-- hash bcrypt. Nunca se almacena la contraseña original.
CREATE FUNCTION interno.hashear_password() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' OR NEW.password_hash IS DISTINCT FROM OLD.password_hash THEN
        NEW.password_hash := public.crypt(NEW.password_hash, public.gen_salt('bf'));
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER users_hashear_password BEFORE INSERT OR UPDATE ON api.users
    FOR EACH ROW EXECUTE FUNCTION interno.hashear_password();

-- completed_at se llena al pasar a 'completada' y se limpia si deja de estarlo.
CREATE FUNCTION interno.marcar_completada() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status = 'completada' THEN
        IF TG_OP = 'INSERT' OR OLD.status IS DISTINCT FROM 'completada' THEN
            NEW.completed_at := now();
        END IF;
    ELSE
        NEW.completed_at := NULL;
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER tasks_completed_at BEFORE INSERT OR UPDATE ON api.tasks
    FOR EACH ROW EXECUTE FUNCTION interno.marcar_completada();

-- =====================================================================
-- Permisos para PostgREST
--   authenticator: rol con el que PostgREST se conecta (LOGIN).
--   web_anon:      rol que PostgREST "asume" en cada petición sin token.
-- La contraseña es SOLO para desarrollo local; debe coincidir con
-- PGRST_DB_URI en compose.yaml.
-- =====================================================================
CREATE ROLE web_anon NOLOGIN;
CREATE ROLE authenticator LOGIN NOINHERIT PASSWORD 'authenticator_dev';
GRANT web_anon TO authenticator;

GRANT USAGE ON SCHEMA api TO web_anon;

GRANT SELECT, INSERT, UPDATE, DELETE ON
    api.roles, api.projects, api.project_members, api.tasks,
    api.equipment_categories, api.equipments
TO web_anon;

-- users: web_anon puede escribir password_hash, pero NO leerlo.
GRANT INSERT, UPDATE, DELETE ON api.users TO web_anon;
GRANT SELECT (id, role_id, email, first_name, last_name, is_active, created_at, updated_at)
    ON api.users TO web_anon;

GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA api TO web_anon;
