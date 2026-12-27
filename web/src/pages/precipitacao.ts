// Página Chuva (/precipitacao) — recordes 30d, mapa, bloco unificado ranking+tabela, intensidade e heatmap (spec 043).

import { attachChartA11y, clearChart, setChartOption } from "../charts";
import { renderMetricStrip } from "../components/metric-comparison";
import { setPageMetaDate } from "../components/page-header";
import { mountPeriodControl } from "../components/period-control";
import { buildRoundedPieces, renderSCMap } from "../components/sc-map";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
import { downloadCSV, renderTable } from "../components/table";
import { fmt1, fmtInt, formatarDataISO, formatarDiaMesISO, slugifyCity } from "../format";
import { CLASS_COLORS, CLASS_LABELS_PT, CLASS_LIMITS_PT, RAIN_SCALE } from "../labels";
import { onThemeChange } from "../theme";
import { createRequestController, isAbortError, onUrlPop, readUrlParams, syncUrlParams } from "../url-state";

interface MapaRow {
  city_name: string;
  mesoregion: string | null;
  precip_total: number | null;
}
interface ChuvaTabelaRow {
  city_name: string;
  mesoregion: string | null;
  precip_acumulada: number | null;
  dias_chuva: number;
  maior_dia_mm: number | null;
  maior_dia_data: string | null;
}
interface IntensidadeRow {
  precipitation_class: string | null;
  qtd: number;
}
interface HeatRow {
  date: string;
  mesoregion: string | null;
  avg_precip: number | null;
}
interface ExtremoRow {
  indicador: string;
  valor: number | null;
  city_name: string | null;
  date: string | null;
}

export function initPrecipitacao(): void {
  const mesoSelect = document.getElementById("precip-meso") as HTMLSelectElement | null;
  const stateEl = document.getElementById("precip-state");
  const csvBtn = document.getElementById("precip-csv-btn") as HTMLButtonElement | null;
  const reqCtrl = createRequestController();

  const initialParams = readUrlParams();
  let days = [7, 30, 90].includes(Number(initialParams.get("days"))) ? Number(initialParams.get("days")) : 30;
  let meso = initialParams.get("meso") ?? "Todas";
  let lastMapaRows: MapaRow[] = [];
  let lastTableRows: ChuvaTabelaRow[] = [];

  const periodCtrl = mountPeriodControl(document.getElementById("precip-periodo"), {
    options: [7, 30, 90],
    initial: days,
    onChange: (d) => {
      days = d;
      syncUrlParams({ days: String(days), meso: meso === "Todas" ? "" : meso }, "push");
      void loadAll();
    },
  });

  csvBtn?.addEventListener("click", () => {
    downloadCSV(
      ["Município", "Macrorregião", "Acumulado (mm)", "Dias de chuva", "Maior dia (mm)", "Data do pico"],
      lastTableRows.map((r) => [
        r.city_name,
        r.mesoregion ?? "",
        r.precip_acumulada,
        r.dias_chuva,
        r.maior_dia_mm,
        r.maior_dia_data ? formatarDataISO(r.maior_dia_data) : "",
      ]),
      `weather-analytics-chuva-${days}d.csv`,
    );
  });

  const redrawMap = () => {
    const pieces = buildRoundedPieces(
      lastMapaRows.map((r) => r.precip_total),
      RAIN_SCALE,
      "mm",
      { floorZero: true },
    );
    void renderSCMap({
      chartId: "precip-mapa",
      legendId: "precip-mapa-legenda",
      unit: "mm",
      pieces,
      ariaLabel: "Mapa de precipitação acumulada nos municípios de Santa Catarina",
      data: lastMapaRows.map((r) => ({
        name: r.city_name,
        value: r.precip_total,
        extra: r.mesoregion ?? undefined,
      })),
    });
  };

  const renderIntensidade = (rows: IntensidadeRow[]) => {
    const order = ["dry", "light", "moderate", "heavy", "extreme"];
    const total = rows.reduce((s, r) => s + r.qtd, 0);
    if (total === 0) {
      clearChart("chart-intensidade");
      return;
    }
    const ordered = order
      .map((code) => ({
        code,
        label: `${CLASS_LABELS_PT[code] ?? code} (${CLASS_LIMITS_PT[code] ?? ""})`,
        qtd: rows.find((r) => r.precipitation_class === code)?.qtd ?? 0,
      }))
      .reverse();

    setChartOption("chart-intensidade", {
      tooltip: {
        trigger: "axis",
        axisPointer: { type: "shadow" },
        formatter: (p: { dataIndex: number }[]) => {
          const item = ordered[p[0]?.dataIndex ?? -1];
          if (!item) return "";
          const pct = (item.qtd / total) * 100;
          return `<strong>${item.label}</strong><br/>${fmtInt(item.qtd)} registros (${fmt1(pct)}%)`;
        },
      },
      grid: { left: 12, right: 88, top: 12, bottom: 24, containLabel: true },
      xAxis: { type: "value", axisLabel: { formatter: (v: number) => fmtInt(v) } },
      yAxis: { type: "category", data: ordered.map((o) => o.label) },
      series: [
        {
          type: "bar",
          data: ordered.map((o) => ({ value: o.qtd, itemStyle: { color: CLASS_COLORS[o.code] ?? "#1B5F92" } })),
          label: {
            show: true,
            position: "right",
            formatter: (p: { value: number }) => `${fmt1((p.value / total) * 100)}%`,
          },
        },
      ],
    });
    attachChartA11y(
      "chart-intensidade",
      "Distribuição de registros diários por classe de intensidade de chuva.",
      ["Classe", "Registros", "Percentual"],
      [...ordered].reverse().map((o) => [o.label, fmtInt(o.qtd), `${fmt1((o.qtd / total) * 100)}%`]),
    );
  };

  const renderHeatmap = (rows: HeatRow[]) => {
    if (rows.length === 0) {
      clearChart("chart-precip-heatmap");
      return;
    }
    const allDates = [...new Set(rows.map((r) => r.date))].sort();
    const isMobile = window.innerWidth <= 720;
    const dates = isMobile && allDates.length > 10 ? allDates.slice(-10) : allDates;
    const sub = document.getElementById("precip-heatmap-sub");
    if (sub !== null) {
      sub.textContent = isMobile && allDates.length > 10
        ? "Exibindo os últimos 10 dias fechados para leitura confortável na tela menor."
        : "Precipitação média diária por macrorregião, em mm.";
    }

    const mesos = [...new Set(rows.map((r) => r.mesoregion).filter((m): m is string => m !== null))].sort();
    const dIdx = new Map(dates.map((d, i) => [d, i]));
    const mIdx = new Map(mesos.map((m, i) => [m, i]));
    const pts: [number, number, number][] = [];
    let maxVal = 10;
    for (const r of rows) {
      if (!r.mesoregion || r.avg_precip === null) continue;
      const xi = dIdx.get(r.date);
      const yi = mIdx.get(r.mesoregion);
      if (xi === undefined || yi === undefined) continue;
      pts.push([xi, yi, r.avg_precip]);
      maxVal = Math.max(maxVal, r.avg_precip);
    }

    setChartOption("chart-precip-heatmap", {
      tooltip: {
        position: "top",
        formatter: (p: { value: [number, number, number] }) =>
          `<strong>${mesos[p.value[1]] ?? ""}</strong><br/>${formatarDataISO(dates[p.value[0]])}: ${fmt1(p.value[2])} mm`,
      },
      grid: { left: 12, right: 20, top: 12, bottom: 56, containLabel: true },
      xAxis: { type: "category", data: dates.map(formatarDiaMesISO) },
      yAxis: { type: "category", data: mesos },
      visualMap: {
        min: 0,
        max: Math.ceil(maxVal),
        orient: "horizontal",
        left: "center",
        bottom: 0,
        text: [`${Math.ceil(maxVal)}\u00A0mm`, "0\u00A0mm"],
        inRange: { color: [...RAIN_SCALE] },
        formatter: (v: number) => `${fmt1(v)}\u00A0mm`,
      },
      series: [{ type: "heatmap", data: pts }],
    });
    attachChartA11y(
      "chart-precip-heatmap",
      "Chuva média diária por macrorregião.",
      ["Macrorregião", "Último dia", "Chuva média (mm)"],
      mesos.map((m) => {
        const lastDate = dates[dates.length - 1];
        const row = rows.find((r) => r.mesoregion === m && r.date === lastDate);
        return [m, formatarDataISO(lastDate), fmt1(row?.avg_precip)];
      }),
    );
  };

  const loadAll = async () => {
    const signal = reqCtrl.nextSignal();
    renderSkeleton(stateEl, 2, false);
    const mesoQS = meso !== "Todas" ? `&meso=${encodeURIComponent(meso)}` : "";

    try {
      const [metaRes, mapaRes, tabRes, intRes, heatRes, extRes] = await Promise.all([
        fetch("/api/v1/ref/daily-meta", { signal }),
        fetch(`/api/v1/temperatura/mapa?days=${days}`, { signal }),
        fetch(`/api/v1/relatorio-chuva-acumulada/dados?dias=${days}${mesoQS}`, { signal }),
        fetch(`/api/v1/precipitacao/intensidade?days=${days}${mesoQS}`, { signal }),
        fetch(`/api/v1/precipitacao/heatmap-mesorregiao?days=${days}`, { signal }),
        fetch(`/api/v1/relatorio-extremos/dados?dias=30${mesoQS}`, { signal }),
      ]);
      if (!tabRes.ok || !mapaRes.ok) throw new Error("Falha na consulta");

      clearState(stateEl);
      if (metaRes.ok) {
        const meta = (await metaRes.json()) as { max_date: string | null };
        setPageMetaDate("precip-caption", meta.max_date);
      }

      if (extRes.ok) {
        const ext = (await extRes.json()) as { rows: ExtremoRow[] };
        const nonThermal = ext.rows.filter(
          (r) => !r.indicador.includes("temperatura") && !r.indicador.includes("amplitude"),
        );
        const container = document.getElementById("precip-recordes");
        if (container !== null) {
          renderMetricStrip(
            container,
            nonThermal.map((r) => {
              const unit = r.indicador.includes("mm") ? " mm" : r.indicador.includes("km/h") ? " km/h" : "";
              return {
                label: r.indicador.replace(" (mm)", "").replace(" (km/h)", ""),
                value: `${fmt1(r.valor)}${unit}`,
                subtext: r.city_name ? `${r.city_name} · ${formatarDataISO(r.date)}` : "—",
              };
            }),
          );
          nonThermal.forEach((r, idx) => {
            if (!r.city_name) return;
            const sub = container.querySelectorAll(".kpi-item__sub")[idx];
            if (sub) {
              sub.replaceChildren();
              const a = document.createElement("a");
              a.href = `/cidades/${slugifyCity(r.city_name)}`;
              a.textContent = r.city_name;
              sub.appendChild(a);
              sub.appendChild(document.createTextNode(` · ${formatarDataISO(r.date)}`));
            }
          });
        }
      }

      const mapa = (await mapaRes.json()) as { rows: MapaRow[] };
      lastMapaRows = meso === "Todas" ? mapa.rows : mapa.rows.filter((r) => r.mesoregion === meso);
      redrawMap();

      const tabData = (await tabRes.json()) as { rows: ChuvaTabelaRow[] };
      lastTableRows = tabData.rows;
      const titulo = document.getElementById("precip-ranking-titulo");
      if (titulo !== null) {
        titulo.textContent = meso === "Todas"
          ? `Maiores acumulados de chuva nos últimos ${days} dias`
          : `Chuva acumulada em ${meso} nos últimos ${days} dias`;
      }
      const tableEl = document.getElementById("tabela-precip") as HTMLTableElement | null;
      const emptyEl = document.getElementById("precip-tabela-vazio");
      const mobileListEl = document.getElementById("precip-mobile-list");
      const verMaisBtn = document.getElementById("precip-ver-mais") as HTMLButtonElement | null;
      let mobileLimit = 10;

      const renderMobileList = () => {
        if (!mobileListEl) return;
        mobileListEl.replaceChildren();
        const slice = tabData.rows.slice(0, mobileLimit);
        for (const r of slice) {
          const row = document.createElement("div");
          row.className = "mobile-rain-row";
          const a = document.createElement("a");
          a.href = `/cidades/${slugifyCity(r.city_name)}`;
          a.textContent = r.city_name;
          const val = document.createElement("span");
          val.className = "mobile-rain-val";
          val.textContent = `${fmt1(r.precip_acumulada)}\u00A0mm`;
          const diasTxt = document.createElement("span");
          diasTxt.className = "mobile-rain-days";
          diasTxt.textContent = r.dias_chuva === 1 ? "1 dia" : `${fmtInt(r.dias_chuva)} dias`;
          row.append(a, val, diasTxt);
          mobileListEl.appendChild(row);
        }
        if (verMaisBtn) {
          const hasMore = window.innerWidth <= 720 && tabData.rows.length > mobileLimit;
          verMaisBtn.hidden = !hasMore;
          verMaisBtn.onclick = () => {
            mobileLimit += 15;
            renderMobileList();
          };
        }
      };

      if (tableEl !== null) {
        const limit = meso === "Todas" ? 25 : undefined;
        const ok = renderTable(
          tableEl,
          tabData.rows.map((r) => ({
            cells: [
              { text: r.city_name, href: `/cidades/${slugifyCity(r.city_name)}` },
              r.mesoregion ?? "—",
              fmt1(r.precip_acumulada),
              fmtInt(r.dias_chuva),
              fmt1(r.maior_dia_mm),
              formatarDataISO(r.maior_dia_data),
            ],
          })),
          {
            limit,
            onEmpty: () => renderEmptyState(emptyEl, "Nenhum registro de precipitação para o filtro escolhido."),
          },
        );
        if (ok) clearState(emptyEl);
        if (csvBtn !== null) csvBtn.hidden = !ok;
        renderMobileList();
      }

      if (intRes.ok) {
        const iData = (await intRes.json()) as { rows: IntensidadeRow[] };
        renderIntensidade(iData.rows);
      }
      if (heatRes.ok) {
        const hData = (await heatRes.json()) as { rows: HeatRow[] };
        renderHeatmap(hData.rows);
      }
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl, "Não foi possível carregar os dados de chuva.", () => void loadAll());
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
    syncUrlParams({ days: String(days), meso: meso === "Todas" ? "" : meso }, "push");
    void loadAll();
  });

  onUrlPop((params) => {
    const d = Number(params.get("days"));
    days = [7, 30, 90].includes(d) ? d : 30;
    meso = params.get("meso") ?? "Todas";
    periodCtrl.setValue(days);
    if (mesoSelect !== null) mesoSelect.value = meso;
    void loadAll();
  });

  onThemeChange(() => {
    if (lastMapaRows.length > 0) redrawMap();
  });

  void loadAll();
}
