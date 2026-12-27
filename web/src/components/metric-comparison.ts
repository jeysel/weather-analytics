// Indicador com comparação histórica (padrão editorial da Home e páginas de município).

export interface MetricComparisonItem {
  label: string;
  value: string;
  delta?: string;
  deltaTone?: "hot" | "cold" | "rain" | "neutral";
  subtext?: string;
}

export function renderMetricStrip(
  container: HTMLElement | null,
  items: MetricComparisonItem[],
): void {
  if (container === null) return;
  container.replaceChildren();
  for (const item of items) {
    const div = document.createElement("div");
    div.className = "kpi-item";

    const label = document.createElement("div");
    label.className = "kpi-item__label";
    label.textContent = item.label;
    div.appendChild(label);

    const row = document.createElement("div");
    row.className = "kpi-item__row";

    const val = document.createElement("span");
    val.className = "kpi-item__value";
    val.textContent = item.value;
    row.appendChild(val);

    if (item.delta !== undefined && item.delta !== "") {
      const d = document.createElement("span");
      d.className = `kpi-item__delta delta--${item.deltaTone ?? "neutral"}`;
      d.textContent = item.delta;
      row.appendChild(d);
    }
    div.appendChild(row);

    if (item.subtext !== undefined && item.subtext !== "") {
      const sub = document.createElement("div");
      sub.className = "kpi-item__sub";
      sub.textContent = item.subtext;
      div.appendChild(sub);
    }

    container.appendChild(div);
  }
}
