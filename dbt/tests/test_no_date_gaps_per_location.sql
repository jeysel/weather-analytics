{{ config(severity = 'error') }}

-- tests/test_no_date_gaps_per_location.sql (spec 046)
-- ─────────────────────────────────────────────────────────────────────────────
-- Verifica se há qualquer dia faltando nos últimos 30 dias fechados para cada
-- um dos 295 municípios do seed `locations`, detectando lacunas no início,
-- meio ou fim da janela. Ignora apenas intervalos em `data_gap_exceptions`.
-- Custo estimado no BigQuery: < 2 MiB (1–2 partições mensais, 2 colunas).
-- ─────────────────────────────────────────────────────────────────────────────

WITH bounds AS (
    SELECT
        MAX(date) AS max_date,
        DATE_SUB(MAX(date), INTERVAL 29 DAY) AS min_date
    FROM {{ ref('mart_climate__daily_facts') }}
    WHERE date >= DATE_SUB(CURRENT_DATE(), INTERVAL 45 DAY)
      AND date < CURRENT_DATE('America/Sao_Paulo')
),

expected AS (
    SELECT
        l.location_id,
        d AS expected_date
    FROM {{ ref('locations') }} l
    CROSS JOIN bounds b
    CROSS JOIN UNNEST(GENERATE_DATE_ARRAY(b.min_date, b.max_date)) AS d
    WHERE b.max_date IS NOT NULL
),

present AS (
    SELECT DISTINCT
        location_id,
        date
    FROM {{ ref('mart_climate__daily_facts') }} f
    CROSS JOIN bounds b
    WHERE f.date BETWEEN b.min_date AND b.max_date
),

-- Expande cada exceção em (location_id, date): o BigQuery não aceita anti-join
-- correlacionado com OR/BETWEEN, só com igualdade.
exceptions AS (
    SELECT DISTINCT
        l.location_id,
        d AS exception_date
    FROM {{ ref('data_gap_exceptions') }} ex
    INNER JOIN {{ ref('locations') }} l
        ON ex.location_id = l.location_id OR ex.location_id = '*'
    CROSS JOIN UNNEST(GENERATE_DATE_ARRAY(CAST(ex.gap_start AS DATE), CAST(ex.gap_end AS DATE))) AS d
)

SELECT
    e.location_id,
    e.expected_date AS missing_date
FROM expected e
LEFT JOIN present p
    ON p.location_id = e.location_id
   AND p.date = e.expected_date
LEFT JOIN exceptions ex
    ON ex.location_id = e.location_id
   AND ex.exception_date = e.expected_date
WHERE p.date IS NULL
  AND ex.exception_date IS NULL
ORDER BY e.location_id, e.expected_date
