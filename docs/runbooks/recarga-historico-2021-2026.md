# Roteiro operacional: recarga seletiva do histórico (2021–2026) e Spec 034

Este roteiro executa o preenchimento das lacunas históricas identificadas em `mart_climate__daily_facts` (spec 045), ativa os testes de completude (spec 046) e aplica a extensão de `dim_datas` a partir de `2021-01-01` (spec 034).

> **Executado em 2026-12-27.** Resultado e fontes usadas na [spec 045](../specs/045-recarga-seletiva-historico/spec.md). O que diferiu do roteiro:
> - Os comandos rodaram como Jobs avulsos no cluster, clonados do CronJob do pipeline, e não com `docker run`.
> - A conta do pipeline não pode criar datasets: o dono do projeto precisa criar `backup_AAAAMMDD` antes do Passo 3.
> - `weather_raw.open_meteo_daily` tinha expiração de partição de 60 dias. Ela foi removida depois da cópia de segurança; sem isso, os dias antigos recarregados sumiriam da camada bruta.
> - As cópias em `backup_20261227` expiram sozinhas em 2027-02-25. Depois disso, as opções A e B do Passo 7 deixam de funcionar.

> **Correção de 2026-12-28.** O horário de 08 a 27/04, o diário de 08 a 16/04 e as médias de 30 dias incompletas foram corrigidos depois da recarga ([spec 045](../specs/045-recarga-seletiva-historico/spec.md)). As cópias anteriores à correção são as tabelas `fix20261228_*` em `backup_20261227`. Restaurar as cópias de 2026-12-27 pela Opção B desfaz também esta correção.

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
| 1.0 | Portão pré-merge: consulta equivalente a `test_no_date_gaps_per_location` (30d) | < 2 MiB |
| 1.1 | Diagnóstico de lacunas por data (`daily_facts`, 2 colunas) | ~16 MiB |
| 1.2 | Início real e cobertura dos 5 municípios (`daily_facts` + `hourly_facts`) | ~20 MiB |
| 1.3 | Contagem de linhas pós-lacuna com rolling 30d incompleta | ~25 MiB |
| 1.4 | Comparação sazonal 2021+ vs. 2024+ (Spec 034) | ~40 MiB |
| 1.5 | Aferição das fontes Open-Meteo em 8 municípios (2021–2026, somente leitura) | < 5 MiB |
| 3 | Backup via `CREATE TABLE ... CLONE` (8 tabelas) | 0 B (metadados) |
| 5A | Piloto abril/2026 (4 dias, 295 municípios — `daily_facts` + `hourly_facts`) | ~10 MiB |
| 5B | Junho–julho/2026 (47 dias, 295 municípios — `daily_facts` + `hourly_facts`) | ~35 MiB |
| 5C | 5 municípios (por bloco anual — `daily_facts`) | ~20 MiB/ano |
| 5D | Rebuild `dim_datas`, `alerts`, `mesoregion_daily`, `seasonal` | ~120 MiB |
| 5E | Testes `test_no_date_gaps_*` e `test_mesoregion_daily_counts_match` | ~50 MiB |
| **Total estimado** | **Todos os passos somados** | **< 450 MiB** *(teto: 10 GiB/passo)* |

---

## Passo 1 — Consultas de diagnóstico prévio (somente leitura)

### 1.0 Portão obrigatório ANTES do merge: equivalente a `test_no_date_gaps_per_location` (< 2 MiB)
> **REGRA DE BLOQUEIO:** Execute esta consulta **antes de fazer merge** de `feat/historico-e-completude` na `main`. Ela reproduz exatamente o teste `test_no_date_gaps_per_location` (`severity: error`). **Se retornar qualquer linha (> 0), NÃO faça o merge** até preencher ou corrigir os dias faltantes nos últimos 30 dias fechados.
>
> **Impacto no DAG se o teste falhar na carga diária:** como o teste depende de `mart_climate__daily_facts`, uma falha em `dbt build` **impede a execução de todos os modelos downstream de `mart_climate__daily_facts`**: deixam de rodar **`mart_climate__alerts`**, **`mart_climate__mesoregion_daily`** e **`mart_climate__seasonal`** (enquanto `staging`, `int_weather__daily_enriched`, `mart_climate__hourly_facts` e `dim_datas` não são bloqueados).

```sql
WITH bounds AS (
  SELECT
    MAX(date) AS max_date,
    DATE_SUB(MAX(date), INTERVAL 29 DAY) AS min_date
  FROM `<PROJETO>.marts.mart_climate__daily_facts`
  WHERE date >= DATE_SUB(CURRENT_DATE(), INTERVAL 45 DAY)
    AND date < CURRENT_DATE('America/Sao_Paulo')
),
expected AS (
  SELECT l.location_id, d AS expected_date
  FROM `<PROJETO>.seeds.locations` l
  CROSS JOIN bounds b
  CROSS JOIN UNNEST(GENERATE_DATE_ARRAY(b.min_date, b.max_date)) AS d
  WHERE b.max_date IS NOT NULL
),
present AS (
  SELECT DISTINCT location_id, date
  FROM `<PROJETO>.marts.mart_climate__daily_facts` f
  CROSS JOIN bounds b
  WHERE f.date BETWEEN b.min_date AND b.max_date
)
SELECT e.location_id, e.expected_date AS missing_date
FROM expected e
LEFT JOIN present p
  ON p.location_id = e.location_id AND p.date = e.expected_date
WHERE p.date IS NULL
ORDER BY e.location_id, e.expected_date;
```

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

### 1.2 Apurar início real e cobertura dos 5 municípios (`daily_facts` e `hourly_facts`, ~20 MiB)
```sql
-- Diário (5 municípios)
SELECT
  location_id,
  MIN(date) AS first_date,
  MAX(date) AS last_date,
  COUNT(DISTINCT date) AS days_present
FROM `<PROJETO>.marts.mart_climate__daily_facts`
WHERE location_id IN ('tigrinhos', 'tijucas', 'timbe_do_sul', 'timbo', 'timbo_grande')
GROUP BY location_id
ORDER BY location_id;

-- Horário: confirmar se os outros 290 municípios possuem dados anteriores a 450 dias
SELECT
  CASE WHEN location_id IN ('tigrinhos', 'tijucas', 'timbe_do_sul', 'timbo', 'timbo_grande')
       THEN '5_municipios' ELSE 'outros_290' END AS grupo,
  MIN(date) AS first_hourly_date,
  MAX(date) AS last_hourly_date,
  COUNTIF(date < DATE_SUB(CURRENT_DATE('America/Sao_Paulo'), INTERVAL 450 DAY)) AS linhas_anteriores_450d
FROM `<PROJETO>.marts.mart_climate__hourly_facts`
GROUP BY grupo;
```
> **Regra para o horário:** `weather_raw.open_meteo_hourly` expira partições em **450 dias**. Se os outros 290 municípios não tiverem dados horários anteriores a 450 dias — e em qualquer caso para datas anteriores a `hoje - 445 dias` — use obrigatoriamente `-daily-only` no `weather-ingest`. O próprio CLI recusa gravar horas além de 445 dias sem `-daily-only`, evitando gravar partições que expirariam antes do dbt.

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

### 1.5 Aferição baseada em evidência: Historical Forecast API vs. Archive API (< 5 MiB, somente leitura)
Antes de escolher a fonte de cada período da recarga, compare as duas APIs da Open-Meteo contra valores já consolidados no `mart_climate__daily_facts` em **8 municípios de relevos distintos** (litoral, vale, planalto e serra), com **10 dias seguidos em cada estação do ano**, de **2021 a 2026**, considerando **apenas datas que existem no mart**:

1. Extraia a amostra de referência do BigQuery (somente leitura, `< 5 MiB`):
   ```sql
   WITH janelas AS (
     SELECT ano, estacao, DATE(ano, mes, 10) AS inicio, DATE(ano, mes, 19) AS fim
     FROM UNNEST([2021, 2022, 2023, 2024, 2025, 2026]) AS ano
     CROSS JOIN UNNEST([
       STRUCT('verao' AS estacao, 1 AS mes),
       STRUCT('outono' AS estacao, 4 AS mes),
       STRUCT('inverno' AS estacao, 7 AS mes),
       STRUCT('primavera' AS estacao, 10 AS mes)
     ])
   )
   SELECT
     j.ano,
     j.estacao,
     f.location_id,
     f.latitude,
     f.longitude,
     f.date,
     f.temp_max_c,
     f.temp_min_c,
     f.precipitation_mm
   FROM `<PROJETO>.marts.mart_climate__daily_facts` f
   JOIN janelas j
     ON f.date BETWEEN j.inicio AND j.fim
   WHERE f.location_id IN (
     'florianopolis', 'joinville', 'blumenau', 'criciuma',
     'chapeco', 'lages', 'sao_joaquim', 'urupema'
   )
   ORDER BY f.date, f.location_id;
   ```
   > Só entram datas que efetivamente existem no mart (dias ausentes em abril ou julho de 2026 ficam automaticamente de fora do `JOIN`).

2. Consulte as duas APIs **por intervalo** (cada janela de 10 dias com os 8 municípios em uma única requisição em lote, fazendo **pausa de 2 segundos entre os pedidos**, somente leitura):
   - **Historical Forecast API:** `https://historical-forecast-api.open-meteo.com/v1/forecast?latitude=<8_lats>&longitude=<8_lons>&start_date=YYYY-MM-10&end_date=YYYY-MM-19&daily=temperature_2m_max,temperature_2m_min,precipitation_sum&timezone=America/Sao_Paulo`
   - **Archive API:** `https://archive-api.open-meteo.com/v1/archive?latitude=<8_lats>&longitude=<8_lons>&start_date=YYYY-MM-10&end_date=YYYY-MM-19&daily=temperature_2m_max,temperature_2m_min,precipitation_sum&timezone=America/Sao_Paulo`
   - Total de requisições: 24 janelas × 2 APIs = **48 chamadas** (com `sleep 2` entre cada pedido).

3. Calcule, **por variável (`temp_max_c`, `temp_min_c`, `precipitation_mm`), por fonte e por ano (2021 a 2026)**, apenas nas datas presentes no mart:
   - **Viés (diferença média com sinal):** `AVG(valor_api - valor_mart)` (mostra se a fonte tende sistematicamente para cima ou para baixo).
   - **MAE (erro médio absoluto):** `AVG(ABS(valor_api - valor_mart))`.
   - **Diferença máxima absoluta:** `MAX(ABS(valor_api - valor_mart))`.
   - **Para chuva (`precipitation_mm`), também o viés do acumulado em %:** `((SUM(chuva_api) - SUM(chuva_mart)) / NULLIF(SUM(chuva_mart), 0)) * 100`.

4. **Critérios de bloqueio (*stop-gate*) — não escolher a fonte "menos ruim" automaticamente:**
   - **Temperatura (`temp_max_c` e `temp_min_c`):** para prosseguir em um período, a fonte escolhida precisa ter **`|viés| ≤ 0,3 °C`** **e** **`MAE ≤ 0,5 °C`**.
   - **Chuva (`precipitation_mm`):** para prosseguir em um período, a fonte escolhida precisa ter **`|viés do acumulado| ≤ 10%`**.
   - **Se nenhuma fonte atender aos limites acima em algum ano/período, PARE e apresente os números completos ao responsável antes de continuar.** Nunca prossiga escolhendo sozinho a fonte "menos ruim".
   - Quando uma fonte passar em todos os critérios (em caso de empate, preferir Historical Forecast por incluir `uv_index_max`), registre a fonte efetivamente utilizada por período em `docs/specs/045-recarga-seletiva-historico/spec.md` e em `docs/steering/weather-analytics.md`.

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

# 5 municípios (ajuste -start/-end conforme Passo 1.2; -daily-only obrigatório para datas > 445 dias atrás)
run_pipe /usr/local/bin/weather-ingest \
  -start 2021-01-01 -end 2025-12-31 \
  -locations tigrinhos,tijucas,timbe_do_sul,timbo,timbo_grande \
  -daily-only -chunk-days 90 -dry-run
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

Use o intervalo real apurado no Passo 1.2 e a fonte escolhida por período no Passo 1.5. Para datas anteriores a 445 dias antes de hoje, use **obrigatoriamente `-daily-only`** (respeitando a expiração de 450 dias de `open_meteo_hourly`).

```bash
# Exemplo por ano (substitua API_BASE pela fonte vencedora do Passo 1.5 em cada período)
for YEAR in 2021 2022 2023 2024 2025; do
  API_BASE="<FONTE_ESCOLHIDA_NO_PASSO_1_5>"
  docker run --rm --env-file .env.prod -v "$PWD/secrets:/app/secrets:ro" \
    -e OPEN_METEO_API_BASE="$API_BASE" \
    "$PIPELINE_IMAGE" \
    /usr/local/bin/weather-ingest \
    -start "${YEAR}-01-01" -end "${YEAR}-12-31" \
    -locations tigrinhos,tijucas,timbe_do_sul,timbo,timbo_grande \
    -skip-existing -daily-only -chunk-days 90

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

- Se `test_no_date_gaps_full_history` retornar **0 linhas**, o teste pode ser promovido de `severity = 'warn'` para `severity = 'error'` (feito em 2026-12-27 e revertido para `warn` em 2026-12-28, ver spec 046).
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

O Passo 3 faz backup tanto das **duas tabelas brutas** (`weather_raw.open_meteo_daily`, `weather_raw.open_meteo_hourly`) quanto dos **seis marts** (`mart_climate__daily_facts`, `mart_climate__hourly_facts`, `mart_climate__alerts`, `mart_climate__mesoregion_daily`, `mart_climate__seasonal`, `dim_datas`).

### Opção A (recomendada) — Volta cirúrgica: remove APENAS o que a recarga inseriu
Preserva integralmente os dados consolidados anteriores e qualquer carga diária que tenha rodado depois do backup (restringindo a remoção às datas anteriores ao backup que não existiam nos clones):

```sql
-- 1. Remove da camada bruta apenas registros históricos inseridos pela recarga (que não existiam no backup)
DELETE FROM `<PROJETO>.weather_raw.open_meteo_daily` t
WHERE t.date <= (SELECT MAX(date) FROM `<PROJETO>.backup_20261227.open_meteo_daily`)
  AND NOT EXISTS (
    SELECT 1 FROM `<PROJETO>.backup_20261227.open_meteo_daily` b
    WHERE b.location_id = t.location_id AND b.date = t.date
  );

DELETE FROM `<PROJETO>.weather_raw.open_meteo_hourly` t
WHERE DATE(t.timestamp) <= (SELECT MAX(DATE(timestamp)) FROM `<PROJETO>.backup_20261227.open_meteo_hourly`)
  AND NOT EXISTS (
    SELECT 1 FROM `<PROJETO>.backup_20261227.open_meteo_hourly` b
    WHERE b.location_id = t.location_id AND b.timestamp = t.timestamp
  );

-- 2. Remove dos marts incrementais apenas linhas históricas inseridas pela recarga
DELETE FROM `<PROJETO>.marts.mart_climate__daily_facts` t
WHERE t.date <= (SELECT MAX(date) FROM `<PROJETO>.backup_20261227.mart_climate__daily_facts`)
  AND NOT EXISTS (
    SELECT 1 FROM `<PROJETO>.backup_20261227.mart_climate__daily_facts` b
    WHERE b.surrogate_key = t.surrogate_key
  );

DELETE FROM `<PROJETO>.marts.mart_climate__hourly_facts` t
WHERE t.date <= (SELECT MAX(date) FROM `<PROJETO>.backup_20261227.mart_climate__hourly_facts`)
  AND NOT EXISTS (
    SELECT 1 FROM `<PROJETO>.backup_20261227.mart_climate__hourly_facts` b
    WHERE b.surrogate_key = t.surrogate_key
  );

-- 3. Reconstrua os marts derivados (alerts, mesoregion_daily, seasonal) a partir de daily_facts
--    e, se desejar reverter também a Spec 034, restaure dim_datas a partir do clone:
--    CREATE OR REPLACE TABLE `<PROJETO>.marts.dim_datas` CLONE `<PROJETO>.backup_20261227.dim_datas`;
```

### Opção B — Restauração integral por clone (use só se nenhuma carga diária rodou após o Passo 3)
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
