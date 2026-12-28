# Testes de completude do histórico e consistência de marts

## Tipo
[x] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [x] com pendências

## Resumo
Ampliar a cobertura dos testes de qualidade do dbt para detectar qualquer dia faltante (início, meio ou fim da série) por município, permitir exceções documentadas em seed, validar a consistência de contagens entre `mart_climate__mesoregion_daily` e `mart_climate__daily_facts` (pendência da spec 028) e proteger a carga diária até a conclusão da recarga histórica (concluída em 2026-12-27).

## Contexto
- `dbt/tests/test_no_date_gaps_per_location.sql` usa `LAG(date)` nos últimos 30 dias, não detectando lacunas no início ou no fim da janela, nem lacunas anteriores a 30 dias.
- A carga agendada executa `dbt build` diariamente usando a imagem fixada pela tag do SHA curto no repositório de infra. Um teste histórico com `severity: error` derrubaria a carga diária antes que o dono execute a recarga seletiva (spec 045).
- A spec 028 deixou pendente um teste automatizado garantindo que as contagens por macrorregião batam com `mart_climate__daily_facts`.

## Requirements (EARS)

- **REQ-1:** WHEN `dbt test` executar `test_no_date_gaps_per_location`, THE system SHALL comparar todos os municípios de `seeds.locations` contra o calendário completo dos últimos 30 dias fechados (até o maior dia fechado da tabela), detectando faltas no início, meio ou fim da janela, ignorando apenas intervalos listados em `seeds.data_gap_exceptions`, com `severity: error`. *(Teste: `dbt parse` + revisão do SQL compilado)*
- **REQ-2:** WHEN `dbt test` executar `test_no_date_gaps_full_history`, THE system SHALL comparar todos os municípios de `seeds.locations` contra o calendário completo desde `var('start_date')` (`2021-01-01`) até o último dia fechado, ignorando apenas intervalos listados em `seeds.data_gap_exceptions`, com `severity: warn` (ver "Severidade de `test_no_date_gaps_full_history`"). *(Teste: `dbt parse` + revisão do SQL compilado)*
- **REQ-3:** WHEN uma lacuna histórica for comprovadamente irrecuperável na origem, THE system SHALL permitir registrá-la no seed `dbt/seeds/data_gap_exceptions.csv` com `location_id`, `gap_start`, `gap_end` e `reason` (motivo público), de forma que os testes de completude ignorem apenas os intervalos registrados ali. *(Teste: `dbt parse` + schema YAML do seed)*
- **REQ-4:** WHEN `dbt test` executar `test_mesoregion_daily_counts_match`, THE system SHALL verificar que `SUM(temp_avg_count)`, `SUM(temp_anomaly_count)` e `SUM(precipitation_count)` em `mart_climate__mesoregion_daily` são idênticos às contagens não nulas correspondentes em `mart_climate__daily_facts` por data e macrorregião, iniciando com `severity: warn` para não interromper a carga diária antes da validação em produção. *(Teste: `dbt parse` + revisão do SQL compilado)*
- **REQ-5:** THE system SHALL limitar o volume lido pelos testes de série completa projetando apenas as colunas mínimas necessárias (`location_id`, `date` no teste de completude; `date`, `mesoregion` e colunas numéricas na checagem de macrorregião), mantendo o custo estimado muito abaixo de 1 GiB por execução. *(Estimativa registrada abaixo)*

## Design

### Estimativa de bytes lidos no BigQuery
Considerando ~645.165 linhas em `mart_climate__daily_facts` (295 municípios × 2.187 dias) no formato colunar do BigQuery:
- `test_no_date_gaps_per_location` (30 dias, 1–2 partições mensais, 2 colunas `location_id` + `date`): **< 2 MiB**.
- `test_no_date_gaps_full_history` (série completa, apenas 2 colunas `location_id` + `date`): ~24 bytes/linha × 645.165 ≈ **15,5 MiB** (faturado no mínimo de 10 MiB por query ou ~16 MiB).
- `test_mesoregion_daily_counts_match` (5 colunas em `daily_facts` + `mesoregion_daily`): ~48 bytes/linha × 645.165 ≈ **31 MiB**.
- Total combinado dos três testes: **< 50 MiB** por carga diária (menos de 0,5% do teto de 10 GiB).

### Severidade de `test_no_date_gaps_full_history`
O critério original para passar de `warn` para `error` era:
1. Concluir os blocos da recarga histórica (spec 045).
2. Registrar no seed `dbt/seeds/data_gap_exceptions.csv` qualquer data irrecuperável (se houver).
3. Confirmar `dbt test --select test_no_date_gaps_full_history` retornando **0 linhas** (PASS) em produção.

**2026-12-27:** critério atendido e severidade elevada para `error`.

**2026-12-28 (decisão vigente):** a severidade voltou para `warn`. Uma falta antiga não deve impedir a atualização diária de alertas, macrorregiões e sazonalidade. As faltas recentes continuam bloqueando em `test_no_date_gaps_per_location` (30 dias, `error`). A versão com `error` nunca rodou na carga agendada.

### Critério para elevar `test_mesoregion_daily_counts_match` de `warn` para `error`
Alterar `severity = 'warn'` para `severity = 'error'` em `dbt/tests/test_mesoregion_daily_counts_match.sql` somente após:
1. Executar pelo menos **duas cargas diárias consecutivas** em produção com o teste retornando **0 linhas** (PASS).
2. Confirmar **0 linhas** também logo após a conclusão dos blocos da recarga histórica (spec 045), descartando qualquer divergência de nulidade ou agrupamento de `mesoregion`.

**Situação em 2026-12-27:** o item 2 foi atendido (0 linhas após a recarga). O item 1 depende de duas cargas agendadas; o teste continua em `warn`.

### Impacto de falha em `test_no_date_gaps_per_location`
Como `test_no_date_gaps_per_location` depende de `mart_climate__daily_facts` e tem `severity = 'error'`, uma falha durante `dbt build` interrompe a execução dos modelos downstream de `mart_climate__daily_facts` na ordem de DAG: **`mart_climate__alerts`**, **`mart_climate__mesoregion_daily`** e **`mart_climate__seasonal`** deixam de rodar. Por isso, a consulta equivalente deve retornar 0 linhas **antes do merge** (Passo 1.0 do roteiro).

## Critérios de aceite
- [x] `dbt parse` passa com os novos testes e o seed `data_gap_exceptions`
- [x] `test_no_date_gaps_full_history` com `severity: warn` e `test_mesoregion_daily_counts_match` com `severity: warn`
- [ ] **PENDENTE:** elevar `test_mesoregion_daily_counts_match` para `error` após duas cargas diárias consecutivas com 0 linhas
- [x] `test_no_date_gaps_per_location` configurado com `severity: error`
- [x] Estimativa de bytes documentada nesta spec e no `dbt/README.md`
