// Página Mapa ("/mapa"): Calor, Frio, Chuva e Dias sem chuva (Pico vs Período, 8 macrorregiões,
// Recordes desde 2021 e tabela completa dos 295 municípios com ordenação e CSV — spec 044).

import { setPageMetaDate } from "../components/page-header";
import { mountPeriodControl } from "../components/period-control";
import { buildIntegerPieces, buildRoundedPieces, renderSCMap } from "../components/sc-map";
import { clearState, createLoadingFeedback, renderEmptyState, renderErrorState } from "../components/states";
import { downloadCSV, renderTable, type RowDef } from "../components/table";
import { fmt1, fmtInt, formatarDataISO, slugifyCity } from "../format";
import { HEAT_SCALE, RAIN_SCALE } from "../labels";
import { onThemeChange } from "../theme";
import { createRequestController, isAbortError, onUrlPop, readUrlParams, syncUrlParams } from "../url-state";

type Indicador = "calor" | "frio" | "chuva" | "seca";
type Medida = "pico" | "periodo";

interface ExtremoMunRow {
  city_name: string;
  slug: string;
  mesoregion: string | null;
  temp_max: number | null;
  temp_max_data: string | null;
  temp_min: number | null;
  temp_min_data: string | null;
  precip_max_dia: number | null;
  precip_max_dia_data: string | null;
}

interface MapaAggRow {
  city_name: string;
  mesoregion: string | null;
  temp_max: number | null;
  temp_min: number | null;
  precip_total: number | null;
}

interface SecaRow {
  city_name: string;
  slug: string;
  mesoregion: string | null;
  dias: number;
  minimo: boolean;
  ultima_chuva_data: string | null;
  ultima_chuva_mm: number | null;
}

interface MacroRow {
  mesoregion: string;
  municipios: number;
  temp_max_media: number | null;
  temp_min_media: number | null;
  precip_acumulada_media: number | null;
  alertas: number;
}

interface RecordeItem {
  city_name: string;
  slug: string;
  valor: number | null;
  data: string | null;
}

interface RecordesResp {
  data_inicial: string | null;
  cobertura_pct: number;
  calor: RecordeItem[];
  frio: RecordeItem[];
  chuva_dia: RecordeItem[];
}

interface NormalizedRow {
  city_name: string;
  slug: string;
  mesoregion: string;
  value: number | null;
  extra: string;
}

const COLD_SCALE = ["#10405F", "#33779F", "#74A9C9", "#B4D2E2", "#E3EEF3"] as const;
const DRY_SCALE = ["#F8E3BF", "#F2BC7C", "#E38645", "#C04E24", "#74190F"] as const;

function parseIndicador(raw: string | null): Indicador {
  if (raw === "frio" || raw === "chuva" || raw === "seca") return raw;
  return "calor";
}

function parseMedida(raw: string | null): Medida {
  return raw === "periodo" ? "periodo" : "pico";
}

export function initMapa(): void {
  const stateEl = document.getElementById("mapa-state");
  const mesoSelect = document.getElementById("mapa-meso") as HTMLSelectElement | null;
  const medidaWrap = document.getElementById("mapa-medida-wrap");
  const periodoWrap = document.getElementById("mapa-periodo-wrap");
  const verTodosBtn = document.getElementById("mapa-ver-todos") as HTMLButtonElement | null;
  const todosWrap = document.getElementById("mapa-todos-wrap");
  const ordenarSel = document.getElementById("mapa-todos-ordenar") as HTMLSelectElement | null;
  const csvBtn = document.getElementById("mapa-csv-btn") as HTMLButtonElement | null;

  const initP = readUrlParams();
  let indicador: Indicador = parseIndicador(initP.get("indicador"));
  let medida: Medida = parseMedida(initP.get("medida"));
  let days = [7, 30, 90].includes(Number(initP.get("days"))) ? Number(initP.get("days")) : 30;
  let meso = initP.get("meso") || "Todas";
  let currentRows: NormalizedRow[] = [];

  const reqCtrl = createRequestController();

  const indBtns = document.querySelectorAll<HTMLButtonElement>("#mapa-indicador-tabs .tab-btn");
  const medBtns = document.querySelectorAll<HTMLButtonElement>("#mapa-medida-group .period-btn");

  const syncControlsUI = () => {
    for (const b of indBtns) b.setAttribute("aria-pressed", String(b.dataset.indicador === indicador));
    for (const b of medBtns) {
      b.setAttribute("aria-pressed", String(b.dataset.medida === medida));
      if (b.dataset.medida === "pico") {
        b.textContent = indicador === "chuva" ? "Maior em um dia" : "Pico";
      } else if (b.dataset.medida === "periodo") {
        b.textContent = indicador === "chuva" ? "Total" : "Média";
      }
    }
    const isSeca = indicador === "seca";
    if (medidaWrap) medidaWrap.hidden = isSeca;
    if (periodoWrap) periodoWrap.hidden = isSeca;
  };

  const syncURL = (mode: "push" | "replace" = "push") => {
    syncUrlParams(
      {
        indicador,
        medida: indicador === "seca" ? null : medida,
        days: indicador === "seca" ? null : String(days),
        meso: meso === "Todas" ? null : meso,
      },
      mode,
    );
  };

  const periodCtrl = mountPeriodControl(document.getElementById("mapa-periodo"), {
    options: [7, 30, 90],
    initial: days,
    onChange: (d) => {
      days = d;
      syncURL();
      void loadAll();
    },
  });

  const metaForSelection = (): {
    unit: string;
    integer: boolean;
    scale: readonly string[];
    valColTitle: string;
    extraColTitle: string;
    ascending: boolean;
  } => {
    if (indicador === "seca") {
      return {
        unit: "dias",
        integer: true,
        scale: DRY_SCALE,
        valColTitle: "Dias sem chuva",
        extraColTitle: "Última chuva (≥ 1 mm)",
        ascending: false,
      };
    }
    if (indicador === "frio") {
      return {
        unit: "°C",
        integer: false,
        scale: COLD_SCALE,
        valColTitle: medida === "pico" ? "Menor temperatura (°C)" : "Média das mínimas (°C)",
        extraColTitle: medida === "pico" ? "Data do pico" : "Período",
        ascending: true,
      };
    }
    if (indicador === "chuva") {
      return {
        unit: "mm",
        integer: false,
        scale: RAIN_SCALE,
        valColTitle: medida === "pico" ? "Maior chuva em um dia (mm)" : "Total acumulado (mm)",
        extraColTitle: medida === "pico" ? "Data do pico" : "Período",
        ascending: false,
      };
    }
    return {
      unit: "°C",
      integer: false,
      scale: HEAT_SCALE,
      valColTitle: medida === "pico" ? "Maior temperatura (°C)" : "Média das máximas (°C)",
      extraColTitle: medida === "pico" ? "Data do pico" : "Período",
      ascending: false,
    };
  };

  const formatRowVal = (v: number | null, m: ReturnType<typeof metaForSelection>): string => {
    if (v === null) return "—";
    if (indicador === "chuva" && medida === "pico" && v === 0) return "sem chuva no período";
    const num = m.integer ? fmtInt(v) : fmt1(v);
    return `${num}\u00A0${m.unit}`;
  };

  const renderAllRowsTable = () => {
    const tbl = document.getElementById("tabela-mapa-todos") as HTMLTableElement | null;
    if (!tbl) return;
    const m = metaForSelection();
    const order = ordenarSel?.value ?? (m.ascending ? "valor-asc" : "valor-desc");
    const sorted = [...currentRows].sort((a, b) => {
      if (order === "nome-asc") return a.city_name.localeCompare(b.city_name, "pt-BR");
      const va = a.value ?? (order === "valor-asc" ? 999999 : -999999);
      const vb = b.value ?? (order === "valor-asc" ? 999999 : -999999);
      return order === "valor-asc" ? va - vb : vb - va;
    });
    renderTable(
      tbl,
      sorted.map((r) => ({
        cells: [
          { text: r.city_name, href: `/cidades/${r.slug}` },
          r.mesoregion,
          formatRowVal(r.value, m),
          r.extra,
        ],
      })),
    );
  };

  const renderData = (rows: NormalizedRow[]) => {
    currentRows = rows;
    const m = metaForSelection();
    const sorted = [...rows]
      .filter((r) => r.value !== null)
      .sort((a, b) => (m.ascending ? (a.value! - b.value!) : (b.value! - a.value!)));

    // Frase do extremo do período
    const fraseEl = document.getElementById("mapa-extremo-frase");
    if (fraseEl) {
      const top = sorted[0];
      if (!top || top.value === null) {
        fraseEl.textContent = "Sem registros fechados para o filtro selecionado.";
      } else if (indicador === "seca") {
        fraseEl.innerHTML =
          `Maior sequência sem chuva: <strong>${fmtInt(top.value)}\u00A0dias</strong> em ` +
          `<a href="/cidades/${top.slug}">${top.city_name}</a>. ${top.extra}.`;
      } else if (indicador === "chuva" && medida === "pico" && top.value === 0) {
        fraseEl.textContent = `Sem chuva registrada nos últimos ${days} dias fechados para o filtro selecionado.`;
      } else {
        const label =
          indicador === "calor"
            ? (medida === "pico" ? "Maior temperatura registrada" : "Maior média das máximas")
            : indicador === "frio"
              ? (medida === "pico" ? "Menor temperatura registrada" : "Menor média das mínimas")
              : (medida === "pico" ? "Maior chuva em um dia" : "Maior chuva acumulada");
        const when = medida === "pico" && top.extra !== "—" ? ` em ${top.extra}` : ` nos últimos ${days} dias`;
        fraseEl.innerHTML =
          `${label}: <strong>${formatRowVal(top.value, m)}</strong> em ` +
          `<a href="/cidades/${top.slug}">${top.city_name}</a>${when}.`;
      }
    }

    // Mapa
    const values = rows.map((r) => r.value);
    const pieces = m.integer
      ? buildIntegerPieces(values, m.scale, { one: "dia", many: "dias" })
      : buildRoundedPieces(values, m.scale, m.unit, { floorZero: indicador === "chuva" });
    void renderSCMap({
      chartId: "mapa-canvas",
      legendId: "mapa-legenda",
      unit: m.unit,
      integer: m.integer,
      pieces,
      ariaLabel: `Mapa de Santa Catarina: ${m.valColTitle}`,
      data: rows.map((r) => ({
        name: r.city_name,
        value: r.value,
        extra: r.extra && r.extra !== "—" ? `${r.mesoregion} · ${r.extra}` : r.mesoregion,
      })),
    });

    // Cabeçalhos das tabelas
    const setH = (id: string, txt: string) => {
      const el = document.getElementById(id);
      if (el) el.textContent = txt;
    };
    setH("mapa-col-valor", m.valColTitle);
    setH("mapa-col-extra", m.extraColTitle);
    setH("mapa-todos-col-valor", m.valColTitle);
    setH("mapa-todos-col-extra", m.extraColTitle);
    const top10Titulo =
      indicador === "seca"
        ? "As 10 maiores sequências sem chuva"
        : indicador === "calor"
          ? (medida === "pico" ? "As 10 maiores temperaturas" : "As 10 maiores médias das máximas")
          : indicador === "frio"
            ? (medida === "pico" ? "As 10 menores temperaturas" : "As 10 menores médias das mínimas")
            : (medida === "pico" ? "As 10 maiores chuvas em um dia" : "Os 10 maiores acumulados de chuva");
    setH("mapa-top10-titulo", top10Titulo);

    const top10Tbl = document.getElementById("tabela-mapa-top10") as HTMLTableElement | null;
    if (top10Tbl) {
      renderTable(
        top10Tbl,
        sorted.slice(0, 10).map((r) => ({
          cells: [
            { text: r.city_name, href: `/cidades/${r.slug}` },
            r.mesoregion,
            formatRowVal(r.value, m),
            r.extra,
          ],
        })),
      );
    }

    if (ordenarSel) ordenarSel.value = m.ascending ? "valor-asc" : "valor-desc";
    if (todosWrap && !todosWrap.hidden) renderAllRowsTable();
    if (csvBtn) csvBtn.hidden = rows.length === 0;
  };

  const mainEl = document.getElementById("mapa-main");
  const loading = createLoadingFeedback(mainEl);
  const loadAll = async () => {
    syncControlsUI();
    const req = reqCtrl.begin((busy) => loading.setBusy(busy));
    const { signal } = req;

    try {
      const metaPromise = fetch("/api/v1/ref/daily-meta", { signal });
      const macroPromise = fetch(`/api/v1/relatorio-macrorregiao/dados?dias=${days}`, { signal });

      let rows: NormalizedRow[] = [];
      let allRowsForMacro: NormalizedRow[] = [];
      if (indicador === "seca") {
        const res = await fetch("/api/v1/precipitacao/dias-sem-chuva", { signal });
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const data = (await res.json()) as { rows: SecaRow[] };
        const mapSeca = (r: SecaRow): NormalizedRow => ({
          city_name: r.city_name,
          slug: r.slug,
          mesoregion: r.mesoregion ?? "—",
          value: r.dias,
          extra: r.minimo
            ? `ao menos ${fmtInt(r.dias)} dias (lacuna na série)`
            : r.ultima_chuva_data
              ? `Última chuva em ${formatarDataISO(r.ultima_chuva_data)}, com ${fmt1(r.ultima_chuva_mm)}\u00A0mm`
              : "Sem chuva ≥ 1 mm na série",
        });
        allRowsForMacro = data.rows.map(mapSeca);
        rows = meso === "Todas" ? allRowsForMacro : allRowsForMacro.filter((r) => r.mesoregion === meso);
      } else if (medida === "pico") {
        const res = await fetch(`/api/v1/extremos/municipios?days=${days}`, { signal });
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const data = (await res.json()) as { rows: ExtremoMunRow[] };
        const mapExt = (r: ExtremoMunRow): NormalizedRow => {
          if (indicador === "frio") {
            return { city_name: r.city_name, slug: r.slug, mesoregion: r.mesoregion ?? "—", value: r.temp_min, extra: formatarDataISO(r.temp_min_data) };
          }
          if (indicador === "chuva") {
            return {
              city_name: r.city_name,
              slug: r.slug,
              mesoregion: r.mesoregion ?? "—",
              value: r.precip_max_dia,
              extra: (r.precip_max_dia ?? 0) > 0 ? formatarDataISO(r.precip_max_dia_data) : "—",
            };
          }
          return { city_name: r.city_name, slug: r.slug, mesoregion: r.mesoregion ?? "—", value: r.temp_max, extra: formatarDataISO(r.temp_max_data) };
        };
        allRowsForMacro = data.rows.map(mapExt);
        rows = meso === "Todas" ? allRowsForMacro : allRowsForMacro.filter((r) => r.mesoregion === meso);
      } else {
        const res = await fetch(`/api/v1/temperatura/mapa?days=${days}`, { signal });
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const data = (await res.json()) as { rows: MapaAggRow[] };
        const mapAgg = (r: MapaAggRow): NormalizedRow => ({
          city_name: r.city_name,
          slug: slugifyCity(r.city_name),
          mesoregion: r.mesoregion ?? "—",
          value: indicador === "frio" ? r.temp_min : indicador === "chuva" ? r.precip_total : r.temp_max,
          extra: `Últimos ${days} dias`,
        });
        allRowsForMacro = data.rows.map(mapAgg);
        rows = meso === "Todas" ? allRowsForMacro : allRowsForMacro.filter((r) => r.mesoregion === meso);
      }

      clearState(stateEl);
      const metaRes = await metaPromise;
      if (metaRes.ok) {
        const dm = (await metaRes.json()) as { max_date: string | null };
        setPageMetaDate("mapa-caption", dm.max_date);
      } else {
        const cap = document.getElementById("mapa-caption");
        if (cap) cap.textContent = "Dados diários fechados";
      }

      if (rows.length === 0) {
        const fraseEl = document.getElementById("mapa-extremo-frase");
        if (fraseEl) fraseEl.textContent = "";
        renderEmptyState(stateEl, "Sem dados fechados para o filtro selecionado.");
      }
      renderData(rows);

      // Tabela por macrorregião acompanhando o indicador e a medida escolhidos (item 6)
      const macroTbl = document.getElementById("tabela-mapa-macros") as HTMLTableElement | null;
      const macroHead = document.getElementById("tabela-mapa-macros-head");
      const macroSub = document.getElementById("mapa-macros-sub");
      const mSel = metaForSelection();

      if (macroTbl && macroHead) {
        if (indicador === "seca" || medida === "pico") {
          const extraLabel = indicador === "seca" ? "Última chuva" : "Data";
          macroHead.innerHTML =
            `<tr><th>Macrorregião</th><th class="col-num">Municípios</th>` +
            `<th class="col-num">${mSel.valColTitle}</th><th>Município</th><th>${extraLabel}</th></tr>`;
          if (macroSub) {
            macroSub.textContent = indicador === "seca"
              ? "Maior sequência sem chuva registrada em cada macrorregião."
              : `Extremo registrado em cada macrorregião nos últimos ${days} dias fechados.`;
          }
          const byMacro = new Map<string, { count: number; best: NormalizedRow | null }>();
          for (const r of allRowsForMacro) {
            const cur = byMacro.get(r.mesoregion) ?? { count: 0, best: null };
            cur.count++;
            if (r.value !== null) {
              if (
                cur.best === null ||
                cur.best.value === null ||
                (mSel.ascending ? r.value < cur.best.value : r.value > cur.best.value)
              ) {
                cur.best = r;
              }
            }
            byMacro.set(r.mesoregion, cur);
          }
          const entries = [...byMacro.entries()].sort((a, b) => {
            const va = a[1].best?.value ?? (mSel.ascending ? 999999 : -999999);
            const vb = b[1].best?.value ?? (mSel.ascending ? 999999 : -999999);
            return mSel.ascending ? va - vb : vb - va;
          });
          const mRows: RowDef[] = entries.map(([name, info]) => ({
            cells: [
              name,
              fmtInt(info.count),
              info.best ? formatRowVal(info.best.value, mSel) : "—",
              info.best ? { text: info.best.city_name, href: `/cidades/${info.best.slug}` } : "—",
              info.best ? info.best.extra : "—",
            ],
          }));
          const bestState = [...allRowsForMacro]
            .filter((r) => r.value !== null)
            .sort((a, b) => (mSel.ascending ? a.value! - b.value! : b.value! - a.value!))[0];
          if (bestState) {
            mRows.push({
              variant: "total",
              cells: [
                "Estado (SC)",
                fmtInt(allRowsForMacro.length),
                formatRowVal(bestState.value, mSel),
                { text: bestState.city_name, href: `/cidades/${bestState.slug}` },
                bestState.extra,
              ],
            });
          }
          renderTable(macroTbl, mRows);
        } else {
          const macroRes = await macroPromise;
          if (macroRes.ok) {
            const mData = (await macroRes.json()) as { rows: MacroRow[]; total_geral: MacroRow | null };
            const colTitle = indicador === "frio"
              ? "Média das mínimas (°C)"
              : indicador === "chuva"
                ? "Chuva acumulada média/município (mm)"
                : "Média das máximas (°C)";
            const valOf = (r: MacroRow) =>
              indicador === "frio"
                ? r.temp_min_media
                : indicador === "chuva"
                  ? r.precip_acumulada_media
                  : r.temp_max_media;
            macroHead.innerHTML =
              `<tr><th>Macrorregião</th><th class="col-num">Municípios</th><th class="col-num">${colTitle}</th></tr>`;
            if (macroSub) {
              macroSub.textContent = indicador === "chuva"
                ? `Média do acumulado por município em cada macrorregião nos últimos ${days} dias fechados.`
                : `Média das temperaturas por macrorregião nos últimos ${days} dias fechados.`;
            }
            const sortedMacros = [...mData.rows].sort((a, b) => {
              const va = valOf(a) ?? (mSel.ascending ? 999999 : -999999);
              const vb = valOf(b) ?? (mSel.ascending ? 999999 : -999999);
              return mSel.ascending ? va - vb : vb - va;
            });
            const mRows: RowDef[] = sortedMacros.map((r) => ({
              cells: [r.mesoregion, fmtInt(r.municipios), formatRowVal(valOf(r), mSel)],
            }));
            if (mData.total_geral) {
              const t = mData.total_geral;
              mRows.push({
                variant: "total",
                cells: ["Estado (SC)", fmtInt(t.municipios), formatRowVal(valOf(t), mSel)],
              });
            }
            renderTable(macroTbl, mRows);
          }
        }
      }
    } catch (err) {
      if (isAbortError(err) || !req.isCurrent()) return;
      const cap = document.getElementById("mapa-caption");
      if (cap && cap.textContent?.startsWith("Carregando")) cap.textContent = "Dados diários fechados";
      const fraseEl = document.getElementById("mapa-extremo-frase");
      if (fraseEl) fraseEl.textContent = "";
      renderErrorState(stateEl, "Não foi possível carregar os dados do mapa.", () => void loadAll());
    } finally {
      req.finish();
    }
  };

  // Recordes desde a primeira data disponível (carregados uma vez)
  const loadRecordes = async () => {
    try {
      const res = await fetch("/api/v1/extremos/recordes");
      if (!res.ok) return;
      const data = (await res.json()) as RecordesResp;
      const tit = document.getElementById("mapa-recordes-titulo");
      if (tit && data.data_inicial) {
        tit.textContent = `Recordes desde ${formatarDataISO(data.data_inicial)}`;
      }
      const fillRec = (id: string, items: RecordeItem[], unit: string) => {
        const tbl = document.getElementById(id) as HTMLTableElement | null;
        if (!tbl) return;
        renderTable(
          tbl,
          items.map((it) => ({
            cells: [
              { text: it.city_name, href: `/cidades/${it.slug}` },
              `${fmt1(it.valor)}\u00A0${unit}`,
              formatarDataISO(it.data),
            ],
          })),
        );
      };
      fillRec("tabela-rec-calor", data.calor ?? [], "°C");
      fillRec("tabela-rec-frio", data.frio ?? [], "°C");
      fillRec("tabela-rec-chuva", data.chuva_dia ?? [], "mm");
    } catch {
      // mantém seção limpa sem quebrar o restante da página
    }
  };

  for (const b of indBtns) {
    b.addEventListener("click", () => {
      const next = parseIndicador(b.dataset.indicador ?? null);
      if (next === indicador) return;
      indicador = next;
      syncURL();
      void loadAll();
    });
  }

  for (const b of medBtns) {
    b.addEventListener("click", () => {
      const next = parseMedida(b.dataset.medida ?? null);
      if (next === medida) return;
      medida = next;
      syncURL();
      void loadAll();
    });
  }

  verTodosBtn?.addEventListener("click", () => {
    if (!todosWrap) return;
    const willShow = todosWrap.hidden;
    todosWrap.hidden = !willShow;
    verTodosBtn.textContent = willShow ? "Ocultar tabela completa" : "Ver os 295 municípios";
    if (willShow) renderAllRowsTable();
  });

  ordenarSel?.addEventListener("change", () => renderAllRowsTable());

  csvBtn?.addEventListener("click", () => {
    const m = metaForSelection();
    downloadCSV(
      ["Município", "Macrorregião", m.valColTitle, m.extraColTitle],
      currentRows.map((r) => [r.city_name, r.mesoregion, r.value, r.extra]),
      `weather-analytics-mapa-${indicador}-${medida}.csv`,
    );
  });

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

  mesoSelect?.addEventListener("change", () => {
    meso = mesoSelect.value;
    syncURL();
    void loadAll();
  });

  onUrlPop((params) => {
    indicador = parseIndicador(params.get("indicador"));
    medida = parseMedida(params.get("medida"));
    const d = Number(params.get("days"));
    days = [7, 30, 90].includes(d) ? d : 30;
    meso = params.get("meso") || "Todas";
    periodCtrl.setValue(days);
    if (mesoSelect) mesoSelect.value = meso;
    void loadAll();
  });

  onThemeChange(() => {
    if (currentRows.length > 0) renderData(currentRows);
  });

  void loadAll();
  void loadRecordes();
}
