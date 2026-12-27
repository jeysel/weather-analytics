// Atualiza os dados de dia fechado e cobertura no rodapé compartilhado (spec 043).

import { fmt1, fmtInt, formatarDataISO } from "./format";

interface PipelineHealth {
  last_date: string | null;
  cities_on_last_date: number;
  total_expected_cities: number;
  coverage_pct: number;
  missing_days: number;
}

export function initFooterHealth(): void {
  const closedEl = document.getElementById("footer-closed-day");
  const covEl = document.getElementById("footer-coverage");
  if (closedEl === null && covEl === null) return;

  void fetch("/api/v1/ref/pipeline-health")
    .then((r) => (r.ok ? r.json() : null))
    .then((h: PipelineHealth | null) => {
      if (h === null || h.last_date === null) return;
      if (closedEl !== null) {
        closedEl.replaceChildren();
        const strong = document.createElement("strong");
        strong.textContent = `Dados fechados até ${formatarDataISO(h.last_date)}. `;
        closedEl.appendChild(strong);
        closedEl.appendChild(
          document.createTextNode(
            "O dia em andamento entra apenas na próxima carga após o fechamento.",
          ),
        );
      }
      if (covEl !== null) {
        covEl.replaceChildren();
        const strong = document.createElement("strong");
        strong.textContent = `Histórico ${fmt1(h.coverage_pct)}% completo. `;
        covEl.appendChild(strong);
        const missingTxt =
          h.missing_days > 0
            ? `Faltam ${fmtInt(h.missing_days)} dias sem registro no período histórico.`
            : "Sem dias inteiros ausentes no período histórico.";
        covEl.appendChild(
          document.createTextNode(
            `${missingTxt} Último dia com ${fmtInt(h.cities_on_last_date)} de ${fmtInt(h.total_expected_cities)} municípios.`,
          ),
        );
      }
    })
    .catch(() => {
      // Mantém texto padrão do rodapé em caso de erro de rede.
    });
}
