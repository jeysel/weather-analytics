// Página Alertas ("/alertas"): apenas eventos extremos por padrão, opção "Incluir desvios da média"
// na URL, contagem em linha por tipo (sem gráfico de barras) e lista paginada (spec 044).

import { setPageMetaDate } from "../components/page-header";
import { mountPeriodControl } from "../components/period-control";
import { clearState, createLoadingFeedback, renderEmptyState, renderErrorState } from "../components/states";
import { renderTable } from "../components/table";
import { fmt1, fmtInt, fmtSigned, formatarDataISO, slugifyCity } from "../format";
import { EXTREME_ALERT_TYPES } from "../labels";
import { createRequestController, isAbortError, onUrlPop, readUrlParams, syncUrlParams } from "../url-state";

interface PorTipoRow {
  alert_type: string;
  alert_type_pt: string;
  severity: string;
  qtd: number;
}

interface AlertaRecente {
  date: string;
  city_name: string;
  mesoregion: string | null;
  alert_type: string;
  alert_type_pt: string;
  severity: string;
  severity_pt: string;
  temp_max: number | null;
  anomalia: number | null;
  precip: number | null;
  vento_max: number | null;
  uv_index_max: number | null;
}

interface RecentesResp {
  total: number;
  rows: AlertaRecente[];
}

const PAGE_SIZE = 20;

export function initAlertas(): void {
  const mesoSelect = document.getElementById("alertas-meso") as HTMLSelectElement | null;
  const sevSelect = document.getElementById("alertas-gravidade") as HTMLSelectElement | null;
  const desviosChk = document.getElementById("alertas-desvios") as HTMLInputElement | null;
  const stateEl = document.getElementById("alertas-state");
  const countsEl = document.getElementById("alertas-contagens");
  const prevBtn = document.getElementById("alertas-prev") as HTMLButtonElement | null;
  const nextBtn = document.getElementById("alertas-next") as HTMLButtonElement | null;
  const reqCtrl = createRequestController();

  const initParams = readUrlParams();
  let days = [7, 30, 60].includes(Number(initParams.get("days"))) ? Number(initParams.get("days")) : 7;
  let meso = initParams.get("meso") ?? "Todas";
  let severity = initParams.get("severity") ?? "";
  let includeDesvios = initParams.get("desvios") === "1";
  let offset = Math.max(0, Number(initParams.get("offset")) || 0);

  if (sevSelect) sevSelect.value = severity;
  if (desviosChk) desviosChk.checked = includeDesvios;

  const syncURL = (mode: "push" | "replace" = "push") => {
    syncUrlParams(
      {
        days: String(days),
        meso: meso === "Todas" ? null : meso,
        severity: severity || null,
        desvios: includeDesvios ? "1" : null,
        offset: offset > 0 ? String(offset) : null,
      },
      mode,
    );
  };

  const periodCtrl = mountPeriodControl(document.getElementById("alertas-periodo"), {
    options: [7, 30, 60],
    initial: days,
    onChange: (d) => {
      days = d;
      offset = 0;
      syncURL();
      void loadAll();
    },
  });

  const renderCountsStrip = (rows: PorTipoRow[]) => {
    if (!countsEl) return;
    countsEl.replaceChildren();
    const filtered = includeDesvios ? rows : rows.filter((r) => EXTREME_ALERT_TYPES.has(r.alert_type));
    const totals = new Map<string, number>();
    for (const r of filtered) {
      totals.set(r.alert_type_pt, (totals.get(r.alert_type_pt) ?? 0) + r.qtd);
    }
    if (totals.size === 0) {
      const span = document.createElement("span");
      span.className = "caption";
      span.textContent = includeDesvios
        ? `Nenhum alerta nos últimos ${days} dias.`
        : `Nenhum evento extremo nos últimos ${days} dias.`;
      countsEl.appendChild(span);
      return;
    }
    for (const [label, qtd] of totals) {
      const item = document.createElement("div");
      item.className = "alert-count-item";
      const val = document.createElement("strong");
      val.textContent = fmtInt(qtd);
      const txt = document.createElement("span");
      txt.textContent = label;
      item.append(val, txt);
      countsEl.appendChild(item);
    }
  };

  const mainEl = document.getElementById("alertas-main");
  const loading = createLoadingFeedback(mainEl);
  const loadAll = async () => {
    const req = reqCtrl.begin((busy) => loading.setBusy(busy));
    const { signal } = req;
    const qs = new URLSearchParams({ days: String(days) });
    if (meso !== "Todas") qs.set("meso", meso);
    if (severity !== "") qs.set("severity", severity);

    const qsRec = new URLSearchParams(qs);
    qsRec.set("limit", includeDesvios ? String(PAGE_SIZE) : "100");
    qsRec.set("offset", includeDesvios ? String(offset) : "0");

    try {
      const [metaRes, tipoRes, recRes] = await Promise.all([
        fetch("/api/v1/ref/daily-meta", { signal }),
        fetch(`/api/v1/alertas/por-tipo?${qs.toString()}`, { signal }),
        fetch(`/api/v1/alertas/recentes?${qsRec.toString()}`, { signal }),
      ]);
      if (!tipoRes.ok || !recRes.ok) throw new Error("Falha ao consultar alertas");
      clearState(stateEl);

      if (metaRes.ok) {
        const meta = (await metaRes.json()) as { max_date: string | null };
        setPageMetaDate("alertas-caption", meta.max_date);
      } else {
        const cap = document.getElementById("alertas-caption");
        if (cap) cap.textContent = "Dados diários fechados";
      }

      const tipos = (await tipoRes.json()) as { rows: PorTipoRow[] };
      renderCountsStrip(tipos.rows);

      const recentes = (await recRes.json()) as RecentesResp;
      const visibleRows = includeDesvios
        ? recentes.rows
        : recentes.rows.filter((r) => EXTREME_ALERT_TYPES.has(r.alert_type)).slice(offset, offset + PAGE_SIZE);
      const totalCount = includeDesvios
        ? recentes.total
        : recentes.rows.filter((r) => EXTREME_ALERT_TYPES.has(r.alert_type)).length;

      const tableEl = document.getElementById("tabela-alertas-recentes") as HTMLTableElement | null;
      const emptyRec = document.getElementById("msg-recentes-vazio");
      const metaEl = document.getElementById("alertas-lista-meta");

      if (metaEl) {
        if (totalCount === 0) {
          metaEl.textContent = includeDesvios
            ? `Nenhum alerta nos últimos ${days} dias.`
            : `Nenhum evento extremo nos últimos ${days} dias.`;
        } else {
          const start = offset + 1;
          const end = Math.min(offset + visibleRows.length, totalCount);
          metaEl.innerHTML =
            `Exibindo ${fmtInt(start)} a ${fmtInt(end)} de ${fmtInt(totalCount)} alertas. ` +
            `<a href="/metodologia">Como calculamos</a>`;
        }
      }

      if (tableEl) {
        const ok = renderTable(
          tableEl,
          visibleRows.map((r) => ({
            cells: [
              formatarDataISO(r.date),
              { text: r.city_name, href: `/cidades/${slugifyCity(r.city_name)}` },
              r.mesoregion ?? "—",
              r.alert_type_pt,
              { text: r.severity_pt, className: `sev-tag sev-tag--${r.severity}` },
              fmt1(r.temp_max),
              fmtSigned(r.anomalia),
              fmt1(r.precip),
              fmt1(r.vento_max),
              r.uv_index_max !== null ? fmtInt(r.uv_index_max) : "—",
            ],
          })),
          {
            onEmpty: () =>
              renderEmptyState(
                emptyRec,
                includeDesvios
                  ? `Nenhum alerta nos últimos ${days} dias.`
                  : `Nenhum evento extremo nos últimos ${days} dias.`,
              ),
          },
        );
        if (ok) clearState(emptyRec);
      }

      if (prevBtn) prevBtn.hidden = offset <= 0;
      if (nextBtn) nextBtn.hidden = offset + PAGE_SIZE >= totalCount;
    } catch (err) {
      if (isAbortError(err) || !req.isCurrent()) return;
      const cap = document.getElementById("alertas-caption");
      if (cap && cap.textContent?.startsWith("Carregando")) cap.textContent = "Dados diários fechados";
      renderErrorState(stateEl, "Não foi possível carregar os alertas.", () => void loadAll());
    } finally {
      req.finish();
    }
  };

  void fetch("/api/v1/ref/mesorregioes")
    .then((r) => (r.ok ? r.json() : []))
    .then((mesos: string[]) => {
      if (!mesoSelect) return;
      for (const m of mesos) {
        const opt = document.createElement("option");
        opt.value = m;
        opt.textContent = m;
        mesoSelect.appendChild(opt);
      }
      if ([...mesoSelect.options].some((o) => o.value === meso)) mesoSelect.value = meso;
    });

  mesoSelect?.addEventListener("change", () => { meso = mesoSelect.value; offset = 0; syncURL(); void loadAll(); });
  sevSelect?.addEventListener("change", () => { severity = sevSelect.value; offset = 0; syncURL(); void loadAll(); });
  desviosChk?.addEventListener("change", () => { includeDesvios = desviosChk.checked; offset = 0; syncURL(); void loadAll(); });
  prevBtn?.addEventListener("click", () => { offset = Math.max(0, offset - PAGE_SIZE); syncURL(); void loadAll(); });
  nextBtn?.addEventListener("click", () => { offset += PAGE_SIZE; syncURL(); void loadAll(); });

  onUrlPop((params) => {
    const d = Number(params.get("days"));
    days = [7, 30, 60].includes(d) ? d : 7;
    meso = params.get("meso") ?? "Todas";
    severity = params.get("severity") ?? "";
    includeDesvios = params.get("desvios") === "1";
    offset = Math.max(0, Number(params.get("offset")) || 0);
    periodCtrl.setValue(days);
    if (mesoSelect) mesoSelect.value = meso;
    if (sevSelect) sevSelect.value = severity;
    if (desviosChk) desviosChk.checked = includeDesvios;
    void loadAll();
  });

  void loadAll();
}
