package web

import "sort"

// Page define uma rota de página SSR, seus metadados SEO e seu item de menu (fonte única — specs 006/017/043).
type Page struct {
	Path         string
	Template     string
	PageID       string
	Title        string
	Description  string
	MenuLabel    string
	MenuPosition int
	MenuGroup    string // vazio = item de topo; preenchido = submenu ("Relatórios")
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

// Pages é a estrutura central de páginas públicas do Weather Analytics.
var Pages = []Page{
	{
		Path:         "/",
		Template:     "home.html",
		PageID:       "home",
		Title:        "Weather Analytics — Clima em Santa Catarina",
		Description:  "Panorama climático semanal dos 295 municípios de Santa Catarina comparado aos anos anteriores.",
		MenuLabel:    "Início",
		MenuPosition: 0,
		ShowInNav:    false, // O logotipo leva à Home
	},
	{
		Path:         "/temperatura",
		Template:     "temperatura.html",
		PageID:       "temperatura",
		Title:        "Temperatura em Santa Catarina — Weather Analytics",
		Description:  "Mapa de temperaturas, recordes de 30 dias, rankings municipais, tendência por macrorregião e relação com altitude.",
		MenuLabel:    "Temperatura",
		MenuPosition: 1,
		ShowInNav:    true,
	},
	{
		Path:         "/precipitacao",
		Template:     "precipitacao.html",
		PageID:       "precipitacao",
		Title:        "Chuva em Santa Catarina — Weather Analytics",
		Description:  "Mapa de chuva acumulada, recordes de 30 dias, ranking municipal, intensidade e evolução por macrorregião.",
		MenuLabel:    "Chuva",
		MenuPosition: 2,
		ShowInNav:    true,
	},
	{
		Path:         "/alertas",
		Template:     "alertas.html",
		PageID:       "alertas",
		Title:        "Alertas climáticos — Weather Analytics",
		Description:  "Eventos climáticos extremos e desvios da média nos municípios de Santa Catarina.",
		MenuLabel:    "Alertas",
		MenuPosition: 3,
		ShowInNav:    true,
	},
	{
		Path:         "/cidades",
		Template:     "cidades.html",
		PageID:       "cidades",
		Title:        "Municípios de Santa Catarina — Weather Analytics",
		Description:  "Busque qualquer um dos 295 municípios catarinenses no mapa ou na lista alfabética.",
		MenuLabel:    "Municípios",
		MenuPosition: 4,
		ShowInNav:    true,
	},
	{
		Path:         "/horario",
		Template:     "horario.html",
		PageID:       "horario",
		Title:        "Padrão horário — Weather Analytics",
		Description:  "Série horária em hora local de temperatura, umidade, vento e chuva nos municípios de Santa Catarina.",
		MenuLabel:    "Horário",
		MenuPosition: 5,
		ShowInNav:    true,
	},
	{
		Path:         "/comparativo",
		Template:     "comparativo.html",
		PageID:       "comparativo",
		Title:        "Comparar municípios — Weather Analytics",
		Description:  "Compare até três municípios de Santa Catarina, veja quando choveu e compare um dia aos 30 dias anteriores.",
		MenuLabel:    "Comparar",
		MenuPosition: 6,
		ShowInNav:    true,
	},
	{
		Path:         "/relatorio-cidade",
		Template:     "relatorio-cidade.html",
		PageID:       "relatorio-cidade",
		Title:        "Relatório por município — Weather Analytics",
		Description:  "Relatório diário por município com subtotais, total geral e exportação em CSV.",
		MenuLabel:    "Por município",
		MenuPosition: 7,
		MenuGroup:    "Relatórios",
		ShowInNav:    true,
	},
	{
		Path:         "/relatorio-mensal",
		Template:     "relatorio-mensal.html",
		PageID:       "relatorio-mensal",
		Title:        "Consolidado mensal — Weather Analytics",
		Description:  "Consolidado mensal por município com indicador de cobertura de dias e exportação em CSV.",
		MenuLabel:    "Consolidado mensal",
		MenuPosition: 8,
		MenuGroup:    "Relatórios",
		ShowInNav:    true,
	},
	{
		Path:         "/relatorio-macrorregiao",
		Template:     "relatorio-macrorregiao.html",
		PageID:       "relatorio-macrorregiao",
		Title:        "Relatório por macrorregião — Weather Analytics",
		Description:  "Panorama agregado das oito macrorregiões de Santa Catarina com chuva média por município.",
		MenuLabel:    "Por macrorregião",
		MenuPosition: 9,
		MenuGroup:    "Relatórios",
		ShowInNav:    true,
	},
	{
		Path:         "/como-foi-feito",
		Template:     "como-foi-feito.html",
		PageID:       "como-foi-feito",
		Title:        "Como foi feito — Weather Analytics",
		Description:  "Arquitetura, processo orientado por especificações (SDD), decisões de engenharia e limites conhecidos.",
		MenuLabel:    "Como foi feito",
		MenuPosition: 10,
		ShowInNav:    true,
		Highlight:    true,
	},
	{
		Path:         "/metodologia",
		Template:     "metodologia.html",
		PageID:       "metodologia",
		Title:        "Metodologia — Weather Analytics",
		Description:  "Definições, fórmulas, fonte Open-Meteo, dia fechado, limites de alerta e médias sazonais.",
		MenuLabel:    "Metodologia",
		MenuPosition: 11,
		ShowInNav:    false,
	},
}

// LegacyStreamlitRedirects mapeia URLs antigas do Streamlit para as novas rotas (308 — spec 015).
var LegacyStreamlitRedirects = map[string]string{
	"/Temperatura":          "/temperatura",
	"/Precipitacao":         "/precipitacao",
	"/Alertas":              "/alertas",
	"/Cidades":              "/cidades",
	"/Comparativo":          "/comparativo",
	"/Relatorio_por_Cidade": "/relatorio-cidade",
	"/Horario":              "/horario",
}

// ConsolidatedReportRedirects mapeia relatórios consolidados para suas páginas (308 — ADR-002).
var ConsolidatedReportRedirects = map[string]string{
	"/relatorio-extremos":        "/",
	"/relatorio-chuva-acumulada": "/precipitacao",
	"/relatorio-horario":         "/horario",
}

// BuildMenu monta a árvore de navegação ordenada por MenuPosition apenas com páginas visíveis no menu.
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

	var top []MenuItem
	groups := make(map[string][]Page)
	var groupOrder []string

	for _, p := range sorted {
		if p.MenuGroup == "" {
			top = append(top, MenuItem{
				IsGroup:      false,
				Page:         p,
				MenuPosition: p.MenuPosition,
			})
		} else {
			if _, exists := groups[p.MenuGroup]; !exists {
				groupOrder = append(groupOrder, p.MenuGroup)
			}
			groups[p.MenuGroup] = append(groups[p.MenuGroup], p)
		}
	}

	for _, label := range groupOrder {
		children := groups[label]
		minPos := children[0].MenuPosition
		for _, c := range children[1:] {
			if c.MenuPosition < minPos {
				minPos = c.MenuPosition
			}
		}
		top = append(top, MenuItem{
			IsGroup:      true,
			Label:        label,
			Children:     children,
			MenuPosition: minPos,
		})
	}

	sort.Slice(top, func(i, j int) bool {
		return top[i].MenuPosition < top[j].MenuPosition
	})
	return top
}
