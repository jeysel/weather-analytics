# Cache das respostas da API e na borda

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [ ] com pendências

## Resumo
Fazer o visitante deixar de esperar o BigQuery: metadados renovados em segundo plano, cache também nos relatórios lentos e `Cache-Control` para a Cloudflare guardar as respostas de `/api/v1`.

## Contexto
Medido em produção em 31/12/2026:

- Cada consulta ao BigQuery leva cerca de 0,56 s (mediana), estável nos últimos dias. Não houve piora no dia.
- `/api/v1/home/resumo` levou até 3,5 s com o cache vazio e 2 ms com ele cheio.
- O cache em processo é por pod (2 réplicas) e sua chave depende de `MaxDate` e `LastExtractedAt`, que vencem em 300 s (`DefaultMetaTTLSeconds`). Com pouco tráfego, quase todo visitante espera ao menos essas duas consultas, feitas em sequência. Os dados mudam uma vez por dia, depois da carga das 09:05.
- `/api/v1/relatorio-macrorregiao/dados` tem mediana de 1,5 s e não usa cache: duas chamadas seguidas levaram 1,8 s e 2,2 s. `/api/v1/relatorio-extremos/dados` tem mediana de 1,2 s.
- As respostas de `/api/v1` não têm `Cache-Control` e saem da Cloudflare como `DYNAMIC`.

## Requirements (EARS)

### Funcionais
- **REQ-1:** WHILE a API estiver no ar, THE system SHALL renovar `MaxDate`, `MinDate` e `LastExtractedAt` da tabela diária em segundo plano, juntos e em uma só consulta, a cada 30 minutos, sem que um visitante espere por essa consulta.
- **REQ-2:** WHEN a API iniciar ou a renovação encontrar uma coleta nova, THE system SHALL calcular `/api/v1/home/resumo` em segundo plano e deixá-lo em cache.
- **REQ-3:** IF a renovação falhar, THE system SHALL manter o último valor conhecido por até 6 horas, registrar o erro no log e tentar de novo em 1 minuto.
- **REQ-4:** THE system SHALL guardar em cache `/api/v1/relatorio-macrorregiao/dados` e `/api/v1/relatorio-extremos/dados`, com a mesma geração (dia fechado e última coleta) e o agrupamento de chamadas simultâneas do `anchorCache`.
- **REQ-5:** WHEN uma rota `GET` de `/api/v1` responder 200, THE system SHALL enviar `Cache-Control: public, max-age=300, s-maxage=1800`.
- **REQ-6:** IF a resposta não for 200, ou a rota for `/health`, `/ready` ou `/api/v1/ref/pipeline-health`, THE system SHALL enviar `Cache-Control: no-store`.

### Não-funcionais
- THE system SHALL mostrar os dados novos WITHIN 65 minutos depois da carga (30 da renovação, 30 da borda e 5 do navegador).
- THE system SHALL limitar o cache novo a 64 entradas por rota, para caber no limite de 64 Mi do pod (pico medido: 46 Mi).
- THE system SHALL ficar abaixo de 2 GiB por dia de leitura faturada com a renovação (1 consulta, 48 vezes, 3 pods contando o staging, 10 a 15 MiB cada: de 1,4 a 2,1 GiB, a conferir em staging).

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| Renovar em segundo plano | Só subir `BIGQUERY_META_TTL_SECONDS` para 3600 | Com TTL maior, o primeiro visitante depois do vencimento ainda espera |
| `Cache-Control` em middleware de `/api/v1` | Cabeçalho em cada handler | Rota nova já nasce coberta |
| Borda obedece ao cabeçalho da origem | TTL fixo na Cloudflare | Erro nunca é guardado, e o prazo fica versionado aqui |
| HTML fora do cache de borda | Guardar também as páginas | Página antiga apontaria para arquivos com hash que a versão nova não tem |

### Componentes afetados
- `api/internal/bq/client.go` — renovação dos metadados.
- `api/internal/handlers/server.go`, `home.go` — rotina em segundo plano, encerrada junto com o servidor.
- `api/internal/handlers/relatorio_macrorregiao.go`, `relatorio_extremos.go`, `histcomp.go` — uso do cache e limite de entradas.
- `api/internal/handlers/refresh.go` (novo) — rotina em segundo plano.
- `api/internal/handlers/cachecontrol.go` (novo) — middleware de `Cache-Control` para `/api/v1`, `/health` e `/ready`.
- `docs/steering/weather-analytics.md` — seção "Cache em processo".

### Dependência externa
A Cloudflare só guarda JSON com uma Cache Rule na zona `jeysel.dev` (elegível, obedecendo ao cabeçalho da origem). Ela é criada pelo dono e não tem efeito antes do REQ-5.

## Casos de borda
- Parâmetros diferentes na URL → entradas separadas na borda (a query faz parte da chave).
- BigQuery fora do ar na inicialização → a API sobe do mesmo jeito (`/health` não depende dele) e a rotina tenta de novo.
- Recarga de histórico no mesmo dia → `LastExtractedAt` muda e descarta o cache em até 30 minutos.

## Tasks
- [x] T1 — Testes que falham hoje: metadado vencido não bloqueia o pedido; falha na renovação mantém o valor; relatório repetido não consulta de novo; `Cache-Control` em 200, 4xx e 5xx.
- [x] T2 — Implementar REQ-1 a REQ-6 com `go test -race ./...` verde.
- [x] T3 — Validar em staging, promover com autorização do dono e medir de fora: `/api/v1/home/resumo` com `cf-cache-status: HIT` na segunda chamada e `/ready` nunca em `HIT`.
- [x] T4 — Atualizar `docs/steering/weather-analytics.md`.

## Validação em staging (31/12/2026, imagem `76a7a05`)
- Na inicialização: uma consulta de metadados (`meta_refresh`, 874 ms) e a home aquecida em cerca de 3 s, sem pedido de visitante.
- `/api/v1/home/resumo`: 6 ms já no primeiro pedido. `relatorio-macrorregiao`: 1,63 s no primeiro e 1 ms no segundo. `relatorio-extremos`: 1,03 s e 1 ms.
- `Cache-Control` público só nas respostas 200 da API; `no-store` em 404, 422, `/health`, `/ready` e `pipeline-health`; HTML sem mudança.
- Quatro rotas comparadas com a produção (`43213f9`): respostas idênticas.
- Memória do pod: 11 Mi de 64 Mi.
- Bytes faturados da renovação: medidos abaixo.

## Em produção (31/12/2026, 13h04, commit `c3e825e`)
Medido de fora, dois pedidos por rota:

| Rota | 1º pedido | 2º pedido |
|---|---|---|
| `/api/v1/home/resumo` | `MISS`, 0,22 s | `HIT`, 0,05 s |
| `/api/v1/relatorio-macrorregiao/dados` | `MISS`, 1,64 s | `HIT`, 0,04 s |
| `/api/v1/relatorio-extremos/dados` | `MISS`, 0,76 s | `HIT`, 0,03 s |

- `/ready` e `/health` em `DYNAMIC`; `pipeline-health` e 404 em `BYPASS`; todos com `no-store`.
- Volta: reverter `c3e825e` e sincronizar de novo (imagem `43213f9`).

## Fora do escopo
- Reescrever as consultas ou mudar os marts.
- Cache compartilhado entre os pods.

## Bytes faturados da renovação (31/12/2026, 13h42)
Lidos no histórico de consultas do BigQuery (`jobs.list`, conta da API; staging e produção usam a mesma lista).

- `meta_refresh` rodou 7 vezes entre 12h27 e 13h35: a primeira processou 9,9 MB e faturou 10 MB; as outras 6 vieram do cache do BigQuery e faturaram 0.
- O cache do BigQuery vale enquanto a tabela não muda, por até 24 h. Com uma carga por dia, a estimativa é de cerca de 10 MB por dia, ou 0,3 GB por mês. O aquecimento da home soma as consultas dela uma vez por carga e por pod; não foi separado.
- Contexto, todas as consultas dessa conta de 23 a 31/12: cerca de 127 GB faturados, com pico de 61 GB em 30/12 (3.701 consultas). Quase tudo está nas consultas das páginas, não nos metadados. A cota gratuita do BigQuery é de 1 TiB por mês e por conta de cobrança; a conta do pipeline não entrou nesta soma.
