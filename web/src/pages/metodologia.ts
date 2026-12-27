// Página Metodologia — carrega a sazonalidade com período dinâmico da API (specs 040, 043).

import { setPageMetaDate } from "../components/page-header";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
import { renderTable, type RowDef } from "../components/table";
import { fmt1, fmtInt, fmtN, formatarDataISO } from "../format";

const ESTACAO_PT: Record<string, string> = {
  summer: "Verão",
  autumn: "Outono",
  winter: "Inverno",
  spring: "Primavera",
  Verão: "Verão",
  Outono: "Outono",
  Inverno: "Inverno",
  Primavera: "Primavera",
};

function labelEstacao(raw: string): string {
  return ESTACAO_PT[raw] ?? raw;
}

interface SazonalRow {
  estacao: string;
  temp_max_media: number | null;
  temp_media: number | null;
  temp_min_media: number | null;
  amplitude_media: number | null;
  precip_media_dia: number | null;
  first_date: string | null;
  last_date: string | null;
  days_count: number | null;
}

interface SazonalResponse {
  rows: SazonalRow[];
}

export function initMetodologia(): void {
  const periodoEl = document.getElementById("sazonal-periodo");
  const stateEl = document.getElementById("sazonal-state");
  const tabela = document.getElementById("tabela-sazonal") as HTMLTableElement | null;

  void (async () => {
    try {
      const metaResp = await fetch("/api/v1/ref/daily-meta");
      if (metaResp.ok) {
        const meta = (await metaResp.json()) as { max_date: string | null };
        setPageMetaDate("metodologia-meta", meta.max_date);
      }
    } catch {
      // mantém texto padrão
    }
  })();

  if (!stateEl || !tabela) return;

  async function carregarSazonal(): Promise<void> {
    tabela!.hidden = true;
    renderSkeleton(stateEl!, 4);
    try {
      const resp = await fetch("/api/v1/temperatura/sazonal");
      if (!resp.ok) {
        if (periodoEl) periodoEl.textContent = "";
        renderErrorState(stateEl!, `Não foi possível carregar os dados sazonais (HTTP ${resp.status}).`, () => {
          void carregarSazonal();
        });
        return;
      }
      const dados = (await resp.json()) as SazonalResponse;
      const rows: RowDef[] = dados.rows.map((r) => ({
        cells: [
          labelEstacao(r.estacao),
          fmt1(r.temp_max_media),
          fmt1(r.temp_media),
          fmt1(r.temp_min_media),
          fmt1(r.amplitude_media),
          fmtN(r.precip_media_dia, 2),
        ],
      }));

      // Período calculado dinamicamente a partir das colunas retornadas pela API (sem texto fixo).
      const firstDates = dados.rows
        .map((r) => r.first_date)
        .filter((d): d is string => d !== null && d !== "")
        .sort();
      const lastDates = dados.rows
        .map((r) => r.last_date)
        .filter((d): d is string => d !== null && d !== "")
        .sort();
      const totalDays = dados.rows.reduce((acc, r) => acc + (r.days_count ?? 0), 0);

      if (periodoEl) {
        if (firstDates.length > 0 && lastDates.length > 0) {
          const minD = firstDates[0]!;
          const maxD = lastDates[lastDates.length - 1]!;
          const diasTxt = totalDays > 0 ? ` (${fmtInt(totalDays)} dias distribuídos nas estações)` : "";
          periodoEl.textContent =
            `Médias estaduais calculadas sobre o histórico disponível de ${formatarDataISO(minD)} a ${formatarDataISO(maxD)}${diasTxt}.`;
        } else {
          periodoEl.textContent = "Período de referência indisponível no momento.";
        }
      }

      clearState(stateEl!);
      renderTable(tabela!, rows, {
        onEmpty: () => {
          renderEmptyState(stateEl!, "Sem dados sazonais disponíveis no momento.");
        },
      });
    } catch {
      if (periodoEl) periodoEl.textContent = "";
      renderErrorState(stateEl!, "Falha de rede ao consultar a sazonalidade.", () => {
        void carregarSazonal();
      });
    }
  }

  void carregarSazonal();
}
