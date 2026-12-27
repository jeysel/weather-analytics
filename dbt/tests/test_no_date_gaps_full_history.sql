{{ config(severity = 'warn') }}

-- tests/test_no_date_gaps_full_history.sql (spec 046)
-- ─────────────────────────────────────────────────────────────────────────────
-- Verifica completude de toda a série histórica (desde var('start_date') até o
-- último dia fechado) para todos os 295 municípios, detectando lacunas no
-- início, meio e fim da série. Ignora apenas intervalos em `data_gap_exceptions`.
-- Mantido em `severity = 'warn'` até a conclusão da recarga histórica (spec 045),
-- para não interromper a carga diária agendada.
-- Custo estimado no BigQuery: ~15,5 MiB (lê apenas 2 colunas: location_id, date).
-- ─────────────────────────────────────────────────────────────────────────────

WITH bounds AS (
    SELECT
        DATE('{{ var("start_date", "2021-01-01") }}') AS min_date,
        MAX(date) AS max_date
    FROM {{ ref('mart_climate__daily_facts') }}
    WHERE date < CURRENT_DATE('America/Sao_Paulo')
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

exceptions AS (
    SELECT
        location_id,
        CAST(gap_start AS DATE) AS gap_start,
        CAST(gap_end AS DATE)   AS gap_end
    FROM {{ ref('data_gap_exceptions') }}
)

SELECT
    e.location_id,
    e.expected_date AS missing_date
FROM expected e
LEFT JOIN present p
    ON p.location_id = e.location_id
   AND p.date = e.expected_date
WHERE p.date IS NULL
  AND NOT EXISTS (
      SELECT 1
      FROM exceptions ex
      WHERE (ex.location_id = e.location_id OR ex.location_id = '*')
        AND e.expected_date BETWEEN ex.gap_start AND ex.gap_end
  )
ORDER BY e.location_id, e.expected_date
