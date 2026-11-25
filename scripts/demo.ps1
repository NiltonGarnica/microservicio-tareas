# =====================================================================
# Demostración guiada de extremo a extremo (pasos 3 a 11).
# Requisitos previos (en otras terminales):
#   Terminal 1:  docker compose up -d        (PostgreSQL + PostgREST)
#   Terminal 2:  air                         (microservicio Go)
# Ejecución (Terminal 3, en la raíz del proyecto):
#   powershell -ExecutionPolicy Bypass -File .\scripts\demo.ps1
# Funciona en Windows PowerShell 5.1 y en PowerShell 7.
# =====================================================================
param(
    [string]$Base = "http://localhost:8080/api/v1",
    [switch]$SinMcp
)
$ErrorActionPreference = "Stop"

# Sufijo para que los valores únicos (email, código...) no choquen si
# ejecutas la demo varias veces.
$sufijo = Get-Date -Format "HHmmss"

function Paso([string]$texto) {
    Write-Host ""
    Write-Host "=== $texto ===" -ForegroundColor Yellow
}

# Llama a la API y devuelve un objeto con Status (código HTTP) y Datos (JSON).
# No lanza excepción con 4xx/5xx para poder comprobar los errores esperados.
function Llamar {
    param([string]$Metodo, [string]$Ruta, $Cuerpo = $null)

    $params = @{
        Method          = $Metodo
        Uri             = "$Base$Ruta"
        UseBasicParsing = $true
        ContentType     = "application/json; charset=utf-8"
    }
    if ($null -ne $Cuerpo) {
        $json = $Cuerpo | ConvertTo-Json -Compress
        $params.Body = [System.Text.Encoding]::UTF8.GetBytes($json)
    }

    try {
        $r = Invoke-WebRequest @params
        $status = [int]$r.StatusCode
        $texto = $r.Content
    } catch {
        if ($null -eq $_.Exception.Response) {
            throw "No se pudo conectar con $Base. ¿Está corriendo 'air' en la Terminal 2?"
        }
        $status = [int]$_.Exception.Response.StatusCode
        $texto = $_.ErrorDetails.Message
    }

    $color = if ($status -lt 300) { "Green" } else { "Red" }
    Write-Host ("{0,-6} {1} -> {2}" -f $Metodo, $Ruta, $status) -ForegroundColor $color
    $datos = $null
    if ($texto) {
        Write-Host "       $texto"
        $datos = $texto | ConvertFrom-Json
    }
    return [pscustomobject]@{ Status = $status; Datos = $datos }
}

function Comprobar([bool]$condicion, [string]$mensaje) {
    if ($condicion) { Write-Host "  OK: $mensaje" -ForegroundColor Green }
    else            { Write-Host "  FALLO: $mensaje" -ForegroundColor Red; $script:fallos++ }
}
$script:fallos = 0

# ---------------------------------------------------------------------
Paso "Pasos 1-2: comprobar que la API Go y PostgREST responden"
$r = Llamar GET "/role"
if ($r.Status -eq 503) { throw "La API responde, pero PostgREST está caído. Ejecuta 'docker compose up -d'." }

Paso "Paso 3: crear un rol y guardar su ID"
$r = Llamar POST "/role" @{ name = "desarrollador-$sufijo"; description = "Equipo de desarrollo" }
$rolId = $r.Datos.id
Comprobar ($r.Status -eq 201) "rol creado con id $rolId"

Paso "Paso 4: crear un usuario con ese rol"
$r = Llamar POST "/user" @{ role_id = $rolId; email = "nilton.$sufijo@usfa.edu.bo"; password = "secreto123"; first_name = "Nilton"; last_name = "Garnica" }
$usuarioId = $r.Datos.id
Comprobar ($r.Status -eq 201 -and $null -eq $r.Datos.password_hash) "usuario creado con id $usuarioId (la API no devuelve el hash)"

Paso "Paso 5: crear un proyecto (responsable = el usuario) y agregarlo como miembro"
$r = Llamar POST "/project" @{ name = "Practica microservicio"; code = "PRJ-$sufijo"; owner_id = $usuarioId; start_date = (Get-Date -Format "yyyy-MM-dd") }
$proyectoId = $r.Datos.id
Comprobar ($r.Status -eq 201) "proyecto creado con id $proyectoId"
$r = Llamar POST "/project/$proyectoId/member" @{ user_id = $usuarioId; role = "lider" }
Comprobar ($r.Status -eq 201) "usuario $usuarioId agregado como lider (tabla project_members)"

Paso "Paso 6: crear dos tareas en el proyecto (una asignada al usuario)"
$r = Llamar POST "/task" @{ title = "Disenar base de datos"; project_id = $proyectoId; created_by_user_id = $usuarioId; assigned_to_user_id = $usuarioId; priority = "alta" }
$tarea1 = $r.Datos.id
Comprobar ($r.Status -eq 201 -and $r.Datos.status -eq "pendiente") "tarea $tarea1 creada en estado pendiente"
$r = Llamar POST "/task" @{ title = "Documentar API"; project_id = $proyectoId; created_by_user_id = $usuarioId }
$tarea2 = $r.Datos.id
Comprobar ($r.Status -eq 201 -and $null -eq $r.Datos.assigned_to_user_id) "tarea $tarea2 creada sin asignar"

Paso "Paso 7: crear una categoria y registrar un equipo asignado al usuario"
# En este modelo el equipo se asigna a un USUARIO (current_user_id), no a un proyecto.
$r = Llamar POST "/equipment-category" @{ name = "Laptops-$sufijo" }
$categoriaId = $r.Datos.id
Comprobar ($r.Status -eq 201) "categoria creada con id $categoriaId"
$r = Llamar POST "/equipment" @{ category_id = $categoriaId; current_user_id = $usuarioId; asset_tag = "INV-$sufijo"; brand = "Dell"; model = "Latitude 5440"; status = "asignado"; specs = @{ ram = "16GB"; cpu = "i7" } }
Comprobar ($r.Status -eq 201) "equipo creado con id $($r.Datos.id)"

Paso "Paso 8: listar tareas, cambiar un estado y ver las pendientes"
$r = Llamar GET "/task?project_id=$proyectoId"
Comprobar (@($r.Datos).Count -eq 2) "el proyecto tiene 2 tareas"
$r = Llamar PATCH "/task/$tarea1" @{ status = "completada" }
Comprobar ($r.Datos.status -eq "completada" -and $null -ne $r.Datos.completed_at) "tarea $tarea1 completada (completed_at lo llena la BD)"
$r = Llamar GET "/task?project_id=$proyectoId&status=pendiente"
Comprobar (@($r.Datos).Count -eq 1 -and @($r.Datos)[0].id -eq $tarea2) "solo la tarea $tarea2 sigue pendiente"

Paso "Paso 9: intentar borrar el proyecto con registros vinculados"
$r = Llamar DELETE "/project/$proyectoId"
Comprobar ($r.Status -eq 409) "PostgreSQL impide el borrado -> 409 Conflict"

Paso "Paso 10: eliminar una tarea por ID y comprobar que la otra sigue"
$r = Llamar DELETE "/task/$tarea2"
Comprobar ($r.Status -eq 200) "tarea $tarea2 eliminada"
$r = Llamar GET "/task/$tarea2"
Comprobar ($r.Status -eq 404) "tarea $tarea2 ya no existe (404)"
$r = Llamar GET "/task/$tarea1"
Comprobar ($r.Status -eq 200) "tarea $tarea1 sigue existiendo"

# ---------------------------------------------------------------------
if (-not $SinMcp) {
    Paso "Paso 11: cliente MCP -> listar_tareas(proyecto_id=$proyectoId, estado=pendiente)"
    # Volvemos a dejar una tarea pendiente para que la consulta muestre algo.
    $null = Llamar POST "/task" @{ title = "Preparar defensa"; project_id = $proyectoId; created_by_user_id = $usuarioId }
    go build -o bin\mcp-tareas.exe .\cmd\mcp
    $env:API_BASE_URL = $Base
    go run .\cmd\mcp-prueba -servidor bin\mcp-tareas.exe -proyecto $proyectoId -estado pendiente
}

Write-Host ""
if ($script:fallos -eq 0) { Write-Host "Demo completa sin fallos." -ForegroundColor Green }
else { Write-Host "Demo terminada con $script:fallos comprobaciones fallidas." -ForegroundColor Red }
