// Package config lee la configuración desde variables de entorno.
// Para no depender de librerías externas, incluye un lector mínimo de .env.
package config

import (
	"bufio"
	"os"
	"strings"
)

// CargarEnv lee un archivo .env (CLAVE=valor por línea) y define esas
// variables si todavía no existen en el entorno. Si el archivo no existe,
// no hace nada: así el programa también funciona sin .env.
func CargarEnv(ruta string) {
	f, err := os.Open(ruta)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		linea := strings.TrimSpace(sc.Text())
		if linea == "" || strings.HasPrefix(linea, "#") {
			continue
		}
		clave, valor, ok := strings.Cut(linea, "=")
		if !ok {
			continue
		}
		clave = strings.TrimSpace(clave)
		valor = strings.Trim(strings.TrimSpace(valor), `"'`)
		if _, existe := os.LookupEnv(clave); !existe {
			os.Setenv(clave, valor)
		}
	}
}

// Obtener devuelve la variable de entorno o un valor por defecto.
func Obtener(clave, porDefecto string) string {
	if v := strings.TrimSpace(os.Getenv(clave)); v != "" {
		return v
	}
	return porDefecto
}
