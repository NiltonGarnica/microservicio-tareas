package lightpanda

// jsMarkdown convierte el DOM de la página en Markdown, DENTRO del navegador
// Lightpanda (se ejecuta con chromedp.Evaluate). Así se conserva la
// estructura de la página, que el texto plano pierde:
//
//	<h2>Precio</h2>              ->  ## Precio
//	<li>16 núcleos</li>          ->  - 16 núcleos
//	<a href="/x">Ver</a>         ->  [Ver](https://sitio/x)
//	<table>...</table>           ->  | Columna | Columna |
//	<strong>Nuevo</strong>       ->  **Nuevo**
//
// Para que sirva con CUALQUIER página:
//   - Se empieza por el contenido principal (<main> o role="main") si existe,
//     así no se gastan caracteres en menús gigantes de cabecera.
//   - Se ignora lo que no es contenido: scripts, estilos, formularios, menús
//     (<nav>, role="navigation"), cabecera/pie del sitio y ventanas emergentes.
//   - NO se salta lo "oculto" (aria-hidden, hidden): en desplegables, pestañas
//     y "ver más" suele estar justo la información importante (por ejemplo las
//     tablas de especificaciones que se abren con un clic).
//
// Debe ejecutarse ANTES de jsTexto, porque jsTexto modifica el documento.
const jsMarkdown = `(() => {
  const OMITIR = new Set(['SCRIPT','STYLE','NOSCRIPT','TEMPLATE','SVG','IFRAME','HEAD','FORM',
    'BUTTON','INPUT','SELECT','TEXTAREA','NAV','FOOTER','DIALOG','CANVAS','VIDEO','AUDIO']);
  const BLOQUE = new Set(['DIV','SECTION','ARTICLE','MAIN','HEADER','ASIDE','FIGURE','FIGCAPTION',
    'DL','DT','DD','DETAILS','SUMMARY','ADDRESS','CENTER']);
  const ROLES_OMITIR = new Set(['navigation', 'banner', 'contentinfo', 'search', 'dialog', 'alertdialog', 'menu', 'menubar']);
  let nivelLista = 0, sinCabecera = false;

  const omitir = (e) => ROLES_OMITIR.has((e.getAttribute('role') || '').toLowerCase()) || e.getAttribute('aria-modal') === 'true';
  // Junta el Markdown de los hijos. Entre dos elementos pegados en el HTML
  // (<span>Núcleos</span><span>24</span>) agrega un espacio para que no quede "Núcleos24".
  const hijos = (n) => {
    let s = '';
    for (const c of n.childNodes) {
      const x = md(c);
      if (c.nodeType === 1 && /[^\s(\[]$/.test(s) && /^[^\s.,;:!?)\]]/.test(x)) s += ' ';
      s += x;
    }
    return s;
  };
  // Fila "etiqueta / valor" (muy común en fichas técnicas):
  // <div><div>Cantidad de núcleos</div><div>24</div></div>  ->  "Cantidad de núcleos: 24"
  const FORMATO = new Set(['B','STRONG','EM','I','A','SUP','SUB','BR','CODE','SMALL','ABBR','TIME','MARK','U','S','IMG']);
  const ESTRUCTURA = 'div,p,ul,ol,dl,table,h1,h2,h3,h4,h5,h6,section,article,header,footer,form';
  // Una "hoja": un pedazo de texto simple (no contiene bloques ni varias partes).
  const hoja = (e) => !e.matches(ESTRUCTURA.replace('div,', '')) && !e.querySelector(ESTRUCTURA) &&
    [...e.children].filter((c) => !FORMATO.has(c.tagName)).length <= 1;
  function parClaveValor(n) {
    const els = [...n.children];
    if (els.length !== 2 || !els.every(hoja)) return null;
    for (const c of n.childNodes) if (c.nodeType === 3 && c.textContent.trim()) return null;
    const a = enLinea(els[0]), b = enLinea(els[1]);
    if (!a || !b || a.length > 80 || b.length > 300) return null;
    return a.replace(/[:：]\s*$/, '') + ': ' + b;
  }

  const enLinea = (n) => hijos(n).replace(/\s+/g, ' ').trim();

  function lista(n) {
    nivelLista++;
    const ordenada = n.tagName === 'OL';
    let i = 0, s = '\n';
    for (const li of n.children) {
      if (li.tagName !== 'LI') continue;
      i++;
      const texto = hijos(li).replace(/\n{2,}/g, '\n').trim();
      if (texto) s += '  '.repeat(nivelLista - 1) + (ordenada ? i + '. ' : '- ') + texto + '\n';
    }
    nivelLista--;
    return nivelLista === 0 ? s + '\n' : s;
  }

  function tabla(n) {
    const filas = [];
    for (const tr of n.querySelectorAll('tr')) {
      const celdas = [];
      for (const c of tr.children) {
        if (c.tagName === 'TD' || c.tagName === 'TH') celdas.push(enLinea(c).replace(/\|/g, '\\|'));
      }
      if (celdas.some((x) => x)) filas.push(celdas);
    }
    if (!filas.length) return '';
    const cols = Math.max(...filas.map((f) => f.length));
    const linea = (f) => '| ' + Array.from({ length: cols }, (_, k) => f[k] || '').join(' | ') + ' |';
    return '\n\n' + [linea(filas[0]), '|' + ' --- |'.repeat(cols), ...filas.slice(1).map(linea)].join('\n') + '\n\n';
  }

  function md(n) {
    if (n.nodeType === 3) return n.textContent.replace(/\s+/g, ' ');
    if (n.nodeType !== 1) return '';
    const t = n.tagName.toUpperCase();
    if (OMITIR.has(t) || omitir(n)) return '';
    if (t === 'HEADER' && sinCabecera && !n.closest('main, article, section')) return '';
    switch (t) {
      case 'H1': case 'H2': case 'H3': case 'H4': case 'H5': case 'H6': {
        const x = enLinea(n);
        return x ? '\n\n' + '#'.repeat(+t[1]) + ' ' + x + '\n\n' : '';
      }
      case 'P': { const x = hijos(n).trim(); return x ? '\n\n' + x + '\n\n' : ''; }
      case 'BR': return '\n';
      case 'HR': return '\n\n---\n\n';
      case 'STRONG': case 'B': { const x = enLinea(n); return x ? '**' + x + '**' : ''; }
      case 'EM': case 'I': { const x = enLinea(n); return x ? '*' + x + '*' : ''; }
      case 'CODE': return n.closest('pre') ? n.textContent : '` + "`" + `' + n.textContent.trim() + '` + "`" + `';
      case 'PRE': return '\n\n` + "```" + `\n' + n.textContent.replace(/\s+$/, '') + '\n` + "```" + `\n\n';
      case 'BLOCKQUOTE': {
        const x = hijos(n).trim();
        return x ? '\n\n> ' + x.replace(/\n+/g, '\n> ') + '\n\n' : '';
      }
      case 'UL': case 'OL': return lista(n);
      case 'TABLE': return tabla(n);
      case 'A': {
        const x = enLinea(n);
        const href = (n.getAttribute('href') || '').trim();
        if (!x) return '';
        if (!href || href.startsWith('#') || href.toLowerCase().startsWith('javascript:')) return x;
        return '[' + x + '](' + (n.href || href) + ')';
      }
      case 'IMG': {
        const alt = (n.getAttribute('alt') || '').trim();
        return alt ? '![' + alt + '](' + (n.src || n.getAttribute('src') || '') + ')' : '';
      }
      default: {
        if (BLOQUE.has(t) || t === 'LI' || t === 'SPAN') {
          const par = parClaveValor(n);
          if (par) return BLOQUE.has(t) ? '\n' + par + '\n' : par;
        }
        return BLOQUE.has(t) ? '\n' + hijos(n) + '\n' : hijos(n);
      }
    }
  }

  const cuerpo = document.body || document.documentElement;
  if (!cuerpo) return '';
  // Contenido principal: <main> o role="main", si tiene texto de verdad.
  // Si no hay, toda la página sin la cabecera ni el pie del sitio.
  const principal = document.querySelector('main, [role="main"]');
  const largo = (e) => (e.textContent || '').replace(/\s+/g, ' ').trim().length;
  let resultado;
  if (principal && largo(principal) > 200) {
    const h1 = principal.querySelector('h1') ? '' : (document.querySelector('h1') ? md(document.querySelector('h1')) : '');
    resultado = h1 + md(principal);
  } else {
    sinCabecera = true;
    resultado = md(cuerpo);
  }
  return resultado
    .split('\n')
    .map((l) => (/^\s*(- |\d+\. )/.test(l) ? l : l.trim()).replace(/[ \t]+$/, ''))
    .join('\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
})()`
