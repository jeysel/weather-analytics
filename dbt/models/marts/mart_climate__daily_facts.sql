{%- set bf_start = var('backfill_start', none) -%}
{%- set bf_end = var('backfill_end', none) -%}
{%- if (bf_start is not none and bf_end is none) or (bf_start is none and bf_end is not none) -%}
  {{ exceptions.raise_compiler_error("Informe backfill_start e backfill_end juntos em --vars.") }}
{%- endif -%}
{%- set is_backfill = bf_start is not none and bf_end is not none -%}
{%- set dest_predicate = "DBT_INTERNAL_DEST.date BETWEEN DATE('" ~ bf_start ~ "') AND DATE('" ~ bf_end ~ "')" if is_backfill else "DBT_INTERNAL_DEST.date >= date_sub(current_date(), interval 90 day)" -%}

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
      "granularity": "month"
    },
    cluster_by = ["location_id", "year_month"]
  )
}}

-- INCREMENTAL POR NECESSIDADE, NÃO SÓ POR CUSTO: weather_raw guarda só uma
-- janela recente (ver ingest/), então um full rebuild ('table') aqui
-- reconstruiria a tabela inteira a partir de uns poucos dias de raw,
-- destruindo o histórico acumulado. Nunca usar --full-refresh.
-- Em modo backfill (vars backfill_start e backfill_end), insere apenas linhas
-- ausentes no destino (sem sobrescrever dias já consolidados) e zera anomalias
-- para NULL quando houver menos de 30 dias na base da média móvel (spec 045).
with enriched as (
    select * from {{ ref('int_weather__daily_enriched') }} as src
    {% if is_incremental() %}
      {% if is_backfill %}
    where src.date between date('{{ bf_start }}') and date('{{ bf_end }}')
      and not exists (
          select 1
          from {{ this }} as dest
          where dest.date between date('{{ bf_start }}') and date('{{ bf_end }}')
            and dest.location_id = src.location_id
            and dest.date = src.date
      )
      {% else %}
    where date >= (
        select date_sub(max(date), interval 35 day) from {{ this }}
    )
      {% endif %}
    {% endif %}
),

final as (
    select
        -- Chave única da linha
        {{ dbt_utils.generate_surrogate_key(['location_id', 'date']) }} as surrogate_key,

        -- Dimensão tempo
        date,
        CAST(extract(year from date) AS {{ dbt.type_int() }})     as year,
        CAST(extract(month from date) AS {{ dbt.type_int() }})    as month,
        CAST(extract(day from date) AS {{ dbt.type_int() }})      as day,
        {% if target.type == 'bigquery' %}
        FORMAT_DATE('%Y-%m', date)
        {% else %}
        to_char(date, 'YYYY-MM')
        {% endif %}                                                as year_month,
        CAST({% if target.type == 'bigquery' %}EXTRACT(DAYOFWEEK FROM date) - 1{% else %}extract(dow from date){% endif %} AS {{ dbt.type_int() }}) as day_of_week,
        case
            when {% if target.type == 'bigquery' %}EXTRACT(DAYOFWEEK FROM date) - 1{% else %}extract(dow from date){% endif %} in (0, 6)
            then true else false
        end                                                        as is_weekend,
        CAST(extract(quarter from date) AS {{ dbt.type_int() }})  as quarter,

        -- Dimensão localização
        location_id,
        city_name,
        state_name,
        country,
        region,
        mesoregion,
        latitude,
        longitude,
        altitude_m,

        -- Métricas de temperatura
        temp_max_c,
        temp_min_c,
        temp_avg_c,
        round(temp_max_c - temp_min_c, 2)                         as temp_amplitude_c,

        -- Anomalia de temperatura
        {% if is_backfill %}
        case when temp_avg_30d_days >= 30 then round(temp_avg_c - temp_avg_30d_c, 2) else null end as temp_anomaly_c,
        case when temp_avg_30d_days >= 30 then temp_avg_30d_c else null end                        as temp_avg_30d_c,
        {% else %}
        round(temp_avg_c - temp_avg_30d_c, 2)                     as temp_anomaly_c,
        temp_avg_30d_c,
        {% endif %}

        -- Precipitação
        precipitation_mm,
        rain_mm,
        {% if is_backfill %}
        case when precip_avg_30d_days >= 30 then precip_avg_30d_mm else null end                        as precip_avg_30d_mm,
        case when precip_avg_30d_days >= 30 then round(precipitation_mm - precip_avg_30d_mm, 2) else null end as precip_anomaly_mm,
        {% else %}
        precip_avg_30d_mm,
        round(precipitation_mm - precip_avg_30d_mm, 2)            as precip_anomaly_mm,
        {% endif %}
        case
            when precipitation_mm = 0     then 'dry'
            when precipitation_mm < 5     then 'light'
            when precipitation_mm < 20    then 'moderate'
            when precipitation_mm < 50    then 'heavy'
            else 'extreme'
        end                                                        as precipitation_class,

        -- Vento e UV
        wind_speed_max_kmh,
        uv_index_max,
        case
            when uv_index_max is null then null
            when uv_index_max < 3     then 'low'
            when uv_index_max < 6     then 'moderate'
            when uv_index_max < 8     then 'high'
            when uv_index_max < 11    then 'very_high'
            else 'extreme'
        end                                                        as uv_risk_level,

        -- Horas de sol
        sunrise_at,
        sunset_at,
        daylight_hours,

        -- Metadados de pipeline
        _extracted_at,
        _loaded_at,
        current_timestamp                                          as _dbt_updated_at

    from enriched
)

select * from final
