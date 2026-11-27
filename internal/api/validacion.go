package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var reEmail = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// errValidacion es un error de datos del cliente (termina en HTTP 400).
type errValidacion struct{ msg string }

func (e errValidacion) Error() string { return e.msg }

func invalido(formato string, args ...any) error {
	return errValidacion{fmt.Sprintf(formato, args...)}
}

// leerID convierte un parámetro de la URL ({id}, {user_id}) en un número > 0.
func leerID(r *http.Request, nombre string) (int64, error) {
	texto := r.PathValue(nombre)
	id, err := strconv.ParseInt(texto, 10, 64)
	if err != nil || id <= 0 {
		return 0, invalido("el %s %q no es válido: debe ser un número entero mayor que 0", nombre, texto)
	}
	return id, nil
}

// leerCuerpo lee el JSON del cliente, valida cada campo según el recurso y
// devuelve un mapa columna -> valor listo para enviar a PostgREST.
// Si esCreacion es true, exige los campos obligatorios.
func leerCuerpo(r *http.Request, rec Recurso, esCreacion bool) (map[string]any, error) {
	cuerpo, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err != nil {
		return nil, invalido("no se pudo leer el cuerpo de la petición")
	}

	var crudo map[string]json.RawMessage
	if err := json.Unmarshal(cuerpo, &crudo); err != nil || crudo == nil {
		return nil, invalido("el cuerpo debe ser un objeto JSON, por ejemplo {\"name\": \"...\"}")
	}

	limpio := make(map[string]any, len(crudo))
	for clave, valor := range crudo {
		campo, ok := buscarCampo(rec.Campos, clave)
		if !ok {
			return nil, invalido("campo no permitido: %q (permitidos: %s)", clave, nombres(rec.Campos))
		}
		v, err := validarValor(campo, valor)
		if err != nil {
			return nil, err
		}
		limpio[campo.columna()] = v
	}

	if esCreacion {
		for _, c := range rec.Campos {
			if _, ok := limpio[c.columna()]; c.Obligatorio && !ok {
				return nil, invalido("falta el campo obligatorio %q", c.Nombre)
			}
		}
	} else if len(limpio) == 0 {
		return nil, invalido("envía al menos un campo para modificar (permitidos: %s)", nombres(rec.Campos))
	}
	return limpio, nil
}

func validarValor(c Campo, valor json.RawMessage) (any, error) {
	if string(valor) == "null" {
		if c.Nulable {
			return nil, nil
		}
		return nil, invalido("el campo %q no puede ser null", c.Nombre)
	}

	switch c.Tipo {
	case Entero:
		var n int64
		if err := json.Unmarshal(valor, &n); err != nil || n <= 0 {
			return nil, invalido("el campo %q debe ser un número entero mayor que 0", c.Nombre)
		}
		return n, nil

	case Contador:
		var n int64
		if err := json.Unmarshal(valor, &n); err != nil || n < 0 {
			return nil, invalido("el campo %q debe ser un número entero mayor o igual a 0", c.Nombre)
		}
		return n, nil

	case Booleano:
		var b bool
		if err := json.Unmarshal(valor, &b); err != nil {
			return nil, invalido("el campo %q debe ser true o false", c.Nombre)
		}
		return b, nil

	case ObjetoJSON:
		var obj map[string]any
		if err := json.Unmarshal(valor, &obj); err != nil || obj == nil {
			return nil, invalido("el campo %q debe ser un objeto JSON, por ejemplo {\"ram\": \"16GB\"}", c.Nombre)
		}
		return obj, nil
	}

	// El resto de tipos llegan como texto.
	var s string
	if err := json.Unmarshal(valor, &s); err != nil {
		return nil, invalido("el campo %q debe ser texto", c.Nombre)
	}
	if c.Tipo != Password {
		s = strings.TrimSpace(s)
	}
	if s == "" {
		if c.Nulable { // texto opcional vacío = sin valor
			return nil, nil
		}
		return nil, invalido("el campo %q no puede estar vacío", c.Nombre)
	}
	if c.Max > 0 && utf8.RuneCountInString(s) > c.Max {
		return nil, invalido("el campo %q admite como máximo %d caracteres", c.Nombre, c.Max)
	}

	switch c.Tipo {
	case Email:
		if !reEmail.MatchString(s) {
			return nil, invalido("el campo %q no tiene formato de correo", c.Nombre)
		}
	case Password:
		if n := utf8.RuneCountInString(s); n < 8 || len(s) > 72 {
			return nil, invalido("el campo %q debe tener entre 8 y 72 caracteres", c.Nombre)
		}
	case Enum:
		if !slices.Contains(c.Valores, s) {
			return nil, invalido("%s %q no válido; usa: %s", c.Nombre, s, strings.Join(c.Valores, ", "))
		}
	case Fecha:
		if _, err := time.Parse("2006-01-02", s); err != nil {
			return nil, invalido("el campo %q debe ser una fecha AAAA-MM-DD", c.Nombre)
		}
	}
	return s, nil
}

// filtrosLista traduce ?project_id=1&status=pendiente al formato de
// PostgREST: project_id=eq.1&status=eq.pendiente
func filtrosLista(r *http.Request, rec Recurso) (url.Values, error) {
	consulta := url.Values{}
	for clave, valores := range r.URL.Query() {
		// Parámetros vacíos ("?user_id=2&=" o "?status=") se ignoran: algunos
		// clientes, como Scalar o Postman, mandan una fila vacía.
		if strings.TrimSpace(clave) == "" || len(valores) == 0 || strings.TrimSpace(valores[0]) == "" {
			continue
		}
		campo, ok := buscarCampo(rec.Filtros, clave)
		if !ok {
			if len(rec.Filtros) == 0 {
				return nil, invalido("%s no admite filtros", rec.Ruta)
			}
			return nil, invalido("filtro no soportado: %q (disponibles: %s)", clave, nombres(rec.Filtros))
		}
		// En la URL todo llega como texto: números y booleanos se pasan sin comillas.
		crudo := json.RawMessage(strconv.Quote(valores[0]))
		if campo.Tipo == Entero || campo.Tipo == Booleano || campo.Tipo == Contador {
			crudo = json.RawMessage(valores[0])
		}
		v, err := validarValor(campo, crudo)
		if err != nil || v == nil {
			return nil, invalido("valor no válido para el filtro %q", clave)
		}
		consulta.Set(campo.columna(), fmt.Sprintf("eq.%v", v))
	}
	return consulta, nil
}

func buscarCampo(campos []Campo, nombre string) (Campo, bool) {
	for _, c := range campos {
		if c.Nombre == nombre {
			return c, true
		}
	}
	return Campo{}, false
}

func nombres(campos []Campo) string {
	n := make([]string, len(campos))
	for i, c := range campos {
		n[i] = c.Nombre
	}
	return strings.Join(n, ", ")
}
