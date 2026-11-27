// Package lightpanda usa el navegador headless Lightpanda (en Docker) para
// abrir una página web y extraer su información.
//
// Lightpanda corre como servidor CDP (Chrome DevTools Protocol) en el puerto
// 9222. Go se conecta con la librería chromedp, que habla CDP:
//
//	API Go --(websocket CDP)--> Lightpanda (Docker :9222) --(HTTP)--> la página
package lightpanda

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// ErrNoDisponible: el contenedor de Lightpanda está apagado o no responde.
var ErrNoDisponible = errors.New("Lightpanda no está disponible")

// Enlace es un <a href> encontrado en la página.
type Enlace struct {
	Texto string `json:"texto"`
	URL   string `json:"url"`
}

// Pagina es lo que se extrae de una URL.
type Pagina struct {
	URLFinal string   // la URL después de redirecciones
	Titulo   string   // <title>
	Texto    string   // texto visible (sin scripts ni estilos), recortado
	Markdown string   // la página convertida a Markdown (títulos, listas, tablas, links)
	Enlaces  []Enlace // enlaces únicos de la página
}

const (
	maxTexto    = 20000  // caracteres de texto que se guardan
	maxMarkdown = 150000 // caracteres de Markdown que se guardan (la IA los lee por partes)
	maxEnlaces  = 200
)

// Cliente guarda la dirección del servidor CDP, por ejemplo ws://127.0.0.1:9222/
type Cliente struct {
	ws      string
	timeout time.Duration
}

func Nuevo(ws string) *Cliente {
	return &Cliente{ws: ws, timeout: 30 * time.Second}
}

// Los enlaces se leen ANTES de tocar el documento; el texto se lee quitando
// scripts/estilos y juntando espacios.
const jsEnlaces = `(() => {
  const vistos = new Set(), salida = [];
  for (const a of document.querySelectorAll('a[href]')) {
    const crudo = (a.getAttribute('href') || '').trim();
    if (!crudo || crudo.startsWith('#') || crudo.toLowerCase().startsWith('javascript:')) continue;
    const url = a.href || crudo;
    if (vistos.has(url)) continue;
    vistos.add(url);
    salida.push({texto: (a.textContent || '').replace(/\s+/g, ' ').trim(), url: url});
  }
  return salida;
})()`

const jsTexto = `(() => {
  for (const e of document.querySelectorAll('script, style, noscript, template')) e.remove();
  const raiz = document.body || document.documentElement;
  if (!raiz) return '';
  // Separar los bloques (párrafos, títulos, filas...) para que el texto no quede pegado.
  for (const e of raiz.querySelectorAll('p,div,h1,h2,h3,h4,h5,h6,li,tr,td,th,br,section,article,header,footer,nav,a')) {
    e.appendChild(document.createTextNode(' '));
  }
  return (raiz.textContent || '').replace(/\s+/g, ' ').trim();
})()`

// Extraer abre la URL en Lightpanda y devuelve título, texto y enlaces.
func (c *Cliente) Extraer(ctx context.Context, url string) (*Pagina, error) {
	ctx, cancelar := context.WithTimeout(ctx, c.timeout)
	defer cancelar()

	// Conectarse al Lightpanda que ya está corriendo (no lanza un navegador nuevo).
	asignador, cancelarAsignador := chromedp.NewRemoteAllocator(ctx, c.ws, chromedp.NoModifyURL)
	defer cancelarAsignador()
	pestaña, cancelarPestaña := chromedp.NewContext(asignador)
	defer cancelarPestaña()

	var p Pagina
	err := chromedp.Run(pestaña,
		chromedp.Navigate(url),
		chromedp.Location(&p.URLFinal),
		chromedp.ActionFunc(esperarContenido),
		chromedp.Title(&p.Titulo),
		chromedp.Evaluate(jsEnlaces, &p.Enlaces),
		chromedp.Evaluate(jsMarkdown, &p.Markdown), // antes de jsTexto: jsTexto modifica el DOM
		chromedp.Evaluate(jsTexto, &p.Texto),
	)
	if err != nil {
		if noResponde(err) {
			return nil, fmt.Errorf("%w en %s: %v", ErrNoDisponible, c.ws, err)
		}
		return nil, fmt.Errorf("no se pudo cargar %s: %w", url, err)
	}

	p.Titulo = strings.TrimSpace(p.Titulo)
	if r := []rune(p.Texto); len(r) > maxTexto {
		p.Texto = string(r[:maxTexto])
	}
	if r := []rune(p.Markdown); len(r) > maxMarkdown {
		p.Markdown = string(r[:maxMarkdown]) + "\n\n…(recortado)"
	}
	if len(p.Enlaces) > maxEnlaces {
		p.Enlaces = p.Enlaces[:maxEnlaces]
	}
	if p.Enlaces == nil {
		p.Enlaces = []Enlace{}
	}
	return &p, nil
}

// esperarContenido da tiempo a las páginas que cargan su contenido con
// JavaScript después de abrir (por ejemplo "Cargando..."). Mide el largo del
// texto cada 400 ms y sigue cuando deja de cambiar (máximo unos 4 segundos).
func esperarContenido(ctx context.Context) error {
	anterior := -1
	for i := 0; i < 10; i++ {
		var largo int
		if err := chromedp.Evaluate(`(document.body ? document.body.textContent.length : 0)`, &largo).Do(ctx); err != nil {
			return err
		}
		if largo > 0 && largo == anterior {
			return nil
		}
		anterior = largo
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}
	return nil
}

// noResponde detecta que no se pudo abrir la conexión con Lightpanda.
func noResponde(err error) bool {
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "connection refused") || strings.Contains(m, "no connection could be made") ||
		strings.Contains(m, "could not dial") || strings.Contains(m, "dial tcp")
}
