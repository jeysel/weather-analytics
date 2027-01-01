# Estabilidade de layout (CLS) da página inicial

## Tipo
[ ] Nova feature  [x] Melhoria  [x] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [ ] com pendências

## Resumo
Eliminar os deslocamentos de layout (CLS) no carregamento da página inicial (`/`) removendo o esqueleto acima do hero, reservando espaço estável para o cartão de destaque, os três indicadores estaduais e a legenda do mapa, e tratando corretamente os estados de erro, vazio e nova tentativa.

## Contexto
Auditoria PageSpeed Insights de 01/01/2027 (07:57) em `https://weather.jeysel.dev/` registrou CLS de `0,242` no celular e `0,19` no computador (desempenho 87/91), ambos acima do limiar "Bom" de Core Web Vitals (`≤ 0,1`).

## Investigação
Reprodução local com API simulada (atraso de 200–250 ms) identificou quatro fontes de deslocamento na página inicial:
1. `renderSkeleton(stateEl, 3, false)` em `web/src/pages/home.ts` abre `#home-state` acima de `.hero-grid`, empurra o conteúdo 126 px para baixo e devolve ao concluir o `fetch`.
2. `#home-spotlight` nasce com `hidden` em `api/internal/web/templates/home.html` e, ao aparecer, empurra `.hero-visual` ~230 px para baixo no celular.
3. `#home-kpis` nasce vazio no HTML e, ao ser populado por `renderMetricStrip`, expande de 0 para 214/214/246 px (em 360, 412 e 768 px) e 246 px cada (em 1350 px), deslocando as seções seguintes.
4. `#home-mapa-legenda` nasce com 0 px e expande para 48 px (em 360 e 412 px) ou 21 px (em 768 e 1350 px) ao desenhar o mapa.

Sem tratar `#home-kpis` e `#home-mapa-legenda`, o CLS no desktop fica em `0,050` (no limite da meta); reservando espaço para ambos, cai para `~0,018`.

## Requirements (EARS)

### Funcionais
- **REQ-1 (Sem deslocamento por esqueleto na Home):** WHEN a página inicial (`/`) iniciar o carregamento de `/api/v1/home/resumo`, THE system SHALL manter `#home-state` oculto durante o carregamento normal, sem injetar esqueleto acima de `.hero-grid`.
- **REQ-2 (Espaço reservado para o cartão de destaque e link válido):** WHEN a página inicial (`/`) for renderizada no SSR, THE system SHALL exibir `#home-spotlight` sem o atributo `hidden`, com valores provisórios (`—`) e `#spot-nome` preenchido com texto provisório e destino válido (`/cidades`), evitando deslocamento de `.hero-visual` e links vazios.
- **REQ-3 (Espaço reservado para indicadores estaduais e legenda do mapa):** WHEN a página inicial (`/`) for renderizada no SSR, THE system SHALL incluir em `#home-kpis` os três `.kpi-item` na mesma estrutura gerada por `renderMetricStrip` (com rótulo, valor `—` e bloco `.kpi-peak`) e reservar altura mínima em `#home-mapa-legenda` compatível com os dados reais (48 px em larguras estreitas e 21 px a partir de 768 px).
- **REQ-4 (Sinalização acessível de carregamento):** WHILE os dados de `/api/v1/home/resumo` estiverem carregando, THE system SHALL manter `aria-busy="true"` na região principal de conteúdo (`.page-main`) e retirá-lo ao concluir o carregamento com sucesso, lista vazia ou erro.
- **REQ-5 (Estado de erro e lista vazia):** IF o carregamento de `/api/v1/home/resumo` falhar ou retornar lista vazia de municípios, THE system SHALL substituir `#home-titulo` por texto neutro (sem manter "Carregando resumo da semana"), ocultar `#home-spotlight` e `#home-kpis`, e exibir o aviso correspondente em `#home-state`.
- **REQ-6 (Nova tentativa sem esqueleto):** WHEN o visitante clicar em "Tentar de novo" no aviso de erro de `#home-state`, THE system SHALL indicar carregamento desabilitando o botão (com texto de carregamento) e reativando `aria-busy="true"`, sem reabrir o esqueleto em `#home-state`.

### Não-funcionais
- **REQ-7 (Meta de CLS):** THE system SHALL atingir CLS `≤ 0,05` na página inicial (`/`) em `412×823` e `1350×940` (esperado cerca de `0,02` no computador), medido pela mediana de 3 execuções contra a build local com API simulada (atraso de 100 a 300 ms), mantendo layout íntegro também em 360 px, 768 px e tema escuro.

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| Reproduzir no template `home.html` os três `.kpi-item` gerados por `renderMetricStrip` | Fixar `min-height` artificial em `#home-kpis` | Acompanha automaticamente a tipografia, o grid responsivo e o número de linhas em 360, 412, 768 e 1350 px sem acoplar o CSS a pixels rígidos. |
| Reservar `min-height` em `#home-mapa-legenda` via media query (`48px` < 768 px, `21px` ≥ 768 px) | Injetar itens falsos de legenda no SSR | A legenda do mapa só tem 1–2 linhas simples; `min-height` evita swatches falsos antes da escala real existir. |
| Ocultar `#home-spotlight` e `#home-kpis` e trocar `#home-titulo` em erro ou lista vazia | Deixar placeholders `—` visíveis em erro | Evita tela confusa com título "Carregando..." e vários `—` sem explicação quando a API falha. |
| Desabilitar o botão "Tentar de novo" durante o retry em vez de chamar `renderSkeleton` | Reabrir esqueleto em `#home-state` | Dá retorno visual claro ao clique sem causar salto de layout adicional. |

### Componentes afetados
- `api/internal/web/templates/home.html` — `aria-busy="true"` em `.page-main`, `#home-spotlight` visível com `#spot-nome` provisório (`/cidades`) e 3 `.kpi-item` iniciais em `#home-kpis`.
- `web/src/pages/home.ts` — remoção do `renderSkeleton`, controle de `aria-busy`, tratamento de erro/lista vazia (título neutro + ocultar spotlight e KPIs) e estado de carregamento no botão "Tentar de novo".
- `web/src/style.css` — `min-height` responsivo em `#home-mapa-legenda` (`48px` até 767 px, `21px` a partir de 768 px) e estilo de botão desabilitado quando aplicável.

## Casos de borda
- Erro de rede em `/api/v1/home/resumo` → `#home-titulo` muda para texto neutro, `#home-spotlight` e `#home-kpis` ficam ocultos, `#home-state` exibe o erro com "Tentar de novo" e `aria-busy` é removido.
- Lista vazia (`municipios: []`) → mesmo comportamento visual seguro (título neutro, cartão e KPIs ocultos, aviso de estado vazio em `#home-state`).
- Nova tentativa bem-sucedida após erro → `#home-state` é limpo, `#home-spotlight` e `#home-kpis` voltam a ficar visíveis com os dados reais.
- Nova tentativa que volta a falhar → `#home-state` volta a exibir o botão "Tentar de novo" habilitado e `aria-busy` é removido.
- Tema escuro e larguras 360 px / 768 px → contraste preservado e sem sobreposição ou salto perceptível.

## Fora do escopo
- Correção de CLS nas demais páginas (`/cidades/{slug}`, `/comparativo`, `/alertas`, `/mapa`, `/cidades`) — coberta pela Spec 049.
- Cache de `/api/v1/ref/pipeline-health` e `/static/api/sc-municipios.geojson` — coberto pela Spec 050.
- Divisão de chunks do ECharts e alterações de CSP/Cloudflare.

## Referências de código
- `api/internal/web/templates/home.html`
- `api/internal/web/web_test.go` (`TestHomeSSRStabilityPlaceholders`)
- `web/src/pages/home.ts`
- `web/src/style.css`
- `web/src/components/metric-comparison.ts`

## Validação local (01/01/2027)
Medido na build local com API simulada (atraso de 250 ms em `/api/v1/home/resumo` e 80 ms nos chunks JS), mediana de 3 execuções em Chromium headless (`PerformanceObserver` `layout-shift`, janela de sessão):

| Largura | Antes (mediana) | Depois — calor (mediana) | Depois — chuva (mediana) |
|---|---:|---:|---:|
| `360×800` | `0,2062` | `0,0000` | `0,0000` |
| `412×823` | `0,1613` | `0,0000` | `0,0584` |
| `768×1024` | `0,2308` | `0,0021` | `0,0021` |
| `1024×768` | — | `0,0021` | `0,0382` |
| `1350×940` | `0,2057` | `0,0017` | `0,0017` |

- Tema escuro: `0,0059` (`412×823`) e `0,0018` (`1350×940`).
- Em `412×823` com manchete de chuva (a mais longa de `BuildHomeHeadline`, ~102 caracteres), `#home-texto` passa de 2 para 3 linhas (+27 px), elevando o CLS para `0,0584` — **desvio aceito pelo dono** em 01/01/2027 (bem abaixo do limite "Bom" do Google Core Web Vitals, `0,1`).
- Erro da API e lista vazia: título trocado para texto neutro, `#home-spotlight` e `#home-kpis` ocultados, `aria-busy` removido.
- Nova tentativa ("Tentar de novo"): botão desabilitado com texto "Carregando…" sem reabrir esqueleto; ao recuperar, limpa `#home-state` e reexibe cartão e indicadores.
- Testes: `web` (`npm test` 12/12 + `npm run build`) e `api` (`go test -race ./...`, incluindo `TestHomeSSRStabilityPlaceholders`) verdes.

## Ver também
- [[042-sistema-visual-componentes]] — tokens, layout editorial e componentes de indicadores/estado.
- [[047-cache-resposta-e-borda]] — cache de `/api/v1/home/resumo` e renovação em segundo plano.
