# Simplificação do frontend público para 5 páginas de dados

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [x] com pendências

Implementada na branch `feat/novo-frontend-publico`. Pendente apenas conferência em staging com dados reais do BigQuery (credencial de leitura não presente no ambiente local).

## Resumo
Organizar o site por pergunta do visitante, reduzindo de 10 páginas de dados para 5 (Início, Mapa, Municípios, Comparar e Alertas) mais Como foi feito no menu (6 itens, sem submenu) e Metodologia no rodapé, preservando todos os endpoints da API (marcando como `deprecated` os que ficam sem tela) e redirecionando rotas antigas com `308` sem cadeia.

## Contexto
Após a adoção do sistema visual editorial (ADR-004), o site ainda espalhava perguntas relacionadas em 10 páginas de dados (Temperatura, Chuva, Alertas, Municípios, Horário, Comparar, 3 Relatórios e Início) com submenu e múltiplos gráficos redundantes. A consolidação dá sequência à ADR-002 (13 → 10 páginas), concentrando cada pergunta principal em uma única tela com no máximo 3 gráficos visíveis por tela ou aba.

## Requirements (EARS)

### Navegação, rotas e redirecionamentos
- **REQ-1 (Menu 6 itens sem submenu):** THE menu principal SHALL exibir exatamente 6 itens em `Pages`: Início (`/`), Mapa (`/mapa`), Municípios (`/cidades`), Comparar (`/comparativo`), Alertas (`/alertas`) e Como foi feito (`/como-foi-feito`, em destaque), sem submenu. Metodologia (`/metodologia`) SHALL permanecer acessível no rodapé e por links `"Como calculamos"` ao lado dos indicadores. *(Teste: `api/internal/web/web_test.go::TestMenuHasSixItemsWithoutSubmenu`)*
- **REQ-2 (Limite de gráficos e links internos):** NENHUMA página ou aba SHALL exibir mais de 3 gráficos visíveis simultaneamente, e NENHUM link interno SHALL apontar para rota que redireciona. *(Teste: `api/internal/web/web_test.go::TestNoInternalLinksToRedirectRoutes` + conferência no navegador)*
- **REQ-3 (Redirecionamentos 308 sem cadeia):** WHEN o visitante acessar `/temperatura`, `/precipitacao`, `/relatorio-macrorregiao`, `/horario`, `/relatorio-mensal`, `/relatorio-cidade` ou rotas legadas (`/Temperatura`, `/Precipitacao`, `/Alertas`, `/Cidades`, `/Comparativo`, `/Relatorio_por_Cidade`, `/Horario`, `/relatorio-extremos`, `/relatorio-chuva-acumulada`, `/relatorio-horario`), the system SHALL responder HTTP `308` com `Cache-Control: max-age=3600` direto ao destino final (sem cadeia), convertendo filtros equivalentes e enviando município inválido para `/cidades`. `/relatorio-cidade` com 1 município redireciona para `/cidades/{slug}?aba=dia`; com 2 ou 3, para `/comparativo`; com 4 ou mais, para `/comparativo` com os 3 primeiros e aviso na tela. *(Teste: `api/internal/web/web_test.go::TestSimplifiedRedirects308NoChain`)*

### API e regras de negócio
- **REQ-4 (Acréscimos em `/api/v1/home/resumo`):** THE endpoint `/api/v1/home/resumo` SHALL acrescentar os picos da semana (maior temperatura, menor temperatura, maior acumulado semanal de chuva e maior chuva em um dia, todos com município e data) e os extremos semanais por município (maior e menor temperatura com datas) sem alterar os campos existentes. *(Teste: `api/internal/handlers/home_test.go::TestHomeResumoIncludesPeaks`)*
- **REQ-5 (`GET /api/v1/cidades/resumo` e módulo compartilhado):** THE endpoint `GET /api/v1/cidades/resumo?city=` SHALL devolver `mes_ate_agora` (do dia 1º ao dia fechado; no dia 1º usar mês anterior completo informando o período), `dias_sem_chuva` (dias consecutivos com `< 1 mm` do dia fechado para trás; parar em lacuna devolvendo `minimo: true`), e `meses` (últimos 12 meses com chuva, média das máximas, média das mínimas, dias de chuva, típico, `dias_com_dado` e `dias_no_periodo`), reutilizando as regras de comparação histórica da spec 041 em um único módulo compartilhado (≥ 90% dos dias por ano, ≥ 3 anos, mês < 90% marcado incompleto sem comparação, mês corrente comparado pelo mesmo intervalo de dias). *(Teste: `api/internal/handlers/cidades_resumo_test.go::TestCidadesResumoEdgeCases`)*
- **REQ-6 (`GET /api/v1/precipitacao/dias-sem-chuva`):** THE endpoint SHALL retornar os 295 municípios com contagem de dias sem chuva, indicação de `minimo`, data da última chuva e valor em mm, usando a mesma lógica de `cidades/resumo`. *(Teste: `api/internal/handlers/cidades_resumo_test.go::TestDiasSemChuvaParityWithCidadesResumo`)*
- **REQ-7 (`GET /api/v1/extremos/municipios` e `GET /api/v1/extremos/recordes` + acréscimo no relatório mensal):**
  - `/api/v1/extremos/municipios?days=&meso=` (7 a 90 dias) SHALL retornar uma linha por município com maior máxima, menor mínima e maior chuva em um dia, cada uma com data.
  - `/api/v1/extremos/recordes?city=` sem `city` SHALL retornar os 5 maiores valores do estado em calor, frio e chuva em um dia desde a primeira data disponível (máximo 1 por município em cada lista); com `city`, os extremos em 30 dias, 12 meses e desde a primeira data real do município, sempre devolvendo a data inicial efetiva e a cobertura.
  - Regras: apenas dias fechados; desempate pela data mais recente; nulos ignorados; chuva máxima `0` exibida como `"sem chuva no período"`; usar `"maior chuva em um dia"` e `"recorde desde {data inicial}"` (nunca `"recorde histórico"`).
  - `/api/v1/relatorio-mensal/dados` SHALL acrescentar `temp_max_abs`, `temp_max_abs_date`, `temp_min_abs`, `temp_min_abs_date`, `precip_max_dia`, `precip_max_dia_date` sem alterar campos existentes.
  *(Teste: `api/internal/handlers/extremos_test.go::TestExtremosTieNullZeroAndStartDate`)*
- **REQ-8 (Compatibilidade e `deprecated` no OpenAPI):** NENHUM endpoint existente SHALL ser removido ou alterado de forma incompatível; os 10 endpoints que ficam sem tela SHALL ser marcados com `Deprecated: true` no OpenAPI. *(Teste: `api/internal/handlers/handlers_test.go::TestDeprecatedEndpointsOpenAPI`)*

### Páginas públicas e componentes
- **REQ-9 (Início `/`):** THE Home SHALL mostrar os 3 indicadores do topo com período e `"Pico da semana"` na mesma coluna (valor ~22px peso 700 + link do município), usar rótulos `"Média das máximas"`, `"Média das mínimas"` e `"Chuva acumulada, média por município"` (nunca `"Máxima média"` nem `"Mínima média"` em nenhuma tela), 4 abas no mapa (**Pico de calor** padrão, **Média das máximas**, **Diferença para os anos anteriores**, **Chuva acumulada**) e painel do município com maior e menor temperatura e datas. *(Verificação: conferência visual 1280px e 390px)*
- **REQ-10 (Classes equilibradas e contorno de seleção nos mapas):** ALL mapas SHALL calcular 5 classes cobrindo `[min, max]` dos dados exibidos sem que nenhuma classe reúna mais de 40% dos municípios (salvo valores quase iguais; contagens inteiras, como Dias sem chuva, usam até 5 classes sem sobreposição e sem classe vazia), e desenhar o município selecionado com linha escura e halo claro acima dos vizinhos. *(Teste: `web/src/components/sc-map.test.ts`)*
- **REQ-11 (Mapa `/mapa`):** SHALL oferecer **Calor**, **Frio**, **Chuva** e **Dias sem chuva**, controle **Pico** (padrão) / **Período** na URL (`?indicador=&medida=`), 7/30/90 dias (oculto em Dias sem chuva), filtro por macrorregião, frase do extremo, mapa, top 10 (10 menores em Frio), tabela das 8 macrorregiões, `"Recordes desde {data}"` (top 5 por categoria) e botão `"Ver os 295 municípios"` com tabela ordenável e CSV. *(Verificação: conferência no navegador)*
- **REQ-12 (Município `/cidades/{slug}`):** SHALL exibir cabeçalho com nome, macrorregião e altitude e 4 abas na URL (`?aba=resumo|mes|dia|hora`): **Resumo** (semana vs típico, Extremos em 30d/12m/desde 1ª data, O mês até agora, Dias sem chuva, alertas extremos 30d; funcionando sem espaço vazio para municípios sem histórico como Timbó), **Mês a mês** (barras 12m + marca do típico + tabela mensal com extremos, padrão visual de incompleto < 90% sem comparação e CSV), **Dia a dia** (faixa máx–mín + chuva + período + tabela/CSV) e **Hora a hora** (temperatura e chuva 3 ou 7d em hora local + extremos com horário). *(Verificação: conferência no navegador)*
- **REQ-13 (Comparar `/comparativo` e Alertas `/alertas`):** Comparar SHALL exibir até 3 municípios, 1 indicador, 1 período, 1 gráfico, tabela-resumo (média, maior e menor com datas) e tabela diária com CSV (aviso quando redirecionado com 4+ municípios). Alertas SHALL exibir só eventos extremos por padrão, checkbox `"Incluir desvios da média"` na URL, contagem em linha por tipo (sem gráfico de barras), lista paginada e estado vazio `"Nenhum evento extremo nos últimos N dias"`. *(Verificação: conferência no navegador)*
- **REQ-14 (Conteúdo Spec 029 e Metodologia):** A faixa da Home e `/como-foi-feito` SHALL usar a Spec 029 (`mart_climate__seasonal` → `/api/v1/temperatura/sazonal` → tabela em Metodologia) conferida no código; Metodologia SHALL documentar mês até agora, dias sem chuva, meses incompletos, diferença entre pico e média e limitação de lacunas em extremos. *(Verificação: conferência contra o código e navegador)*
- **REQ-15 (Teto de 10 mil linhas, coalescing e observabilidade de consultas):** NENHUMA consulta de serving ao BigQuery SHALL devolver mais de **10.000 linhas** (agregando no SQL como em `dias-sem-chuva` ou rejeitando combinações maiores com HTTP `422` em relatórios parametrizáveis). Todos os caches por data-âncora SHALL agrupar pedidos simultâneos em uma única consulta (singleflight), e cada consulta ao BigQuery SHALL registrar em log apenas nome fixo da operação, linhas lidas e duração em ms (com aviso `WARN` se exceder 10.000 linhas, sem SQL, parâmetros, IP, projeto ou conta de serviço). *(Testes: `api/internal/handlers/cidades_resumo_test.go::TestAnchorCacheSingleflightCoalescesConcurrentCalls`, `BenchmarkDiasSemChuvaMontagem295Municipios`, `api/internal/bq/client_test.go::TestLogQueryMetricsSafeAndWarnsAbove10k`)*

## Endpoints marcados como `deprecated` no OpenAPI
1. `GET /api/v1/temperatura/rankings`
2. `GET /api/v1/temperatura/tendencia-mesorregiao`
3. `GET /api/v1/temperatura/anomalia`
4. `GET /api/v1/precipitacao/intensidade`
5. `GET /api/v1/precipitacao/heatmap-mesorregiao`
6. `GET /api/v1/alertas/municipios`
7. `GET /api/v1/horario/padrao-24h`
8. `GET /api/v1/comparativo/chuva-heatmap`
9. `GET /api/v1/comparativo/dia-vs-historico`
10. `GET /api/v1/relatorio-extremos/dados`

## Fora do escopo
- Alterar `deploy/`, `.github/workflows/`, `dbt/` ou `ingest/`.
- Remover `mart_climate__mesoregion_daily` (registrado na spec 028 para decisão D2).
