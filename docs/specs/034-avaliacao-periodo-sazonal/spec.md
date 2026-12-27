# Avaliação do período usado no resumo sazonal

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [x] com pendências

Decisão implementada em 2026-12-27 (**Opção B**: `dim_datas` a partir de `2021-01-01`, limite mínimo de 30 dias distintos por estação em `mart_climate__seasonal`, e período dinâmico já exibido em `/metodologia` pela API). Consulta comparativa e reconstrução dos marts executadas em 2026-12-27; resta confirmar V3.

## Pendências
- [x] Escolher entre as opções A, B e C (**Opção B** aprovada em 2026-12-27).
- [x] Confirmar que `/metodologia` exibe o período real retornado pela API (`web/src/pages/metodologia.ts` lê `first_date`, `last_date` e `days_count`, sem texto fixo).
- [x] Executar a consulta comparativa (com vs. sem 2021–2023) e registrar o resultado. Rodou em 2026-12-27, depois da recarga da spec 045, e não antes do `dbt build` como previsto; os dois recortes usam a mesma base.
- [ ] **PENDENTE:** V3, confirmar se alguma ferramenta externa lê `dim_datas`.

## Resumo
Decidir se as médias por estação da home devem incluir os dados de 2021 a 2023, hoje ignorados, e
se a tela deve informar o período. Esta spec é uma avaliação e termina numa decisão registrada.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.

- **[V]** `dim_datas` cobre de 2024-01-01 a 2030-12-31 (`dbt/models/marts/dim_datas.sql:17`).
- **[V]** `mart_climate__seasonal` usa `INNER JOIN` com ela, o que descarta datas anteriores
  (`dbt/models/marts/mart_climate__seasonal.sql`). `/temperatura/sazonal` só lê esse mart.
- **[V]** A [[002-daylight-hours-threshold]] registra dados de 2021 a 2025 no mart diário.
- **[V]** A home diz "Médias históricas por estação", sem o período
  (`api/internal/web/templates/home.html:41`).
- **[V]** Nenhum endpoint da API consulta `dim_datas` diretamente. O mart guarda `first_date`,
  `last_date` e `days_count`, que podem informar o período na home.
- **[V]** O período 2024–2030 está documentado no README, no steering e no `dim_datas.yml`. Não
  foi encontrado motivo registrado para excluir os anos anteriores.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN a avaliação começar, the system SHALL registrar a primeira data e os dias
  disponíveis por ano em `mart_climate__daily_facts`.
- REQ-2: The system SHALL comparar as cinco médias de cada estação com e sem 2021 a 2023.
- REQ-3: WHEN a comparação terminar, the system SHALL registrar nesta spec a opção escolhida.
- REQ-4: IF o período mudar, the system SHALL atualizar a documentação e informar o período na
  interface na mesma entrega (confirmado: `/metodologia` já consome `first_date`, `last_date` e
  `days_count` de `/api/v1/temperatura/sazonal`).
- REQ-6: WHEN `mart_climate__seasonal` agregar cada estação, THE system SHALL incluir apenas estações
  com pelo menos **30 dias distintos** (`HAVING COUNT(DISTINCT f.date) >= 30`), evitando que estações
  com amostra mínima distorçam as médias históricas.

### Não-funcionais
- REQ-5: The system SHALL não alterar tabelas de produção durante a avaliação.

## Design
### Decisões de arquitetura
| Opção | Vantagens | Desvantagens |
|---|---|---|
| A. Manter 2024 em diante e mostrar o período | Números não mudam; a tela fica clara | Usa menos histórico |
| B. `dim_datas` começar em 2021 e mostrar o período | Média com mais anos | Muda os números da home |
| C. Não mudar nada | Sem trabalho | "Históricas" continua sem dizer de quando |

**Decisão registrada (2026-12-27):** **Opção B** — estender `dim_datas` para iniciar em `2021-01-01`
(`var('start_date', '2021-01-01')`), exigir `HAVING COUNT(DISTINCT f.date) >= 30` em
`mart_climate__seasonal` e manter a exibição dinâmica do período em `/metodologia` (já implementada
sem texto fixo em `web/src/pages/metodologia.ts`).

### Consulta de leitura para comparação (com vs. sem 2021–2023)
Execute no BigQuery antes do `dbt build` (estimativa: ~40 MiB):
```sql
WITH base AS (
  SELECT
    f.date,
    CASE
      WHEN (EXTRACT(MONTH FROM f.date) = 12 AND EXTRACT(DAY FROM f.date) >= 21)
        OR EXTRACT(MONTH FROM f.date) IN (1, 2)
        OR (EXTRACT(MONTH FROM f.date) = 3 AND EXTRACT(DAY FROM f.date) <= 20) THEN 'Verão'
      WHEN (EXTRACT(MONTH FROM f.date) = 3 AND EXTRACT(DAY FROM f.date) >= 21)
        OR EXTRACT(MONTH FROM f.date) IN (4, 5)
        OR (EXTRACT(MONTH FROM f.date) = 6 AND EXTRACT(DAY FROM f.date) <= 20) THEN 'Outono'
      WHEN (EXTRACT(MONTH FROM f.date) = 6 AND EXTRACT(DAY FROM f.date) >= 21)
        OR EXTRACT(MONTH FROM f.date) IN (7, 8)
        OR (EXTRACT(MONTH FROM f.date) = 9 AND EXTRACT(DAY FROM f.date) <= 22) THEN 'Inverno'
      ELSE 'Primavera'
    END AS estacao,
    f.temp_max_c,
    f.temp_avg_c,
    f.temp_min_c,
    f.temp_amplitude_c,
    f.precipitation_mm
  FROM `<PROJETO>.marts.mart_climate__daily_facts` f
  WHERE f.date >= DATE('2021-01-01')
)
SELECT
  '2021+' AS recorte,
  estacao,
  ROUND(AVG(temp_max_c), 1)       AS temp_max_media,
  ROUND(AVG(temp_avg_c), 1)       AS temp_media,
  ROUND(AVG(temp_min_c), 1)       AS temp_min_media,
  ROUND(AVG(temp_amplitude_c), 1) AS amplitude_media,
  ROUND(AVG(precipitation_mm), 2) AS precip_media_dia,
  MIN(date) AS first_date,
  MAX(date) AS last_date,
  COUNT(DISTINCT date) AS days_count
FROM base
GROUP BY estacao
UNION ALL
SELECT
  '2024+' AS recorte,
  estacao,
  ROUND(AVG(temp_max_c), 1),
  ROUND(AVG(temp_avg_c), 1),
  ROUND(AVG(temp_min_c), 1),
  ROUND(AVG(temp_amplitude_c), 1),
  ROUND(AVG(precipitation_mm), 2),
  MIN(date),
  MAX(date),
  COUNT(DISTINCT date)
FROM base
WHERE date >= DATE('2024-01-01')
GROUP BY estacao
ORDER BY estacao, recorte;
```

### Resultado da comparação (2026-12-27, após a recarga da spec 045)
| Estação | Recorte | Máx. média (°C) | Média (°C) | Mín. média (°C) | Amplitude (°C) | Chuva (mm/dia) | Dias |
|---|---|---:|---:|---:|---:|---:|---:|
| Verão | 2021+ | 28,1 | 23,5 | 19,0 | 9,2 | 5,68 | 537 |
| Verão | 2024+ | 28,6 | 23,9 | 19,3 | 9,3 | 5,60 | 267 |
| Outono | 2021+ | 22,8 | 18,4 | 14,0 | 8,8 | 4,29 | 552 |
| Outono | 2024+ | 23,5 | 19,1 | 14,7 | 8,8 | 4,29 | 276 |
| Inverno | 2021+ | 21,1 | 16,3 | 11,5 | 9,5 | 4,39 | 564 |
| Inverno | 2024+ | 20,9 | 16,1 | 11,3 | 9,7 | 5,13 | 282 |
| Primavera | 2021+ | 25,1 | 20,6 | 16,1 | 9,0 | 6,52 | 534 |
| Primavera | 2024+ | 25,2 | 20,7 | 16,1 | 9,1 | 6,15 | 267 |

Cobertura por ano: 295 municípios em todos os dias de 2021 (365), 2022 (365), 2023 (365), 2024 (366), 2025 (365) e 2026 (361, até 27/12). O recorte 2021+ é o publicado em `mart_climate__seasonal`.

### Componentes afetados
- A e B: `api/internal/web/templates/home.html` e a forma de obter o período (API ou texto).
- B: `dbt/models/marts/dim_datas.sql`, `schema/dim_datas.yml`, `README.md` e
  `docs/steering/weather-analytics.md`.

### Impacto em contratos
- **API:** nenhum em C. Em A e B, campos opcionais de período, se vierem pela API.
- **Dados:** em B, os valores de `/temperatura/sazonal` mudam.
- **Consumidores externos:** ferramentas de BI que leiam `dim_datas` veriam mais linhas em B
  (ver V3).

## Critérios de aceite
- [x] Cobertura por ano registrada nesta spec.
- [x] Tabela das cinco médias por estação, com e sem 2021 a 2023.
- [x] Opção escolhida, com motivo e data.
- [x] Se A ou B: o período exibido confere com as datas usadas no cálculo.

## Casos de borda
- Ano incompleto no início do histórico → pesa mais numa estação; considerar só anos completos.
- Verão atravessa dois anos → a média é por estação, não por ano, e não é afetada.

## Riscos
- Mudar números públicos sem explicação gera dúvida; por isso o REQ-4.
- A consulta de avaliação varre a tabela diária; limitar com `MaxBytesBilled`.

## Dependências
- A avaliação não depende de outra spec.
- Se B for escolhida, a implementação é **bloqueada por** [[026-testes-dados-endpoints]].
- Relacionada: [[029-mart-sazonal]], que preserva o período atual até esta decisão.

## Decisões e pendências
A recomendação é do rascunho. Ao resolver um item, trocar "PENDENTE" pela
resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | O resumo deve incluir 2021 a 2023? | Sim, se V1 confirmar anos completos | Implementação | Sim, opção B (2026-12-27) |
| D2 | A home deve mostrar o período usado? | Sim, em qualquer caso | Implementação | Sim, em `/metodologia` (2026-12-27) |
| D3 | Qual o limite de bytes aprovado para a avaliação? | 1 GB | Início | Consulta executada com 44,4 MiB (2026-12-27) |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | O histórico de 2021 a 2023 ainda existe, e os anos estão completos? | Data mínima e contagem de dias por ano no mart diário | D1 | Resolvido (2026-12-27): anos completos, ver "Resultado da comparação" |
| V2 | Quanto mudam as médias? | Comparação do REQ-2 | D1 | Resolvido (2026-12-27): até 0,7 °C no outono e 0,74 mm/dia no inverno |
| V3 | Alguma ferramenta externa lê `dim_datas`? Um comentário do modelo cita o Looker Studio | Perguntar ao responsável ou consultar o histórico de jobs | Opção B | **PENDENTE** |

## Fora do escopo
- Desempenho do endpoint (spec 029).
- Recuperar ou importar histórico novo.

## Referências de código
- `dbt/models/marts/dim_datas.sql` — período e definição das estações.
- `dbt/models/marts/mart_climate__seasonal.sql` — junção que limita o período.
- `api/internal/handlers/temperatura.go` — leitura do mart.

## Ver também
- [[029-mart-sazonal]] — cálculo do resumo uma vez por carga.
