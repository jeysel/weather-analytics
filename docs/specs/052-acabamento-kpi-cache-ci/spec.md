# Acabamento: teste de placeholders KPI, cache de favicon/og-image e CI

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [ ] com pendências

## Resumo
Garantir em teste automatizado que os `.kpi-item` provisórios no SSR (`home.html` e `cidade-detalhe.html`) não divirjam de `renderMetricStrip`, estender `Cache-Control: public, max-age=86400` + `ETag`/`304` para `favicon.svg` e `og-image.png` reutilizando o mecanismo do GeoJSON, e atualizar `actions/setup-node` no workflow da API para a versão estável atual (`v7`, último release `v7.2.0`).

## Requirements (EARS)

### Funcionais
- **REQ-1 (Consistência dos placeholders `.kpi-item`):** WHEN `npm test` for executado em `web/`, THE test suite SHALL falhar se a quantidade, os rótulos, os cabeçalhos de pico ou a estrutura DOM dos `.kpi-item` provisórios em `home.html` (`#home-kpis`) e `cidade-detalhe.html` (`#cidade-semana-kpis`, `#cidade-mes-seca-kpis`) divergirem do que `renderMetricStrip` e `home.ts`/`cidades.ts` geram.
- **REQ-2 (Cache e ETag em arquivos estáticos públicos sem hash):** WHEN `GET /static/api/favicon.svg` ou `GET /static/api/og-image.png` for solicitado, THE system SHALL responder com `Cache-Control: public, max-age=86400` (sem `immutable`) e `ETag` calculado na inicialização, retornando `304 Not Modified` sem corpo quando `If-None-Match` corresponder — reutilizando o mesmo mapa de ETags de `sc-municipios.geojson`.
- **REQ-3 (CI atualizado):** THE workflow `.github/workflows/build-and-push-api.yml` SHALL usar `actions/setup-node@v7` (versão estável atual, alinhada com `actions/checkout@v7` e `actions/setup-go@v7`).

## Validação local (01/01/2027)
- `gofmt -l api ingest`: sem arquivos fora do padrão.
- `cd api && go vet ./... && go test -race -count=1 ./...`: verde (incluindo `TestStaticFilesCacheControlAndETagRevalidation` cobrindo `sc-municipios.geojson`, `favicon.svg` e `og-image.png`).
- `cd ingest && go vet ./... && go test -race -count=1 ./...`: verde.
- `cd web && npm test && npm run build`: 16/16 testes verdes e build Vite sem erros.

## Validação em produção (01/01/2027)
- **CI e promoção:** workflow `build-and-push-api.yml` verde para `ee91535` (run `53143569625`); imagem promovida em `deploy/k8s/api/overlays/production/kustomization.yaml` (`8e62ace`, rollback `1b1c9f2`) e sincronizada no Argo CD (2/2 réplicas `Running`).
- **Conferência pós-deploy:** `./scripts/validar-producao.sh --apos-csp` retornou **19/19 OK** (CSP única e limpa, páginas 200, `pipeline-health` `< 0,2 s`, `/api/v1/home/resumo` `HIT`, GeoJSON `max-age=86400` + `ETag`/`304`).
- **Estáticos públicos (REQ-2):**
  - `/static/api/favicon.svg`: `200` com `Cache-Control: public, max-age=86400` e `ETag`, e `304 Not Modified` com `If-None-Match`.
  - `/static/api/og-image.png`: `200` com `Cache-Control: public, max-age=86400` e `ETag`, e `304 Not Modified` com `If-None-Match`.

## Referências de código
- `web/src/components/metric-comparison.test.ts`
- `api/internal/web/handler.go`, `api/internal/web/web_test.go`
- `.github/workflows/build-and-push-api.yml`

## Ver também
- [[048-cls-pagina-inicial]], [[049-cls-outras-paginas]], [[050-cache-pipeline-health-geojson]], [[051-polimento-carregamento-cls-ci]]
