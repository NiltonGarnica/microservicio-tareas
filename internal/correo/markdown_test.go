package correo

import (
	"strings"
	"testing"
)

func TestTablaMarkdownAHTML(t *testing.T) {
	md := "Comparativa:\n\n| Característica | Go | Python |\n|---|---|---|\n| Tipos | **Estático** | Dinámico |\n| Año | 2009 | 1991 |\n\nSaludos."
	h := MarkdownAHTML(md)
	for _, esperado := range []string{"<table", "<th", ">Característica</th>", "<b>Estático</b>", ">1991</td>", "<p>Saludos.</p>"} {
		if !strings.Contains(h, esperado) {
			t.Fatalf("falta %q en:\n%s", esperado, h)
		}
	}
	if strings.Contains(h, "|---") {
		t.Fatalf("quedó la línea separadora de la tabla:\n%s", h)
	}
}

func TestListasTitulosYLinks(t *testing.T) {
	h := MarkdownAHTML("## Resumen\n- uno\n- [Go](https://go.dev)\n1. primero\n2. segundo")
	for _, esperado := range []string{"<h2>Resumen</h2>", "<ul>", "<li", `<a href="https://go.dev">Go</a>`, "<ol>"} {
		if !strings.Contains(h, esperado) {
			t.Fatalf("falta %q en:\n%s", esperado, h)
		}
	}
}

// Lo que escribe la IA nunca debe poder meter HTML propio en el correo.
func TestEscapaHTML(t *testing.T) {
	h := MarkdownAHTML(`<script>alert(1)</script> y [x](javascript:alert(1))`)
	if strings.Contains(h, "<script>") || strings.Contains(h, `href="javascript`) {
		t.Fatalf("no escapó el HTML:\n%s", h)
	}
}
