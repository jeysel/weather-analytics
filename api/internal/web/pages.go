package web

import "sort"

// Page define uma rota de página SSR, seus metadados SEO e seu item de menu (fonte única — specs 006/043/044).
type Page struct {
	Path         string
	Template     string
	PageID       string
	Title        string
	Description  string
	MenuLabel    string
	MenuPosition int
	MenuGroup    string // reservado; sem submenu na spec 044
	ShowInNav    bool
	Highlight    bool
}

// MenuItem representa um item na barra de navegação.
type MenuItem struct {
	IsGroup      bool
	Label        string
	Page         Page
	Children     []Page
	MenuPosition int
}

// Pages é a estrutura central de páginas públicas do Weather Analytics (5 páginas de dados + Como foi feito + Metodologia).
var Pages = []Page{
	{
		Path:         "/",
		Template:     "home.html",
		PageID:       "home",
		Title:        "Weather Analytics · Clima em Santa Catarina",
		Description:  "Panorama climático semanal dos 295 municípios de Santa Catarina comparado aos anos anteriores.",
		MenuLabel:    "Início",
		MenuPosition: 1,
		ShowInNav:    true,
	},
	{
		Path:         "/mapa",
		Template:     "mapa.html",
		PageID:       "mapa",
		Title:        "Mapa de Santa Catarina · Weather Analytics",
		Description:  "Onde fez mais calor, mais frio, choveu mais ou há mais dias sem chuva nos 295 municípios de Santa Catarina.",
		MenuLabel:    "Mapa",
		MenuPosition: 2,
		ShowInNav:    true,
	},
	{
		Path:         "/cidades",
		Template:     "cidades.html",
		PageID:       "cidades",
		Title:        "Municípios de Santa Catarina · Weather Analytics",
		Description:  "Busque qualquer um dos 295 municípios catarinenses no mapa ou na lista alfabética.",
		MenuLabel:    "Municípios",
		MenuPosition: 3,
		ShowInNav:    true,
	},
	{
		Path:         "/comparativo",
		Template:     "comparativo.html",
		PageID:       "comparativo",
		Title:        "Comparar municípios · Weather Analytics",
		Description:  "Compare até três municípios de Santa Catarina no mesmo gráfico, com resumo de extremos e exportação CSV.",
		MenuLabel:    "Comparar",
		MenuPosition: 4,
		ShowInNav:    true,
	},
	{
		Path:         "/alertas",
		Template:     "alertas.html",
		PageID:       "alertas",
		Title:        "Alertas climáticos · Weather Analytics",
		Description:  "Eventos climáticos extremos e desvios da média nos municípios de Santa Catarina.",
		MenuLabel:    "Alertas",
		MenuPosition: 5,
		ShowInNav:    true,
	},
	{
		Path:         "/como-foi-feito",
		Template:     "como-foi-feito.html",
		PageID:       "como-foi-feito",
		Title:        "Como foi feito · Weather Analytics",
		Description:  "Arquitetura, processo orientado por especificações, decisões de engenharia e limites conhecidos.",
		MenuLabel:    "Como foi feito",
		MenuPosition: 6,
		ShowInNav:    true,
		Highlight:    true,
	},
	{
		Path:         "/metodologia",
		Template:     "metodologia.html",
		PageID:       "metodologia",
		Title:        "Metodologia · Weather Analytics",
		Description:  "Definições, fórmulas, fonte Open-Meteo, dia fechado, limites de alerta e médias sazonais.",
		MenuLabel:    "Metodologia",
		MenuPosition: 7,
		ShowInNav:    false,
	},
}

// BuildMenu monta a barra de navegação ordenada por MenuPosition apenas com páginas visíveis no menu.
func BuildMenu(pages []Page) []MenuItem {
	sorted := make([]Page, 0, len(pages))
	for _, p := range pages {
		if p.ShowInNav {
			sorted = append(sorted, p)
		}
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].MenuPosition < sorted[j].MenuPosition
	})

	top := make([]MenuItem, 0, len(sorted))
	for _, p := range sorted {
		top = append(top, MenuItem{
			IsGroup:      false,
			Page:         p,
			MenuPosition: p.MenuPosition,
		})
	}
	return top
}
