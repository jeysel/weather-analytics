# Páginas públicas, URLs por município, SEO, Como foi feito e Metodologia

## Tipo
[x] Nova feature  [x] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado  [x] com pendências

> **Nota (2026-12-27):** Parte das rotas e páginas definidas abaixo (menu com submenu, `/temperatura`, `/precipitacao`, `/horario`, `/relatorio-cidade`, `/relatorio-mensal`, `/relatorio-macrorregiao` e as abas removidas de `/comparativo` e `/alertas`) foi **substituída pela [Spec 044](../044-simplificacao-5-paginas-dados/spec.md)** (ADR-005: simplificação para 5 páginas de dados). Este documento é preservado como histórico.

## Resumo
Refazer todas as páginas públicas do Weather Analytics seguindo o contrato visual da Home, adicionar rotas `/cidades/{slug}`, `/como-foi-feito`, `/metodologia`, página 404 real, SEO completo (`/sitemap.xml`, `/robots.txt`, Open Graph) e novo rodapé.

## Requirements (EARS)

### Navegação, rotas e URLs por município
- **REQ-1 (Menu e compatibilidade de rotas):** THE `Pages` (`api/internal/web/pages.go`) SHALL permanecer fonte única do menu: Temperatura, Chuva (`/precipitacao`), Alertas, Municípios (`/cidades`), Horário, Comparar (`/comparativo`), Relatórios (submenu) e Como foi feito (em destaque). O menu SHALL marcar Relatórios como ativo nas páginas de relatório e Municípios como ativo em `/cidades/{slug}`. O logotipo SHALL levar à Home; o menu mobile SHALL ter alvo de toque ≥ 44px e preservar as correções de touch da spec 025. Todas as rotas atuais e redirects 308 SHALL ser mantidos. *(Teste: `api/internal/web/web_test.go::TestAllPageRoutesRender`, `TestLegacyAndConsolidatedRedirects308`)*
- **REQ-2 (Slugs dos 295 municípios sem BigQuery):** WHEN a API inicializar, the system SHALL construir o mapa de slugs (sem acento, minúsculas, hífen, ex.: `herval-d-oeste`) a partir do `sc-municipios.geojson` embarcado, garantindo 295 slugs únicos. `GET /cidades/{slug}` SHALL renderizar a página do município sem consultar o BigQuery no SSR e responder `404` para slugs desconhecidos. *(Teste: `api/internal/web/slugs_test.go::TestAll295MunicipiosHaveUniqueSlugs`, `api/internal/web/web_test.go::TestCidadeSlugRouteAnd404`)*
- **REQ-3 (Página 404 real):** WHEN uma rota desconhecida for acessada, the system SHALL retornar status HTTP `404` com página HTML própria contendo busca de município e link para a Home. *(Teste: `api/internal/web/web_test.go::TestCustom404Page`)*
- **REQ-4 (Ligação entre páginas):** WHERE um município aparecer em mapa, ranking, tabela ou alerta, the system SHALL ligá-lo a `/cidades/{slug}`. *(Verificação: conferência no navegador em todas as páginas)*

### Páginas públicas
- **REQ-5 (Home `/`):** THE Home SHALL seguir o contrato visual de referência alimentado por `/api/v1/home/resumo` e `/api/v1/ref/pipeline-health`: manchete, busca de município com cartão de detalhes, mapa com 3 indicadores (Máxima média, Diferença histórica, Chuva), 3 indicadores estaduais comparados, série de 30 dias com faixa histórica, comparação por macrorregiões (dumbbell), faixa escura do processo ("Do requisito à tela") e rodapé com situação dos dados. Recordes de 30 dias saem da Home para Temperatura e Chuva; sazonalidade sai para Metodologia. *(Verificação: conferência visual 1280px e 390px)*
- **REQ-6 (Temperatura `/temperatura`):** THE página Temperatura SHALL exibir mapa grande (máxima, média, mínima), recordes térmicos de 30 dias, rankings "Maiores máximas médias" e "Menores mínimas médias", tendência com uma macrorregião em destaque e demais em cinza, heatmap "Desvio da média móvel de 30 dias" (com alternativa legível no celular) e dispersão Altitude × temperatura com frase de leitura. *(Verificação: conferência no navegador)*
- **REQ-7 (Chuva `/precipitacao`):** THE página Chuva SHALL exibir recordes de chuva e maior velocidade do vento de 30 dias, mapa de acumulado com 5 classes arredondadas pelos dados, ranking e tabela no mesmo bloco sem repetir informação (e lista compacta de 10 municípios com botão "Ver mais" no celular), intensidade com limites em mm visíveis, e heatmap por macrorregião e dia com escala numérica e alternativa legível no celular. *(Verificação: conferência no navegador)*
- **REQ-8 (Alertas `/alertas`):** THE página Alertas SHALL destacar quantos municípios foram afetados e quais eventos raros ocorreram antes do total, separar **eventos extremos** (Calor extremo, Chuva forte, Vento forte, Geada, UV extremo) de **desvios da média** (Desvio de calor, Desvio de frio, Desvio de chuva), exibir filtros em português, lista paginada via API (`limit`/`offset`/`total`) com botões Anterior/Próxima em linha e limites reais de `dbt/dbt_project.yml` visíveis. *(Verificação: conferência no navegador)*
- **REQ-9 (Municípios `/cidades` e `/cidades/{slug}`):** THE `/cidades` SHALL exibir busca, mapa clicável e lista A a Z; `/cidades/{slug}` SHALL exibir nome no título, macrorregião e altitude no cabeçalho, semana atual comparada ao típico (atual, típico, diferença, máxima do último dia e chuva, com mensagem clara sem histórico ou em erro), série, chuva, velocidade máxima do vento, UV, alertas e links já preenchidos para Comparar, Horário e Relatório por município. *(Verificação: conferência no navegador)*
- **REQ-10 (Horário `/horario`):** THE página Horário SHALL abrir em Florianópolis (ou município da URL), exibir temperatura e umidade em dois gráficos alinhados (não eixo duplo), informar explicitamente que as horas estão em hora local e remover qualquer menção a "barra lateral". *(Verificação: conferência no navegador)*
- **REQ-11 (Comparar `/comparativo`):** THE página Comparar SHALL exibir até três cidades nas cores A, B e C com rótulo direto, aba "Quando choveu" (com alternativa legível no celular) e aba "Dia comparado aos 30 dias anteriores". *(Verificação: conferência no navegador)*
- **REQ-12 (Relatórios):** THE páginas `/relatorio-cidade`, `/relatorio-mensal` e `/relatorio-macrorregiao` SHALL abrir com um exemplo preenchido e editável, avisar quando o período for limitado ao dia fechado (REQ-4 da spec 039), avisar meses incompletos ("X de Y dias", nunca mostrando `0,0 mm` como mês seco sem dado), usar `precip_acumulada_media` na macrorregião e manter linha de total sempre visível. *(Verificação: conferência no navegador)*
- **REQ-13 (Como foi feito `/como-foi-feito`):** THE página SHALL apresentar o problema, papel humano e dos agentes ("Especificação e revisão de Jeysel Pacheco Bastos, com implementação por agentes de IA."), arquitetura em diagrama HTML/CSS refletindo as duas imagens Docker (pipeline agendado por cron + API/frontend), rastreamento fiel da Spec 028 (tabela sem partição, medição de bytes pendente) do requisito à tela com links reais, qualidade/testes, ADRs e limites conhecidos, afirmando apenas o que o repositório comprova. *(Verificação: revisão de conteúdo contra arquivos do repositório e conferência no navegador)*
- **REQ-14 (Metodologia `/metodologia`):** THE página SHALL documentar definição, fórmula, granularidade, fonte e limitação de cada métrica conforme os modelos dbt reais (`temp_avg_c`, média móvel de 30 dias incluindo o próprio dia `29 preceding and current row`, `wind_speed_max_kmh` de `wind_speed_10m_max`), explicar dados de modelo (estimados) vs. estação e o conceito de dia fechado, listar limiares de alerta reais e exibir a sazonalidade com período obtido dinamicamente de `/api/v1/temperatura/sazonal`. *(Verificação: conferência no navegador)*

### SEO, compartilhamento e rodapé
- **REQ-15 (SEO e Open Graph):** EVERY página SSR (inclusive `/cidades/{slug}`) SHALL renderizar `lang="pt-BR"`, `title`, `description`, `canonical` e tags Open Graph usando URL base configurável (`PUBLIC_BASE_URL`, padrão `https://weather.jeysel.dev`), imagem OG estática `1200×630` sem números, `favicon`, `/sitemap.xml` (páginas + 295 municípios) e `/robots.txt` apontando para o sitemap. *(Teste: `api/internal/web/web_test.go::TestSEOEndpointsAndMetaTags`)*
- **REQ-16 (Rodapé com licenças separadas):** THE rodapé SHALL exibir data do dia fechado, cobertura do histórico, fonte Open-Meteo com link e licença CC BY 4.0, código com licença MIT (separada da licença dos dados), links para API, Metodologia, case (`https://jeysel.dev/cases/weather-analytics`) e contato (`contato@jeysel.dev`). *(Verificação: `api/internal/web/web_test.go` e conferência no navegador)*

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| Slugs derivados do `sc-municipios.geojson` embarcado | Consultar BigQuery na inicialização | Permite SSR de `/cidades/{slug}` e `/sitemap.xml` sem credenciais nem latência externa. |
| Alternativa mobile para heatmaps (janela reduzida de 7–10 dias ou lista ordenada por dia/região) | Mensagem pedindo desktop | Cumpre a diretriz de usabilidade mobile sem esconder o dado. |
| Imagem OG `1200×630` estática em `web/public/og-image.png` | Geração dinâmica por request | Zero custo de CPU/memória, sem números que envelheçam. |

### Componentes afetados
- `api/internal/config/config.go` — `PublicBaseURL` (`PUBLIC_BASE_URL`, default `https://weather.jeysel.dev`).
- `api/internal/web/slugs.go`, `slugs_test.go`, `pages.go`, `handler.go`, `templates/*.html`.
- `web/src/pages/*.ts`, `web/public/og-image.png`, `web/public/favicon.svg`.

## Casos de borda
- Slug com apóstrofo (`Herval d'Oeste` → `herval-d-oeste`) e acentos (`São José do Cerrito` → `sao-jose-do-cerrito`) → normalização NFD + remoção de diacríticos + hífen.
- Proxy externo pode interceptar `/robots.txt` antes da aplicação → documentado na entrega para conferência em staging.

## Fora do escopo
- Alterar `deploy/` ou configurações de proxy/Ingress.

## Pendências
- [ ] **PENDENTE:** conferir todas as páginas em staging com dados reais do BigQuery e substituir `docs/images/home-weather.png` pela captura real (nunca gerar a captura do README com fixture).
- [ ] **PENDENTE:** incluir `cd web && npm test` no workflow de CI quando ajustes em `.github/workflows/` entrarem em escopo.
