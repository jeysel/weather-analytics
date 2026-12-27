// Página Alertas — municípios afetados, eventos extremos separados de desvios e paginação real (spec 043).

import { attachChartA11y, clearChart, setChartOption } from "../charts";
import { renderMetricStrip } from "../components/metric-comparison";
import { setPageMetaDate } from "../components/page-header";
import { mountPeriodControl } from "../components/period-control";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
import { renderTable } from "../components/table";
import { fmt1, fmtInt, fmtSigned, formatarDataISO, slugifyCity } from "../format";
import { ANOMALY_ALERT_TYPES, EXTREME_ALERT_TYPES, sevColor } from "../labels";
import { createRequestController, isAbortError, onUrlPop, readUrlParams, syncUrlParams } from "../url-state";

interface Resumo {
  total: number;
  critical: number;
  high: number;
  medium: number;
  low: number;
}
interface PorTipoRow {
  alert_type: string;
  alert_type_pt: string;
  severity: string;
  severity_pt: string;
  qtd: number;
}
interface MunicipioRow {
  city_name: string;
  mesoregion: string | null;
  alertas: number;
}
interface RecenteRow {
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
interface RecentesResponse {
  total: number;
  rows: RecenteRow[];
}

const PAGE_SIZE = 20;
const SEV_ORDER = ["critical", "high", "medium", "low"] as const;

export function initAlertas(): void {
  const mesoSelect = document.getElementById("alertas-meso") as HTMLSelectElement | null;
  const sevSelect = document.getElementById("alertas-sev") as HTMLSelectElement | null;
  const stateEl = document.getElementById("alertas-state");
  const prevBtn = document.getElementById("alertas-prev") as HTMLButtonElement | null;
  const nextBtn = document.getElementById("alertas-next") as HTMLButtonElement | null;
  const reqCtrl = createRequestController();

  const initialParams = readUrlParams();
  let days = [7, 30, 60].includes(Number(initialParams.get("days"))) ? Number(initialParams.get("days")) : 7;
  let meso = initialParams.get("meso") ?? "Todas";
  let severity = initialParams.get("severity") ?? "";
  let offset = Math.max(0, Number(initialParams.get("offset")) || 0);

  if (sevSelect !== null) sevSelect.value = severity;

  const syncURL = () => {
    syncUrlParams(
      {
        days: String(days),
        meso: meso === "Todas" ? "" : meso,
        severity,
        offset: offset > 0 ? String(offset) : "",
      },
      "push",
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

  const renderCategoryChart = (chartId: string, emptyId: string, rows: PorTipoRow[], emptyMsg: string) => {
    const emptyEl = document.getElementById(emptyId);
    if (rows.length === 0) {
      clearChart(chartId);
      renderEmptyState(emptyEl, emptyMsg);
      return;
    }
    clearState(emptyEl);

    const isDark = document.documentElement.dataset.theme === "dark";
    const tipos = [...new Set(rows.map((r) => r.alert_type_pt))];
    const presentSevs = SEV_ORDER.filter((s) => rows.some((r) => r.severity === s));
    const countFor = (t: string, s: string) =>
      rows.find((r) => r.alert_type_pt === t && r.severity === s)?.qtd ?? 0;
    const sevLabel = (s: string) => rows.find((r) => r.severity === s)?.severity_pt ?? s;

    setChartOption(chartId, {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      legend: { top: 0 },
      grid: { left: 12, right: 24, top: 34, bottom: 20, containLabel: true },
      xAxis: { type: "value", axisLabel: { formatter: (v: number) => fmtInt(v) } },
      yAxis: { type: "category", data: tipos },
      series: presentSevs.map((s) => ({
        name: sevLabel(s),
        type: "bar",
        stack: "total",
        itemStyle: { color: sevColor(s, isDark) },
        data: tipos.map((t) => countFor(t, s)),
      })),
    });

    attachChartA11y(
      chartId,
      "Contagem de alertas por tipo e gravidade.",
      ["Tipo", ...presentSevs.map(sevLabel)],
      tipos.map((t) => [t, ...presentSevs.map((s) => fmtInt(countFor(t, s)))]),
    );
  };

  const loadAll = async () => {
    const signal = reqCtrl.nextSignal();
    renderSkeleton(stateEl, 2, false);
    const qs = new URLSearchParams({ days: String(days) });
    if (meso !== "Todas") qs.set("meso", meso);
    if (severity !== "") qs.set("severity", severity);
    const qsRec = new URLSearchParams(qs);
    qsRec.set("limit", String(PAGE_SIZE));
    qsRec.set("offset", String(offset));

    try {
      const [metaRes, resumoRes, tipoRes, munRes, recRes] = await Promise.all([
        fetch("/api/v1/ref/alerts-meta", { signal }),
        fetch(`/api/v1/alertas/resumo?${qs.toString()}`, { signal }),
        fetch(`/api/v1/alertas/por-tipo?${qs.toString()}`, { signal }),
        fetch(`/api/v1/alertas/municipios?${qs.toString()}`, { signal }),
        fetch(`/api/v1/alertas/recentes?${qsRec.toString()}`, { signal }),
      ]);
      if (!resumoRes.ok || !tipoRes.ok || !recRes.ok) throw new Error("Falha ao consultar alertas");

      clearState(stateEl);
      if (metaRes.ok) {
        const meta = (await metaRes.json()) as { max_date: string | null };
        setPageMetaDate("alertas-caption", meta.max_date);
      }

      const resumo = (await resumoRes.json()) as Resumo;
      const porTipo = ((await tipoRes.json()) as { rows: PorTipoRow[] }).rows;
      const municipios = munRes.ok ? ((await munRes.json()) as { rows: MunicipioRow[] }).rows : [];
      const recentes = (await recRes.json()) as RecentesResponse;

      const extremosRows = porTipo.filter((r) => EXTREME_ALERT_TYPES.has(r.alert_type));
      const desviosRows = porTipo.filter((r) => ANOMALY_ALERT_TYPES.has(r.alert_type));
      const extremosTotal = extremosRows.reduce((s, r) => s + r.qtd, 0);
      const rareTypes = [...new Set(extremosRows.map((r) => r.alert_type_pt))];

      // Destaques ANTES do total: municípios afetados e eventos raros primeiro!
      renderMetricStrip(document.getElementById("alertas-destaques"), [
        {
          label: "Municípios afetados",
          value: municipios.length >= 15 && meso === "Todas" ? `${fmtInt(municipios.length)}+` : fmtInt(municipios.length),
          subtext: municipios[0] ? `Mais frequente: ${municipios[0].city_name} (${fmtInt(municipios[0].alertas)})` : "Nenhum município afetado",
        },
        {
          label: "Eventos extremos",
          value: fmtInt(extremosTotal),
          subtext: rareTypes.length > 0 ? rareTypes.join(", ") : "Nenhum evento extremo registrado",
        },
        {
          label: "Total de alertas",
          value: fmtInt(resumo.total),
          subtext: `Crítica: ${fmtInt(resumo.critical)} · Alta: ${fmtInt(resumo.high)} · Média: ${fmtInt(resumo.medium)} · Baixa: ${fmtInt(resumo.low)}`,
        },
      ]);

      renderCategoryChart("chart-extremos", "msg-extremos-vazio", extremosRows, "Nenhum evento extremo no período selecionado.");
      renderCategoryChart("chart-desvios", "msg-desvios-vazio", desviosRows, "Nenhum desvio da média de 30 dias no período selecionado.");

      const tableEl = document.getElementById("tabela-alertas-recentes") as HTMLTableElement | null;
      const emptyRec = document.getElementById("msg-recentes-vazio");
      const metaEl = document.getElementById("alertas-lista-meta");

      if (metaEl !== null) {
        if (recentes.total === 0) {
          metaEl.textContent = "Nenhum alerta para o filtro selecionado.";
        } else {
          const start = offset + 1;
          const end = Math.min(offset + recentes.rows.length, recentes.total);
          metaEl.textContent = `Exibindo ${fmtInt(start)} a ${fmtInt(end)} de ${fmtInt(recentes.total)} alertas.`;
        }
      }

      if (tableEl !== null) {
        const ok = renderTable(
          tableEl,
          recentes.rows.map((r) => ({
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
            onEmpty: () => renderEmptyState(emptyRec, "Nenhum alerta encontrado para os filtros aplicados."),
          },
        );
        if (ok) clearState(emptyRec);
      }

      if (prevBtn !== null) prevBtn.hidden = offset <= 0;
      if (nextBtn !== null) nextBtn.hidden = offset + PAGE_SIZE >= recentes.total;
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl, "Não foi possível carregar os alertas climáticos.", () => void loadAll());
    }
  };

  void fetch("/api/v1/ref/mesorregioes")
    .then((r) => (r.ok ? r.json() : []))
    .then((mesos: string[]) => {
      if (mesoSelect === null) return;
      for (const m of mesos) {
        const opt = document.createElement("option");
        opt.value = m;
        opt.textContent = m;
        mesoSelect.appendChild(opt);
      }
      if ([...mesoSelect.options].some((o) => o.value === meso)) mesoSelect.value = meso;
    });

  mesoSelect?.addEventListener("change", () => {
    meso = mesoSelect.value;
    offset = 0;
    syncURL();
    void loadAll();
  });

  sevSelect?.addEventListener("change", () => {
    severity = sevSelect.value;
    offset = 0;
    syncURL();
    void loadAll();
  });

  prevBtn?.addEventListener("click", () => {
    offset = Math.max(0, offset - PAGE_SIZE);
    syncURL();
    void loadAll();
  });

  nextBtn?.addEventListener("click", () => {
    offset += PAGE_SIZE;
    syncURL();
    void loadAll();
  });

  onUrlPop((params) => {
    const d = Number(params.get("days"));
    days = [7, 30, 60].includes(d) ? d : 7;
    meso = params.get("meso") ?? "Todas";
    severity = params.get("severity") ?? "";
    offset = Math.max(0, Number(params.get("offset")) || 0);
    periodCtrl.setValue(days);
    if (mesoSelect !== null) mesoSelect.value = meso;
    if (sevSelect !== null) sevSelect.value = severity;
    void loadAll();
  });

  void loadAll();
}
