package web

import (
	"fmt"
	"html/template"
)

// Apenas ícones funcionais de controle (spec 042 — sem ícones decorativos ao lado de títulos).
var iconPaths = map[string]string{
	"sun":  `<circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/>`,
	"moon": `<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>`,
}

// Icon renderiza o ícone SVG inline usado em controles de interface.
func Icon(name string, size int) template.HTML {
	if size <= 0 {
		size = 16
	}
	inner, ok := iconPaths[name]
	if !ok {
		return ""
	}
	svg := fmt.Sprintf(
		`<svg class="ui-icon" width="%d" height="%d" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">%s</svg>`,
		size,
		size,
		inner,
	)
	return template.HTML(svg)
}
