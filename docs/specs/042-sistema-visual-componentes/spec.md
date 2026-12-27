# Sistema visual editorial e componentes do frontend

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [ ] com pendências

## Resumo
Substituir o sistema visual Material 3 por tokens editoriais próprios (`tokens.css` + `style.css`), tipografia variável local Archivo, ECharts modular com code splitting por página e biblioteca de componentes vanilla em `web/src/components/`.

## Requirements (EARS)

### Funcionais
- **REQ-1 (Tokens claro/escuro):** THE frontend SHALL substituir `m3-tokens.css` por `tokens.css` com os tokens exatos de claro e escuro (fundo `#F5F7F6`/`#0F1A18`, superfície `#FFFFFF`/`#162421`, texto `#12211E`/`#E8EFED`, secundário `#4A5B57`/`#A9BAB6`, linha `#D3DBD9`/`#2A3B37`, borda `#6B7C78`/`#7C908B`, séries A `#A8321C`/`#F0805F`, B `#1B5F92`/`#7DB8DE`, C `#7A5C00`/`#D9B44A`, típico `#5F736E`/`#8FA39E`, faixa histórica `#CBD6D3`/`#2C403B`, faixa escura `#12312C`/`#0A2420`) e escalas de calor, chuva, divergente e severidade. *(Verificação: inspeção de `web/src/tokens.css` e auditoria visual claro/escuro)*
- **REQ-2 (Tipografia local com preload via manifest):** THE frontend SHALL servir a fonte variável Archivo via `@fontsource-variable/archivo` (versão fixada no `package.json`, licença OFL preservada, sem Google Fonts em runtime) e pré-carregar apenas o arquivo `.woff2` latino resolvido dinamicamente a partir do `.vite/manifest.json`. *(Teste: `api/internal/web/web_test.go::TestFontPreloadResolvedFromManifest`)*
- **REQ-3 (Composição editorial):** THE layout SHALL adotar largura máxima de `1280px` (`40px` laterais no desktop, `20px` no celular), separação por espaço e linha fina única (sem linhas divisórias duplas, cards cinza, sombras, gradientes, bordas laterais coloridas ou emojis), raio `4px` em campos/botões e `0` em gráficos/tabelas, `48px` antes e `16px` depois de cada `H2` nas páginas editoriais, alinhamento de rótulos e campos de filtro na mesma linha de base, espaço não separável (`\u00A0`) entre número e unidade, e `tabular-nums` em números. *(Verificação: auditoria visual em 1280px e 390px)*
- **REQ-4 (ECharts modular e code splitting):** THE frontend SHALL importar apenas os módulos usados de `echarts/core` e carregar cada página via `import()` dinâmico em `main.ts`, reduzindo o JS inicial da Home em gzip em relação ao baseline (`396.516` bytes). *(Verificação: medição do bundle após `npm run build`)*
- **REQ-5 (Componentes reutilizáveis):** THE diretório `web/src/components/` SHALL fornecer componentes sem framework para: cabeçalho de página, controle de período (7/30/90 dias ajustados aos limites do endpoint), abas em linha (inclusive no celular), indicador com comparação, mapa coroplético (`roam: false`, preenchendo a largura disponível mantendo a proporção, com 5 classes arredondadas calculadas pelos dados exibidos e sempre visíveis na legenda, contorno no selecionado), faixa histórica (com legenda da linha tracejada de média histórica), comparação por pontos (dumbbell), tabela acessível com largura total (`border-collapse: collapse`) e exportação CSV, seletor de município, estado vazio, erro com botão "Tentar de novo" e esqueleto de carregamento. *(Verificação: build `tsc && vite build` e checagem visual em todas as páginas)*
- **REQ-6 (Formatação pt-BR, CSV e estado na URL):** THE módulo `web/src/format.ts` SHALL formatar números em `pt-BR` (vírgula decimal, ponto de milhar) em telas, tooltips e eixos; a exportação CSV SHALL usar separador `;`, vírgula decimal, UTF-8 com BOM e exportar todas as linhas do filtro; requisições anteriores SHALL ser canceladas com `AbortController`; filtros SHALL sincronizar com a URL preservando o botão Voltar (`popstate`). *(Testes: `web/src/format.test.ts`, `web/src/components/table.test.ts`, `web/src/url-state.test.ts` via `node --test`)*

### Não-funcionais
- **REQ-7 (Acessibilidade e redução de movimento):** TODO gráfico (inclusive heatmaps e "Quando choveu") SHALL possuir resumo textual para leitor de tela, legenda com valores/unidade imediatamente abaixo do gráfico (antes de "Ver dados do gráfico em tabela") e tabela equivalente acessível; animações SHALL respeitar `prefers-reduced-motion`; navegação por teclado, foco visível e contraste AA SHALL ser atendidos. *(Verificação: inspeção no navegador)*

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| `@fontsource-variable/archivo` (versão exata fixada) | Google Fonts CDN | Zero dependência externa em runtime, privacidade e disponibilidade offline/read-only. |
| `echarts/core` + imports modulares + dynamic `import()` | Bundle único com `import * as echarts` | Reduz drasticamente o JS inicial da Home (de ~387 KiB gz para uma fração). |
| Testes TS com `node --test` (Node 22+) | Vitest / Jest | Zero dependência nova, execução direta em TypeScript no Node nativo. |

### Dependências novas
- `@fontsource-variable/archivo` (licença SIL Open Font License 1.1 / MIT wrapper, versão fixada em `web/package.json`).

### Componentes afetados
- `web/package.json`, `web/src/tokens.css` (substitui `m3-tokens.css`), `web/src/style.css`, `web/src/main.ts`, `web/src/format.ts`, `web/src/charts.ts`, `web/src/url-state.ts`, `web/src/components/*`.
- `api/internal/web/manifest.go` — leitura do caminho de preload da fonte latina a partir do manifest do Vite.

## Casos de borda
- `prefers-reduced-motion: reduce` → desativa animações ECharts (`animation: false`) e transições CSS.
- Troca rápida de filtros → `AbortController` cancela o `fetch` anterior sem exibir erro de aborto na UI.
- CSV com vírgula/ponto e vírgula/aspas nos valores → escape RFC 4180 preservado.

## Fora do escopo
- Adoção de frameworks JS (React, Vue, Svelte) ou Tailwind CSS.
