# Estabilidade de layout (CLS) nas demais páginas de dados

## Tipo
[ ] Nova feature  [x] Melhoria  [x] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [ ] com pendências

## Resumo
Eliminar os deslocamentos de layout (CLS) em `/cidades/{slug}`, `/comparativo`, `/alertas`, `/mapa` e `/cidades` com placeholders estruturais reutilizando o padrão da Spec 048, dimensões estáveis para filtros e controle de período, textos provisórios com comprimento compatível e remoção de esqueletos que deslocam o conteúdo no carregamento inicial.

## Contexto
Medição em produção (01/01/2027) e reprodução local com API simulada (atraso de 220 ms) apontaram CLS acima de `0,1` em três páginas de dados e próximo do limite em `/mapa`:
- `/cidades/{slug}` (295 páginas): `0,508` (celular) / `0,164` (computador) em produção; `0,310` em `768 px` local.
- `/comparativo`: `0,405` (computador) em produção e local; `0,261` em `768 px` local.
- `/alertas`: `0,157` (computador) em produção; `0,642` (`768 px`) e `0,549` (`1350 px`) local.
- `/mapa`: `0,086` (`1350 px`).
- `/cidades`: `0,046` (`412 px`), `0,096` (`768 px`), `0,066` (`1350 px`).

## Requirements (EARS)

### Funcionais
- **REQ-1 (Indicadores e cabeçalho estáveis em `/cidades/{slug}`):** WHEN `/cidades/{slug}` for renderizada no SSR, THE system SHALL incluir os 4 `.kpi-item` iniciais em `#cidade-semana-kpis` e os 3 `.kpi-item` iniciais em `#cidade-mes-seca-kpis` (na estrutura do `renderMetricStrip`), manter texto provisório em `#cidade-meta-linha` compatível com a linha preenchida e não abrir esqueleto em `#cidade-resumo-state` durante o carregamento inicial.
- **REQ-2 (Filtros e controle de período com largura estável):** WHEN qualquer página com `.filter-bar` (`/comparativo`, `/alertas`, `/mapa`, `/cidades/{slug}`) for renderizada no SSR, THE system SHALL reservar dimensões estáveis para `.period-group` (antes da montagem por `mountPeriodControl`) e largura estável para `.filter-field select` (sem expandir ao receber as 295 cidades ou 8 macrorregiões), evitando deslocamento lateral ou quebra de linha dos controles vizinhos.
- **REQ-3 (Estabilidade da lista e rodapé em `/alertas`):** WHEN `/alertas` for renderizada no SSR, THE system SHALL reservar altura mínima na faixa `.alert-counts` e no contêiner da tabela de alertas, além de reservar o espaço da barra de rolagem (`scrollbar-gutter: stable`), evitando que o carregamento dos dados empurre `footer.site-footer` ou desloque o layout horizontalmente.
- **REQ-4 (Carregamento inicial sem esqueleto deslocador e com `aria-busy`):** WHILE o carregamento inicial de `/cidades/{slug}` (aba Resumo), `/comparativo`, `/alertas`, `/mapa` ou `/cidades` estiver em andamento, THE system SHALL sinalizar `aria-busy="true"` na região `.page-main` e manter o contêiner de estado oculto até eventual erro ou estado vazio, preservando `renderSkeleton` nas abas secundárias sob demanda (`Dia a dia` e `Hora a hora` em `/cidades/{slug}`).
- **REQ-5 (Legendas de mapa e textos provisórios):** WHEN `/mapa` ou `/cidades` for renderizada no SSR, THE system SHALL reservar altura mínima na legenda do mapa (`.chart-legend--map`) e texto provisório de 1 linha em `#mapa-extremo-frase`.

### Não-funcionais
- **REQ-6 (Meta de CLS):** THE system SHALL atingir CLS `≤ 0,1` em todas as 5 páginas (`/cidades/{slug}`, `/comparativo`, `/alertas`, `/mapa`, `/cidades`) — buscando `≤ 0,05` onde viável — nas larguras `412×823`, `768×1024` e `1350×940`, medido pela mediana de 3 execuções contra a build local com API simulada (atraso de 100 a 300 ms).

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| Reutilizar o padrão de `.kpi-item` SSR da Spec 048 em `#cidade-semana-kpis` e `#cidade-mes-seca-kpis` | Criar novo componente ou fixar `min-height` por breakpoint | Acompanha automaticamente o grid responsivo em 412, 768 e 1350 px com código uniforme. |
| Solução única de CSS para `.filter-field select` (`width: 200px` no desktop, `100%` no mobile) e `.period-group:empty` (`min-width: 218px; min-height: 44px`) | Ajustes manuais isolados por página | Cobre `/comparativo`, `/alertas`, `/mapa` e abas de `/cidades/{slug}` de uma só vez. |
| `html { scrollbar-gutter: stable; }` + `min-height` no contêiner da tabela de `/alertas` | Apenas aumentar altura de `main` | Elimina tanto o salto vertical do rodapé quanto o deslocamento horizontal de `7,5 px` causado pelo surgimento da scrollbar. |
| Preservar `renderSkeleton` nas abas "Dia a dia" e "Hora a hora" de `/cidades/{slug}` | Remover `renderSkeleton` globalmente | Essas abas só carregam após clique do usuário (`hadRecentInput`) e se beneficiam de feedback visual explícito. |

### Componentes afetados
- `api/internal/web/templates/cidade-detalhe.html`, `comparativo.html`, `alertas.html`, `mapa.html`, `cidades.html`
- `web/src/pages/cidades.ts`, `comparativo.ts`, `alertas.ts`, `mapa.ts`
- `web/src/style.css`
- `api/internal/web/web_test.go`

## Casos de borda
- Erro da API ou estado vazio em qualquer das 5 páginas → exibe aviso em `#*-state` e remove `aria-busy`.
- Troca de aba para "Dia a dia" ou "Hora a hora" em `/cidades/{slug}` → mantém `renderSkeleton` enquanto busca a série diária/horária.
- Município com nome longo nos `<select>` de `/comparativo` → texto truncado nativamente pelo `<select>` sem alterar largura da `.filter-bar`.

## Fora do escopo
- Cache de `/api/v1/ref/pipeline-health` e `/static/api/sc-municipios.geojson` (Spec 050).
- Alterações na Home (já concluídas na Spec 048).

## Referências de código
- `api/internal/web/templates/cidade-detalhe.html`, `comparativo.html`, `alertas.html`, `mapa.html`, `cidades.html`
- `api/internal/web/web_test.go` (`TestOtherPagesSSRStabilityPlaceholders`)
- `web/src/pages/cidades.ts`, `comparativo.ts`, `alertas.ts`, `mapa.ts`
- `web/src/style.css`

## Validação local (01/01/2027)
Medido na build local com API simulada (`220 ms` nas rotas `/api/v1/*` e `80 ms` nos chunks JS), mediana de 3 execuções em Chromium headless (`PerformanceObserver` `layout-shift`, janela de sessão):

| Página | `412×823` (antes → depois) | `768×1024` (antes → depois) | `1350×940` (antes → depois) |
|---|---:|---:|---:|
| `/cidades/florianopolis` | `0,0000` *(prod: `0,508`)* → **`0,0000`** | `0,3103` → **`0,0011`** | `0,1643` → **`0,0082`** |
| `/comparativo` | `0,0034` → **`0,0000`** | `0,2606` → **`0,0041`** | `0,4051` → **`0,0028`** |
| `/alertas` | `0,0000` *(prod: `0,019`)* → **`0,0000`** | `0,6424` → **`0,0034`** | `0,5485` → **`0,0048`** |
| `/mapa` | `0,0000` → **`0,0000`** | `0,0472` → **`0,0001`** | `0,0858` → **`0,0000`** |
| `/cidades` | `0,0000` *(prod: `0,046`)* → **`0,0000`** | `0,0963` → **`0,0002`** | `0,0662` → **`0,0000`** |

- Testes: `web` (`npm test` 12/12 + `npm run build`) e `api` (`go test -race ./...`, incluindo `TestOtherPagesSSRStabilityPlaceholders`) verdes.
- Capturas de tela conferidas antes e depois em `412 px` e `1350 px`.
- `renderSkeleton` preservado nas abas sob demanda "Dia a dia" e "Hora a hora" de `/cidades/{slug}`.

## Ver também
- [[048-cls-pagina-inicial]] — padrão de placeholders SSR para `.kpi-strip` e legenda de mapa.
