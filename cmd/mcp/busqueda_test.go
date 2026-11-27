package main

import (
	"strings"
	"testing"
)

// Una página larga se entrega por partes y avisa cómo seguir leyendo.
func TestParteBusquedaPorPartes(t *testing.T) {
	contenido := strings.Repeat("a", maxMarkdownIA) + strings.Repeat("b", 10)

	p1 := parteBusqueda(7, "T", "https://x.com", 3, contenido, 1)
	if !strings.Contains(p1, "parte 1 de 2") || !strings.Contains(p1, "id=7 y parte=2") || strings.Contains(p1, "ab") {
		t.Fatalf("parte 1 incorrecta: %.200s", p1)
	}
	p2 := parteBusqueda(7, "T", "https://x.com", 3, contenido, 2)
	if !strings.Contains(p2, "parte 2 de 2") || !strings.HasSuffix(p2, "bbbbbbbbbb") {
		t.Fatalf("parte 2 incorrecta: %.200s", p2)
	}
	if p3 := parteBusqueda(7, "T", "https://x.com", 3, contenido, 3); !strings.Contains(p3, "solo tiene 2") {
		t.Fatalf("parte 3 debería avisar que no existe: %s", p3)
	}
}

// Una página corta cabe en una sola parte, sin aviso de continuación.
func TestParteBusquedaCorta(t *testing.T) {
	p := parteBusqueda(1, "T", "https://x.com", 0, "# Hola", 1)
	if !strings.Contains(p, "parte 1 de 1") || strings.Contains(p, "continúa") {
		t.Fatalf("página corta incorrecta: %s", p)
	}
}
