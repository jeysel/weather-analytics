{%- set bf_start = var('backfill_start', none) -%}
{%- set bf_end = var('backfill_end', none) -%}
{%- if (bf_start is not none and bf_end is none) or (bf_start is none and bf_end is not none) -%}
  {{ exceptions.raise_compiler_error("Informe backfill_start e backfill_end juntos em --vars.") }}
{%- endif -%}
{%- set is_backfill = bf_start is not none and bf_end is not none -%}
{%- set dest_predicate = "DBT_INTERNAL_DEST.date BETWEEN DATE('" ~ bf_start ~ "') AND DATE('" ~ bf_end ~ "')" if is_backfill else "DBT_INTERNAL_DEST.date >= date_sub(current_date(), interval 30 day)" -%}

{{
  config(
    materialized = 'incremental',
    unique_key = 'surrogate_key',
    incremental_strategy = 'merge',
    incremental_predicates = [dest_predicate],
    on_schema_change = 'sync_all_columns',
    schema = 'marts',
    partition_by = {
      "field": "date",
      "data_type": "date",
      "granularity": "day"
    },
    cluster_by = ["location_id", "mesoregion"]
  )
}}

-- Sem dependência de rolling window (diferente de daily_facts) — cada linha
-- é independente, então incremental por delta é seguro sem recomputar
-- histórico. Nunca usar --full-refresh.
-- Em modo backfill (vars backfill_start e backfill_end), insere apenas linhas
-- ausentes no destino sem sobrescrever dias já consolidados (spec 045).
with hourly as (
    select * from {{ ref('stg_weather__hourly') }} as src
    {% if is_incremental() %}
      {% if is_backfill %}
    where {% if target.type == 'bigquery' %}DATE(src.observed_at){% else %}CAST(src.observed_at AS DATE){% endif %}
          between date('{{ bf_start }}') and date('{{ bf_end }}')
      and not exists (
          select 1
          from {{ this }} as dest
          where dest.date between date('{{ bf_start }}') and date('{{ bf_end }}')
            and dest.location_id = src.location_id
            and dest.observed_at = src.observed_at
      )
      {% else %}
    where observed_at >= (
        select date_sub(max(observed_at), interval 4 day) from {{ this }}
    )
      {% endif %}
    {% endif %}
),

locations as (
    select * from {{ ref('locations') }}
),

joined as (
    select
        -- Chave única da linha
        {{ dbt_utils.generate_surrogate_key(['h.location_id', 'h.observed_at']) }} as surrogate_key,

        -- Dimensão tempo
        h.observed_at,
        {% if target.type == 'bigquery' %}
        DATE(h.observed_at)
        {% else %}
        CAST(h.observed_at AS DATE)
        {% endif %}                                                          as date,
        CAST(EXTRACT(HOUR FROM h.observed_at) AS {{ dbt.type_int() }})      as hour,
        CAST(EXTRACT(YEAR FROM h.observed_at) AS {{ dbt.type_int() }})      as year,
        CAST(EXTRACT(MONTH FROM h.observed_at) AS {{ dbt.type_int() }})     as month,
        {% if target.type == 'bigquery' %}
        FORMAT_DATE('%Y-%m', DATE(h.observed_at))
        {% else %}
        TO_CHAR(DATE(h.observed_at), 'YYYY-MM')
        {% endif %}                                                          as year_month,

        -- Dimensão localização
        h.location_id,
        l.city_name,
        l.state_name,
        l.region,
        l.mesoregion,
        l.latitude,
        l.longitude,

        -- Temperatura
        h.temperature_c,

        -- Umidade
        h.relative_humidity_pct,

        -- Precipitação
        h.precipitation_mm,

        -- Vento
        h.wind_speed_kmh,
        h.wind_direction_deg,

        -- Atmosfera
        h.surface_pressure_hpa,
        h.cloud_cover_pct,
        h.visibility_m,

        -- Condição climática
        h.wmo_weather_code,
        {{ wmo_code_to_label('h.wmo_weather_code') }}                       as wmo_weather_label,

        -- Metadados de pipeline
        h._extracted_at,
        h._loaded_at,
        current_timestamp                                                    as _dbt_updated_at

    from hourly h
    left join locations l using (location_id)
)

select * from joined
