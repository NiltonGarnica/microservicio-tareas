package correo

// MarkdownAHTML convierte el Markdown que escribe la IA (tablas, listas,
// títulos, negritas, links) en HTML para el cuerpo del correo.
//
// Sin esto, el correo llegaba con las rayitas "| Go | Python |" y los "**"
// sueltos. Los estilos van "en línea" (style="...") porque Hotmail y Gmail
// ignoran las hojas de estilo.
//
// Todo el texto se escapa con html.EscapeString antes de convertirlo, así que
// lo que escriba la IA nunca puede meter HTML propio en el correo.

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

const (
	estiloTabla = `style="border-collapse:collapse;margin:8px 0;font-size:14px"`
	estiloTH    = `style="border:1px solid #d0d7de;padding:6px 10px;background:#f3f4f6;text-align:left"`
	estiloTD    = `style="border:1px solid #d0d7de;padding:6px 10px;vertical-align:top"`
)

var (
	reTitulo    = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	reItem      = regexp.MustCompile(`^(\s*)([-*+]|\d+[.)])\s+(.*)$`)
	reSeparador = regexp.MustCompile(`^\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?$`)
	reCodigo    = regexp.MustCompile("`([^`]+)`")
	reLink      = regexp.MustCompile(`\[([^\]]+)\]\(((?:https?://|mailto:)[^)\s]+)\)`)
	reNegrita   = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__`)
	reCursiva   = regexp.MustCompile(`(^|[^*\w])\*([^*\s][^*]*)\*`)
)

func MarkdownAHTML(md string) string {
	lineas := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var sb strings.Builder
	var parrafo []string
	cerrarParrafo := func() {
		if len(parrafo) > 0 {
			sb.WriteString("<p>" + strings.Join(parrafo, "<br>") + "</p>\n")
			parrafo = nil
		}
	}

	for i := 0; i < len(lineas); {
		t := strings.TrimSpace(lineas[i])
		switch {
		case t == "":
			cerrarParrafo()
			i++

		case strings.HasPrefix(t, "```"): // bloque de código
			cerrarParrafo()
			var cod []string
			for i++; i < len(lineas) && !strings.HasPrefix(strings.TrimSpace(lineas[i]), "```"); i++ {
				cod = append(cod, html.EscapeString(lineas[i]))
			}
			i++ // saltar el ``` de cierre
			sb.WriteString(`<pre style="background:#f6f8fa;padding:10px;border-radius:6px"><code>` +
				strings.Join(cod, "\n") + "</code></pre>\n")

		case reTitulo.MatchString(t):
			cerrarParrafo()
			m := reTitulo.FindStringSubmatch(t)
			fmt.Fprintf(&sb, "<h%d>%s</h%d>\n", len(m[1]), enLinea(m[2]), len(m[1]))
			i++

		case t == "---" || t == "***" || t == "___":
			cerrarParrafo()
			sb.WriteString("<hr>\n")
			i++

		case esFila(t) && i+1 < len(lineas) && reSeparador.MatchString(strings.TrimSpace(lineas[i+1])):
			cerrarParrafo()
			sb.WriteString("<table " + estiloTabla + ">\n<tr>")
			for _, c := range celdas(t) {
				sb.WriteString("<th " + estiloTH + ">" + enLinea(c) + "</th>")
			}
			sb.WriteString("</tr>\n")
			for i += 2; i < len(lineas) && esFila(strings.TrimSpace(lineas[i])); i++ {
				sb.WriteString("<tr>")
				for _, c := range celdas(strings.TrimSpace(lineas[i])) {
					sb.WriteString("<td " + estiloTD + ">" + enLinea(c) + "</td>")
				}
				sb.WriteString("</tr>\n")
			}
			sb.WriteString("</table>\n")

		case reItem.MatchString(lineas[i]):
			cerrarParrafo()
			ordenada := !strings.ContainsAny(reItem.FindStringSubmatch(lineas[i])[2], "-*+")
			etiqueta := "ul"
			if ordenada {
				etiqueta = "ol"
			}
			sb.WriteString("<" + etiqueta + ">\n")
			for ; i < len(lineas) && reItem.MatchString(lineas[i]); i++ {
				m := reItem.FindStringSubmatch(lineas[i])
				if m[1] == "" && strings.ContainsAny(m[2], "-*+") == ordenada {
					break // cambió de lista con viñetas a numerada (o al revés)
				}
				sangria := len(strings.ReplaceAll(m[1], "\t", "  ")) / 2 * 20 // sublistas
				fmt.Fprintf(&sb, `<li style="margin-left:%dpx">%s</li>`+"\n", sangria, enLinea(m[3]))
			}
			sb.WriteString("</" + etiqueta + ">\n")

		case strings.HasPrefix(t, ">"):
			cerrarParrafo()
			var cita []string
			for ; i < len(lineas) && strings.HasPrefix(strings.TrimSpace(lineas[i]), ">"); i++ {
				cita = append(cita, enLinea(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lineas[i]), ">"))))
			}
			sb.WriteString(`<blockquote style="border-left:3px solid #d0d7de;margin:8px 0;padding-left:10px;color:#555">` +
				strings.Join(cita, "<br>") + "</blockquote>\n")

		default:
			parrafo = append(parrafo, enLinea(t))
			i++
		}
	}
	cerrarParrafo()
	return sb.String()
}

func esFila(t string) bool {
	return strings.HasPrefix(t, "|") && strings.Count(t, "|") >= 2
}

// celdas separa "| a | b |" en ["a", "b"], respetando "\|" dentro de una celda.
func celdas(fila string) []string {
	fila = strings.TrimSuffix(strings.TrimPrefix(fila, "|"), "|")
	fila = strings.ReplaceAll(fila, `\|`, "\x00")
	partes := strings.Split(fila, "|")
	for k, p := range partes {
		partes[k] = strings.TrimSpace(strings.ReplaceAll(p, "\x00", "|"))
	}
	return partes
}

// enLinea escapa el texto y convierte `código`, [links](url), **negritas**,
// *cursivas* y los <br> que la IA a veces pone dentro de las celdas.
func enLinea(s string) string {
	s = html.EscapeString(s)
	s = strings.NewReplacer("&lt;br&gt;", "<br>", "&lt;br/&gt;", "<br>", "&lt;br /&gt;", "<br>").Replace(s)
	s = reCodigo.ReplaceAllString(s, `<code style="background:#f6f8fa;padding:1px 4px;border-radius:4px">$1</code>`)
	s = reLink.ReplaceAllString(s, `<a href="$2">$1</a>`)
	s = reNegrita.ReplaceAllString(s, "<b>$1$2</b>")
	s = reCursiva.ReplaceAllString(s, "$1<i>$2</i>")
	return s
}
