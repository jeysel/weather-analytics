// Componente de mapa coroplético dos 295 municípios de SC (ECharts Map, roam: false, classes fixas).

import { attachChartA11y, echarts, setChartOption } from "../charts";
import { fmt1, fmtSigned, slugifyCity } from "../format";

export interface MapPiece {
  min?: number;
  max?: number;
  lt?: number;
  gt?: number;
  lte?: number;
  gte?: number;
  label: string;
  color: string;
}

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
  const strokeSel = isDark ? "#E8EFED" : "#12211E";

  const seriesData = opts.data.map((d) => {
    const isSel = opts.selectedCity !== null && opts.selectedCity !== undefined && d.name === opts.selectedCity;
    return {
      name: d.name,
      value: d.value,
      extra: d.extra,
      itemStyle: isSel
        ? { borderColor: strokeSel, borderWidth: 2.5, shadowBlur: 0 }
        : undefined,
    };
  });

  const fmtVal = (v: number | null | undefined) =>
    v === null || v === undefined || Number.isNaN(v)
      ? "Sem dado"
      : `${opts.signed ? fmtSigned(v) : fmt1(v)} ${opts.unit}`;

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
      show: false,
      pieces: opts.pieces,
      outOfRange: { color: isDark ? "#23332F" : "#E1E7E5" },
    },
    series: [
      {
        type: "map",
        map: "SC",
        roam: false,
        aspectScale: 0.88,
        layoutCenter: ["50%", "50%"],
        layoutSize: "98%",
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
            borderWidth: 1.6,
          },
        },
        data: seriesData,
      },
    ],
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

  // Tabela acessível resumida (top 20 ordenados por valor)
  const sorted = [...opts.data]
    .filter((d): d is SCMapDatum & { value: number } => d.value !== null)
    .sort((a, b) => b.value - a.value);
  attachChartA11y(
    opts.chartId,
    opts.ariaLabel,
    ["Município", `Valor (${opts.unit})`],
    sorted.slice(0, 20).map((d) => [d.name, opts.signed ? fmtSigned(d.value) : fmt1(d.value)]),
  );
}
