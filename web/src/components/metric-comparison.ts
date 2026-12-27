// Indicador com comparação histórica e bloco opcional "Pico da semana" na mesma coluna (specs 042, 044).

export interface MetricPeakLine {
  value: string;
  cityName: string;
  cityHref: string;
  date?: string;
  prefix?: string;
}

export interface MetricPeakBlock {
  heading: string;
  primary: MetricPeakLine;
  secondary?: MetricPeakLine;
}

export interface MetricComparisonItem {
  label: string;
  value: string;
  delta?: string;
  deltaTone?: "hot" | "cold" | "rain" | "neutral";
  subtext?: string;
  peak?: MetricPeakBlock;
}

function buildPeakLine(line: MetricPeakLine): HTMLDivElement {
  const wrap = document.createElement("div");
  wrap.className = "kpi-peak__line";

  if (line.prefix) {
    const pref = document.createElement("span");
    pref.className = "kpi-peak__prefix";
    pref.textContent = `${line.prefix}: `;
    wrap.appendChild(pref);
  }

  const val = document.createElement("span");
  val.className = "kpi-peak__value";
  val.textContent = line.value;
  wrap.appendChild(val);

  wrap.appendChild(document.createTextNode(" em "));

  const link = document.createElement("a");
  link.className = "kpi-peak__city";
  link.href = line.cityHref;
  link.textContent = line.cityName;
  wrap.appendChild(link);

  if (line.date) {
    wrap.appendChild(document.createTextNode(` (${line.date})`));
  }
  return wrap;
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

    if (item.peak !== undefined) {
      const peakBox = document.createElement("div");
      peakBox.className = "kpi-peak";

      const head = document.createElement("div");
      head.className = "kpi-peak__head";
      head.textContent = item.peak.heading;
      peakBox.appendChild(head);

      peakBox.appendChild(buildPeakLine(item.peak.primary));
      if (item.peak.secondary) {
        peakBox.appendChild(buildPeakLine(item.peak.secondary));
      }
      div.appendChild(peakBox);
    }

    container.appendChild(div);
  }
}
