# Dia fechado, janela de N dias e hora local na API

## Tipo
[ ] Nova feature  [x] Melhoria  [x] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [x] em implementação  [ ] implementado  [ ] arquivado  [ ] com pendências

## Resumo
Garantir que todos os endpoints da API ancorem no último dia fechado (excluindo o dia em andamento), apliquem janelas de exatamente `N` dias e exponham horários sem dupla conversão de fuso.

## Contexto
A ingestão roda pela manhã e grava o dia corrente com valores previstos/parciais. Como a API usava `MAX(date)` sem limite superior, o dia em andamento entrava em recordes, alertas e relatórios. Além disso, `date >= DATE_SUB(@max_date, INTERVAL @days DAY)` retornava `N + 1` dias, e `observed_at` (armazenado como hora local de `America/Sao_Paulo` em coluna `TIMESTAMP`) sofria dupla subtração de 3 horas em `relatorio_horario.go` e deslocamento no navegador em `/horario/serie`.

## Requirements (EARS)

### Funcionais
- **REQ-1 (Dia fechado):** WHEN a API determinar a data-âncora da tabela diária (`mart_climate__daily_facts`), the system SHALL retornar o maior `date` tal que `date < DATE(_extracted_at, 'America/Sao_Paulo')`, mantendo cache em memória com TTL configurável e `MaxBytesBilled`. *(Teste: `api/internal/bq/client_test.go::TestMaxClosedDateQueryAndCache`)*
- **REQ-2 (Âncora única e limite superior):** WHEN qualquer endpoint analítico, de alertas, horário, comparativo ou de relatório consultar dados por janela, the system SHALL usar o dia fechado da tabela diária como âncora e aplicar o limite superior `date <= @max_date`. *(Teste: `api/internal/handlers/handlers_test.go::TestClosedDayAnchorAndUpperBound`)*
- **REQ-3 (Metadados e horário):** WHEN `/api/v1/ref/daily-meta` responder, the system SHALL devolver o dia fechado em `max_date`; WHEN endpoints horários consultarem a data-âncora de um município, the system SHALL usar o menor valor entre o dia fechado e a última data do município (`date <= @closed_date`). *(Teste: `api/internal/handlers/handlers_test.go::TestHourlyAnchorRespectsClosedDay`)*
- **REQ-4 (Limite em relatórios e datas disponíveis):** WHEN um relatório (`/relatorio-cidade/dados`, `/relatorio-mensal/dados`) ou `/comparativo/datas-disponiveis` receber um período que ultrapasse o dia fechado, the system SHALL limitar a data final ao dia fechado e devolver o período efetivamente usado (`fim_efetivo` e `periodo_limitado`) sem cortar em silêncio. *(Teste: `api/internal/handlers/handlers_test.go::TestReportsClampFimToClosedDay`)*
- **REQ-5 (Janela exata de N dias):** WHEN qualquer endpoint aplicar uma janela de `N` dias (exceto a janela de 30 dias anteriores em `dia-vs-historico`), the system SHALL usar um único predicado reutilizável `date > DATE_SUB(@max_date, INTERVAL @days DAY) AND date <= @max_date`. *(Teste: `api/internal/handlers/handlers_test.go::TestExactNDaysWindowClause`)*
- **REQ-6 (Hora local sem deslocamento):** WHEN `/api/v1/relatorio-horario/dados` formatar instantes de extremos, the system SHALL omitir o argumento `'America/Sao_Paulo'` em `FORMAT_TIMESTAMP`; WHEN `/api/v1/horario/serie` devolver `observed_at`, the system SHALL serializar como hora local sem fuso (`YYYY-MM-DDTHH:MM:SS`, sem sufixo `Z`). *(Teste: `api/internal/handlers/handlers_test.go::TestLocalTimeNoOffsetShift`)*

### Não-funcionais
- **REQ-7 (Sem alteração de dados gravados):** The system SHALL corrigir o fuso e o dia fechado apenas na camada de consulta/serialização da API, sem alterar tabelas do BigQuery, `dbt/` ou `ingest/`. *(Verificação: inspeção do diff sem alterações em `dbt/` ou `ingest/`)*

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| Âncora em `date < DATE(_extracted_at, 'America/Sao_Paulo')` | `date < CURRENT_DATE('America/Sao_Paulo')` | Mantém a regra ancorada no dado gravado, não no relógio do servidor. |
| Usar âncora da tabela diária para `mart_climate__alerts` | Consultar `MAX(date)` em `mart_climate__alerts` | `mart_climate__alerts` pode não possuir `_extracted_at` e deve refletir a mesma janela fechada. |
| Campos aditivos `fim_efetivo` e `periodo_limitado` nos relatórios | Retornar erro 422 ou truncar silenciosamente | Preserva compatibilidade com clientes existentes e permite à UI exibir o período real consultado. |
| Serializar `observed_at` como string `2006-01-02T15:04:05` | Manter `time.Time` com `Z` | Evita que `Date` do navegador desloque 3 horas no gráfico horário. |

### Componentes afetados
- `api/internal/bq/client.go` — `MaxDate` para `mart_climate__daily_facts` usa o filtro de dia fechado.
- `api/internal/handlers/server.go` — helper único `dateWindowClause(col, daysParam)` e `anchorDate`/`maxDateForHourly`.
- `api/internal/handlers/*.go` — adoção da âncora fechada, janela exata e limite superior em todos os handlers.
- `api/internal/handlers/horario.go` e `relatorio_horario.go` — correção de hora local.

## Casos de borda
- Tabela diária vazia → `anchorDate` retorna `nil`, endpoints devolvem respostas vazias válidas (`200`).
- Município com última data horária anterior ao dia fechado → `maxDateForHourly` retorna a data do município.
- Relatório com `inicio` posterior ao dia fechado → retorna `fim_efetivo` limitado ao dia fechado e resultado vazio com `periodo_limitado: true`.

## Fora do escopo
- Alterar o armazenamento de `observed_at` em `ingest/` ou `dbt/`.
- Alterar a janela de 30 dias anteriores em `/api/v1/comparativo/dia-vs-historico`.

## Referências de código
- `api/internal/bq/client.go` — `MaxDate`, `cachedMeta`.
- `api/internal/handlers/server.go` — `anchorDate`, `maxDateForHourly`.
- `api/internal/handlers/relatorio_horario.go` e `api/internal/handlers/horario.go`.

## Ver também
- [[040-metricas-cobertura-rotulos-alertas]]
- [[041-endpoint-home-resumo]]
