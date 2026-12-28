# Recarga seletiva do histórico (ingest + dbt)

## Tipo
[x] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [x] com pendências

## Resumo
Tornar a ingestão (`ingest/`) e os modelos incrementais (`dbt/`) seguros para preencher lacunas históricas específicas por período e por município, sem sobrescrever dias já consolidados e documentando explicitamente toda mudança que passa a valer na carga diária padrão.

## Contexto
Em conferência pela API pública em 2026-12-27 foram observadas lacunas no histórico de `mart_climate__daily_facts`:
- 620.496 linhas registradas contra 645.165 esperadas (295 municípios × 2.187 dias desde 2021-01-01).
- Municípios conferidos tinham 2.136 datas de 2.187, com lacunas em **2026-04-17 a 2026-04-20** (4 dias) e **2026-06-03 a 2026-07-19** (47 dias).
- Cinco municípios (**Tigrinhos, Tijucas, Timbé do Sul, Timbó e Timbó Grande**) não tinham registros em dezembro de 2021 a 2025 (início real a confirmar no BigQuery).

O fluxo atual apresenta quatro riscos se usado para recarga seletiva:
1. `BQStore.DeleteWindow` apaga o intervalo de datas para **todos** os municípios; recarregar 5 municípios apagaria os outros 290 da camada bruta.
2. `mart_climate__daily_facts` lê apenas `MAX(date) - 35d` e `mart_climate__hourly_facts` lê apenas `MAX(observed_at) - 4d`; datas antigas nunca chegariam aos marts.
3. Os `incremental_predicates` podam o destino em 90 dias (diário) e 30 dias (horário); qualquer linha antiga já existente seria duplicada pelo `MERGE`.
4. A média móvel de 30 dias em `int_weather__daily_enriched` depende dos 29 dias anteriores na camada bruta; sem eles, `temp_anomaly_c` e `precip_anomaly_mm` sairiam distorcidos.

### Fontes históricas da Open-Meteo (documentação oficial `open-meteo.com`)
- **Historical Forecast API:** `https://historical-forecast-api.open-meteo.com/v1/forecast`. Mesmo contrato `/forecast` e variáveis da Forecast API (`temperature_2m_max`, `temperature_2m_min`, `precipitation_sum`, `rain_sum`, `wind_speed_10m_max`, `sunrise`, `sunset`, `uv_index_max` e horárias incluindo `visibility`). Cobertura global a partir de ~2021–2022 conforme modelo.
- **Historical Weather / Archive API:** `https://archive-api.open-meteo.com/v1/archive`. Série desde `1940-01-01` (atraso ~5 dias). Sem o parâmetro `models`, a API escolhe o melhor modelo disponível; na aferição de 2026-12-27 a chuva de 2021 a 2025 foi idêntica à do ECMWF IFS, e não à do ERA5. Não disponibiliza `uv_index_max` nem `visibility` (permanecem `NULL`).
- **Limites gratuitos não comerciais:** até 10.000 chamadas/dia e 600 chamadas/minuto, sem chave de API.

## Requirements (EARS)

### Ingestão (`ingest/`)
- **REQ-1:** WHEN `-locations` for informado com uma lista separada por vírgulas de `location_id`, THE system SHALL validar todos os IDs contra `locations.csv` (rejeitando ID desconhecido ou lista vazia) e coletar apenas os municípios solicitados. *(Teste: `TestFilterLocations`)*
- **REQ-2:** WHEN `-locations` for informado, THE system SHALL filtrar o `DELETE` da camada bruta por `location_id IN UNNEST(@location_ids)` para nunca apagar dados de outros municípios. *(Teste: `TestDeleteWindowLocationsFilter`, `TestRunWithLocationsDoesNotDeleteOthers`)*
- **REQ-3:** WHEN `-start` ou `-end` for informado, THE system SHALL exigir ambos juntos, validar formato `YYYY-MM-DD`, exigir `start <= end` e recusar qualquer data futura (`> hoje` em `America/Sao_Paulo`). *(Teste: `TestValidateDateRange`)*
- **REQ-4:** WHEN `-dry-run` for informado, THE system SHALL exibir período, quantidade de municípios, blocos de dias, lotes e total estimado de chamadas HTTP, encerrando sem abrir conexão ou gravar no BigQuery. *(Teste: `TestRunDryRunDoesNotWrite`)*
- **REQ-5:** WHEN um período exceder o tamanho do bloco (`-chunk-days`, padrão 31 em backfill), THE system SHALL dividir a coleta em blocos contíguos de dias, respeitando pausas/rate limit e retry com `Retry-After`. *(Teste: `TestSplitDateChunks`)*
- **REQ-6:** WHEN `-skip-existing` for informado (ex.: para aquecimento dos 29 dias anteriores à lacuna), THE system SHALL não executar `DELETE` na camada bruta e inserir apenas linhas cuja chave `(location_id, date)` ou `(location_id, timestamp)` ainda não exista no destino (ou via `MERGE WHEN NOT MATCHED`). *(Teste: `TestRunSkipExistingDoesNotDelete`)*
- **REQ-7:** WHEN a origem histórica não disponibilizar uma variável (ex.: `uv_index_max` ou `visibility` na Archive API), THE system SHALL manter o campo `NULL`, nunca preenchendo com zero, e adaptar os parâmetros solicitados quando `OPEN_METEO_API_BASE` apontar para `/archive`. *(Teste: `TestArchiveEndpointOmitsUnsupportedVarsAndKeepsNull`)*
- **REQ-8:** WHEN nenhuma flag nova (`-locations`, `-start`, `-end`, `-dry-run`, `-skip-existing`, `-daily-only`, `-chunk-days`) for informada no `weather-ingest`, THE system SHALL preservar o comportamento da carga diária de ingestão (`-days 2`, todos os municípios, `DeleteWindow` sem filtro de `location_id`, diário e horário). *(Teste: `TestRunDailyDefaultBehaviorUnchanged`)*
- **REQ-13:** WHEN `-daily-only` for informado, THE system SHALL coletar e gravar apenas `open_meteo_daily` (sem consultar nem tocar em `open_meteo_hourly`); AND IF `-daily-only` não for informado para datas anteriores a 445 dias antes de hoje (margem sobre a expiração de 450 dias de `open_meteo_hourly`), THE system SHALL recusar a execução antes de chamar a API ou gravar no BigQuery. *(Testes: `TestRunDailyOnlySkipsHourlyTableAndRequestParam`, `TestRunRejectsHourlyOlderThanRetentionWithoutDailyOnly`)*

### dbt (`dbt/`)
- **REQ-9:** WHEN `backfill_start` e `backfill_end` não forem passados em `--vars`, THE system SHALL manter a mesma janela incremental e `incremental_predicates` atuais em `mart_climate__daily_facts` e `mart_climate__hourly_facts`, aplicando apenas as mudanças planejadas listadas na seção "Diferenças de comportamento na carga diária". *(Teste: comparação de SQL compilado anexada nesta spec + `dbt parse`)*
- **REQ-10:** WHEN `backfill_start` e `backfill_end` forem passados em `--vars`, THE system SHALL filtrar a leitura e o `incremental_predicates` do destino pelo mesmo intervalo `[backfill_start, backfill_end]`, inserindo **apenas linhas que não existem no destino** (`NOT EXISTS`) sem sobrescrever dias já consolidados. *(Teste: comparação de SQL compilado + `dbt parse`)*
- **REQ-11:** WHEN `mart_climate__daily_facts` rodar em modo backfill (`backfill_start`/`backfill_end`), IF a janela móvel de 30 dias tiver menos de 30 dias disponíveis na camada bruta para uma data, THE system SHALL gravar `NULL` em `temp_anomaly_c`, `temp_avg_30d_c`, `precip_anomaly_mm` e `precip_avg_30d_mm`. *(Teste: inspeção do SQL compilado + `dbt parse`)*
- **REQ-12:** WHEN `uv_index_max` for `NULL`, THE system SHALL classificar `uv_risk_level` como `NULL` (em vez de `'extreme'`). *(Teste: `dbt parse` + revisão do SQL compilado)*

## Design

### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| Inserir apenas ausentes via `NOT EXISTS` no backfill do dbt | `MERGE` sobrescrevendo linhas existentes | Garante que nenhum dado já consolidado seja alterado |
| `-skip-existing` no `ingest/` usando tabela temporária + `MERGE WHEN NOT MATCHED` no BigQuery | `DELETE` parcial ou `INSERT` duplicado | Permite carregar os 29 dias de aquecimento sem tocar em linhas já gravadas na camada bruta |
| Suporte transparente a `/forecast` e `/archive` via `OPEN_METEO_API_BASE` | Cliente separado só para Archive | Permite usar Historical Forecast (2022–2026) e Archive (demais períodos) com o mesmo binário |
| Não recalcular dias pós-lacuna nesta entrega | Reprocessar 29 dias após cada lacuna | Evita sobrescrever dias consolidados sem aprovação explícita; quantidade de linhas afetadas é medida no roteiro e registrada como decisão pendente |

### Diferenças de comportamento na carga diária (sem opções novas)
A imagem publicada após o merge desta entrega **não** tem comportamento idêntico ao da imagem anterior mesmo quando executada sem flags novas ou sem `backfill_*`. Toda diferença intencional está listada abaixo:

| Mudança | Onde ocorre | Efeito nos marts | Efeito no site público |
|---|---|---|---|
| `uv_risk_level` retorna `NULL` quando `uv_index_max IS NULL` (antes caía em `ELSE 'extreme'`) | `mart_climate__daily_facts` | Evita falsas classificações `'extreme'` em dias com UV ausente; linhas com UV preenchido não mudam | Exibe `—` quando ausente, em vez de classificar como extremo |
| Novas colunas `temp_avg_30d_days` e `precip_avg_30d_days` | `int_weather__daily_enriched` (view) | Nenhuma mudança no schema ou nos valores de `mart_climate__daily_facts` no modo diário (usadas só quando `backfill_*` está ativo) | Nenhum |
| `dim_datas` inicia em `2021-01-01` (antes `2024-01-01`, Spec 034) | `dim_datas` e `mart_climate__seasonal` | `mart_climate__seasonal` passa a agregar 2021–2026 em vez de 2024–2026 | A tabela de sazonalidade e o período exibido em `/metodologia` passam a refletir todo o histórico desde `2021-01-01` |
| `HAVING COUNT(DISTINCT f.date) >= 30` | `mart_climate__seasonal` | Exclui estações com menos de 30 dias distintos; sem efeito no histórico atual (~540 dias/estação) | Protege `/metodologia` contra médias distorcidas em bases parciais |
| `test_no_date_gaps_per_location` (`severity: error`) passa a comparar calendário completo × 295 municípios nos últimos 30 dias fechados | `dbt build` (após `mart_climate__daily_facts`) | Se houver falta na janela de 30 dias, falha o teste e **bloqueia** a execução dos marts downstream (`mart_climate__alerts`, `mart_climate__mesoregion_daily`, `mart_climate__seasonal`). Exige conferência de 0 linhas **antes do merge** | Evita publicação silenciosa de dias faltantes recentes |
| `test_no_date_gaps_full_history` (`severity: warn`, ver spec 046) e `test_mesoregion_daily_counts_match` (`severity: warn`) + seed `data_gap_exceptions` | `dbt build` | Executam com `warn` (~15,5 MiB + ~31 MiB), sem interromper a carga diária | Nenhum |

### Registro da fonte Open-Meteo escolhida por período
Aferição executada em 2026-12-27 (Passo 1.5 do roteiro), em 8 municípios de relevos distintos, contra os dados já consolidados no mart. Limites: |viés| ≤ 0,3 °C e MAE ≤ 0,5 °C na temperatura; |viés do acumulado| ≤ 10% na chuva.

| Período recarregado | Fonte usada | Resultado da aferição |
|---|---|---|
| 2021-01-01 a 2025-12-31 (cinco municípios) | Archive API | MAE da máxima entre 0,12 e 0,29 °C e da mínima entre 0,20 e 0,41 °C; chuva idêntica (MAE 0,00 mm). A Historical Forecast API foi reprovada na temperatura nesses anos |
| 2026-01-01 a 2026-04-06 (cinco municípios), 2026-04-17 a 2026-04-20 e 2026-06-03 a 2026-07-19 (295 municípios), mais 14 dias avulsos | Historical Forecast API | Viés/MAE da máxima 0,00/0,31 °C e da mínima −0,13/0,41 °C; chuva com MAE de 0,58 mm e +7,3% no acumulado |

Nenhum período foi pulado. Os dias de 2021 a 2025 vindos da Archive API ficam com `uv_index_max` nulo, como as demais linhas desses anos.

### Execução da recarga (2026-12-27)
| Medida em `mart_climate__daily_facts` | Antes | Depois |
|---|---:|---:|
| Linhas | 620.496 | 645.165 |
| Datas com dado | 2.136 | 2.187 |
| Linhas faltantes (295 municípios × 2.187 dias) | 24.669 | 0 |
| Cobertura em `/api/v1/ref/pipeline-health` | 96,2% | 100% |

- `mart_climate__hourly_facts` passou de 7.330.242 para 7.690.773 linhas.
- As linhas que já existiam foram comparadas com a cópia de segurança: nenhuma removida e nenhuma alterada, no diário e no horário.
- Sem chaves duplicadas e sem temperatura ou chuva nula nas linhas novas. As 145 linhas de janeiro de 2021 dos cinco municípios sem 30 dias anteriores ficaram com médias móveis e anomalias nulas (REQ-11).
- `dbt test` completo: 140 aprovados, 0 avisos, 0 erros.

### Correção de abril de 2026 e das médias móveis (2026-12-28)
Fonte: Historical Forecast API, 295 municípios, horas em `America/Sao_Paulo`. A nova coleta foi idêntica à que já estava na camada bruta, por isso as tabelas brutas não foram alteradas. As médias foram calculadas a partir do próprio `mart_climate__daily_facts`.

| Tabela | Linhas alteradas |
|---|---|
| `mart_climate__daily_facts` | 21.102 regravadas (21.086 com valor diferente): 2.655 de 08 a 16/04, 17.307 com média incompleta (45 em comum) e 1.185 inseridas na recarga entre 17/04 e 15/05 |
| `mart_climate__hourly_facts` | 140.715 linhas de 08 a 27/04 trocadas por 141.600 |
| `mart_climate__alerts` | 1.127 novas, 431 removidas e 2.843 alteradas (66.324 → 67.020) |
| `mart_climate__mesoregion_daily` | 630 |
| `mart_climate__seasonal` | 1 (chuva média do outono: 4,29 → 4,31 mm/dia) |

- Comparação linha a linha com a cópia feita antes: nada mudou fora das linhas previstas. Fora de 08 a 16/04, só mudaram as médias de 30 dias e as anomalias.
- As 21.102 linhas têm 30 dias completos na janela. Sem chaves duplicadas.
- Cópia de segurança: tabelas `fix20261228_*` em `backup_20261227`, com expiração em 2027-02-26.

### Recálculo das demais médias de 30 dias (2026-12-28)
Mesmo método, a partir do próprio `mart_climate__daily_facts`, sem coleta nova.

| Tabela | Linhas alteradas |
|---|---|
| `mart_climate__daily_facts` | 37.920 (só médias de 30 dias e anomalias) |
| `mart_climate__alerts` | 423 novas, 319 removidas e 4.660 alteradas (67.020 → 67.124) |
| `mart_climate__mesoregion_daily` | 1.035 (só a anomalia) |
| `mart_climate__seasonal` | 0 |

- Conferência após a gravação: 0 médias divergentes nas 636.905 linhas desde 2021-01-30, todas com 30 dias na janela.
- Cópia de segurança: tabelas `fix20261228b_*` em `backup_20261227`. Restaurar as cópias `fix20261228_*` desfaz também este recálculo.

### Comparação de SQL compilado (sem vs. com `backfill_*`)
Validado offline com `dbt parse` (`dbt-core 1.12.8`, `dbt-bigquery 1.9.1`, `--network none`, `GCP_PROJECT_ID=<PROJETO>`):

#### `mart_climate__daily_facts`
- **Sem `backfill_*` (carga diária padrão — idêntico ao comportamento anterior):**
  - `incremental_predicates`: `["DBT_INTERNAL_DEST.date >= date_sub(current_date(), interval 90 day)"]`
  - Filtro incremental:
    ```sql
    with enriched as (
        select * from `<PROJETO>.intermediate.int_weather__daily_enriched` as src
        where date >= (
            select date_sub(max(date), interval 35 day) from `<PROJETO>.marts.mart_climate__daily_facts`
        )
    )
    ```
  - Anomalias: `round(temp_avg_c - temp_avg_30d_c, 2)` e `round(precipitation_mm - precip_avg_30d_mm, 2)`.
- **Com `--vars '{"backfill_start": "2026-04-17", "backfill_end": "2026-04-20"}'`:**
  - `incremental_predicates`: `["DBT_INTERNAL_DEST.date BETWEEN DATE('2026-04-17') AND DATE('2026-04-20')"]`
  - Filtro incremental (insere somente linhas ausentes, sem sobrescrever dias consolidados):
    ```sql
    with enriched as (
        select * from `<PROJETO>.intermediate.int_weather__daily_enriched` as src
        where src.date between date('2026-04-17') and date('2026-04-20')
          and not exists (
              select 1
              from `<PROJETO>.marts.mart_climate__daily_facts` as dest
              where dest.date between date('2026-04-17') and date('2026-04-20')
                and dest.location_id = src.location_id
                and dest.date = src.date
          )
    )
    ```
  - Anomalias: `case when temp_avg_30d_days >= 30 then round(temp_avg_c - temp_avg_30d_c, 2) else null end` (e equivalente para `precip_anomaly_mm`, `temp_avg_30d_c` e `precip_avg_30d_mm`).

#### `mart_climate__hourly_facts`
- **Sem `backfill_*`:** `incremental_predicates` em `30 day` e `where observed_at >= (select date_sub(max(observed_at), interval 4 day) from <PROJETO>.marts.mart_climate__hourly_facts)`.
- **Com `backfill_*`:** `incremental_predicates` em `BETWEEN DATE('2026-04-17') AND DATE('2026-04-20')` e `where DATE(src.observed_at) between date('2026-04-17') and date('2026-04-20') and not exists (... dest.location_id = src.location_id and dest.observed_at = src.observed_at)`.
- **Apenas `backfill_start` sem `backfill_end`:** falha de compilação (`exit 2`, `"Informe backfill_start e backfill_end juntos em --vars."`).

## Critérios de aceite
- [x] `go test -v -race ./...` em `ingest/` passa com testes de REQ-1 a REQ-8
- [x] `dbt parse` passa sem erros
- [x] Comparação de SQL compilado (sem vs. com `backfill_*`) anexada sem ID de projeto
- [x] Roteiro operacional (`docs/runbooks/recarga-historico-2021-2026.md`) com backup, piloto, estimativa de bytes (< 10 GiB/passo), conferência antes/depois e rollback

## Decisões e pendências
- **Concluído em 2026-12-28:** médias de 30 dias incompletas após as lacunas (17.307 linhas, de 2026-04-07 a 2026-08-18) recalculadas. Resultado em "Correção de abril de 2026 e das médias móveis".
- **Concluído em 2026-12-28:** outras 37.920 linhas com média de 30 dias divergente (2026-05-18 a 2026-11-25) recalculadas. Causas: 8.438 linhas até 2026-07-01 usaram a camada bruta recarregada, um pouco diferente dos dias consolidados; 29.482 linhas a partir de 2026-08-18 perderam parte da janela porque a camada bruta expirava em 60 dias e a carga regrava os últimos 35 dias.
- **Concluído em 2026-12-28:** 885 linhas de 2026-10-25 a 2026-10-27 (295 municípios por dia) inseridas em `weather_raw.open_meteo_daily`, copiadas de `mart_climate__daily_facts` com a data de coleta original. Sem elas, a carga de 2026-12-29 regravaria 2026-11-23 a 2026-11-25 com janelas de 27 a 29 dias. O restante da tabela ficou igual à cópia (`fix20261228c_open_meteo_daily`, em `backup_20261227`), sem duplicatas. Nos dias que a carga regrava (2026-11-23 a 2026-12-28, 10.620 linhas), `int_weather__daily_enriched` e `mart_climate__daily_facts` têm as mesmas médias de 30 dias: 0 divergências.
- **Concluído em 2026-12-27:** diagnóstico, cópia de segurança, piloto e recarga em blocos no BigQuery. Resultado na seção "Execução da recarga".
- **Concluído em 2026-12-28:** horas em UTC de abril de 2026, 885 horas ausentes de 2026-04-21 e diário de 2026-04-08 a 2026-04-16 corrigidos.
- **PENDENTE:** `xaxim` e `turvo` não têm dado horário de 2024-01 a 2026-03. Lacuna anterior à recarga, que só cobriu o horário das lacunas de 2026.
