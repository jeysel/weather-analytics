# Cache de pipeline-health e do GeoJSON dos municípios

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [ ] com pendências

## Resumo
Cachear `/api/v1/ref/pipeline-health` em memória por geração do dia fechado (aquecido em segundo plano como `/api/v1/home/resumo`, mantendo `Cache-Control: no-store`) e adicionar `Cache-Control: public, max-age=86400` + `ETag` com revalidação `304` em `/static/api/sc-municipios.geojson`.

## Contexto
Verificação técnica de 01/01/2027 apontou:
1. `/api/v1/ref/pipeline-health` é chamado em todas as páginas pelo rodapé (`web/src/footer.ts`), não tinha cache em processo e executava 1 consulta agregada ao BigQuery por pedido (~1,3 s no PageSpeed).
2. `/static/api/sc-municipios.geojson` (120 KB) era servido de `embed.FS` sem `Cache-Control`, sem `Last-Modified` e sem `ETag`, gerando download completo a cada visita.

## Requirements (EARS)

### Funcionais
- **REQ-1 (Cache por geração em `pipeline-health`):** WHEN `/api/v1/ref/pipeline-health` for consultado com o cache preenchido para a geração atual (`max_date` + `last_extracted_at`), THE system SHALL responder 200 sem consultar o BigQuery, mantendo o formato JSON atual e `Cache-Control: no-store`.
- **REQ-2 (Aquecimento em segundo plano):** WHILE a API estiver em execução, THE system SHALL aquecer `/api/v1/ref/pipeline-health` na rotina em segundo plano (`RunRefresher`), junto com `/api/v1/home/resumo`, sem bloquear a inicialização do servidor.
- **REQ-3 (Falha não polui o cache):** IF o cálculo de `/api/v1/ref/pipeline-health` falhar, THE system SHALL retornar erro sem gravar valor no cache e sem impedir o servidor de subir.
- **REQ-4 (Cache de navegador e revalidação no GeoJSON):** WHEN `GET /static/api/sc-municipios.geojson` for solicitado, THE system SHALL responder com `Cache-Control: public, max-age=86400` (sem `immutable`) e `ETag` calculado na inicialização a partir do conteúdo embarcado; IF o cliente enviar `If-None-Match` correspondente ao `ETag`, THE system SHALL responder `304 Not Modified` sem corpo.

### Não-funcionais
- THE system SHALL preservar o caminho `/static/api/sc-municipios.geojson` (usado por `LoadCitySlugs` e `/sitemap.xml`) e o teste `TestCacheControlHeaders` que exige `no-store` em `/api/v1/ref/pipeline-health`.

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| `anchorCache[PipelineHealthResponse]` aquecido no `RunRefresher` mantendo `no-store` | Liberar cache na borda Cloudflare | Mantém compatibilidade com qualquer consumidor que espere `no-store`, enquanto elimina a latência (~1,3 s) e a query no BigQuery a cada pageview. |
| `ETag` SHA-256 calculado uma vez em `NewRendererWithBaseURL` + `max-age=86400` | Adicionar hash ao nome do arquivo | Preserva o caminho estável exigido por `LoadCitySlugs`, sitemap e frontend; como `embed.FS` tem `ModTime` zero (sem `Last-Modified`), o `ETag` evita redownload na revalidação. |

### Componentes afetados
- `api/internal/handlers/server.go` — campo `pipelineHealthCache anchorCache[PipelineHealthResponse]`.
- `api/internal/handlers/ref.go` — `getPipelineHealthCached` e `computePipelineHealth`.
- `api/internal/handlers/refresh.go` — aquecimento de `pipeline-health` em `refreshOnce`.
- `api/internal/handlers/cache_test.go` — testes de contagem de consultas, recarga no mesmo dia, aquecimento e falha.
- `api/internal/web/handler.go` — cálculo de `geojsonETag` na inicialização, `Cache-Control: public, max-age=86400`, `ETag` e `304 Not Modified`.
- `api/internal/web/web_test.go` — teste de `Cache-Control`, `ETag` e `304` em `/static/api/sc-municipios.geojson`.
- `docs/steering/weather-analytics.md` — documentação da seção de cache.

## Casos de borda
- BigQuery indisponível na inicialização → `RunRefresher` registra o erro e tenta novamente em 1 min; a API sobe normalmente.
- Recarga no mesmo dia (`last_extracted_at` muda) → chave do `anchorCache` muda e descarta o valor anterior na renovação seguinte.
- `If-None-Match` com lista separada por vírgula ou prefixo fraco `W/` → reconhecido corretamente e respondido com `304`.

## Fora do escopo
- Alterar a Cache Rule da Cloudflare (cobre apenas `/api/v1/`).
- Alterar o contrato JSON de `/api/v1/ref/pipeline-health`.

## Referências de código
- `api/internal/handlers/server.go`, `ref.go`, `refresh.go`, `cache_test.go`
- `api/internal/web/handler.go`, `web_test.go`
- `docs/steering/weather-analytics.md`

## Validação local (01/01/2027)
- `cd api && go test -race -count=1 ./...` verde em todos os pacotes (`bq`, `handlers`, `labels`, `web`):
  - `TestClosedDayCachesRefreshOnSameDayReload/pipeline-health`: 1ª chamada consulta o BigQuery, 2ª chamada faz **0** consultas, e recarga no mesmo dia (`last_extracted_at` alterado) descarta o cache.
  - `TestPipelineHealthWarmedByRefresherAndFailureNotCached`: falha retorna `500` sem gravar no cache; após `refreshOnce`, o pedido seguinte responde `200` com **0** consultas ao BigQuery.
  - `TestCacheControlHeaders`: `/api/v1/ref/pipeline-health` continua com `Cache-Control: no-store`.
  - `TestGeoJSONCacheControlAndETagRevalidation`: `/static/api/sc-municipios.geojson` retorna `200` com `Cache-Control: public, max-age=86400` (sem `immutable`) e `ETag`; `If-None-Match` correspondente retorna `304 Not Modified` sem corpo.

## Ver também
- [[047-cache-resposta-e-borda]] — `anchorCache` e rotina `RunRefresher`.
