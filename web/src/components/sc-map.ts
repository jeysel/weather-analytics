// Componente de mapa coroplético dos 295 municípios de SC (ECharts Map, roam: false,
// classes equilibradas cobrindo [min, max] e contorno com halo acima dos vizinhos — specs 042, 044).

import { attachChartA11y, echarts, setChartOption } from "../charts";
import { fmt1, fmtInt, fmtSigned, slugifyCity } from "../format";
import { buildIntegerPieces, buildRoundedPieces, type MapPiece } from "./map-scale";

export { buildIntegerPieces, buildRoundedPieces, type MapPiece };

export interface SCMapDatum {
  name: string;
  value: number | null;
  extra?: string;
}

export interface RenderSCMapOptions {
  chartId: string;
  legendId?: string;
  data: SCMapDatum[];
  pieces: MapPiece[];
  unit: string;
  signed?: boolean;
  integer?: boolean;
  selectedCity?: string | null;
  ariaLabel: string;
  onSelectCity?: (cityName: string, slug: string) => void;
  navigateOnClick?: boolean;
}

let geoLoaded: Promise<void> | null = null;

export function ensureSCGeoJSON(): Promise<void> {
  if (geoLoaded !== null) return geoLoaded;
  geoLoaded = fetch("/static/api/sc-municipios.geojson")
    .then((r) => {
      if (!r.ok) throw new Error(`HTTP ${r.status}`);
      return r.json();
    })
    .then((geo) => {
      echarts.registerMap("SC", geo);
    })
    .catch((err) => {
      geoLoaded = null;
      throw err;
    });
  return geoLoaded;
}

export async function renderSCMap(opts: RenderSCMapOptions): Promise<void> {
  await ensureSCGeoJSON();

  const isDark = document.documentElement.dataset.theme === "dark";
  const borderCol = isDark ? "#0F1A18" : "#F5F7F6";
  const haloCol = "#FFFFFF";
  const strokeSel = "#12211E";

  const seriesData = opts.data.map((d) => ({
    name: d.name,
    value: d.value,
    extra: d.extra,
  }));

  const fmtVal = (v: number | null | undefined) => {
    if (v === null || v === undefined || Number.isNaN(v)) return "Sem dado";
    const num = opts.integer ? fmtInt(v) : (opts.signed ? fmtSigned(v) : fmt1(v));
    return `${num}\u00A0${opts.unit}`;
  };

  const series: Record<string, unknown>[] = [
    {
      type: "map",
      map: "SC",
      roam: false,
      aspectScale: 0.88,
      top: 6,
      right: 6,
      bottom: 6,
      left: 6,
      selectedMode: false,
      itemStyle: {
        borderColor: borderCol,
        borderWidth: 0.6,
      },
      emphasis: {
        label: { show: false },
        itemStyle: {
          areaColor: undefined,
          borderColor: strokeSel,
          borderWidth: 1.8,
        },
      },
      data: seriesData,
    },
  ];

  // Contorno do município selecionado acima de todos os vizinhos: halo claro por fora + linha escura por dentro.
  if (opts.selectedCity) {
    const selName = opts.selectedCity;
    const hideOthers = { areaColor: "transparent", borderColor: "transparent", borderWidth: 0 };
    const overlayData = opts.data.map((d) => ({
      name: d.name,
      value: d.name === selName ? 1 : null,
      itemStyle: d.name === selName
        ? { areaColor: "transparent", borderColor: haloCol, borderWidth: 4.5 }
        : hideOthers,
    }));
    const innerData = opts.data.map((d) => ({
      name: d.name,
      value: d.name === selName ? 1 : null,
      itemStyle: d.name === selName
        ? { areaColor: "transparent", borderColor: strokeSel, borderWidth: 2.0 }
        : hideOthers,
    }));
    series.push(
      {
        type: "map",
        map: "SC",
        roam: false,
        aspectScale: 0.88,
        top: 6,
        right: 6,
        bottom: 6,
        left: 6,
        silent: true,
        zlevel: 2,
        itemStyle: hideOthers,
        data: overlayData,
      },
      {
        type: "map",
        map: "SC",
        roam: false,
        aspectScale: 0.88,
        top: 6,
        right: 6,
        bottom: 6,
        left: 6,
        silent: true,
        zlevel: 3,
        itemStyle: hideOthers,
        data: innerData,
      },
    );
  }

  const chart = setChartOption(opts.chartId, {
    tooltip: {
      trigger: "item",
      formatter: (p: { name?: string; value?: number; data?: { extra?: string } }) => {
        const name = p.name ?? "";
        const val = typeof p.value === "number" ? fmtVal(p.value) : "Sem dado";
        const extra = p.data?.extra ? `<br/>${p.data.extra}` : "";
        return `<strong>${name}</strong><br/>${val}${extra}`;
      },
    },
    visualMap: {
      type: "piecewise",
      seriesIndex: 0,
      show: false,
      pieces: opts.pieces,
      outOfRange: { color: isDark ? "#23332F" : "#E1E7E5" },
    },
    series,
  });

  if (chart !== null) {
    chart.off("click");
    chart.on("click", (params: { name?: string }) => {
      if (!params.name) return;
      const slug = slugifyCity(params.name);
      if (opts.onSelectCity) {
        opts.onSelectCity(params.name, slug);
      } else if (opts.navigateOnClick !== false) {
        window.location.href = `/cidades/${slug}`;
      }
    });
  }

  if (opts.legendId !== undefined) {
    const legEl = document.getElementById(opts.legendId);
    if (legEl !== null) {
      legEl.replaceChildren();
      for (const p of opts.pieces) {
        const item = document.createElement("span");
        item.className = "legend-item";
        const sw = document.createElement("span");
        sw.className = "legend-swatch";
        sw.setAttribute("aria-hidden", "true");
        sw.style.background = p.color;
        item.appendChild(sw);
        item.appendChild(document.createTextNode(p.label));
        legEl.appendChild(item);
      }
    }
  }

  const sorted = [...opts.data]
    .filter((d): d is SCMapDatum & { value: number } => d.value !== null)
    .sort((a, b) => b.value - a.value);
  attachChartA11y(
    opts.chartId,
    opts.ariaLabel,
    ["Município", `Valor (${opts.unit})`],
    sorted.slice(0, 20).map((d) => [
      d.name,
      opts.integer ? fmtInt(d.value) : (opts.signed ? fmtSigned(d.value) : fmt1(d.value)),
    ]),
  );
}
