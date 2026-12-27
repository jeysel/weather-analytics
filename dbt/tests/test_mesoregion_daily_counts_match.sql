{{ config(severity = 'warn') }}

-- tests/test_mesoregion_daily_counts_match.sql (specs 028, 046)
-- ─────────────────────────────────────────────────────────────────────────────
-- Verifica a igualdade entre as contagens de valores não nulos em
-- `mart_climate__mesoregion_daily` e em `mart_climate__daily_facts` por
-- (date, mesoregion). Resolve a pendência da spec 028.
-- Inicia em `severity = 'warn'` para não interromper a carga diária antes da
-- validação em produção; elevar para `error` conforme critério da spec 046.
-- Custo estimado no BigQuery: ~31 MiB (projeção mínima de colunas).
-- ─────────────────────────────────────────────────────────────────────────────

WITH daily_counts AS (
    SELECT
        date,
        COALESCE(mesoregion, '__NULL__') AS mesoregion_key,
        COUNT(temp_avg_c)                AS temp_avg_count,
        COUNT(temp_anomaly_c)            AS temp_anomaly_count,
        COUNT(precipitation_mm)          AS precipitation_count
    FROM {{ ref('mart_climate__daily_facts') }}
    GROUP BY date, COALESCE(mesoregion, '__NULL__')
),

meso_counts AS (
    SELECT
        date,
        COALESCE(mesoregion, '__NULL__') AS mesoregion_key,
        temp_avg_count,
        temp_anomaly_count,
        precipitation_count
    FROM {{ ref('mart_climate__mesoregion_daily') }}
)

SELECT
    COALESCE(d.date, m.date)                     AS date,
    COALESCE(d.mesoregion_key, m.mesoregion_key) AS mesoregion,
    d.temp_avg_count                             AS daily_temp_avg_count,
    m.temp_avg_count                             AS meso_temp_avg_count,
    d.temp_anomaly_count                         AS daily_temp_anomaly_count,
    m.temp_anomaly_count                         AS meso_temp_anomaly_count,
    d.precipitation_count                        AS daily_precipitation_count,
    m.precipitation_count                        AS meso_precipitation_count
FROM daily_counts d
FULL OUTER JOIN meso_counts m
    ON d.date = m.date
   AND d.mesoregion_key = m.mesoregion_key
WHERE d.date IS NULL
   OR m.date IS NULL
   OR d.temp_avg_count != m.temp_avg_count
   OR d.temp_anomaly_count != m.temp_anomaly_count
   OR d.precipitation_count != m.precipitation_count
ORDER BY date, mesoregion
