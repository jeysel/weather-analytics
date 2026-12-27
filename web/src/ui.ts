// Ponte leve para helpers de DOM e ECharts modular (spec 042).

import { clearChart as clearModularChart, getChart, type echarts } from "./charts";
import { initTabs as initModularTabs } from "./components/tabs";

export function byId<T extends HTMLElement>(id: string): T | null {
  return document.getElementById(id) as T | null;
}

export function toggle(node: HTMLElement | null, visible: boolean): void {
  if (node !== null) node.hidden = !visible;
}

export function toggleId(id: string, visible: boolean): void {
  toggle(byId(id), visible);
}

export function setText(id: string, text: string): void {
  const node = byId(id);
  if (node !== null) {
    node.hidden = false;
    node.textContent = text;
  }
}

export function chartFor(id: string): echarts.ECharts | null {
  return getChart(id);
}

export function clearChart(id: string): void {
  clearModularChart(id);
}

export function initTabs(onShow?: (name: string) => void): void {
  initModularTabs(document, onShow);
}
