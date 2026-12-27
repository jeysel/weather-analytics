// Página Horário — abre em Florianópolis, gráficos alinhados (sem eixo duplo), hora local explícita (spec 043).

import { attachChartA11y, setChartOption } from "../charts";
import { renderMetricStrip } from "../components/metric-comparison";
import { setPageMetaDate } from "../components/page-header";
import { mountPeriodControl } from "../components/period-control";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
import { downloadCSV, renderTable, type RowDef } from "../components/table";
import { initTabs } from "../components/tabs";
import { fmt1, fmtInt, formatarDataISO, formatarDiaMesISO } from "../format";
import { createRequestController, isAbortError, onUrlPop, readUrlParams, syncUrlParams } from "../url-state";

interface SerieRow {
  observed_at: string; // "2026-01-31T13:00:00" (hora local, sem Z)
  temperature_c: number | null;
  relative_humidity_pct: number | null;
  wind_speed_kmh: number | null;
  precipitation_mm: number | null;
}
interface Padrao24hRow {
  hour: number;
  avg_temp: number | null;
  avg_humidity: number | null;
  avg_wind: number | null;
  avg_precip_dia: number | null;
}
interface RelHorarioResponse {
  max_date: string | null;
  extremos: { indicador: string; valor: number | null; quando: string | null }[];
  dias: {
    date: string | null;
    temp_min: number | null;
    temp_avg: number | null;
    temp_max: number | null;
    humidity_avg: number | null;
    precip_total: number | null;
    wind_max: number | null;
  }[];
  total: {
    temp_min: number | null;
    temp_avg: number | null;
    temp_max: number | null;
    humidity_avg: number | null;
    precip_total: number | null;
    wind_max: number | null;
  } | null;
}

function fmtLocalObs(obs: string): string {
  const [datePart, timePart] = obs.split("T");
  if (!datePart || !timePart) return obs;
  return `${formatarDiaMesISO(datePart)} ${timePart.slice(0, 5)}`;
}

export function initHorario(): void {
  const select = document.getElementById("horario-cidade") as HTMLSelectElement | null;
  const stateEl = document.getElementById("horario-state");
  const csvBtn = document.getElementById("horario-csv-btn") as HTMLButtonElement | null;
  const reqCtrl = createRequestController();

  const initial = readUrlParams();
  let city = initial.get("city") || "Florianópolis";
  let days = [3, 7, 14, 30].includes(Number(initial.get("days"))) ? Number(initial.get("days")) : 7;
  let lastRel: RelHorarioResponse | null = null;

  initTabs(document, () => {
    window.dispatchEvent(new Event("resize"));
  });

  const periodCtrl = mountPeriodControl(document.getElementById("horario-periodo"), {
    options: [3, 7, 14, 30],
    initial: days,
    onChange: (d) => {
      days = d;
      syncUrlParams({ city, days: String(days) }, "push");
      void loadAll();
    },
  });

  csvBtn?.addEventListener("click", () => {
    if (!lastRel) return;
    downloadCSV(
      ["Data", "Mín (°C)", "Média (°C)", "Máx (°C)", "Umid. média (%)", "Chuva (mm)", "Vento máx (km/h)"],
      lastRel.dias.map((d) => [
        formatarDataISO(d.date),
        d.temp_min,
        d.temp_avg,
        d.temp_max,
        d.humidity_avg,
        d.precip_total,
        d.wind_max,
      ]),
      `weather-analytics-horario-${days}d.csv`,
    );
  });

  const loadAll = async () => {
    const signal = reqCtrl.nextSignal();
    renderSkeleton(stateEl, 2, false);
    const enc = encodeURIComponent(city);
    try {
      const [serieRes, padraoRes, relRes] = await Promise.all([
        fetch(`/api/v1/horario/serie?city=${enc}&days=${days}`, { signal }),
        fetch(`/api/v1/horario/padrao-24h?city=${enc}&days=${days}`, { signal }),
        fetch(`/api/v1/relatorio-horario/dados?city=${enc}&days=${days}`, { signal }),
      ]);
      if (!serieRes.ok) throw new Error(`HTTP ${serieRes.status}`);
      clearState(stateEl);

      const serie = (await serieRes.json()) as { max_date: string | null; rows: SerieRow[] };
      setPageMetaDate("horario-caption", serie.max_date);

      if (serie.rows.length === 0) {
        renderEmptyState(stateEl, "Sem dados horários fechados para este município no período.");
        return;
      }

      const isDark = document.documentElement.dataset.theme === "dark";
      const labels = serie.rows.map((r) => fmtLocalObs(r.observed_at));

      // Dois gráficos alinhados (Temperatura e Umidade), sem eixo duplo!
      setChartOption("chart-horario-temp", {
        tooltip: {
          trigger: "axis",
          formatter: (p: { dataIndex: number }[]) => {
            const r = serie.rows[p[0]?.dataIndex ?? -1];
            return r ? `<strong>${fmtLocalObs(r.observed_at)} (hora local)</strong><br/>Temperatura: ${fmt1(r.temperature_c)} °C` : "";
          },
        },
        grid: { left: 52, right: 20, top: 16, bottom: 28 },
        xAxis: { type: "category", data: labels, boundaryGap: false },
        yAxis: { type: "value", scale: true, axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")} °C` } },
        series: [{ type: "line", showSymbol: false, itemStyle: { color: isDark ? "#F0805F" : "#A8321C" }, data: serie.rows.map((r) => r.temperature_c) }],
      });
      attachChartA11y(
        "chart-horario-temp",
        `Temperatura horária em ${city} (hora local).`,
        ["Data e hora local", "Temperatura (°C)"],
        serie.rows.slice(-24).map((r) => [fmtLocalObs(r.observed_at), fmt1(r.temperature_c)]),
      );

      setChartOption("chart-horario-umid", {
        tooltip: {
          trigger: "axis",
          formatter: (p: { dataIndex: number }[]) => {
            const r = serie.rows[p[0]?.dataIndex ?? -1];
            return r ? `<strong>${fmtLocalObs(r.observed_at)} (hora local)</strong><br/>Umidade: ${fmt1(r.relative_humidity_pct)} %` : "";
          },
        },
        grid: { left: 52, right: 20, top: 16, bottom: 28 },
        xAxis: { type: "category", data: labels, boundaryGap: false },
        yAxis: { type: "value", min: 0, max: 100, axisLabel: { formatter: (v: number) => `${fmtInt(v)}%` } },
        series: [{ type: "line", showSymbol: false, itemStyle: { color: isDark ? "#7DB8DE" : "#1B5F92" }, data: serie.rows.map((r) => r.relative_humidity_pct) }],
      });

      // Vento e Chuva alinhados
      setChartOption("chart-horario-chuva", {
        tooltip: {
          trigger: "axis",
          formatter: (p: { dataIndex: number }[]) => {
            const r = serie.rows[p[0]?.dataIndex ?? -1];
            return r ? `<strong>${fmtLocalObs(r.observed_at)} (hora local)</strong><br/>Chuva: ${fmt1(r.precipitation_mm)} mm` : "";
          },
        },
        grid: { left: 52, right: 20, top: 16, bottom: 28 },
        xAxis: { type: "category", data: labels },
        yAxis: { type: "value", min: 0, axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")} mm` } },
        series: [{ type: "bar", itemStyle: { color: isDark ? "#7DB8DE" : "#1B5F92" }, data: serie.rows.map((r) => r.precipitation_mm) }],
      });

      setChartOption("chart-horario-vento", {
        tooltip: {
          trigger: "axis",
          formatter: (p: { dataIndex: number }[]) => {
            const r = serie.rows[p[0]?.dataIndex ?? -1];
            return r ? `<strong>${fmtLocalObs(r.observed_at)} (hora local)</strong><br/>Vento: ${fmt1(r.wind_speed_kmh)} km/h` : "";
          },
        },
        grid: { left: 52, right: 20, top: 16, bottom: 28 },
        xAxis: { type: "category", data: labels, boundaryGap: false },
        yAxis: { type: "value", min: 0, axisLabel: { formatter: (v: number) => `${fmtInt(v)} km/h` } },
        series: [{ type: "line", showSymbol: false, itemStyle: { color: isDark ? "#D9B44A" : "#7A5C00" }, data: serie.rows.map((r) => r.wind_speed_kmh) }],
      });

      // Padrão 24h
      if (padraoRes.ok) {
        const pad = (await padraoRes.json()) as { rows: Padrao24hRow[] };
        const horas = pad.rows.map((r) => `${String(r.hour).padStart(2, "0")}h`);
        setChartOption("chart-horario-padrao-temp", {
          tooltip: {
            trigger: "axis",
            formatter: (p: { dataIndex: number }[]) => {
              const r = pad.rows[p[0]?.dataIndex ?? -1];
              return r ? `<strong>${String(r.hour).padStart(2, "0")}h (hora local)</strong><br/>Temp. média: ${fmt1(r.avg_temp)} °C` : "";
            },
          },
          grid: { left: 52, right: 20, top: 16, bottom: 28 },
          xAxis: { type: "category", data: horas, boundaryGap: false },
          yAxis: { type: "value", scale: true, axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")} °C` } },
          series: [{ type: "line", itemStyle: { color: isDark ? "#F0805F" : "#A8321C" }, data: pad.rows.map((r) => r.avg_temp) }],
        });
        setChartOption("chart-horario-padrao-umid", {
          tooltip: {
            trigger: "axis",
            formatter: (p: { dataIndex: number }[]) => {
              const r = pad.rows[p[0]?.dataIndex ?? -1];
              return r ? `<strong>${String(r.hour).padStart(2, "0")}h (hora local)</strong><br/>Umidade média: ${fmt1(r.avg_humidity)} %` : "";
            },
          },
          grid: { left: 52, right: 20, top: 16, bottom: 28 },
          xAxis: { type: "category", data: horas, boundaryGap: false },
          yAxis: { type: "value", min: 0, max: 100, axisLabel: { formatter: (v: number) => `${fmtInt(v)}%` } },
          series: [{ type: "line", itemStyle: { color: isDark ? "#7DB8DE" : "#1B5F92" }, data: pad.rows.map((r) => r.avg_humidity) }],
        });
      }

      // Resumo & extremos
      if (relRes.ok) {
        const rel = (await relRes.json()) as RelHorarioResponse;
        lastRel = rel;
        renderMetricStrip(
          document.getElementById("horario-extremos"),
          rel.extremos.map((e) => ({
            label: e.indicador,
            value: fmt1(e.valor),
            subtext: e.quando ? `${e.quando} (hora local)` : "—",
          })),
        );
        const tbl = document.getElementById("tabela-horario-dias") as HTMLTableElement | null;
        if (tbl) {
          const rows: RowDef[] = rel.dias.map((d) => ({
            cells: [
              formatarDataISO(d.date),
              fmt1(d.temp_min),
              fmt1(d.temp_avg),
              fmt1(d.temp_max),
              fmt1(d.humidity_avg),
              fmt1(d.precip_total),
              fmt1(d.wind_max),
            ],
          }));
          if (rel.total) {
            rows.push({
              variant: "total",
              cells: [
                "Período total",
                fmt1(rel.total.temp_min),
                fmt1(rel.total.temp_avg),
                fmt1(rel.total.temp_max),
                fmt1(rel.total.humidity_avg),
                fmt1(rel.total.precip_total),
                fmt1(rel.total.wind_max),
              ],
            });
          }
          const ok = renderTable(tbl, rows);
          if (csvBtn) csvBtn.hidden = !ok;
        }
      }
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl, "Não foi possível carregar os dados horários.", () => void loadAll());
    }
  };

  renderSkeleton(stateEl, 2, false);
  void fetch("/api/v1/horario/cidades")
    .then((r) => (r.ok ? r.json() : []))
    .then((cidades: string[]) => {
      if (select === null) return;
      select.replaceChildren();
      for (const c of cidades) {
        const opt = document.createElement("option");
        opt.value = c;
        opt.textContent = c;
        select.appendChild(opt);
      }
      if (cidades.includes(city)) {
        select.value = city;
      } else if (cidades.includes("Florianópolis")) {
        city = "Florianópolis";
        select.value = city;
      } else if (cidades[0]) {
        city = cidades[0];
        select.value = city;
      }
      void loadAll();
    });

  select?.addEventListener("change", () => {
    city = select.value;
    syncUrlParams({ city, days: String(days) }, "push");
    void loadAll();
  });

  onUrlPop((params) => {
    city = params.get("city") || "Florianópolis";
    const d = Number(params.get("days"));
    days = [3, 7, 14, 30].includes(d) ? d : 7;
    if (select && [...select.options].some((o) => o.value === city)) select.value = city;
    periodCtrl.setValue(days);
    void loadAll();
  });
}
