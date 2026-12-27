# Endpoint de resumo da Home com comparação histórica

## Tipo
[x] Nova feature  [ ] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [ ] com pendências

## Resumo
Criar `GET /api/v1/home/resumo` comparando os últimos 7 dias fechados de Santa Catarina com a mesma semana calendário dos anos anteriores, com manchete determinística e cache por data-âncora.

## Requirements (EARS)

### Funcionais
- **REQ-1 (Janela de 7 dias fechados e anos anteriores):** WHEN `GET /api/v1/home/resumo` for chamado, the system SHALL considerar os últimos 7 dias fechados (`inicio` a `fim`) e comparar com as mesmas datas calendário de anos anteriores (`DATE_SUB(..., INTERVAL k YEAR)`), tratando corretamente virada de ano e 29/02. *(Teste: `api/internal/handlers/home_test.go::TestHomeResumoYearBoundaryAndLeapDay`)*
- **REQ-2 (Critério de completude histórica e da semana atual):** THE comparação histórica SHALL incluir apenas anos anteriores com ao menos 90% dos municípios-dia esperados na janela e exigir no mínimo 3 anos válidos (sem isso, os campos típicos/diferença retornam `null`). A semana atual também SHALL ter ao menos 90% dos municípios-dia esperados; abaixo disso, a manchete SHALL ser neutra informando dados incompletos. *(Teste: `api/internal/handlers/home_test.go::TestHomeResumoIncompleteCurrentWeekAndInsufficientHistory`)*
- **REQ-3 (Base comparável do estado):** WHEN calcular os indicadores estaduais comparados (`estado`), the system SHALL considerar apenas municípios que possuam histórico nos anos comparados utilizados. *(Teste: `api/internal/handlers/home_test.go::TestHomeResumoComparableCitiesOnly`)*
- **REQ-4 (Estrutura da resposta):** THE resposta de `GET /api/v1/home/resumo` SHALL conter: `periodo` (`inicio`, `fim`), `anos_comparados`, `semana_completa`, `manchete` (`tipo`, `titulo`, `texto`), `estado` (máxima média, mínima média e chuva média por município com atual, típico e diferença), `municipios` (nome, slug, macrorregião, máxima média, típica, máxima do último dia e chuva), `macrorregioes` (atual, típica, diferença) e `serie` (últimos 30 dias fechados com atual, menor, maior e média dos anos anteriores), além dos subtítulos condicionais da série e das macrorregiões. *(Teste: `api/internal/handlers/home_test.go::TestHomeResumoResponseShape`)*
- **REQ-5 (Regras puras de manchete):** THE geração da manchete SHALL ser executada por função pura em Go nesta prioridade:
  1. Semana atual incompleta (< 90%) → neutra informando dados incompletos.
  2. Mais quente ou mais fria que todos os anos comparados com diferença `>= 2,0 °C`.
  3. Mais chuvosa (`>= 2x` típica) ou mais seca (`<= 0,5x` típica) que todos os anos comparados.
  4. Neutra: `"Semana dentro do esperado para a época"`.
  Sempre usando `"desde {primeiro ano comparado}"`, nunca `"recorde histórico"` e sem citar feriados. *(Teste: `api/internal/handlers/home_test.go::TestBuildHomeHeadlineRules`)*
- **REQ-6 (Subtítulos condicionais):** THE subtítulos dos blocos de série e macrorregiões SHALL usar frase conclusiva apenas quando a condição for verdadeira nos dados; caso contrário, título descritivo neutro. *(Teste: `api/internal/handlers/home_test.go::TestBuildHomeSubtitles`)*
- **REQ-7 (Cache em memória com coalescing):** THE endpoint SHALL manter a resposta em cache em memória indexada pela data-âncora (dia fechado) e evitar consultas simultâneas repetidas (singleflight/coalescing). *(Teste: `api/internal/handlers/home_test.go::TestHomeResumoCacheAndCoalescing`)*

### Não-funcionais
- **REQ-8 (Mart vazio):** IF a tabela diária estiver vazia, the system SHALL retornar `200` com estrutura válida vazia e manchete informativa sem erro 500. *(Teste: `api/internal/handlers/home_test.go::TestHomeResumoEmptyMart`)*

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| Regras de manchete e subtítulos em funções puras Go | Gerar textos no frontend | Garante determinismo, testabilidade unitária e consistência para consumidores da API. |
| Cache por data-âncora com coalescing manual (`sync.Mutex` + `chan struct{}`) | Nova dependência `singleflight` | Segue o mesmo padrão já usado em `bq.Client.Ready` (spec 032), sem dependência extra. |

### Componentes afetados
- `api/internal/handlers/home.go` — novo handler e regras puras.
- `api/internal/handlers/home_test.go` — testes unitários e de integração com `fakeBQ`.
- `api/internal/handlers/server.go` — registro do handler.

## Casos de borda
- Empate exato com o ano mais quente/frio/chuvoso/seco → não dispara manchete extrema (exige estritamente maior/menor que todos os anos comparados).
- 29/02 na janela → `DATE_SUB(DATE '2024-02-29', INTERVAL 1 YEAR)` no BigQuery mapeia para 28/02; deduplicação por data garante contagens consistentes.
- Virada de ano (ex.: 28/12 a 03/01) → cada dia da janela é deslocado individualmente por `k` anos.

## Fora do escopo
- Comparação com normais climatológicas de 30 anos (o histórico do projeto começa em 2021).
