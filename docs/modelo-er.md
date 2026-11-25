# Modelo entidad-relación

Coincide con `db/init/01_esquema.sql`. Todas las tablas viven en el esquema `api`.

```mermaid
erDiagram
    ROLES ||--o{ USERS : "role_id"
    USERS ||--o{ PROJECTS : "owner_id"
    PROJECTS ||--o{ PROJECT_MEMBERS : "project_id"
    USERS ||--o{ PROJECT_MEMBERS : "user_id"
    PROJECTS ||--o{ TASKS : "project_id"
    USERS |o--o{ TASKS : "assigned_to_user_id"
    USERS ||--o{ TASKS : "created_by_user_id"
    EQUIPMENT_CATEGORIES ||--o{ EQUIPMENTS : "category_id"
    USERS |o--o{ EQUIPMENTS : "current_user_id"

    ROLES {
        bigint id PK
        varchar name UK "50, NN"
        text description
        timestamptz created_at
        timestamptz updated_at
    }
    USERS {
        bigint id PK
        bigint role_id FK "NN"
        varchar email UK "255, NN"
        varchar password_hash "255, NN, bcrypt"
        varchar first_name "100, NN"
        varchar last_name "100, NN"
        boolean is_active
        timestamptz created_at
        timestamptz updated_at
    }
    PROJECTS {
        bigint id PK
        varchar name "150, NN"
        varchar code UK "20, NN"
        text description
        bigint owner_id FK "NN"
        date start_date
        date end_date
        boolean is_active
        timestamptz created_at
        timestamptz updated_at
    }
    PROJECT_MEMBERS {
        bigint project_id PK, FK
        bigint user_id PK, FK
        project_role role "NN"
        timestamptz joined_at
    }
    TASKS {
        bigint id PK
        bigint project_id FK "NN"
        bigint assigned_to_user_id FK
        bigint created_by_user_id FK "NN"
        varchar title "200, NN"
        text description
        task_status status "NN"
        task_priority priority "NN"
        date due_date
        timestamptz completed_at
        timestamptz created_at
        timestamptz updated_at
    }
    EQUIPMENT_CATEGORIES {
        bigint id PK
        varchar name UK "100, NN"
        text description
    }
    EQUIPMENTS {
        bigint id PK
        bigint category_id FK "NN"
        bigint current_user_id FK
        varchar asset_tag UK "50, NN"
        varchar serial_number UK "100"
        varchar brand "100, NN"
        varchar model "100, NN"
        jsonb specs
        equipment_status status "NN"
        date purchase_date
        timestamptz created_at
        timestamptz updated_at
    }
```

## Relaciones

| Relación | Tipo | Lectura | Implementación |
|---|---|---|---|
| roles → users | N a 1 | Cada usuario tiene exactamente 1 rol. | `users.role_id NOT NULL` |
| users → projects | N a 1 | Cada proyecto tiene 1 responsable. | `projects.owner_id NOT NULL` |
| projects ↔ users | **N a N** | Un proyecto tiene muchos miembros y un usuario participa en muchos proyectos. | Tabla puente `project_members` con PK compuesta `(project_id, user_id)` |
| projects → tasks | N a 1 | Cada tarea pertenece a 1 proyecto. | `tasks.project_id NOT NULL` |
| users → tasks (asignado) | N a 0..1 | Una tarea puede estar sin asignar. | `tasks.assigned_to_user_id NULL` |
| users → tasks (creador) | N a 1 | Cada tarea tiene 1 creador. | `tasks.created_by_user_id NOT NULL` |
| equipment_categories → equipments | N a 1 | Cada equipo tiene 1 categoría. | `equipments.category_id NOT NULL` |
| users → equipments | N a 0..1 | Un equipo lo tiene 0 o 1 usuario a la vez. | `equipments.current_user_id NULL` |

`tasks` tiene **dos** claves foráneas a `users` con significados distintos (quién la hace y quién la creó).

## Tipos enumerados

| Tipo | Valores | Por defecto |
|---|---|---|
| `task_status` | pendiente, en_progreso, completada | pendiente |
| `task_priority` | baja, media, alta | media |
| `equipment_status` | disponible, asignado, en_mantenimiento, de_baja | disponible |
| `project_role` | lider, miembro, observador | miembro |

## Reglas automáticas en la base de datos

- `ON DELETE RESTRICT` en todas las claves foráneas: no se puede borrar algo que sigue referenciado (la API responde **409**).
- `CHECK` para impedir textos obligatorios vacíos, `end_date >= start_date` y `specs` siempre objeto JSON.
- Trigger `hashear_password`: la contraseña llega en texto plano y se guarda como hash bcrypt (`pgcrypto`).
- Trigger `tocar_updated_at`: actualiza `updated_at` en cada modificación.
- Trigger `marcar_completada`: llena `completed_at` cuando la tarea pasa a `completada` y lo limpia si vuelve atrás.
- Permisos por columna: `web_anon` puede escribir `password_hash` pero no leerlo.
