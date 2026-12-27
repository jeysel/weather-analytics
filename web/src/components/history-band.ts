// Gráfico de série de 30 dias com faixa histórica (mín–máx) e média tracejada (spec 042).

import { attachChartA11y, setChartOption } from "../charts";
import { fmt1, formatarDataISO, formatarDiaMesISO } from "../format";

export interface HistoryBandPoint {
  date: string;
  atual: number | null;
  hist_min: number | null;
  hist_max: number | null;
  hist_media: number | null;
}

export function renderHistoryBand(
  chartId: string,
  points: HistoryBandPoint[],
  anosLabel: string,
): void {
  if (points.length === 0) return;

  const isDark = document.documentElement.dataset.theme === "dark";
  const colorActual = isDark ? "#F0805F" : "#A8321C";
  const colorTypical = isDark ? "#8FA39E" : "#5F736E";
  const colorBand = isDark ? "#2C403B" : "#CBD6D3";

  const dates = points.map((p) => formatarDiaMesISO(p.date));
  const hasBand = points.some((p) => p.hist_min !== null && p.hist_max !== null);

  const allVals: number[] = [];
  for (const p of points) {
    if (p.atual !== null) allVals.push(p.atual);
    if (p.hist_min !== null) allVals.push(p.hist_min);
    if (p.hist_max !== null) allVals.push(p.hist_max);
  }
  const yMin = allVals.length > 0 ? Math.floor(Math.min(...allVals) - 1) : undefined;
  const yMax = allVals.length > 0 ? Math.ceil(Math.max(...allVals) + 1) : undefined;

  const series: Record<string, unknown>[] = [];
  if (hasBand) {
    // Faixa min–max via empilhamento de base transparente + amplitude
    series.push(
      {
        name: "Base histórica",
        type: "line",
        stack: "hist-band",
        symbol: "none",
        lineStyle: { opacity: 0 },
        areaStyle: { opacity: 0 },
        tooltip: { show: false },
        data: points.map((p) => p.hist_min),
      },
      {
        name: `Faixa ${anosLabel}`,
        type: "line",
        stack: "hist-band",
        symbol: "none",
        lineStyle: { opacity: 0 },
        areaStyle: { color: colorBand, opacity: 0.9 },
        tooltip: { show: false },
        data: points.map((p) =>
          p.hist_min !== null && p.hist_max !== null ? Number((p.hist_max - p.hist_min).toFixed(1)) : null,
        ),
      },
      {
        name: `Média ${anosLabel}`,
        type: "line",
        symbol: "none",
        lineStyle: { color: colorTypical, width: 1.6, type: "dashed" },
        itemStyle: { color: colorTypical },
        data: points.map((p) => p.hist_media),
      },
    );
  }

  const lastIdx = points.length - 1;
  series.push({
    name: "Atual",
    type: "line",
    symbol: "circle",
    symbolSize: (_val: unknown, params: { dataIndex: number }) => (params.dataIndex === lastIdx ? 8 : 0),
    showAllSymbol: true,
    lineStyle: { color: colorActual, width: 3 },
    itemStyle: { color: colorActual },
    label: {
      show: true,
      position: "right",
      formatter: (p: { dataIndex: number; value: number }) =>
        p.dataIndex === lastIdx ? fmt1(p.value) : "",
      color: colorActual,
      fontWeight: 700,
      fontSize: 14,
    },
    data: points.map((p) => p.atual),
  });

  setChartOption(chartId, {
    tooltip: {
      trigger: "axis",
      formatter: (params: { dataIndex: number }[]) => {
        const idx = params[0]?.dataIndex;
        if (idx === undefined) return "";
        const pt = points[idx];
        if (!pt) return "";
        const lines = [`<strong>${formatarDataISO(pt.date)}</strong>`];
        lines.push(`Atual: <strong>${fmt1(pt.atual)} °C</strong>`);
        if (pt.hist_media !== null) lines.push(`Média (${anosLabel}): ${fmt1(pt.hist_media)} °C`);
        if (pt.hist_min !== null && pt.hist_max !== null) {
          lines.push(`Faixa (${anosLabel}): ${fmt1(pt.hist_min)} a ${fmt1(pt.hist_max)} °C`);
        }
        return lines.join("<br/>");
      },
    },
    grid: { left: 44, right: 56, top: 18, bottom: 32 },
    xAxis: {
      type: "category",
      data: dates,
      boundaryGap: false,
    },
    yAxis: {
      type: "value",
      min: yMin,
      max: yMax,
      axisLabel: {
        formatter: (v: number) => fmt1(v).replace(",0", ""),
      },
    },
    series,
  });

  const last = points[lastIdx];
  const summary = last
    ? `Série de média das máximas diárias dos últimos ${points.length} dias. Em ${formatarDataISO(last.date)}, marcou ${fmt1(last.atual)} °C.`
    : "Série diária de temperatura máxima.";

  attachChartA11y(
    chartId,
    summary,
    ["Data", "Atual (°C)", `Média ${anosLabel} (°C)`, `Mínimo ${anosLabel} (°C)`, `Máximo ${anosLabel} (°C)`],
    points.map((p) => [
      formatarDataISO(p.date),
      fmt1(p.atual),
      fmt1(p.hist_media),
      fmt1(p.hist_min),
      fmt1(p.hist_max),
    ]),
  );
}
