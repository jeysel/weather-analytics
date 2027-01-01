# Polimento de carregamento, CLS mobile residual e checagens de CI

## Tipo
[ ] Nova feature  [x] Melhoria  [x] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [ ] com pendências

## Resumo
Adicionar sinalização visual e acessível de recarga ao trocar filtros sem causar salto de layout, impedir que requisições abortadas limpem `aria-busy` da requisição mais recente, zerar o CLS residual em 412 px de `/comparativo` e `/alertas`, padronizar formatação Go (`gofmt`) e reforçar o CI (`gofmt`, `go vet` e testes do frontend).

## Contexto
Achados da revisão da build `de9baba` (Specs 048–050):
1. Sem o esqueleto da Spec 049, trocar filtros em `/alertas`, `/mapa` e `/comparativo` não exibia feedback visual enquanto os dados novos carregavam.
2. Em `alertas.ts`, `mapa.ts` e `comparativo.ts`, o `finally` de uma requisição cancelada apagava `aria-busy` mesmo com outra requisição mais recente em andamento.
3. Em `412×823`, `/comparativo` (`0,076`) e `/alertas` (`0,069`) ainda deslocavam a `.filter-bar` porque `.filter-field` só encolhia ao conteúdo provisório até `480px`.
4. `cidades.ts` tinha recuo desalinhado no `try` de `loadResumoAndMeses`, 8 arquivos Go estavam fora do `gofmt`, e o CI não rodava `gofmt`, `go vet` nem `npm test`.

## Requirements (EARS)

### Funcionais
- **REQ-1 (Sinalização de recarga sem salto de layout):** WHEN o visitante trocar um filtro em `/alertas`, `/mapa` ou `/comparativo` e a resposta demorar mais de `150 ms`, THE system SHALL esmaecer apenas a área de resultados (sem esmaecer nem bloquear os filtros) e exibir `"Atualizando dados"` em `role="status"`, sem alterar altura nem posição de elementos e respeitando `prefers-reduced-motion`.
- **REQ-2 (Controle centralizado de `aria-busy` em requisições concorrentes):** WHEN uma nova requisição for disparada antes do término da anterior via `createRequestController().begin(onBusy)`, THE system SHALL cancelar a anterior e impedir que o `finish()` da requisição abortada limpe `aria-busy` ou o estado de carregamento da requisição mais recente.
- **REQ-3 (CLS residual mobile zerado):** WHEN a largura da viewport for `≤ 480 px`, THE system SHALL renderizar cada `.filter-field` ocupando a linha inteira (`flex: 1 1 100%; width: 100%`) desde o HTML inicial, mantendo CLS `≤ 0,02` em `/comparativo` e `/alertas` a `412×823`.
- **REQ-4 (Qualidade e CI):** THE workflows de CI SHALL verificar `gofmt`, `go vet ./...` e `go test -v -race ./...` em `api/` e `ingest/`, além de `npm ci`, `npm test` e `npm run build` em `web/`.

### Não-funcionais
- THE system SHALL manter todas as páginas de dados com CLS `≤ 0,02` em `412×823`, `768×1024` e `1350×940` (com FCP anterior à resposta da API, atraso `≥ 800 ms`).

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| `createRequestController().begin(onBusy)` com contador monotônico (`seq`) | Guardas manuais `if (signal.aborted)` espalhadas por página | Resolve a condição de corrida em um único ponto testável (`url-state.test.ts`). |
| `createLoadingFeedback(mainEl, 150)` com classe `.is-reloading` e pill `position: fixed` | Inserir banner no fluxo acima da tabela | Zero salto de layout, sem piscar em respostas em cache (< 150 ms), mantendo filtros interativos. |
| `.filter-field { flex: 1 1 100%; width: 100% }` em `@media (max-width: 480px)` | Larguras fixas em px no mobile | Elimina o salto de 2→1 coluna quando os `<select>` recebem as 295 cidades ou 8 macrorregiões. |

### Componentes afetados
- `web/src/url-state.ts`, `web/src/url-state.test.ts` — `RequestController.begin` e teste de requisição abortada.
- `web/src/components/states.ts`, `web/src/style.css` — `createLoadingFeedback`, `.is-reloading`, `.reload-status` e `.filter-field` 100% até 480 px.
- `web/src/pages/alertas.ts`, `mapa.ts`, `comparativo.ts`, `cidades.ts`.
- `.github/workflows/build-and-push-api.yml`, `.github/workflows/build-and-push.yml`.
- 8 arquivos Go formatados com `gofmt -w api ingest`.

## Validação local (01/01/2027)
- `cd api && go vet ./... && go test -race -count=1 ./...` e `cd ingest && go vet ./... && go test -race -count=1 ./...`: verdes.
- `cd web && npm test && npm run build`: 13/13 testes verdes (incluindo o novo teste de requisição abortada em `url-state.test.ts`).
- CLS com FCP < resposta da API (`900 ms` de atraso local, mediana de 3 execuções) e **medição real em produção (`1b1c9f2`)** em `412×823` / `768×1024` / `1350×940`:

| Página | Local (`1b1c9f2`) | Produção agora (`1b1c9f2`) |
|---|---|---|
| `/` (Home) | `0,0000` / `0,0021` / `0,0017` | **`0,0059` / `0,0021` / `0,0017`** |
| `/mapa` | `0,0000` / `0,0001` / `0,0001` | **`0,0000` / `0,0001` / `0,0001`** |
| `/cidades` | `0,0000` / `0,0002` / `0,0000` | **`0,0000` / `0,0002` / `0,0000`** |
| `/cidades/florianopolis` | `0,0000` / `0,0011` / `0,0082` | **`0,0000` / `0,0011` / `0,0082`** |
| `/comparativo` | `0,0000` / `0,0012` / `0,0003` | **`0,0000` / `0,0012` / `0,0003`** |
| `/alertas` | `0,0000` / `0,0034` / `0,0054` | **`0,0000` / `0,0025` / `0,0062`** |
| `/metodologia` | — | **`0,0000` / `0,0000` / `0,0000`** |

## Validação em produção e PageSpeed (01/01/2027)
- **CSP em produção:** aplicada no host a partir do commit `d2d019c` do repositório `infra` (removendo `googletagmanager.com`, `google-analytics.com` e `cdn.jsdelivr.net`, mantendo `unpkg.com` em `script-src` e `style-src`).
- **Conferência pós-CSP:** `./scripts/validar-producao.sh --apos-csp` retornou **19/19 OK** (header CSP único e limpo, `/health` e `/ready` 200 com `no-store`, 6 páginas + `/cidades/florianopolis` + `/docs` 200, 404 na rota inexistente, `pipeline-health` em cache `< 0,2 s`, `/api/v1/home/resumo` com `HIT` na borda e GeoJSON `max-age=86400` + `ETag`/`304`), `https://jeysel.dev/` e `https://contratos-sc.jeysel.dev/` retornaram `200`, e `/mapa` e `/docs` foram conferidas sem erros de console (com `/docs` renderizando por completo).
- **PageSpeed Insights em produção (`1b1c9f2`):**
  - **Desempenho (celular / computador):** Início `99/100`; `/cidades/florianopolis` `100/100`; `/comparativo` `100/100`; `/alertas` `100/100`; `/mapa` `100/100`.
  - **Acessibilidade, Práticas recomendadas e SEO:** `100` em todas as páginas medidas.
  - **Referência inicial do mesmo dia (página inicial, antes das specs 048–051):** desempenho `87/91`, CLS `0,242/0,19`, Práticas recomendadas `92`.

## Referências de código
- `web/src/url-state.ts`, `web/src/url-state.test.ts`
- `web/src/components/states.ts`, `web/src/style.css`
- `.github/workflows/build-and-push-api.yml`, `.github/workflows/build-and-push.yml`

## Ver também
- [[048-cls-pagina-inicial]], [[049-cls-outras-paginas]], [[050-cache-pipeline-health-geojson]]
