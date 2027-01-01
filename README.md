# Weather Analytics — Pipeline & Dashboard Climático de Santa Catarina

[![Dashboard ao vivo](https://img.shields.io/badge/Dashboard-weather.jeysel.dev-2563EB?style=flat-square)](https://weather.jeysel.dev)
[![Licença: MIT](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)

Projeto end-to-end de **Analytics Engineering** que coleta dados climáticos diários e horários dos **295 municípios de Santa Catarina** a partir da API pública [Open-Meteo](https://open-meteo.com/), modela a camada analítica no **BigQuery** com **dbt** e disponibiliza um painel interativo em **Go 1.26 (Chi + Huma v2 + `html/template`) + TypeScript/ECharts** — com **zero código Python autoral** (apenas `dbt-bigquery` mantido no núcleo analítico).

🔗 **Aplicação em produção:** [https://weather.jeysel.dev](https://weather.jeysel.dev)

![Dashboard Weather Analytics — Home](docs/images/home-weather.png)

---

## Arquitetura e Linhagem de Dados

```mermaid
flowchart LR
    API["Open-Meteo API<br/>(295 municípios de SC)"] -->|Lotes de 50 coords<br/>goroutines + retry| ING["ingest/<br/>(Go 1.26 CLI)"]
    ING -->|Fetch → validação → swap| RAW[("BigQuery<br/>weather_raw")]
    RAW --> STG["dbt: staging<br/>stg_weather__daily<br/>stg_weather__hourly<br/>(views deduplicadas)"]
    SEED["dbt: seeds<br/>locations.csv<br/>(295 municípios)"] --> INT["dbt: intermediate<br/>int_weather__daily_enriched<br/>(rolling 30d calendário)"]
    STG --> INT
    INT --> DAILY[("marts<br/>mart_climate__daily_facts<br/>incremental · part. mês")]
    STG --> HOURLY[("marts<br/>mart_climate__hourly_facts<br/>incremental · part. dia")]
    SEED --> HOURLY
    DAILY --> MESO[("marts<br/>mart_climate__mesoregion_daily<br/>table · 8 linhas/dia")]
    DAILY --> SEAS[("marts<br/>mart_climate__seasonal<br/>table · 4 estações")]
    DIM[("marts<br/>dim_datas<br/>calendário 2021–2030")] --> SEAS
    DAILY --> ALERTS[("marts<br/>mart_climate__alerts<br/>multi-evento · part. mês")]
    DAILY --> WEB["Go 1.26 (Chi + Huma v2)<br/>+ html/template + Vite/ECharts"]
    MESO --> WEB
    SEAS --> WEB
    HOURLY --> WEB
    ALERTS --> WEB
```

| Camada | Tecnologia | Responsabilidade |
|---|---|---|
| **Ingestão** | Go 1.26 (`ingest/`) | Binário estático (`weather-ingest`) com coleta concorrente em lotes (50 municípios/request), retry exponencial + `Retry-After` e gravação segura (*fetch → validação → replace*) via BigQuery Load Job NDJSON em `weather_raw.*` |
| **Warehouse** | Google BigQuery | Datasets `weather_raw`, `staging`, `intermediate`, `marts` e `seeds` (`southamerica-east1`) |
| **Transformação & Qualidade** | dbt (`dbt-bigquery`) | Modelagem em camadas, testes genéricos/singulares, `source freshness` e execução via `dbt build` |
| **Serving & Frontend** | Go 1.26 (`chi/v5` + `Huma v2` + `html/template` + `embed.FS`) + Vite/TypeScript + ECharts modular | 5 páginas de dados + 2 institucionais + 295 páginas de município (`/cidades/{slug}`), OpenAPI 3.1 (`/openapi.json`, `/docs`), `/health` + `/ready`, `/sitemap.xml`, `/robots.txt` e 38 endpoints `/api/v1/*` (10 marcados como `deprecated`) ancorados no dia fechado com `MaxBytesBilled` e cache em memória; sistema visual editorial com fonte Archivo local e code splitting por página; imagem `distroless` ([medições](#medições-da-migração-para-go)) |
| **CI/CD** | GitHub Actions + GHCR | `gofmt`, `go vet`, `go test -v -race ./...`, testes/build de `web/` (`npm test` + `npm run build`), `dbt parse`, smoke test de container `--read-only`, publicação de imagens Docker e Dependabot semanal (Go, npm e actions) |

---

## Modelagem dbt & Qualidade de Dados

O núcleo do projeto vive em [`dbt/`](dbt/), seguindo a convenção `staging → intermediate → marts`. Comandos, linhagem e limiares de alerta estão em [`dbt/README.md`](dbt/README.md):

| Modelo | Camada | Materialização | Granularidade | Otimização BigQuery |
|---|---|---|---|---|
| `stg_weather__daily` | Staging | `view` | 1 linha por `(location_id, date)` | Deduplicação por `_extracted_at DESC` |
| `stg_weather__hourly` | Staging | `view` | 1 linha por `(location_id, observed_at)` | Deduplicação por `_extracted_at DESC` |
| `int_weather__daily_enriched` | Intermediate | `view` | 1 linha por `(location_id, date)` | Join com `seeds.locations`, `daylight_hours` e médias móveis de 30 dias calendário (`RANGE`) |
| `mart_climate__daily_facts` | Mart | `incremental` (`merge`) | `(location_id, date)` | Partição mensal + cluster `(location_id, year_month)` + `incremental_predicates` (90d) |
| `mart_climate__hourly_facts` | Mart | `incremental` (`merge`) | `(location_id, observed_at)` | Partição diária + cluster `(location_id, mesoregion)` + `incremental_predicates` (30d) |
| `mart_climate__alerts` | Mart | `table` | `(location_id, date, alert_type)` | Multi-evento via `UNNEST`, limiares via `vars`, partição mensal + cluster `(severity, alert_type, mesoregion)` |
| `mart_climate__mesoregion_daily` | Mart | `table` | `(date, mesoregion)` | Pré-agregação diária das 8 macrorregiões (8 linhas/dia vs. 295), cluster `(date, mesoregion)` |
| `mart_climate__seasonal` | Mart | `table` | `estacao` (4 linhas) | Resumo sazonal pré-calculado 1×/dia; elimina full scan na Home |
| `dim_datas` | Mart | `table` | 1 linha por data (2021–2030) | Dimensão calendário em português + estações do Hemisfério Sul (spec 034) |

### Testes e Governança
- **Execução em ordem de DAG (`dbt build`):** falhas em `staging` interrompem o pipeline antes de propagar dados inválidos aos `marts`.
- **Testes genéricos:** unicidade e não-nulidade de `surrogate_key`, `accepted_values` em classes de precipitação/UV/alertas e `accepted_range` físico (temperaturas, umidade, chuva, vento, `daylight_hours`).
- **Testes singulares (`dbt/tests/`):** integridade referencial de alertas (`test_alerts_have_valid_location`), consistência térmica (`test_temp_min_less_than_max`), completude dos últimos 30 dias fechados (`test_no_date_gaps_per_location`, `error`) e da série completa desde 2021 (`test_no_date_gaps_full_history`, `warn`, com seed de exceções `data_gap_exceptions`), consistência de contagens em `mart_climate__mesoregion_daily` (`test_mesoregion_daily_counts_match`), unicidade da chave composta (`test_unique_daily_facts_pk`) e frescor por município (`test_raw_data_freshness`).
- **Freshness na fonte:** `dbt source freshness` monitora `_extracted_at` com SLA de alerta em 25h e erro em 49h.

---

## Principais Decisões de Engenharia (ADRs)

| Decisão | Motivação | Referência |
|---|---|---|
| **Batching Open-Meteo + ordem *fetch → replace*** | Reduz de 295 para 6 chamadas HTTP com retry exponencial e impede perda de dados em `weather_raw` se a API falhar | [ADR-001](docs/adr/001-hardening-ingestao-e-modelagem-dbt.md) |
| **`MERGE` incremental com `incremental_predicates`** | Poda partições no destino do BigQuery sem exigir `insert_overwrite` mensal (que sobrescreveria dias anteriores do mês) | [ADR-001](docs/adr/001-hardening-ingestao-e-modelagem-dbt.md) |
| **`mart_climate__alerts` multi-evento via `UNNEST`** | Evita descarte de eventos simultâneos (ex.: chuva intensa + vendaval no mesmo dia) com leitura única da fato diária | [ADR-001](docs/adr/001-hardening-ingestao-e-modelagem-dbt.md) |
| **Consolidação 13 → 10 páginas + melhorias de DataViz** | Remove páginas redundantes (com redirects `308`), substitui pizza por barra horizontal e desempilha 3 eixos Y em 2 painéis sincronizados | [ADR-002](docs/adr/002-consolidacao-dashboard-e-melhorias-dataviz.md) |
| **Migração da ingestão e Serving API para Go 1.26** | Eficiência: menor uso de recursos (memória e imagem), binário compilado estático, menor superfície de ataque (distroless sem shell, non-root, `readOnlyRootFilesystem`) e mais vazão por CPU, eliminando 100% do Python autoral e preservando `dbt-bigquery` e contratos `/api/v1/*`. Resultados em [Medições da migração para Go](#medições-da-migração-para-go) | [ADR-003](docs/adr/003-migracao-ingestao-e-api-para-go.md) |
| **Sistema visual editorial e substituição do Material 3** | Paleta própria claro/escuro de alto contraste, tipografia Archivo variável servida localmente, ECharts modular com code splitting por página e componentes sem framework | [ADR-004](docs/adr/004-sistema-visual-editorial-e-troca-m3.md) |
| **Simplificação de 10 para 5 páginas de dados** | Organiza a navegação por pergunta do visitante (menu de 6 itens sem submenu, máximo de 3 gráficos por tela/aba), unifica Temperatura/Chuva/Macrorregiões em `/mapa` e Horário/Relatórios em `/cidades/{slug}` com redirects `308` diretos | [ADR-005](docs/adr/005-simplificacao-para-5-paginas-de-dados.md) |
| **Âncora no dia fechado + 2 Service Accounts separadas** | O dia em andamento fica fora de recordes e alertas (`date < DATE(_extracted_at, 'America/Sao_Paulo')`); pipeline (`Data Editor`) e dashboard (`Data Viewer`) operam com privilégio mínimo | [Steering](docs/steering/weather-analytics.md) |

### Medições da migração para Go

API em Python/FastAPI → API em Go, medidas em 12/12/2026. Nenhuma consulta ao BigQuery foi medida:

- **Imagem da API:** 242,4 MB → 31,8 MB descomprimida; 81,7 MB → 11,0 MB no registry (imagens publicadas no GHCR).
- **Memória ociosa:** 60 MiB → 8,6 MiB (local, 30 s após subir, 1 CPU).
- **Pico de memória:** 76 MiB → 21 MiB sob carga local só em páginas HTML e no JS (20 conexões, 1 CPU, sem BigQuery).
- **Tempo até responder `/health`:** 0,50 s → 0,16 s (local).
- **Em produção (só a versão Go):** o pod da API ficou em 10 MiB durante 10 minutos, sem carga gerada (medido em `de0a7c2`; produção em `3014656` difere apenas em caminho de módulo Go, links e comentários).

---

## Páginas públicas

Menu principal com 6 itens (sem submenu): **Início**, **Mapa**, **Municípios**, **Comparar**, **Alertas** e **Como foi feito**. **Metodologia** fica no rodapé e em links "Como calculamos". Rotas antigas respondem `308` diretamente para o destino equivalente.

- **Início (`/`):** manchete semanal comparada aos anos anteriores (`/api/v1/home/resumo`), busca de município com extremos da semana, mapa com 4 abas (Pico de calor como padrão), 3 colunas de indicadores combinando período e "Pico da semana", série de 30 dias com faixa histórica, comparação por macrorregião, faixa do processo (Spec 029) e situação dos dados no rodapé.
- **Mapa (`/mapa`):** responde "onde fez mais calor, frio ou choveu mais?" com 4 indicadores (**Calor**, **Frio**, **Chuva** e **Dias sem chuva**), alternância **Pico** (padrão, com data) vs. **Período**, filtro de 7/30/90 dias e macrorregião, lista dos 10 primeiros, tabela das 8 macrorregiões, **Recordes desde a primeira data disponível** e tabela completa dos 295 municípios com CSV.
- **Municípios (`/cidades` e `/cidades/{slug}`):** índice com busca, mapa clicável e lista A–Z; página individual com 4 abas na URL (`?aba=resumo|mes|dia|hora`): **Resumo** (semana vs. típico, Extremos em 30d/12m/desde o início, O mês até agora, Dias sem chuva e alertas extremos), **Mês a mês** (barras de 12 meses com típico e meses incompletos sem comparação + tabela mensal com extremos e CSV), **Dia a dia** (faixa térmica + chuva + tabela/CSV) e **Hora a hora** (temperatura e chuva em hora local + extremos com horário).
- **Comparar (`/comparativo`):** até 3 municípios, 1 indicador e 1 período, com gráfico único, tabela-resumo (média, maior e menor com data) e tabela diária com CSV.
- **Alertas (`/alertas`):** mostra apenas **eventos extremos** por padrão (calor, chuva, vento, geada e UV), opção "Incluir desvios da média", contagem em linha por tipo, lista paginada e tabela de limiares.
- **Como foi feito (`/como-foi-feito`):** problema, papel humano e dos agentes, arquitetura em HTML/CSS, rastreabilidade da Spec 029 do requisito à tela, testes, ADRs e limites conhecidos.
- **Metodologia (`/metodologia`):** definição, fórmula, granularidade, fonte e limitação de cada métrica (incluindo pico vs. média, mês até agora, dias sem chuva e meses incompletos), dia fechado, modelo meteorológico, limiares de alerta e tabela de sazonalidade alimentada pela API.

---

## Estrutura do Repositório

```text
weather-analytics/
├── ingest/         # CLI de ingestão Open-Meteo → BigQuery em Go 1.26 (concorrente + retry + testes -race)
├── pipeline/       # Dockerfile multi-stage (Go ingest + dbt-bigquery), run_pipeline.sh e profiles dbt
├── dbt/            # Modelos (staging, intermediate, marts), macros, seeds e testes de qualidade
├── api/            # Serving API em Go 1.26 (Chi + Huma v2, html/template + embed.FS, BigQuery SDK, testes -race)
├── web/            # Frontend TypeScript + Vite + ECharts (build em api/internal/web/static)
├── deploy/         # Templates de crontab, manifests k8s e runbooks de manutenção
├── docs/           # ADRs (docs/adr/), arquitetura (docs/steering/) e histórico de specs
└── .github/        # Workflows CI/CD (testes Go -race, dbt parse, build/push no GHCR) e Dependabot
```

---

## Como Executar Localmente (Docker-first)

Não é necessário instalar Go no host — `docker-compose.dev.yml` provê `golang:1.26-bookworm` com cache de módulos persistente (`go_pkg_cache`).

### 1. Credenciais GCP
Configure duas Service Accounts distintas (privilégio mínimo):
- **Pipeline (`GOOGLE_APPLICATION_CREDENTIALS_PIPELINE`):** `BigQuery Data Editor` + `BigQuery Job User`
- **API (`GOOGLE_APPLICATION_CREDENTIALS_API`):** `BigQuery Data Viewer` + `BigQuery Job User`

Salve as chaves JSON em `secrets/` (montada como `/app/secrets` nos containers) e crie os arquivos de ambiente, ambos ignorados pelo Git:
```bash
mkdir -p secrets
cp api/.env.example api/.env          # usado pela API (passo 3)
cp .env.prod.example .env.prod        # usado pelo pipeline (passo 4)
```
Em cada arquivo, preencha o projeto GCP e ajuste o nome da chave. O passo 2 não depende dessa configuração.

### 2. Testes Automatizados (sem credenciais GCP)
```bash
# Testes da ingestão Go (-race)
docker compose -f docker-compose.dev.yml run --rm go-dev sh -c "cd ingest && go test -v -race ./..."

# Testes da Serving API Go (-race, incluindo paridade de labels contra web/src/labels.ts e mart_climate.yml)
docker compose -f docker-compose.dev.yml run --rm go-dev sh -c "cd api && go test -v -race ./..."

# Testes unitários do frontend TypeScript (Node 22+ nativo, sem dependência extra)
cd web && npm test
```

### 3. Build e Execução da Serving API
```bash
docker build -t weather-analytics-api:local -f Dockerfile .
docker run --rm --read-only -p 8000:8000 \
  --env-file api/.env \
  -v ./secrets:/app/secrets:ro \
  weather-analytics-api:local
```

### 4. Pipeline (Ingestão Go + dbt)
O build usa a mesma tag do `docker-compose.pipeline.yml`, para que o compose execute a imagem local em vez da publicada no GHCR. Esta execução grava no BigQuery do projeto configurado em `.env.prod`.
```bash
docker build -t ghcr.io/jeysel/weather-pipeline:latest -f pipeline/Dockerfile .
docker compose -f docker-compose.pipeline.yml run --rm weather-pipeline
```

---

## Licença

- **Código, modelos dbt e documentação:** licença **[MIT](LICENSE)**.
- **Dados climáticos:** fornecidos pela [Open-Meteo](https://open-meteo.com/) sob **[CC BY 4.0](https://open-meteo.com/en/licence)**.
- **Tipografia:** Archivo Variable (`@fontsource-variable/archivo`) sob **[SIL Open Font License 1.1](https://openfontlicense.org/)**.
