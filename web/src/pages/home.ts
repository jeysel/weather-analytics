// Página Início ("/") — período + pico na mesma coluna, mapa 4 abas e faixa histórica (specs 041, 044).

import { bindCityDatalistSearch } from "../components/city-search";
import { renderDotComparison } from "../components/dot-comparison";
import { renderHistoryBand, type HistoryBandPoint } from "../components/history-band";
import { renderMetricStrip, type MetricComparisonItem } from "../components/metric-comparison";
import { buildRoundedPieces, renderSCMap, type MapPiece } from "../components/sc-map";
import { clearState, renderEmptyState, renderErrorState } from "../components/states";
import {
  fmt1,
  fmtPctDelta,
  fmtSigned,
  formatarDiaMesISO,
  formatarPeriodoExtenso,
} from "../format";
import { DIVERGING_SCALE, HEAT_SCALE, RAIN_SCALE } from "../labels";
import { onThemeChange } from "../theme";

interface HomeMetrica {
  atual: number | null;
  tipico: number | null;
  diferenca: number | null;
  diferenca_pct?: number | null;
}

interface HomePico {
  valor: number | null;
  municipio: string;
  slug: string;
  data?: string | null;
}

interface HomeMunicipio {
  nome: string;
  slug: string;
  macrorregiao: string;
  temp_max_media: number | null;
  temp_max_tipica: number | null;
  diferenca_temp_max: number | null;
  temp_max_ultimo_dia: number | null;
  precip_semana: number | null;
  temp_max_abs?: number | null;
  temp_max_abs_data?: string | null;
  temp_min_abs?: number | null;
  temp_min_abs_data?: string | null;
}

interface HomeMacro {
  macrorregiao: string;
  atual: number | null;
  tipica: number | null;
  diferenca: number | null;
}

interface HomeResumo {
  periodo: { inicio: string; fim: string } | null;
  anos_comparados: number[];
  semana_completa: boolean;
  manchete: { tipo: string; titulo: string; texto: string };
  subtitulo_serie: string;
  subtitulo_macrorregioes: string;
  estado: {
    temp_max_media: HomeMetrica;
    temp_min_media: HomeMetrica;
    precip_media: HomeMetrica;
  };
  picos?: {
    calor?: HomePico | null;
    frio?: HomePico | null;
    chuva_acumulada?: HomePico | null;
    chuva_dia?: HomePico | null;
  };
  municipios: HomeMunicipio[];
  macrorregioes: HomeMacro[];
  serie: HistoryBandPoint[];
}

type HomeMetricKey = "temp_max_abs" | "temp_max_media" | "diferenca_temp_max" | "precip_semana";

function anosRangeLabel(anos: number[]): string {
  if (anos.length === 0) return "anos anteriores";
  if (anos.length === 1) return String(anos[0]);
  return `${anos[0]} a ${anos[anos.length - 1]}`;
}

function metricValue(m: HomeMunicipio, key: HomeMetricKey): number | null {
  if (key === "temp_max_abs") return m.temp_max_abs ?? m.temp_max_ultimo_dia ?? m.temp_max_media;
  return m[key];
}

function mapPiecesFor(
  metric: HomeMetricKey,
  municipios: HomeMunicipio[],
): { pieces: MapPiece[]; unit: string; signed: boolean } {
  const vals = municipios.map((m) => metricValue(m, metric));
  if (metric === "precip_semana") {
    return {
      unit: "mm",
      signed: false,
      pieces: buildRoundedPieces(vals, RAIN_SCALE, "mm", { floorZero: true }),
    };
  }
  if (metric === "diferenca_temp_max") {
    return {
      unit: "°C",
      signed: true,
      pieces: buildRoundedPieces(vals, DIVERGING_SCALE, "°C", { signed: true }),
    };
  }
  return {
    unit: "°C",
    signed: false,
    pieces: buildRoundedPieces(vals, HEAT_SCALE, "°C"),
  };
}

export function initHome(): void {
  const mainEl = document.getElementById("home-main");
  const stateEl = document.getElementById("home-state");
  const kpisEl = document.getElementById("home-kpis");
  const spotEl = document.getElementById("home-spotlight");
  let dataCache: HomeResumo | null = null;
  let activeMetric: HomeMetricKey = "temp_max_abs";
  let selectedCity: HomeMunicipio | null = null;

  const setLoading = (busy: boolean) => {
    if (mainEl === null) return;
    if (busy) {
      mainEl.setAttribute("aria-busy", "true");
    } else {
      mainEl.removeAttribute("aria-busy");
    }
  };

  const showUnavailable = (titulo: string, texto: string) => {
    setText("home-titulo", titulo);
    setText("home-texto", texto);
    if (spotEl !== null) spotEl.hidden = true;
    if (kpisEl !== null) kpisEl.hidden = true;
  };

  const setText = (id: string, text: string) => {
    const el = document.getElementById(id);
    if (el !== null) el.textContent = text;
  };

  const renderSpotlight = (city: HomeMunicipio | null, anosTxt: string) => {
    const box = document.getElementById("home-spotlight");
    if (box === null) return;
    if (city === null) {
      box.hidden = true;
      return;
    }
    box.hidden = false;
    const link = document.getElementById("spot-nome") as HTMLAnchorElement | null;
    if (link !== null) {
      link.textContent = city.nome;
      link.href = `/cidades/${city.slug}`;
    }
    setText("spot-macro", city.macrorregiao || "Santa Catarina");
    setText("spot-max", `${fmt1(city.temp_max_media)}\u00A0°C`);
    setText("spot-tipica-label", `Mesma semana, ${anosTxt}`);
    setText("spot-tipica", city.temp_max_tipica !== null ? `${fmt1(city.temp_max_tipica)}\u00A0°C` : "Sem histórico");

    const maxAbs = city.temp_max_abs ?? city.temp_max_ultimo_dia;
    const maxAbsData = city.temp_max_abs_data ? ` (${formatarDiaMesISO(city.temp_max_abs_data)})` : "";
    setText("spot-pico-max", `${fmt1(maxAbs)}\u00A0°C${maxAbsData}`);

    const minAbs = city.temp_min_abs ?? null;
    const minAbsData = city.temp_min_abs_data ? ` (${formatarDiaMesISO(city.temp_min_abs_data)})` : "";
    setText("spot-pico-min", minAbs !== null ? `${fmt1(minAbs)}\u00A0°C${minAbsData}` : "—");
    setText("spot-chuva", `${fmt1(city.precip_semana)}\u00A0mm`);
  };

  const redrawMap = () => {
    if (dataCache === null) return;
    const cfg = mapPiecesFor(activeMetric, dataCache.municipios);
    const anosTxt = anosRangeLabel(dataCache.anos_comparados);
    void renderSCMap({
      chartId: "home-mapa",
      legendId: "home-mapa-legenda",
      unit: cfg.unit,
      signed: cfg.signed,
      pieces: cfg.pieces,
      selectedCity: selectedCity?.nome ?? null,
      ariaLabel: "Mapa dos 295 municípios de Santa Catarina pelo indicador selecionado",
      data: dataCache.municipios.map((m) => {
        const extraParts = [m.macrorregiao];
        if (activeMetric === "temp_max_abs" && m.temp_max_abs_data) {
          extraParts.push(`em ${formatarDiaMesISO(m.temp_max_abs_data)}`);
        }
        return {
          name: m.nome,
          value: metricValue(m, activeMetric),
          extra: extraParts.filter(Boolean).join(" · "),
        };
      }),
      onSelectCity: (cityName) => {
        const found = dataCache?.municipios.find((m) => m.nome === cityName) ?? null;
        if (found !== null) {
          selectedCity = found;
          renderSpotlight(found, anosTxt);
          redrawMap();
        }
      },
    });
  };

  const renderAll = (d: HomeResumo) => {
    dataCache = d;
    const anosTxt = anosRangeLabel(d.anos_comparados);
    const hasHist = d.anos_comparados.length >= 3;

    if (d.periodo !== null) {
      setText("home-periodo", `Santa Catarina, ${formatarPeriodoExtenso(d.periodo.inicio, d.periodo.fim)}`);
    } else {
      setText("home-periodo", "Santa Catarina");
    }
    setText("home-titulo", d.manchete.titulo);
    setText("home-texto", d.manchete.texto);

    const diffTab = document.getElementById("home-tab-diff") as HTMLButtonElement | null;
    if (diffTab !== null) {
      diffTab.textContent = hasHist ? `Diferença para ${anosTxt}` : "Diferença para os anos anteriores";
      diffTab.hidden = !hasHist;
      if (!hasHist && activeMetric === "diferenca_temp_max") {
        activeMetric = "temp_max_abs";
      }
    }

    if (selectedCity === null && d.municipios.length > 0) {
      const sorted = [...d.municipios].sort(
        (a, b) => (metricValue(b, "temp_max_abs") ?? -999) - (metricValue(a, "temp_max_abs") ?? -999),
      );
      selectedCity = sorted[0] ?? null;
    }
    renderSpotlight(selectedCity, anosTxt);

    const input = document.getElementById("home-busca") as HTMLInputElement | null;
    const dl = document.getElementById("home-municipios-list") as HTMLDataListElement | null;
    if (input !== null && dl !== null && d.municipios.length > 0) {
      bindCityDatalistSearch({
        input,
        datalist: dl,
        cities: d.municipios.map((m) => m.nome),
        onSelect: (cityName) => {
          const found = d.municipios.find((m) => m.nome === cityName) ?? null;
          if (found !== null) {
            selectedCity = found;
            renderSpotlight(found, anosTxt);
            redrawMap();
          }
        },
      });
    }

    redrawMap();

    const pCalor = d.picos?.calor;
    const pFrio = d.picos?.frio;
    const pChuvaAcum = d.picos?.chuva_acumulada;
    const pChuvaDia = d.picos?.chuva_dia;

    const kpis: MetricComparisonItem[] = [
      {
        label: "Média das máximas",
        value: `${fmt1(d.estado.temp_max_media.atual)}\u00A0°C`,
        delta: d.estado.temp_max_media.diferenca !== null ? `${fmtSigned(d.estado.temp_max_media.diferenca)}\u00A0°C` : undefined,
        deltaTone: (d.estado.temp_max_media.diferenca ?? 0) > 0 ? "hot" : (d.estado.temp_max_media.diferenca ?? 0) < 0 ? "cold" : "neutral",
        subtext: hasHist && d.estado.temp_max_media.tipico !== null
          ? `${fmt1(d.estado.temp_max_media.tipico)}\u00A0°C na mesma semana, ${anosTxt}`
          : "Sem histórico suficiente para comparação",
        peak: pCalor && pCalor.valor !== null
          ? {
              heading: "Maior da semana",
              primary: {
                value: `${fmt1(pCalor.valor)}\u00A0°C`,
                cityName: pCalor.municipio,
                cityHref: `/cidades/${pCalor.slug}`,
                date: pCalor.data ? formatarDiaMesISO(pCalor.data) : undefined,
              },
            }
          : undefined,
      },
      {
        label: "Média das mínimas",
        value: `${fmt1(d.estado.temp_min_media.atual)}\u00A0°C`,
        delta: d.estado.temp_min_media.diferenca !== null ? `${fmtSigned(d.estado.temp_min_media.diferenca)}\u00A0°C` : undefined,
        deltaTone: (d.estado.temp_min_media.diferenca ?? 0) > 0 ? "hot" : (d.estado.temp_min_media.diferenca ?? 0) < 0 ? "cold" : "neutral",
        subtext: hasHist && d.estado.temp_min_media.tipico !== null
          ? `${fmt1(d.estado.temp_min_media.tipico)}\u00A0°C na mesma semana, ${anosTxt}`
          : "Sem histórico suficiente para comparação",
        peak: pFrio && pFrio.valor !== null
          ? {
              heading: "Menor da semana",
              primary: {
                value: `${fmt1(pFrio.valor)}\u00A0°C`,
                cityName: pFrio.municipio,
                cityHref: `/cidades/${pFrio.slug}`,
                date: pFrio.data ? formatarDiaMesISO(pFrio.data) : undefined,
              },
            }
          : undefined,
      },
      {
        label: "Chuva acumulada, média por município",
        value: `${fmt1(d.estado.precip_media.atual)}\u00A0mm`,
        delta: d.estado.precip_media.diferenca_pct !== null && d.estado.precip_media.diferenca_pct !== undefined
          ? fmtPctDelta(d.estado.precip_media.diferenca_pct)
          : undefined,
        deltaTone: "rain",
        subtext: hasHist && d.estado.precip_media.tipico !== null
          ? `${fmt1(d.estado.precip_media.tipico)}\u00A0mm na mesma semana, ${anosTxt}`
          : "Sem histórico suficiente para comparação",
        peak: pChuvaAcum && pChuvaAcum.valor !== null
          ? {
              heading: "Maior da semana",
              primary: {
                prefix: "Acumulado",
                value: `${fmt1(pChuvaAcum.valor)}\u00A0mm`,
                cityName: pChuvaAcum.municipio,
                cityHref: `/cidades/${pChuvaAcum.slug}`,
              },
              secondary: pChuvaDia && pChuvaDia.valor !== null && pChuvaDia.valor > 0
                ? {
                    prefix: "Em um dia",
                    value: `${fmt1(pChuvaDia.valor)}\u00A0mm`,
                    cityName: pChuvaDia.municipio,
                    cityHref: `/cidades/${pChuvaDia.slug}`,
                    date: pChuvaDia.data ? formatarDiaMesISO(pChuvaDia.data) : undefined,
                  }
                : undefined,
            }
          : undefined,
      },
    ];
    renderMetricStrip(document.getElementById("home-kpis"), kpis);

    // Série 30 dias com faixa histórica
    setText(
      "home-serie-titulo",
      d.subtitulo_serie
        .replace("Máxima média diária", "Média das máximas diárias")
        .replace("Máxima média", "Média das máximas"),
    );
    renderHistoryBand("home-serie-chart", d.serie, anosTxt);
    const serieLeg = document.getElementById("home-serie-legenda");
    if (serieLeg !== null) {
      const anoAtual = d.periodo ? d.periodo.fim.slice(0, 4) : "Atual";
      serieLeg.innerHTML =
        `<span class="legend-item"><span class="legend-line" style="background: var(--series-a)" aria-hidden="true"></span>${anoAtual}</span>` +
        (hasHist
          ? `<span class="legend-item"><span class="legend-line--dashed" aria-hidden="true"></span>Média de ${anosTxt}</span>` +
            `<span class="legend-item"><span class="legend-swatch" style="background: var(--band)" aria-hidden="true"></span>Do menor ao maior valor, ${anosTxt}</span>`
          : "");
    }

    // Macrorregiões (dumbbell)
    setText("home-macro-titulo", d.subtitulo_macrorregioes.replace("Máxima média", "Média das máximas"));
    setText(
      "home-macro-sub",
      hasHist
        ? `Média das máximas da semana, em °C: ${anosTxt} (cinza) e atual (destaque)`
        : "Média das máximas da semana por macrorregião, em °C",
    );
    renderDotComparison(
      document.getElementById("home-macro-dots"),
      d.macrorregioes.map((m) => ({
        label: m.macrorregiao,
        atual: m.atual,
        tipica: m.tipica,
        diferenca: m.diferenca,
      })),
      anosTxt,
    );
  };

  const mapTabs = document.querySelectorAll<HTMLButtonElement>("#home-map-tabs .tab-btn");
  for (const btn of mapTabs) {
    btn.addEventListener("click", () => {
      const m = btn.dataset.metric as HomeMetricKey | undefined;
      if (m === undefined) return;
      activeMetric = m;
      for (const b of mapTabs) b.setAttribute("aria-pressed", String(b === btn));
      redrawMap();
    });
  }

  onThemeChange(() => {
    if (dataCache !== null) {
      redrawMap();
      renderHistoryBand("home-serie-chart", dataCache.serie, anosRangeLabel(dataCache.anos_comparados));
    }
  });

  const load = async (fromRetry = false) => {
    setLoading(true);
    if (fromRetry && stateEl !== null) {
      const btn = stateEl.querySelector<HTMLButtonElement>("button");
      if (btn !== null) {
        btn.disabled = true;
        btn.textContent = "Carregando…";
      }
    }
    try {
      const res = await fetch("/api/v1/home/resumo");
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const payload = (await res.json()) as HomeResumo;
      clearState(stateEl);
      if (payload.municipios.length === 0) {
        showUnavailable(
          "Resumo da semana sem dados fechados",
          "Ainda não há dados fechados disponíveis para compor a semana.",
        );
        renderEmptyState(stateEl, "Ainda não há dados fechados disponíveis para compor a semana.");
        return;
      }
      if (kpisEl !== null) kpisEl.hidden = false;
      renderAll(payload);
    } catch {
      showUnavailable(
        "Resumo da semana indisponível",
        "Não foi possível obter os dados fechados no momento.",
      );
      renderErrorState(stateEl, "Não foi possível carregar o resumo da semana.", () => void load(true));
    } finally {
      setLoading(false);
    }
  };

  void load();
}
