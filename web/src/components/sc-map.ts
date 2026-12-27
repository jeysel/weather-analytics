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

function niceStep(rawStep: number): number {
  if (rawStep <= 0 || !Number.isFinite(rawStep)) return 1;
  const candidates = [0.5, 1, 2, 2.5, 5, 10, 15, 20, 25, 30, 50, 75, 100, 150, 200, 250, 500];
  for (const c of candidates) {
    if (c >= rawStep) return c;
  }
  return Math.ceil(rawStep / 100) * 100;
}

function fmtCut(v: number, signed: boolean): string {
  const rounded = Math.abs(v - Math.round(v)) < 1e-6 ? Math.round(v) : Number(v.toFixed(1));
  const absTxt = String(Math.abs(rounded)).replace(".", ",");
  if (!signed) return rounded < 0 ? `−${absTxt}` : absTxt;
  if (rounded > 0) return `+${absTxt}`;
  if (rounded < 0) return `−${absTxt}`;
  return "0";
}

// Calcula 5 classes arredondadas a partir dos dados exibidos (spec 042).
export function buildRoundedPieces(
  values: (number | null | undefined)[],
  colors: readonly string[],
  unit: string,
  opts: { signed?: boolean; floorZero?: boolean } = {},
): MapPiece[] {
  const valid = values
    .filter((v): v is number => typeof v === "number" && Number.isFinite(v))
    .sort((a, b) => a - b);

  const signed = opts.signed === true;
  if (valid.length === 0) {
    return [
      { lt: 1, label: `menos de 1`, color: colors[0] ?? "#E3EEF3" },
      { gte: 1, lt: 2, label: `1 a 2`, color: colors[1] ?? "#B4D2E2" },
      { gte: 2, lt: 3, label: `2 a 3`, color: colors[2] ?? "#74A9C9" },
      { gte: 3, lt: 4, label: `3 a 4`, color: colors[3] ?? "#33779F" },
      { gte: 4, label: `4 ou mais\u00A0${unit}`, color: colors[4] ?? "#10405F" },
    ];
  }

  if (signed) {
    const p95 = Math.max(Math.abs(valid[0]!), Math.abs(valid[valid.length - 1]!));
    const step = niceStep(Math.max(0.5, p95 / 2.2));
    const c1 = -step * 2;
    const c2 = -step;
    const c3 = step;
    const c4 = step * 2;
    return [
      { lt: c1, label: `abaixo de ${fmtCut(c1, true)}`, color: colors[0]! },
      { gte: c1, lt: c2, label: `${fmtCut(c1, true)} a ${fmtCut(c2, true)}`, color: colors[1]! },
      { gte: c2, lte: c3, label: `${fmtCut(c2, true)} a ${fmtCut(c3, true)}`, color: colors[2]! },
      { gt: c3, lte: c4, label: `${fmtCut(c3, true)} a ${fmtCut(c4, true)}`, color: colors[3]! },
      { gt: c4, label: `acima de ${fmtCut(c4, true)}\u00A0${unit}`, color: colors[4]! },
    ];
  }

  // Usa percentis 10–90 para evitar que um único extremo comprima todos os 295 municípios.
  const lo = valid[Math.floor(valid.length * 0.1)]!;
  const hi = valid[Math.min(valid.length - 1, Math.floor(valid.length * 0.9))]!;
  const span = Math.max(2, hi - lo);
  const step = niceStep(span / 4);
  let start = Math.floor(lo / step) * step;
  if (opts.floorZero && start < 0) start = 0;
  if (opts.floorZero && start === 0) start = step;

  const c1 = start;
  const c2 = Number((c1 + step).toFixed(2));
  const c3 = Number((c2 + step).toFixed(2));
  const c4 = Number((c3 + step).toFixed(2));

  return [
    { lt: c1, label: `menos de ${fmtCut(c1, false)}`, color: colors[0]! },
    { gte: c1, lt: c2, label: `${fmtCut(c1, false)} a ${fmtCut(c2, false)}`, color: colors[1]! },
    { gte: c2, lt: c3, label: `${fmtCut(c2, false)} a ${fmtCut(c3, false)}`, color: colors[2]! },
    { gte: c3, lt: c4, label: `${fmtCut(c3, false)} a ${fmtCut(c4, false)}`, color: colors[3]! },
    { gte: c4, label: `${fmtCut(c4, false)} ou mais\u00A0${unit}`, color: colors[4]! },
  ];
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
      : `${opts.signed ? fmtSigned(v) : fmt1(v)}\u00A0${opts.unit}`;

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
