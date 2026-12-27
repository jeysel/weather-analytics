// Componente de comparação por pontos (dumbbell) para macrorregiões (spec 042).

import { fmt1, fmtSigned } from "../format";

export interface DotComparisonRow {
  label: string;
  atual: number | null;
  tipica: number | null;
  diferenca: number | null;
}

export function renderDotComparison(
  container: HTMLElement | null,
  rows: DotComparisonRow[],
  anosLabel: string,
): void {
  if (container === null) return;
  container.replaceChildren();

  const vals: number[] = [];
  for (const r of rows) {
    if (r.atual !== null) vals.push(r.atual);
    if (r.tipica !== null) vals.push(r.tipica);
  }
  if (vals.length === 0) return;

  const minV = Math.floor(Math.min(...vals) - 1);
  const maxV = Math.ceil(Math.max(...vals) + 1);
  const span = Math.max(1, maxV - minV);
  const pct = (v: number) => Math.max(0, Math.min(100, ((v - minV) / span) * 100));

  const list = document.createElement("div");
  list.className = "dot-list";
  list.setAttribute("role", "list");

  for (const r of rows) {
    const rowEl = document.createElement("div");
    rowEl.className = "dot-row";
    rowEl.setAttribute("role", "listitem");

    const name = document.createElement("span");
    name.textContent = r.label;
    rowEl.appendChild(name);

    const track = document.createElement("span");
    track.className = "dot-track";
    const tipTxt = r.tipica !== null ? `${fmt1(r.tipica)} °C (${anosLabel})` : "sem base histórica";
    const curTxt = r.atual !== null ? `${fmt1(r.atual)} °C atual` : "sem dado atual";
    track.title = `${r.label}: ${tipTxt}; ${curTxt}`;

    if (r.atual !== null && r.tipica !== null) {
      const pTip = pct(r.tipica);
      const pCur = pct(r.atual);
      const left = Math.min(pTip, pCur);
      const width = Math.abs(pCur - pTip);
      const isCool = r.atual < r.tipica;

      const bar = document.createElement("span");
      bar.className = isCool ? "dot-bar dot-bar--cool" : "dot-bar";
      bar.setAttribute("aria-hidden", "true");
      bar.style.left = `${left.toFixed(1)}%`;
      bar.style.width = `${width.toFixed(1)}%`;
      track.appendChild(bar);

      const ptTip = document.createElement("span");
      ptTip.className = "dot-pt dot-pt--typical";
      ptTip.setAttribute("aria-hidden", "true");
      ptTip.style.left = `${pTip.toFixed(1)}%`;
      track.appendChild(ptTip);

      const ptCur = document.createElement("span");
      ptCur.className = isCool ? "dot-pt dot-pt--cool" : "dot-pt dot-pt--current";
      ptCur.setAttribute("aria-hidden", "true");
      ptCur.style.left = `${pCur.toFixed(1)}%`;
      track.appendChild(ptCur);
    } else if (r.atual !== null) {
      const ptCur = document.createElement("span");
      ptCur.className = "dot-pt dot-pt--current";
      ptCur.setAttribute("aria-hidden", "true");
      ptCur.style.left = `${pct(r.atual).toFixed(1)}%`;
      track.appendChild(ptCur);
    }
    rowEl.appendChild(track);

    const delta = document.createElement("span");
    delta.className = "dot-delta";
    if (r.diferenca !== null) {
      delta.textContent = fmtSigned(r.diferenca);
      delta.classList.add(r.diferenca > 0 ? "delta--hot" : r.diferenca < 0 ? "delta--cold" : "delta--neutral");
    } else {
      delta.textContent = r.atual !== null ? `${fmt1(r.atual)} °C` : "—";
    }
    rowEl.appendChild(delta);

    list.appendChild(rowEl);
  }
  container.appendChild(list);
}
