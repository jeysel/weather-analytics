// Componente de cabeçalho de página (título, achado principal e data do dia fechado).

import { formatarDataISO } from "../format";

export function setPageMetaDate(elId: string, maxDateISO: string | null): void {
  const el = document.getElementById(elId);
  if (el === null) return;
  if (maxDateISO === null) {
    el.textContent = "Sem dados fechados disponíveis.";
    return;
  }
  el.textContent = `Dados fechados até ${formatarDataISO(maxDateISO)}`;
}
