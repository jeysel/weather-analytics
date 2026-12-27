# ADR-005 — Simplificação do frontend público de 10 para 5 páginas de dados

- **Data:** 2026-12-27
- **Status:** Aceita
- **Contexto relacionado:** [ADR-002](002-consolidacao-dashboard-e-melhorias-dataviz.md), [ADR-004](004-sistema-visual-editorial-e-troca-m3.md), [Spec 044](../specs/044-simplificacao-5-paginas-dados/spec.md)

## Contexto

A ADR-002 reduziu o dashboard de 13 para 10 páginas de dados. Ainda assim, a navegação continuava organizada por entidade técnica (Temperatura, Chuva, Horário, 3 Relatórios em submenu), espalhando perguntas simples do visitante por telas separadas e acumulando gráficos secundários (heatmaps, dispersão, perfil 24 h, barras de alerta) que aumentavam o ruído visual e o volume de código carregado.

## Decisão

Reorganizar o frontend público em **5 páginas de dados** guiadas por pergunta do visitante, com **6 itens no menu principal e sem submenu** (Início, Mapa, Municípios, Comparar, Alertas e Como foi feito; Metodologia no rodapé e em links "Como calculamos"):

| O que era (10 páginas de dados) | O que passa a ser (5 páginas de dados) |
|---|---|
| Início (`/`) | **Início (`/`)** — semana atual com período + pico na mesma coluna, mapa de 4 abas, faixa histórica 30d e macrorregiões |
| Temperatura (`/temperatura`), Chuva (`/precipitacao`), Por macrorregião (`/relatorio-macrorregiao`) | **Mapa (`/mapa`)** — Calor, Frio, Chuva e Dias sem chuva, alternando Pico (padrão) e Período, top 10, 8 macrorregiões, recordes desde 2021 e tabela dos 295 municípios |
| Municípios (`/cidades` + `/cidades/{slug}`), Horário (`/horario`), Consolidado mensal (`/relatorio-mensal`), Relatório por cidade (1 município) | **Município (`/cidades/{slug}`)** — 4 abas (`Resumo`, `Mês a mês`, `Dia a dia`, `Hora a hora`) + diretório `/cidades` |
| Comparar (`/comparativo`), Relatório por cidade (2+ municípios) | **Comparar (`/comparativo`)** — até 3 municípios, 1 indicador, 1 gráfico, tabela-resumo com extremos e tabela diária/CSV |
| Alertas (`/alertas`) | **Alertas (`/alertas`)** — eventos extremos por padrão, opção para incluir desvios da média, contagem em linha e lista paginada |

### O que sai da interface
Heatmap de desvio da média móvel, heatmaps de chuva, "Quando choveu", "Dia comparado aos 30 dias anteriores", distribuição por intensidade, tendência por macrorregião, dispersão Altitude × Temperatura, umidade horária e perfil médio de 24 horas. Os 10 endpoints correspondentes permanecem ativos na API marcados como `deprecated` no OpenAPI para não quebrar consumidores.

### Preservação de URLs
Todas as rotas antigas e legadas redirecionam com HTTP `308` (`Cache-Control: max-age=3600`) direto ao destino final sem cadeia, convertendo filtros equivalentes.

## Consequências

- **Positivas:** navegação direta sem submenu; no máximo 3 gráficos por tela ou aba; menos código TypeScript, CSS e módulos ECharts carregados; respostas mais rápidas às perguntas reais de quem visita o site (extremos, seca, resumo municipal e comparação).
- **Custos / trade-offs:** `mart_climate__mesoregion_daily` (spec 028) fica sem consumidor de tela no momento (registrado na própria spec para decisão futura, sem alterar `dbt/`).
