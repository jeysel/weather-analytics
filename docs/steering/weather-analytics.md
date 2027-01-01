# Steering — Weather Analytics

Documentação técnica da arquitetura em regime deste repositório: datasets,
fluxo de dados, modelagem dbt e convenções da camada de serving. Detalhes
físicos de infraestrutura (paths de servidor, IPs, mecanismo exato de deploy)
ficam fora deste repositório por segurança.

## Fluxo de dados

```
 ┌──────────────────────┐
 │   Open-Meteo API     │  REST JSON, gratuita, sem autenticação
 └──────────┬───────────┘
            │  HTTP GET em lotes (50 coords/req), retry + backoff, 1x/dia
            ▼
 ┌──────────────────────────────────────────────────────┐
 │   ingest/ (Go 1.26 — /usr/local/bin/weather-ingest)  │
 │   Fetch concorrente → validação → swap no BigQuery   │
 └──────────────────┬───────────────────────────────────┘
                    │
                    ▼
             ┌──────────────────────────────┐
             │   BigQuery — dataset          │
             │   weather_raw                 │
             │                               │
             │   open_meteo_daily            │
             │   open_meteo_hourly           │
             └──────────────┬────────────────┘
                            │
                            │  dbt source freshness + dbt build
                            ▼
             ┌──────────────────────────────────────────┐
             │   BigQuery — datasets                     │
             │                                          │
             │   staging.*      (views deduplicadas)    │
             │   intermediate.* (view — rolling 30d)    │
             │   marts.*        (tabelas particionadas) │
             │   seeds.*        (locations: 295 mun.)   │
             │                                          │
             │   mart_climate__daily_facts              │
             │   mart_climate__hourly_facts             │
             │   mart_climate__alerts                   │
             │   mart_climate__mesoregion_daily         │
             │   mart_climate__seasonal                 │
             │   dim_datas                              │
             └──────────────┬───────────────────────────┘
                            │
                            │  cloud.google.com/go/bigquery (Go SDK)
                            ▼
             ┌──────────────────────────────────────────┐
             │   Serving API Go 1.26 (api/ + web/)      │
             │   5 pág. de dados + 2 inst. + /cidades/* │
             │   + 38 endpoints /api/v1 (Chi + Huma)    │
             └──────────────────────────────────────────┘
```

### Estratégia incremental e retenção
- `mart_climate__daily_facts` e `mart_climate__hourly_facts` são `materialized='incremental'` com `incremental_strategy='merge'` e **`incremental_predicates`** (90 dias em `daily_facts`, 30 dias em `hourly_facts`) para podar partições no BigQuery sem full scan e sem risco de sobrescrever dias anteriores de uma partição mensal.
- `open_meteo_daily` não possui expiração (havia uma de 60 dias na tabela de produção, removida em 2026-12-27) para preservar a janela móvel de 30 dias calendário (`order by unix_date(date) range between 29 preceding and current row`) em `int_weather__daily_enriched`.
- `open_meteo_hourly` expira em ~450 dias; o histórico consolidado permanece em `mart_climate__hourly_facts`.
- `mart_climate__alerts` é `materialized='table'` (reconstruída a partir de `mart_climate__daily_facts`), com granularidade de **1 linha por `(location_id, date, alert_type)`** via `UNNEST`, particionada por mês e clusterizada por `severity`, `alert_type` e `mesoregion`.
- `mart_climate__mesoregion_daily` (spec 028) e `mart_climate__seasonal` (spec 029) são `table`, reconstruídas de `mart_climate__daily_facts` a cada carga. `mart_climate__seasonal` alimenta a tabela de sazonalidade em `/metodologia`. Após a simplificação de telas (ADR-005), `mart_climate__mesoregion_daily` permanece ativo para compatibilidade dos endpoints marcados como `deprecated`, com a decisão de manter ou arquivar registrada na spec 028 (D2).
- O histórico de `mart_climate__daily_facts` começa em 2021-01-01. Com a resolução da [spec 034](../specs/034-avaliacao-periodo-sazonal/spec.md) (Opção B), `dim_datas` passa a cobrir `2021-01-01` a `2030-12-31` e `mart_climate__seasonal` exige ao menos 30 dias distintos por estação.
- Recargas seletivas de histórico usam as flags `-locations`, `-start`/`-end`, `-dry-run`, `-chunk-days` e `-skip-existing` no `weather-ingest`, combinadas com `--vars '{backfill_start, backfill_end}'` nos marts incrementais (inserindo apenas linhas ausentes, sem sobrescrever dias consolidados — [spec 045](../specs/045-recarga-seletiva-historico/spec.md), roteiro em [`docs/runbooks/recarga-historico-2021-2026.md`](../runbooks/recarga-historico-2021-2026.md)). Na recarga de 2026-12-27, a fonte foi a Archive API para 2021 a 2025 e a Historical Forecast API para 2026.
- Completude histórica verificada por `test_no_date_gaps_per_location` (30 dias, `error`) e `test_no_date_gaps_full_history` (série completa desde 2021, `warn`: uma falta antiga avisa sem interromper a carga diária), com exceções documentadas em `dbt/seeds/data_gap_exceptions.csv` ([spec 046](../specs/046-testes-completude-historico/spec.md)).

### `intermediate` é dataset físico no BigQuery
`dbt_project.yml` define `intermediate: +materialized: ephemeral` como padrão da pasta, mas `int_weather__daily_enriched.sql` sobrescreve explicitamente para `materialized='view'` no schema `intermediate`. A service account do pipeline precisa de permissão de escrita nesse dataset.

## Lineage dbt

```
weather_raw.open_meteo_daily ──► stg_weather__daily ──► int_weather__daily_enriched (view)
                                                                    │
seeds.locations ─────────────────────────────────────────────►──────┤
                                                                    ▼
                                                        mart_climate__daily_facts
                                                        (incremental, part. mês)
                                                                    │
                          ┌─────────────────────────────────────────┼──────────────────────┐
                          ▼                                         ▼                      ▼
                mart_climate__alerts            mart_climate__mesoregion_daily   mart_climate__seasonal
                (table, multi-evento)           (table, 8 linhas/dia)            (table, até 4 linhas)
                                                                                           ▲
dbt_date ──► dim_datas (table, calendário 2021–2030 + estações do Hemisfério Sul) ─────────┘

weather_raw.open_meteo_hourly ──► stg_weather__hourly ──► mart_climate__hourly_facts ◄── seeds.locations
                                                          (incremental, part. dia)
```

Comandos, janelas incrementais e limiares de alerta: [`dbt/README.md`](../../dbt/README.md).

## Execução do pipeline

Rodado 1×/dia via `pipeline/run_pipeline.sh` (com `dbt-bigquery==1.9.1` / `dbt-core 1.12.8`, validado por `dbt parse` e `go test -v -race ./...` no CI):
1. `/usr/local/bin/weather-ingest` — binário estático Go 1.26 que coleta em lotes concorrentes da Open-Meteo e grava no BigQuery apenas se a taxa de falhas ficar abaixo de `INGEST_MAX_FAILURE_RATE` (10%). Aborta o job em caso de erro crítico.
2. `dbt source freshness` — verifica SLA de atualização (`warn_after: 25h`, `error_after: 49h`).
3. `dbt build` — executa `seed`, `run` e `test` em ordem de DAG (falhas em `staging` bloqueiam a atualização dos `marts`). Os pacotes dbt são instalados no build da imagem (`pipeline/Dockerfile`).

### Enriquecimento geográfico (`seeds.locations` e malha IBGE)
- `dbt/seeds/locations.csv` contém os 295 municípios de SC com `altitude_m` real (obtida via Open-Meteo Elevation API) e macrorregião (crosswalk FECAM/SAS).
- `web/public/sc-municipios.geojson` armazena a malha simplificada do IBGE (120 KB), reconciliada 295/295 com `locations.csv` e servida estaticamente em `/static/api/sc-municipios.geojson` (carregada sob demanda nas páginas `/`, `/mapa` e `/cidades`, fora do bundle JS principal).

## Credenciais GCP — privilégio mínimo

- **Pipeline (`GOOGLE_APPLICATION_CREDENTIALS_PIPELINE`):** roles `BigQuery Data Editor` + `BigQuery Job User`.
- **API (`GOOGLE_APPLICATION_CREDENTIALS_API`):** roles `BigQuery Data Viewer` + `BigQuery Job User`.

## Convenções da camada de serving (`api/` + `web/`)

- **Âncora no dia fechado:** a tabela diária usa como âncora o maior `date` em que `date < DATE(_extracted_at, 'America/Sao_Paulo')` (`api/internal/bq/client.go::MaxDate`), mantendo todos os endpoints limitados ao dia fechado (`date <= @max_date`) e janelas exatas de N dias (`date > DATE_SUB(@max_date, INTERVAL @days DAY) AND date <= @max_date`).
- **Hora local:** as séries horárias (`America/Sao_Paulo`) são devolvidas sem sufixo `Z` e sem dupla subtração de fuso.
- **Cache em processo:**
  - Client BigQuery: singleton lazy thread-safe (`sync.Mutex`) com `MaxBytesBilled` explícito.
  - Listas de referência (`/api/v1/ref/mesorregioes`, `/api/v1/ref/cidades`, `/api/v1/horario/cidades`, `/api/v1/cidades/lista`): cache em memória protegido por `sync.RWMutex`.
  - `MaxDate()` / `MinDate()`: cache em memória thread-safe com TTL configurável (`BIGQUERY_META_TTL_SECONDS`, padrão `300s`).
  - **Renovação em segundo plano (specs 047 e 050):** a cada 30 min, e na inicialização, uma única consulta renova `MaxDate`, `MinDate` e `LastExtractedAt` de `daily_facts` e aquece `/api/v1/home/resumo` e `/api/v1/ref/pipeline-health`. Em falha, repete em 1 min e mantém o último valor por até 6 h; só depois disso a consulta volta a ser feita no pedido. Custo medido em 31/12/2026: 10 MB faturados na primeira consulta depois de cada carga; as repetições saem do cache do BigQuery.
  - `/api/v1/home/resumo`, `/api/v1/ref/pipeline-health`, `/api/v1/cidades/resumo`, `/api/v1/precipitacao/dias-sem-chuva`, `/api/v1/extremos/municipios`, `/api/v1/extremos/recordes`, `/api/v1/relatorio-macrorregiao/dados` e `/api/v1/relatorio-extremos/dados` (estes dois com até 64 entradas): cache em memória indexado pela data-âncora (dia fechado) e pelo `last_extracted_at` (`MAX(_extracted_at)` de `daily_facts`), com agrupamento de pedidos simultâneos. O valor só é gravado após o sucesso do cálculo, e uma recarga no mesmo dia descarta os valores antigos na renovação seguinte (até 30 min).
  - Demais queries analíticas: sem cache de aplicação, aproveitando o cache server-side de 24h do BigQuery para SQL parametrizado idêntico.
- **Cache HTTP (specs 047 e 050):** `GET` 200 de `/api/v1/*` sai com `Cache-Control: public, max-age=300, s-maxage=1800`; erro, `/api/v1/ref/pipeline-health`, `/health` e `/ready` saem com `no-store`. A borda só guarda JSON com a Cache Rule da zona, que obedece a esse cabeçalho. Em `/static/api/`: assets com hash (`/static/api/assets/*`) saem com `public, max-age=31536000, immutable`, e `/static/api/sc-municipios.geojson` sai com `public, max-age=86400` e `ETag` calculado na inicialização (suportando `304 Not Modified` via `If-None-Match`).
- **Saúde:** `/health` não depende do BigQuery e é usado pelas probes de liveness e readiness. `/ready` executa `SELECT 1` no BigQuery, com cache de 60 s (sucesso) ou 15 s (falha), e serve só para diagnóstico (spec 032).
- **Rotas, slugs e SEO:** fonte única do menu em `Pages` (`api/internal/web/pages.go`). Os 295 slugs de `/cidades/{slug}` são montados na inicialização a partir de `web/public/sc-municipios.geojson` embarcado, sem depender do BigQuery. URLs antigas respondem `308`; rotas ou slugs desconhecidos respondem `404` com página própria. O servidor expõe `/sitemap.xml`, `/robots.txt` e meta tags Open Graph usando `PUBLIC_BASE_URL` (padrão `https://weather.jeysel.dev`).
- **Padrão visual e DataViz (ADR-004):**
  - Sistema visual editorial em `web/src/tokens.css` e `web/src/style.css`, sem emojis e sem Material 3.
  - Tipografia Archivo variável local (`@fontsource-variable/archivo`, SIL OFL 1.1) com preload do subconjunto latino resolvido pelo manifest do Vite.
  - ECharts modular (`web/src/charts.ts`) com code splitting dinâmico por página (`web/src/main.ts`) e componentes reutilizáveis em `web/src/components/`.
  - **Estabilidade de layout e carregamento (specs 048, 049 e 051):** páginas de dados nascem no SSR com placeholders estruturais (`.kpi-item`, `#home-spotlight`, `.period-group`, `.chart-legend--map`) e `aria-busy="true"` no contêiner principal, sem injetar esqueletos que deslocam o topo. Larguras de `<select>` são fixadas por papel de campo (`.select--city`, `.select--meso`, `.select--metric`, `.select--severity`, `.select--sort`) no desktop e `.filter-field` ocupa 100% da linha até `480px`. Em recargas de filtro (> 150 ms), `createLoadingFeedback` esmaece apenas a área de resultados (`.is-reloading`) e exibe `"Atualizando dados"` em `role="status"` (`position: fixed`, respeitando `prefers-reduced-motion`); `createRequestController().begin` garante que requisições abortadas nunca encerrem o `aria-busy` de uma requisição mais recente.
  - Formatação pt-BR centralizada em `web/src/format.ts` e exportação CSV (`;`, vírgula decimal, UTF-8 com BOM) em `web/src/components/table.ts`.
  - Sazonalidade exposta na página `/metodologia` via `/api/v1/temperatura/sazonal` com período dinâmico (`first_date`, `last_date`, `days_count`).
- **`generate_schema_name`:** macro em `dbt/macros/weather_utils.sql` materializa schemas exatamente como configurados (`staging`, `intermediate`, `marts`, `seeds`), sem prefixo do dataset base.
- **`mesoregion`:** contém as 8 macrorregiões de Santa Catarina (crosswalk FECAM/SAS no seed `locations.csv`); o nome da coluna é preservado por compatibilidade histórica.

## CI/CD e promoção

- **Pull requests e `main`:** `build-and-push-api.yml` verifica `gofmt`, `go vet ./...`, roda `go test -v -race ./...` em `api/`, executa `npm ci`, `npm test` e `npm run build` em `web/` e faz um smoke test da imagem com `--read-only`. `build-and-push.yml` verifica `gofmt`, `go vet ./...`, roda `go test -v -race ./...` em `ingest/` e executa `dbt parse`. Cada workflow só dispara quando arquivos dos seus caminhos mudam.
- **API:** um push na `main` publica a imagem com a tag do SHA curto e grava essa tag no overlay de staging, que o Argo CD sincroniza sozinho. A produção é manual: alterar `newTag` em `deploy/k8s/api/overlays/production/`, fazer commit e sincronizar a aplicação no Argo CD.
- **Pipeline:** um push na `main` publica `weather-pipeline` com as tags do SHA curto e `latest`. O agendamento fica no repositório privado de infra, com a imagem fixada pela tag do SHA curto: a carga diária só muda quando essa tag é alterada e sincronizada no Argo CD.
- **`[skip ci]`:** usado em commits só de documentação ou de deploy, para não gerar imagem.
- **Dependências:** o Dependabot verifica toda semana os módulos Go de `/api` e `/ingest`, o npm de `/web` e as actions (`.github/dependabot.yml`). As correções automáticas de segurança estão ativadas. Pacotes dbt, `pipeline/requirements.txt` e imagens base são atualizados manualmente.

## Referências
- [`docs/adr/001-hardening-ingestao-e-modelagem-dbt.md`](../adr/001-hardening-ingestao-e-modelagem-dbt.md)
- [`docs/adr/002-consolidacao-dashboard-e-melhorias-dataviz.md`](../adr/002-consolidacao-dashboard-e-melhorias-dataviz.md)
- [`docs/adr/003-migracao-ingestao-e-api-para-go.md`](../adr/003-migracao-ingestao-e-api-para-go.md)
- [`docs/adr/004-sistema-visual-editorial-e-troca-m3.md`](../adr/004-sistema-visual-editorial-e-troca-m3.md)
- [`docs/adr/005-simplificacao-para-5-paginas-de-dados.md`](../adr/005-simplificacao-para-5-paginas-de-dados.md)

## Conferência em produção (qualquer agente ou script)

Ao conferir o ambiente publicado por script ou linha de comando:

- Faça **um pedido por vez**, com pausa de pelo menos **2 segundos** entre eles.
- **Nunca peça caminhos sensíveis ao domínio público** (`/.env`, `/.git`, `/_profiler`, `/cgi-bin`, `.php`, `wp-*`, etc.): a jail `nginx-recon-scan` usa `maxretry = 1` independente do status HTTP e bane o IP imediatamente. Valide esses caminhos apenas em testes automatizados locais (como `TestSensitivePathsReturn404`) e use rotas neutras inexistentes em produção.
- Em caso de recusa (ex.: HTTP 403 ou 429) ou erro inesperado de acesso, **pare imediatamente** e avise o mantenedor, sem insistir com novas tentativas.
