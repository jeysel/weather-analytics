# Métricas: chuva por município, dia de chuva, cobertura mensal, sazonalidade, rótulos e paginação de alertas

## Tipo
[ ] Nova feature  [x] Melhoria  [x] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [ ] com pendências

## Resumo
Corrigir e enriquecer as métricas de precipitação, cobertura histórica/mensal, sazonalidade, paginação/ordenação de alertas e paridade de rótulos com os modelos dbt.

## Requirements (EARS)

### Funcionais
- **REQ-1 (Chuva média por município na macrorregião):** WHEN `/api/v1/relatorio-macrorregiao/dados` responder, the system SHALL incluir `precip_acumulada_media` (média do acumulado por município na janela) em cada linha e em `total_geral`, mantendo `precip_acumulada` por compatibilidade. *(Teste: `api/internal/handlers/handlers_test.go::TestRelatorioMacrorregiaoPrecipMediaPorMunicipio`)*
- **REQ-2 (Constante única de dia de chuva):** WHEN qualquer endpoint ou agregação em Go (`cidades.go`, `precipitacao.go`, `relatorio_chuva_acumulada.go`, `relatorio_mensal.go`) contabilizar dias de chuva, the system SHALL usar uma única constante `rainDayThresholdMM = 1.0` (`precipitation_mm >= 1`). *(Teste: `api/internal/handlers/handlers_test.go::TestRainDayThresholdConsistent`)*
- **REQ-3 (Cobertura mensal):** WHEN `/api/v1/relatorio-mensal/dados` responder, the system SHALL incluir `dias_com_dado` e `dias_no_periodo` em cada item de `meses`, considerando para o mês corrente apenas os dias até o dia fechado. *(Teste: `api/internal/handlers/handlers_test.go::TestRelatorioMensalCobertura`)*
- **REQ-4 (Cobertura do histórico):** WHEN `/api/v1/ref/pipeline-health` responder, the system SHALL incluir `expected_daily_rows`, `coverage_pct` e `missing_days` (número de dias sem nenhum município entre a primeira data e o dia fechado). *(Teste: `api/internal/handlers/handlers_test.go::TestPipelineHealthCoverage`)*
- **REQ-5 (Paginação e gravidade real em alertas):** WHEN `/api/v1/alertas/recentes` responder, the system SHALL aceitar `limit` (padrão 20, máximo 100) e `offset` (padrão 0), retornar `total`, e ordenar por `date DESC` e gravidade real (`critical` > `high` > `medium` > `low`). *(Teste: `api/internal/handlers/handlers_test.go::TestAlertasRecentesPaginationAndSeverityOrder`)*
- **REQ-6 (Rótulos completos e verificados contra dbt):** THE dicionários `api/internal/labels/labels.go` e `web/src/labels.ts` SHALL traduzir todos os `accepted_values` de `alert_type`, `severity` e `precipitation_class` definidos em `dbt/models/marts/schema/mart_climate.yml`, incluindo `extreme_heat` ("Calor extremo"), `frost` ("Geada"), `high_winds` ("Vento forte") e `extreme_uv` ("UV extremo"). *(Teste: `api/internal/labels/labels_test.go::TestAllMartClimateAcceptedValuesTranslated`)*
- **REQ-7 (Período na sazonalidade):** WHEN `/api/v1/temperatura/sazonal` responder, the system SHALL incluir `first_date`, `last_date` e `days_count` lidos de `mart_climate__seasonal`. *(Teste: `api/internal/handlers/handlers_test.go::TestSazonalReturnsPeriodMetadata`)*

### Não-funcionais
- **REQ-8 (Compatibilidade aditiva e versão da API):** The system SHALL realizar apenas acréscimos de campos ao contrato existente (exceto as correções desta entrega e da spec 039), atualizar o inventário OpenAPI e incrementar a versão da API para `1.1.0`. *(Teste: `api/internal/handlers/handlers_test.go::TestOpenAPIInventory`)*

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| `precip_acumulada_media` calculada via `SUM(precipitation_mm) / NULLIF(COUNT(DISTINCT city_name), 0)` | Subquery por município | Equivalente quando todas as cidades têm soma acumulada; simples e sem scan extra. |
| `dias_no_periodo` calculado em Go a partir de `year_month` e do dia fechado | SQL com calendário | Evita join extra e trata o mês corrente até o dia fechado de forma exata e testável. |
| `CASE severity WHEN 'critical' THEN 1 ...` no `ORDER BY` | Ordenação alfabética | Corrige a ordem real de gravidade. |

### Componentes afetados
- `api/internal/handlers/server.go` — constante `rainDayThresholdMM`.
- `api/internal/handlers/relatorio_macrorregiao.go`, `relatorio_mensal.go`, `relatorio_chuva_acumulada.go`, `precipitacao.go`, `cidades.go`, `ref.go`, `alertas.go`, `temperatura.go`.
- `api/internal/labels/labels.go`, `api/internal/labels/labels_test.go`, `web/src/labels.ts`.

## Casos de borda
- Mês bissexto (fevereiro com 29 dias) → `dias_no_periodo` devolve 29 (ou o dia fechado, se for o mês corrente).
- `offset >= total` em `/alertas/recentes` → `rows: []` e `total` preservado.
- Mart vazio em `/ref/pipeline-health` → `expected_daily_rows: 0`, `coverage_pct: 0`, `missing_days: 0`.

## Fora do escopo
- Alterar o período de `dim_datas` (pertence à spec 034).

## Referências de código
- `dbt/models/marts/schema/mart_climate.yml` — `accepted_values`.
- `dbt/models/marts/mart_climate__seasonal.sql` — `first_date`, `last_date`, `days_count`.
