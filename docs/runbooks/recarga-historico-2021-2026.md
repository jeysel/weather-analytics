# Roteiro operacional: recarga seletiva do histórico (2021–2026) e Spec 034

Este roteiro executa o preenchimento das lacunas históricas identificadas em `mart_climate__daily_facts` (spec 045), ativa os testes de completude (spec 046) e aplica a extensão de `dim_datas` a partir de `2021-01-01` (spec 034).

> **Regras de segurança**
> - Execute no servidor do pipeline usando a configuração e credenciais já existentes lá (não crie credencial nova).
> - **Nunca** use a tag `latest` durante a recarga: fixe a imagem pela tag do SHA curto publicado após o merge (`IMAGE=ghcr.io/jeysel/weather-pipeline:<SHA>`).
> - **Não execute durante o horário da carga diária agendada.**
> - **Nunca use `--full-refresh`** em `mart_climate__daily_facts` ou `mart_climate__hourly_facts`.
> - Substitua `<PROJETO>` pelo ID do projeto GCP apenas no seu terminal local/servidor (não salve em arquivos versionados).

---

## Estimativa de bytes no BigQuery por etapa

| Etapa | Descrição | Estimativa de leitura |
|---|---|---:|
| 1.1 | Diagnóstico de lacunas por data (`daily_facts`, 2 colunas) | ~16 MiB |
| 1.2 | Início real e cobertura dos 5 municípios (`daily_facts`, 2 colunas) | ~16 MiB |
| 1.3 | Contagem de linhas pós-lacuna com rolling 30d incompleta | ~25 MiB |
| 1.4 | Comparação sazonal 2021+ vs. 2024+ (Spec 034) | ~40 MiB |
| 3 | Backup via `CREATE TABLE ... CLONE` (8 tabelas) | 0 B (metadados) |
| 5A | Piloto abril/2026 (4 dias, 295 municípios — `daily_facts` + `hourly_facts`) | ~10 MiB |
| 5B | Junho–julho/2026 (47 dias, 295 municípios — `daily_facts` + `hourly_facts`) | ~35 MiB |
| 5C | 5 municípios (por bloco anual — `daily_facts`) | ~20 MiB/ano |
| 5D | Rebuild `dim_datas`, `alerts`, `mesoregion_daily`, `seasonal` | ~120 MiB |
| 5E | Testes `test_no_date_gaps_*` e `test_mesoregion_daily_counts_match` | ~50 MiB |
| **Total estimado** | **Todos os passos somados** | **< 450 MiB** *(teto: 10 GiB/passo)* |

---

## Passo 1 — Consultas de diagnóstico prévio (somente leitura)

### 1.1 Confirmar cobertura total e datas com menos de 295 municípios (~16 MiB)
```sql
SELECT
  date,
  COUNT(DISTINCT location_id) AS municipios
FROM `<PROJETO>.marts.mart_climate__daily_facts`
WHERE date >= DATE('2021-01-01')
  AND date < CURRENT_DATE('America/Sao_Paulo')
GROUP BY date
HAVING COUNT(DISTINCT location_id) < 295
ORDER BY date;
```

### 1.2 Apurar início real e cobertura dos 5 municípios (~16 MiB)
```sql
SELECT
  location_id,
  MIN(date) AS first_date,
  MAX(date) AS last_date,
  COUNT(DISTINCT date) AS days_present
FROM `<PROJETO>.marts.mart_climate__daily_facts`
WHERE location_id IN ('tigrinhos', 'tijucas', 'timbe_do_sul', 'timbo', 'timbo_grande')
GROUP BY location_id
ORDER BY location_id;
```

### 1.3 Medir linhas pós-lacuna com média móvel de 30 dias incompleta (~25 MiB)
> Apenas diagnóstico para decisão futura (não recalcular linhas já consolidadas nesta entrega).
```sql
WITH w AS (
  SELECT
    location_id,
    date,
    COUNT(temp_avg_c) OVER (
      PARTITION BY location_id
      ORDER BY UNIX_DATE(date)
      RANGE BETWEEN 29 PRECEDING AND CURRENT ROW
    ) AS window_days
  FROM `<PROJETO>.marts.mart_climate__daily_facts`
  WHERE date >= DATE('2021-01-30')
)
SELECT
  COUNT(*) AS linhas_com_janela_menor_que_30d,
  COUNT(DISTINCT location_id) AS municipios_afetados,
  MIN(date) AS primeira_data_afetada,
  MAX(date) AS ultima_data_afetada
FROM w
WHERE window_days < 30;
```

### 1.4 Comparação sazonal com e sem 2021–2023 (Spec 034, ~40 MiB)
Execute a consulta registrada em `docs/specs/034-avaliacao-periodo-sazonal/spec.md` e anote os valores antes de rebuildar `dim_datas` e `mart_climate__seasonal`.

---

## Passo 2 — Conferência ANTES pelos endpoints públicos (pausa de 2s)

> Faça **um pedido por vez**, com pausa de 2 segundos. Em caso de HTTP 403/429, pare imediatamente.

```bash
mkdir -p /tmp/wa-backfill-check
for ep in \
  "https://weather.jeysel.dev/api/v1/ref/pipeline-health" \
  "https://weather.jeysel.dev/api/v1/extremos/recordes" \
  "https://weather.jeysel.dev/api/v1/cidades/resumo?city=Florian%C3%B3polis" \
  "https://weather.jeysel.dev/api/v1/cidades/resumo?city=Timb%C3%B3" \
  "https://weather.jeysel.dev/api/v1/temperatura/sazonal"; do
  echo "=== BEFORE $ep ===" >> /tmp/wa-backfill-check/before.log
  curl -sf "$ep" >> /tmp/wa-backfill-check/before.log || { echo "Recusa em $ep — parando"; break; }
  echo "" >> /tmp/wa-backfill-check/before.log
  sleep 2
done
```

---

## Passo 3 — Cópia de segurança (BigQuery Table Clones)

Crie clones imutáveis antes de qualquer escrita (custo adicional inicial zero):

```sql
CREATE SCHEMA IF NOT EXISTS `<PROJETO>.backup_20261227` OPTIONS (location = 'southamerica-east1');

CREATE OR REPLACE TABLE `<PROJETO>.backup_20261227.open_meteo_daily`
  CLONE `<PROJETO>.weather_raw.open_meteo_daily`;
CREATE OR REPLACE TABLE `<PROJETO>.backup_20261227.open_meteo_hourly`
  CLONE `<PROJETO>.weather_raw.open_meteo_hourly`;
CREATE OR REPLACE TABLE `<PROJETO>.backup_20261227.mart_climate__daily_facts`
  CLONE `<PROJETO>.marts.mart_climate__daily_facts`;
CREATE OR REPLACE TABLE `<PROJETO>.backup_20261227.mart_climate__hourly_facts`
  CLONE `<PROJETO>.marts.mart_climate__hourly_facts`;
CREATE OR REPLACE TABLE `<PROJETO>.backup_20261227.mart_climate__alerts`
  CLONE `<PROJETO>.marts.mart_climate__alerts`;
CREATE OR REPLACE TABLE `<PROJETO>.backup_20261227.mart_climate__mesoregion_daily`
  CLONE `<PROJETO>.marts.mart_climate__mesoregion_daily`;
CREATE OR REPLACE TABLE `<PROJETO>.backup_20261227.mart_climate__seasonal`
  CLONE `<PROJETO>.marts.mart_climate__seasonal`;
CREATE OR REPLACE TABLE `<PROJETO>.backup_20261227.dim_datas`
  CLONE `<PROJETO>.marts.dim_datas`;
```

---

## Passo 4 — Simulação (`-dry-run`, sem gravar)

Defina a imagem fixada pelo SHA curto no terminal do servidor:

```bash
export PIPELINE_IMAGE="ghcr.io/jeysel/weather-pipeline:<SHA>"

run_pipe() {
  docker run --rm --env-file .env.prod -v "$PWD/secrets:/app/secrets:ro" "$PIPELINE_IMAGE" "$@"
}

# Piloto abril/2026 (4 dias, 295 municípios)
run_pipe /usr/local/bin/weather-ingest -start 2026-04-17 -end 2026-04-20 -dry-run

# Junho-julho/2026 (47 dias, 295 municípios, blocos de 31 dias)
run_pipe /usr/local/bin/weather-ingest -start 2026-06-03 -end 2026-07-19 -chunk-days 31 -dry-run

# 5 municípios (ajuste -start/-end conforme Passo 1.2)
run_pipe /usr/local/bin/weather-ingest \
  -start 2021-01-01 -end 2025-12-31 \
  -locations tigrinhos,tijucas,timbe_do_sul,timbo,timbo_grande \
  -chunk-days 90 -dry-run
```

Confirme nos logs o total estimado de chamadas HTTP (muito abaixo dos limites gratuitos da Open-Meteo: 600/min e 10.000/dia).

---

## Passo 5 — Execução em blocos

### 5A — Piloto: lacuna de 4 dias de abril/2026 (`2026-04-17` a `2026-04-20`)

1. Aquecimento da média móvel de 30 dias (29 dias anteriores na camada bruta **sem apagar existentes**):
   ```bash
   docker run --rm --env-file .env.prod -v "$PWD/secrets:/app/secrets:ro" \
     -e OPEN_METEO_API_BASE="https://historical-forecast-api.open-meteo.com/v1" \
     "$PIPELINE_IMAGE" \
     /usr/local/bin/weather-ingest -start 2026-03-19 -end 2026-04-16 -skip-existing -chunk-days 29
   ```
2. Ingestão dos 4 dias faltantes:
   ```bash
   docker run --rm --env-file .env.prod -v "$PWD/secrets:/app/secrets:ro" \
     -e OPEN_METEO_API_BASE="https://historical-forecast-api.open-meteo.com/v1" \
     "$PIPELINE_IMAGE" \
     /usr/local/bin/weather-ingest -start 2026-04-17 -end 2026-04-20 -skip-existing
   ```
3. Carga incremental seletiva nos marts (insere **apenas** linhas ausentes):
   ```bash
   run_pipe dbt run --project-dir /app/dbt --profiles-dir /app/pipeline --no-use-colors \
     --select mart_climate__daily_facts mart_climate__hourly_facts \
     --vars '{"backfill_start": "2026-04-17", "backfill_end": "2026-04-20"}'
   ```
4. **Validação do piloto antes de continuar:** confirme 295 municípios em cada dia de `2026-04-17` a `2026-04-20` e 0 duplicatas em `test_unique_daily_facts_pk`.

### 5B — Lacuna de junho–julho/2026 (`2026-06-03` a `2026-07-19`)

1. Aquecimento dos 29 dias anteriores (`2026-05-05` a `2026-06-02`) sem sobrescrever:
   ```bash
   docker run --rm --env-file .env.prod -v "$PWD/secrets:/app/secrets:ro" \
     -e OPEN_METEO_API_BASE="https://historical-forecast-api.open-meteo.com/v1" \
     "$PIPELINE_IMAGE" \
     /usr/local/bin/weather-ingest -start 2026-05-05 -end 2026-06-02 -skip-existing -chunk-days 29
   ```
2. Ingestão de `2026-06-03` a `2026-07-19` em blocos de 31 dias:
   ```bash
   docker run --rm --env-file .env.prod -v "$PWD/secrets:/app/secrets:ro" \
     -e OPEN_METEO_API_BASE="https://historical-forecast-api.open-meteo.com/v1" \
     "$PIPELINE_IMAGE" \
     /usr/local/bin/weather-ingest -start 2026-06-03 -end 2026-07-19 -skip-existing -chunk-days 31
   ```
3. Carga incremental seletiva nos marts:
   ```bash
   run_pipe dbt run --project-dir /app/dbt --profiles-dir /app/pipeline --no-use-colors \
     --select mart_climate__daily_facts mart_climate__hourly_facts \
     --vars '{"backfill_start": "2026-06-03", "backfill_end": "2026-07-19"}'
   ```

### 5C — Cinco municípios (`tigrinhos,tijucas,timbe_do_sul,timbo,timbo_grande`)

Use o intervalo real apurado no Passo 1.2. Para períodos anteriores à cobertura da Historical Forecast API (ex.: 2021), aponte `OPEN_METEO_API_BASE` para `https://archive-api.open-meteo.com/v1/archive` (`uv_index_max` e `visibility` ficam `NULL`, nunca zero).

```bash
# Exemplo por ano (repita para cada ano faltante conforme Passo 1.2)
for YEAR in 2021 2022 2023 2024 2025; do
  API_BASE="https://historical-forecast-api.open-meteo.com/v1"
  if [ "$YEAR" = "2021" ]; then
    API_BASE="https://archive-api.open-meteo.com/v1/archive"
  fi
  docker run --rm --env-file .env.prod -v "$PWD/secrets:/app/secrets:ro" \
    -e OPEN_METEO_API_BASE="$API_BASE" \
    "$PIPELINE_IMAGE" \
    /usr/local/bin/weather-ingest \
    -start "${YEAR}-01-01" -end "${YEAR}-12-31" \
    -locations tigrinhos,tijucas,timbe_do_sul,timbo,timbo_grande \
    -skip-existing -chunk-days 90

  run_pipe dbt run --project-dir /app/dbt --profiles-dir /app/pipeline --no-use-colors \
    --select mart_climate__daily_facts \
    --vars "{\"backfill_start\": \"${YEAR}-01-01\", \"backfill_end\": \"${YEAR}-12-31\"}"
done
```

> Nota: para os primeiros 29 dias de `2021-01-01` (sem base anterior em 2020), `temp_anomaly_c`, `temp_avg_30d_c`, `precip_anomaly_mm` e `precip_avg_30d_mm` serão gravados como `NULL`, conforme REQ-11 da spec 045.

### 5D — Marts derivados, Spec 034 e testes de completude

```bash
run_pipe dbt seed --project-dir /app/dbt --profiles-dir /app/pipeline --no-use-colors --select data_gap_exceptions
run_pipe dbt run  --project-dir /app/dbt --profiles-dir /app/pipeline --no-use-colors \
  --select dim_datas mart_climate__alerts mart_climate__mesoregion_daily mart_climate__seasonal
run_pipe dbt test --project-dir /app/dbt --profiles-dir /app/pipeline --no-use-colors \
  --select test_unique_daily_facts_pk test_no_date_gaps_per_location test_no_date_gaps_full_history test_mesoregion_daily_counts_match
```

- Se `test_no_date_gaps_full_history` retornar **0 linhas**, o teste pode ser promovido de `severity = 'warn'` para `severity = 'error'` em um commit futuro.
- Se alguma data continuar irrecuperável na origem, registre o período e o motivo público em `dbt/seeds/data_gap_exceptions.csv`.

---

## Passo 6 — Conferência DEPOIS (BigQuery + endpoints públicos)

1. Reexecute as consultas 1.1 e 1.2 no BigQuery e confirme cobertura esperada (295 municípios/dia).
2. Reexecute o checklist público com pausa de 2 segundos e compare com `/tmp/wa-backfill-check/before.log`:
   ```bash
   for ep in \
     "https://weather.jeysel.dev/api/v1/ref/pipeline-health" \
     "https://weather.jeysel.dev/api/v1/extremos/recordes" \
     "https://weather.jeysel.dev/api/v1/cidades/resumo?city=Florian%C3%B3polis" \
     "https://weather.jeysel.dev/api/v1/cidades/resumo?city=Timb%C3%B3" \
     "https://weather.jeysel.dev/api/v1/temperatura/sazonal"; do
     echo "=== AFTER $ep ===" >> /tmp/wa-backfill-check/after.log
     curl -sf "$ep" >> /tmp/wa-backfill-check/after.log || { echo "Recusa em $ep — parando"; break; }
     echo "" >> /tmp/wa-backfill-check/after.log
     sleep 2
   done
   ```
   Verifique especialmente: aumento de `coverage_pct` e redução de `missing_days` em `/pipeline-health`, histórico completo em Timbó (`/cidades/resumo`), `first_date: 2021-01-01` em `/temperatura/sazonal` e eventuais novos recordes desde 2021 em `/extremos/recordes`.

---

## Passo 7 — Volta ao estado anterior (Rollback)

Em caso de anomalia inesperada, restaure instantaneamente a partir dos clones criados no Passo 3:

```sql
CREATE OR REPLACE TABLE `<PROJETO>.weather_raw.open_meteo_daily`
  CLONE `<PROJETO>.backup_20261227.open_meteo_daily`;
CREATE OR REPLACE TABLE `<PROJETO>.weather_raw.open_meteo_hourly`
  CLONE `<PROJETO>.backup_20261227.open_meteo_hourly`;
CREATE OR REPLACE TABLE `<PROJETO>.marts.mart_climate__daily_facts`
  CLONE `<PROJETO>.backup_20261227.mart_climate__daily_facts`;
CREATE OR REPLACE TABLE `<PROJETO>.marts.mart_climate__hourly_facts`
  CLONE `<PROJETO>.backup_20261227.mart_climate__hourly_facts`;
CREATE OR REPLACE TABLE `<PROJETO>.marts.mart_climate__alerts`
  CLONE `<PROJETO>.backup_20261227.mart_climate__alerts`;
CREATE OR REPLACE TABLE `<PROJETO>.marts.mart_climate__mesoregion_daily`
  CLONE `<PROJETO>.backup_20261227.mart_climate__mesoregion_daily`;
CREATE OR REPLACE TABLE `<PROJETO>.marts.mart_climate__seasonal`
  CLONE `<PROJETO>.backup_20261227.mart_climate__seasonal`;
CREATE OR REPLACE TABLE `<PROJETO>.marts.dim_datas`
  CLONE `<PROJETO>.backup_20261227.dim_datas`;
```

Após 7 dias de operação estável sem necessidade de rollback, remova o dataset temporário `backup_20261227`.
