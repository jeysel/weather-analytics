# ADR-004 — Sistema visual editorial e substituição do Material 3

- **Data:** 2026-12-27
- **Status:** Aceita
- **Contexto relacionado:** Specs [042](../specs/042-sistema-visual-componentes/spec.md) e [043](../specs/043-paginas-publicas-municipios-seo/spec.md)

## Contexto

A primeira versão do frontend em HTML + TypeScript adotou tokens inspirados no Material 3 (`m3-tokens.css`), cards sombreados em torno de cada bloco, ícones decorativos em títulos e um único bundle JavaScript (`main-*.js` com ~396 kB em gzip) carregando todo o ECharts em qualquer página. Com a consolidação do painel como publicação de dados climáticos de Santa Catarina, o estilo genérico de componentes de aplicativo dificultava a leitura comparativa de séries e mapas, aumentava o ruído visual e penalizava o carregamento inicial de páginas textuais ou tabulares.

## Decisão

Substituir o Material 3 por um **sistema visual editorial próprio**, sem framework de UI:

1. **Tokens próprios em claro e escuro (`web/src/tokens.css`):** paleta sóbria de alto contraste (contraste AA verificado), sem cards cinza em volta de cada seção, sem sombras, gradientes, bordas laterais coloridas ou emojis. Seções separadas por espaço e linha fina, em grade de largura máxima 1280 px (40 px de margem lateral no desktop e 20 px no celular).
2. **Tipografia local com Archivo variável:** pacote `@fontsource-variable/archivo` (versão fixada, licença SIL OFL 1.1) servido pelo próprio site, sem Google Fonts em tempo de execução, com pré-carregamento apenas do subconjunto latino resolvido dinamicamente via manifest do Vite. Números usam `font-variant-numeric: tabular-nums`.
3. **Gráficos e carregamento sob demanda:** importação modular do ECharts (`echarts/core` em `web/src/charts.ts`) e carregamento dinâmico por página (`import()` em `web/src/main.ts`). Macrorregiões nunca são diferenciadas por cor simultânea (destaque de uma série por vez); no máximo três séries coloridas por gráfico; resumo em texto e tabela equivalente acessível em todo gráfico.
4. **Componentes sem framework (`web/src/components/`):** cabeçalho, controle de período, abas, indicador com comparação, mapa coroplético (`roam: false`), faixa histórica, comparação por pontos, tabela com exportação CSV (`;`, vírgula decimal, UTF-8 com BOM), busca de município e estados de carregamento, vazio e erro com botão "Tentar de novo".

## Consequências

- **Positivas:** redução de ~43% no JavaScript transferido na Home e carregamento mínimo (~3,6 kB a 6 kB em gzip) nas páginas sem gráfico; leitura mais direta de comparações e séries; zero dependência de CDN externa para fontes ou ícones; navegação consistente por teclado e URL.
- **Custos / trade-offs:** manutenção manual do CSS editorial e dos componentes DOM em TypeScript (mitigada por testes nativos com `node --test` e estrutura simples sem abstrações pesadas).
