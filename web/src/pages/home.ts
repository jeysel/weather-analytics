// Página Home ("/") — contrato visual editorial alimentado por /api/v1/home/resumo (specs 041, 043).

import { bindCityDatalistSearch } from "../components/city-search";
import { renderDotComparison } from "../components/dot-comparison";
import { renderHistoryBand, type HistoryBandPoint } from "../components/history-band";
import { renderMetricStrip, type MetricComparisonItem } from "../components/metric-comparison";
import { renderSCMap, type MapPiece } from "../components/sc-map";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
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

interface HomeMunicipio {
  nome: string;
  slug: string;
  macrorregiao: string;
  temp_max_media: number | null;
  temp_max_tipica: number | null;
  diferenca_temp_max: number | null;
  temp_max_ultimo_dia: number | null;
  precip_semana: number | null;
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
  municipios: HomeMunicipio[];
  macrorregioes: HomeMacro[];
  serie: HistoryBandPoint[];
}

type HomeMetricKey = "temp_max_media" | "diferenca_temp_max" | "precip_semana";

function anosRangeLabel(anos: number[]): string {
  if (anos.length === 0) return "anos anteriores";
  if (anos.length === 1) return String(anos[0]);
  return `${anos[0]} a ${anos[anos.length - 1]}`;
}

function mapPiecesFor(metric: HomeMetricKey): { pieces: MapPiece[]; unit: string; signed: boolean } {
  if (metric === "precip_semana") {
    return {
      unit: "mm",
      signed: false,
      pieces: [
        { lt: 5, label: "menos de 5", color: RAIN_SCALE[0] },
        { gte: 5, lt: 20, label: "5 a 20", color: RAIN_SCALE[1] },
        { gte: 20, lt: 50, label: "20 a 50", color: RAIN_SCALE[2] },
        { gte: 50, lt: 100, label: "50 a 100", color: RAIN_SCALE[3] },
        { gte: 100, label: "100 ou mais mm", color: RAIN_SCALE[4] },
      ],
    };
  }
  if (metric === "diferenca_temp_max") {
    return {
      unit: "°C",
      signed: true,
      pieces: [
        { lt: -3, label: "abaixo de −3", color: DIVERGING_SCALE[0] },
        { gte: -3, lt: -1, label: "−3 a −1", color: DIVERGING_SCALE[1] },
        { gte: -1, lte: 1, label: "−1 a +1", color: DIVERGING_SCALE[2] },
        { gt: 1, lte: 3, label: "+1 a +3", color: DIVERGING_SCALE[3] },
        { gt: 3, label: "acima de +3 °C", color: DIVERGING_SCALE[4] },
      ],
    };
  }
  return {
    unit: "°C",
    signed: false,
    pieces: [
      { lt: 20, label: "menos de 20", color: HEAT_SCALE[0] },
      { gte: 20, lt: 25, label: "20 a 25", color: HEAT_SCALE[1] },
      { gte: 25, lt: 30, label: "25 a 30", color: HEAT_SCALE[2] },
      { gte: 30, lt: 35, label: "30 a 35", color: HEAT_SCALE[3] },
      { gte: 35, label: "35 ou mais °C", color: HEAT_SCALE[4] },
    ],
  };
}

export function initHome(): void {
  const stateEl = document.getElementById("home-state");
  let dataCache: HomeResumo | null = null;
  let activeMetric: HomeMetricKey = "temp_max_media";
  let selectedCity: HomeMunicipio | null = null;

  const setText = (id: string, text: string) => {
    const el = document.getElementById(id);
    if (el !== null) el.textContent = text;
  };

  const renderSpotlight = (city: HomeMunicipio | null, periodoFim: string | null, anosTxt: string) => {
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
    setText("spot-max", `${fmt1(city.temp_max_media)} °C`);
    setText("spot-tipica-label", `Mesma semana, ${anosTxt}`);
    setText("spot-tipica", city.temp_max_tipica !== null ? `${fmt1(city.temp_max_tipica)} °C` : "Sem histórico");
    setText("spot-ultimo-label", periodoFim ? `Máxima em ${formatarDiaMesISO(periodoFim)}` : "Máxima no último dia");
    setText("spot-ultimo", `${fmt1(city.temp_max_ultimo_dia)} °C`);
    setText("spot-chuva", `${fmt1(city.precip_semana)} mm`);
  };

  const redrawMap = () => {
    if (dataCache === null) return;
    const cfg = mapPiecesFor(activeMetric);
    const anosTxt = anosRangeLabel(dataCache.anos_comparados);
    void renderSCMap({
      chartId: "home-mapa",
      legendId: "home-mapa-legenda",
      unit: cfg.unit,
      signed: cfg.signed,
      pieces: cfg.pieces,
      selectedCity: selectedCity?.nome ?? null,
      ariaLabel: "Mapa dos 295 municípios de Santa Catarina pelo indicador selecionado",
      data: dataCache.municipios.map((m) => ({
        name: m.nome,
        value: m[activeMetric],
        extra: m.macrorregiao,
      })),
      onSelectCity: (cityName) => {
        const found = dataCache?.municipios.find((m) => m.nome === cityName) ?? null;
        if (found !== null) {
          selectedCity = found;
          renderSpotlight(found, dataCache?.periodo?.fim ?? null, anosTxt);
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
      diffTab.textContent = hasHist ? `Diferença para ${anosTxt}` : "Diferença histórica";
      diffTab.hidden = !hasHist;
      if (!hasHist && activeMetric === "diferenca_temp_max") {
        activeMetric = "temp_max_media";
      }
    }

    // Seleciona destaque inicial (município mais quente da semana ou Florianópolis)
    if (selectedCity === null && d.municipios.length > 0) {
      const sorted = [...d.municipios].sort((a, b) => (b.temp_max_media ?? -999) - (a.temp_max_media ?? -999));
      selectedCity = sorted[0] ?? null;
    }
    renderSpotlight(selectedCity, d.periodo?.fim ?? null, anosTxt);

    // Busca de município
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
            renderSpotlight(found, d.periodo?.fim ?? null, anosTxt);
            redrawMap();
          }
        },
      });
    }

    redrawMap();

    // 3 indicadores estaduais comparados
    const kpis: MetricComparisonItem[] = [
      {
        label: "Máxima média",
        value: `${fmt1(d.estado.temp_max_media.atual)} °C`,
        delta: d.estado.temp_max_media.diferenca !== null ? `${fmtSigned(d.estado.temp_max_media.diferenca)} °C` : undefined,
        deltaTone: (d.estado.temp_max_media.diferenca ?? 0) > 0 ? "hot" : (d.estado.temp_max_media.diferenca ?? 0) < 0 ? "cold" : "neutral",
        subtext: hasHist && d.estado.temp_max_media.tipico !== null
          ? `${fmt1(d.estado.temp_max_media.tipico)} °C na mesma semana, ${anosTxt}`
          : "Sem base histórica suficiente para comparação",
      },
      {
        label: "Mínima média",
        value: `${fmt1(d.estado.temp_min_media.atual)} °C`,
        delta: d.estado.temp_min_media.diferenca !== null ? `${fmtSigned(d.estado.temp_min_media.diferenca)} °C` : undefined,
        deltaTone: (d.estado.temp_min_media.diferenca ?? 0) > 0 ? "hot" : (d.estado.temp_min_media.diferenca ?? 0) < 0 ? "cold" : "neutral",
        subtext: hasHist && d.estado.temp_min_media.tipico !== null
          ? `${fmt1(d.estado.temp_min_media.tipico)} °C na mesma semana, ${anosTxt}`
          : "Sem base histórica suficiente para comparação",
      },
      {
        label: "Chuva acumulada, média por município",
        value: `${fmt1(d.estado.precip_media.atual)} mm`,
        delta: d.estado.precip_media.diferenca_pct !== null && d.estado.precip_media.diferenca_pct !== undefined
          ? fmtPctDelta(d.estado.precip_media.diferenca_pct)
          : undefined,
        deltaTone: "rain",
        subtext: hasHist && d.estado.precip_media.tipico !== null
          ? `${fmt1(d.estado.precip_media.tipico)} mm na mesma semana, ${anosTxt}`
          : "Sem base histórica suficiente para comparação",
      },
    ];
    renderMetricStrip(document.getElementById("home-kpis"), kpis);

    // Série 30 dias com faixa histórica
    setText("home-serie-titulo", d.subtitulo_serie);
    renderHistoryBand("home-serie-chart", d.serie, anosTxt);
    const serieLeg = document.getElementById("home-serie-legenda");
    if (serieLeg !== null) {
      const anoAtual = d.periodo ? d.periodo.fim.slice(0, 4) : "Atual";
      serieLeg.innerHTML =
        `<span class="legend-item"><span class="legend-line" style="background: var(--series-a)" aria-hidden="true"></span>${anoAtual}</span>` +
        (hasHist
          ? `<span class="legend-item"><span class="legend-swatch" style="background: var(--band)" aria-hidden="true"></span>Do menor ao maior valor, ${anosTxt}</span>`
          : "");
    }

    // Macrorregiões (dumbbell)
    setText("home-macro-titulo", d.subtitulo_macrorregioes);
    setText(
      "home-macro-sub",
      hasHist
        ? `Máxima média da semana, em °C: ${anosTxt} (cinza) e atual (destaque)`
        : "Máxima média da semana por macrorregião, em °C",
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

  // Tabs do mapa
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

  const load = async () => {
    renderSkeleton(stateEl, 3, false);
    try {
      const res = await fetch("/api/v1/home/resumo");
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const payload = (await res.json()) as HomeResumo;
      clearState(stateEl);
      if (payload.municipios.length === 0) {
        renderEmptyState(stateEl, "Ainda não há dados fechados disponíveis para compor a semana.");
      }
      renderAll(payload);
    } catch {
      renderErrorState(stateEl, "Não foi possível carregar o resumo da semana.", () => void load());
    }
  };

  void load();
}
