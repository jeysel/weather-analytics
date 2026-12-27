// Wrapper modular do ECharts (tree-shaking) + tema editorial claro/escuro + acessibilidade (spec 042).

import * as echarts from "echarts/core";
import { BarChart, HeatmapChart, LineChart, MapChart, ScatterChart } from "echarts/charts";
import {
  AxisPointerComponent,
  GridComponent,
  LegendComponent,
  TitleComponent,
  TooltipComponent,
  VisualMapComponent,
} from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
import type { ECBasicOption } from "echarts/types/dist/shared";

import { getTheme, onThemeChange, type Theme } from "./theme";

echarts.use([
  BarChart,
  LineChart,
  HeatmapChart,
  ScatterChart,
  MapChart,
  TitleComponent,
  TooltipComponent,
  GridComponent,
  LegendComponent,
  VisualMapComponent,
  AxisPointerComponent,
  CanvasRenderer,
]);

export { echarts };

function cssToken(name: string, fallback: string): string {
  const val = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return val !== "" ? val : fallback;
}

export function prefersReducedMotion(): boolean {
  return window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
}

function buildEditorialTheme(theme: Theme): Record<string, unknown> {
  const dark = theme === "dark";
  const text = cssToken("--text", dark ? "#E8EFED" : "#12211E");
  const secondary = cssToken("--text-secondary", dark ? "#A9BAB6" : "#4A5B57");
  const line = cssToken("--line", dark ? "#2A3B37" : "#D3DBD9");
  const surface = cssToken("--surface", dark ? "#162421" : "#FFFFFF");
  const seriesA = cssToken("--series-a", dark ? "#F0805F" : "#A8321C");
  const seriesB = cssToken("--series-b", dark ? "#7DB8DE" : "#1B5F92");
  const seriesC = cssToken("--series-c", dark ? "#D9B44A" : "#7A5C00");
  const fontFamily = cssToken("--font-sans", '"Archivo Variable", "Helvetica Neue", Arial, sans-serif');

  return {
    color: [seriesA, seriesB, seriesC],
    backgroundColor: "transparent",
    textStyle: {
      fontFamily,
      color: secondary,
      fontSize: 13,
    },
    legend: {
      textStyle: { color: secondary, fontSize: 13 },
    },
    tooltip: {
      backgroundColor: surface,
      borderColor: line,
      borderWidth: 1,
      textStyle: { color: text, fontSize: 13 },
    },
    categoryAxis: {
      axisLine: { lineStyle: { color: line } },
      axisTick: { show: false },
      axisLabel: { color: secondary, fontSize: 13 },
      nameTextStyle: { color: secondary, fontSize: 13 },
      splitLine: { show: false },
    },
    valueAxis: {
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: secondary, fontSize: 13 },
      nameTextStyle: { color: secondary, fontSize: 13 },
      splitLine: { lineStyle: { color: line } },
    },
    visualMap: {
      textStyle: { color: secondary, fontSize: 13 },
    },
    map: {
      itemStyle: {
        areaColor: surface,
        borderColor: line,
      },
    },
  };
}

function registerTheme(theme: Theme): string {
  const name = theme === "dark" ? "editorial-dark" : "editorial-light";
  echarts.registerTheme(name, buildEditorialTheme(theme));
  return name;
}

const trackedCharts = new Set<string>();
const lastOptions = new Map<string, ECBasicOption>();
let listenersBound = false;

function ensureListeners(): void {
  if (listenersBound) return;
  listenersBound = true;

  window.addEventListener("resize", () => {
    for (const id of trackedCharts) {
      const el = document.getElementById(id);
      if (el !== null) echarts.getInstanceByDom(el)?.resize();
    }
  });

  onThemeChange((theme) => {
    const themeName = registerTheme(theme);
    for (const id of trackedCharts) {
      const el = document.getElementById(id);
      if (el === null) continue;
      const existing = echarts.getInstanceByDom(el);
      if (existing === undefined) continue;
      const saved = lastOptions.get(id);
      existing.dispose();
      const fresh = echarts.init(el, themeName);
      if (saved !== undefined) {
        fresh.setOption({ ...saved, animation: !prefersReducedMotion() }, true);
      }
      requestAnimationFrame(() => fresh.resize());
    }
  });
}

export function getChart(id: string): echarts.ECharts | null {
  const el = document.getElementById(id);
  if (el === null) return null;
  ensureListeners();
  trackedCharts.add(id);

  let chart = echarts.getInstanceByDom(el);
  if (chart === undefined) {
    chart = echarts.init(el, registerTheme(getTheme()));
  }
  requestAnimationFrame(() => chart.resize());
  return chart;
}

export function setChartOption(id: string, option: ECBasicOption): echarts.ECharts | null {
  const chart = getChart(id);
  if (chart === null) return null;
  const opt: ECBasicOption = {
    animation: !prefersReducedMotion(),
    ...option,
  };
  lastOptions.set(id, opt);
  chart.setOption(opt, true);
  return chart;
}

export function clearChart(id: string): void {
  lastOptions.delete(id);
  const el = document.getElementById(id);
  if (el === null) return;
  echarts.getInstanceByDom(el)?.clear();
}

// Vincula resumo textual para leitor de tela e tabela equivalente acessível a qualquer gráfico.
export function attachChartA11y(
  chartId: string,
  summaryText: string,
  headers: string[],
  rows: string[][],
): void {
  const container = document.getElementById(chartId);
  if (container === null) return;
  container.setAttribute("role", "img");
  container.setAttribute("aria-label", summaryText);

  const disclosureId = `${chartId}-a11y-table`;
  let details = document.getElementById(disclosureId) as HTMLDetailsElement | null;
  if (details === null) {
    details = document.createElement("details");
    details.id = disclosureId;
    details.className = "data-disclosure";
    const summary = document.createElement("summary");
    summary.textContent = "Ver dados do gráfico em tabela";
    details.appendChild(summary);
    const anchor = container.nextElementSibling?.classList.contains("chart-legend")
      ? container.nextElementSibling
      : container;
    anchor.insertAdjacentElement("afterend", details);
  } else {
    while (details.children.length > 1) {
      details.lastElementChild?.remove();
    }
  }

  const wrap = document.createElement("div");
  wrap.className = "table-wrap";
  const table = document.createElement("table");
  table.className = "data-table";

  const thead = document.createElement("thead");
  const trHead = document.createElement("tr");
  for (const h of headers) {
    const th = document.createElement("th");
    th.textContent = h;
    trHead.appendChild(th);
  }
  thead.appendChild(trHead);
  table.appendChild(thead);

  const tbody = document.createElement("tbody");
  for (const row of rows) {
    const tr = document.createElement("tr");
    row.forEach((cell, idx) => {
      const td = document.createElement("td");
      td.textContent = cell;
      td.dataset.label = headers[idx] ?? "";
      tr.appendChild(td);
    });
    tbody.appendChild(tr);
  }
  table.appendChild(tbody);
  wrap.appendChild(table);
  details.appendChild(wrap);
}
