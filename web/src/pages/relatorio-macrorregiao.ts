// Página Relatório por Macrorregião (specs 040, 042, 043).

import { setPageMetaDate } from "../components/page-header";
import { mountPeriodControl } from "../components/period-control";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
import { downloadCSV, renderTable, type RowDef } from "../components/table";
import { fmt1, fmtInt, fmtN } from "../format";
import { createRequestController, isAbortError, readUrlParams, syncUrlParams } from "../url-state";

interface MacroRow {
  mesoregion: string;
  municipios: number;
  temp_max_media: number | null;
  temp_min_media: number | null;
  precip_media: number | null;
  precip_acumulada: number | null;
  precip_acumulada_media: number | null;
  alertas: number;
}

interface MacroResponse {
  rows: MacroRow[];
  total_geral: MacroRow | null;
}

const VALID_PERIODS = [7, 30, 90];

function parseDias(raw: string | null): number {
  const n = Number.parseInt(raw ?? "", 10);
  if (Number.isNaN(n)) return 30;
  return Math.min(365, Math.max(7, n));
}

function rowToCells(nome: string, r: MacroRow): string[] {
  return [
    nome,
    fmtInt(r.municipios),
    fmt1(r.temp_max_media),
    fmt1(r.temp_min_media),
    fmtN(r.precip_media, 2),
    fmt1(r.precip_acumulada_media),
    fmtInt(r.alertas),
  ];
}

export function initRelatorioMacrorregiao(): void {
  const periodHost = document.getElementById("macro-periodo");
  const tabela = document.getElementById("tabela-macro") as HTMLTableElement | null;
  const stateEl = document.getElementById("macro-state");
  const captionEl = document.getElementById("macro-caption");
  const acoesEl = document.getElementById("macro-acoes");
  const csvBtn = document.getElementById("btn-exportar-csv") as HTMLButtonElement | null;
  const shareBtn = document.getElementById("btn-compartilhar") as HTMLAnchorElement | null;

  if (!periodHost || !tabela || !stateEl) return;

  const ctrl = createRequestController();
  let currentDias = parseDias(readUrlParams().get("dias"));
  let lastDados: MacroResponse | null = null;

  const periodCtrl = mountPeriodControl(periodHost, {
    options: VALID_PERIODS,
    initial: VALID_PERIODS.includes(currentDias) ? currentDias : 30,
    onChange: (dias) => {
      currentDias = dias;
      void carregar(dias, true);
    },
  });

  async function carregar(dias: number, pushHistory: boolean): Promise<void> {
    syncUrlParams({ dias: String(dias) }, pushHistory ? "push" : "replace");
    if (acoesEl) acoesEl.hidden = true;
    tabela!.hidden = true;
    renderSkeleton(stateEl!, 8);

    const signal = ctrl.nextSignal();
    try {
      const resp = await fetch(`/api/v1/relatorio-macrorregiao/dados?dias=${dias}`, { signal });
      if (!resp.ok) {
        renderErrorState(stateEl!, `Não foi possível carregar o relatório (HTTP ${resp.status}).`, () => {
          void carregar(dias, false);
        });
        return;
      }
      const dados = (await resp.json()) as MacroResponse;
      lastDados = dados;

      if (captionEl) {
        captionEl.hidden = false;
        captionEl.textContent = `Janela dos últimos ${dias} dias fechados · Chuva acumulada expressa como média por município.`;
      }

      const rows: RowDef[] = dados.rows.map((r) => ({ cells: rowToCells(r.mesoregion, r) }));
      if (dados.total_geral) {
        rows.push({ cells: rowToCells("Total Geral", dados.total_geral), variant: "total" });
      }

      clearState(stateEl!);
      const ok = renderTable(tabela!, rows, {
        onEmpty: () => {
          renderEmptyState(stateEl!, "Sem dados disponíveis para o período selecionado.");
        },
      });

      if (acoesEl) acoesEl.hidden = !ok;
      if (ok && shareBtn) {
        const shareUrl = `${window.location.origin}/relatorio-macrorregiao?dias=${dias}`;
        const msg = `Panorama por macrorregião em Santa Catarina — últimos ${dias} dias: ${shareUrl}`;
        shareBtn.href = `https://wa.me/?text=${encodeURIComponent(msg)}`;
      }
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl!, "Falha de rede ao consultar o relatório por macrorregião.", () => {
        void carregar(dias, false);
      });
    }
  }

  if (csvBtn) {
    csvBtn.addEventListener("click", () => {
      if (!lastDados) return;
      const csvRows: (string | number | null)[][] = lastDados.rows.map((r) => [
        r.mesoregion,
        r.municipios,
        r.temp_max_media,
        r.temp_min_media,
        r.precip_media,
        r.precip_acumulada_media,
        r.alertas,
      ]);
      if (lastDados.total_geral) {
        const t = lastDados.total_geral;
        csvRows.push([
          "Total Geral",
          t.municipios,
          t.temp_max_media,
          t.temp_min_media,
          t.precip_media,
          t.precip_acumulada_media,
          t.alertas,
        ]);
      }
      downloadCSV(
        [
          "Macrorregião",
          "Municípios",
          "Máxima média (°C)",
          "Mínima média (°C)",
          "Chuva diária média (mm)",
          "Chuva acumulada média/município (mm)",
          "Alertas",
        ],
        csvRows,
        `weather-analytics-macrorregiao-${currentDias}d.csv`,
      );
    });
  }

  window.addEventListener("popstate", () => {
    currentDias = parseDias(readUrlParams().get("dias"));
    if (VALID_PERIODS.includes(currentDias)) periodCtrl.setValue(currentDias);
    void carregar(currentDias, false);
  });

  void (async () => {
    try {
      const metaResp = await fetch("/api/v1/ref/daily-meta");
      if (metaResp.ok) {
        const meta = (await metaResp.json()) as { max_date: string | null };
        setPageMetaDate("rel-macro-meta", meta.max_date);
      }
    } catch {
      // mantém texto padrão
    }
  })();

  void carregar(currentDias, false);
}
