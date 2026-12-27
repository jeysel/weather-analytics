// Página Relatório por Cidade (specs 039, 042, 043).

import { enhanceCitySelect } from "../citypicker";
import { setPageMetaDate } from "../components/page-header";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
import { downloadCSV, renderTable, type RowDef } from "../components/table";
import { fmt1, formatarDataISO, slugifyCity } from "../format";
import { createRequestController, isAbortError, readUrlParams, syncUrlParams } from "../url-state";

interface DiaRow {
  date: string;
  city_name: string;
  temp_max_c: number | null;
  temp_min_c: number | null;
  precipitation_mm: number | null;
  wind_speed_max_kmh: number | null;
}

interface SubtotalRow {
  city_name: string;
  temp_maxima: number | null;
  temp_maxima_media: number | null;
  temp_minima: number | null;
  temp_minima_media: number | null;
  precip_acumulada: number | null;
  vento_maximo: number | null;
}

interface RelatorioResponse {
  dias: DiaRow[];
  subtotais: SubtotalRow[];
  total_geral: SubtotalRow | null;
  fim_efetivo?: string | null;
  periodo_limitado?: boolean;
}

const DEFAULT_CITIES = ["Florianópolis", "Joinville"];

function subtrairDias(iso: string, dias: number): string {
  const d = new Date(`${iso}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() - dias);
  return d.toISOString().slice(0, 10);
}

function foldMedia(valor: number | null, media: number | null): string {
  if (valor === null) return "—";
  return `${fmt1(valor)} (méd. ${fmt1(media)})`;
}

function linhaFecho(rotulo: string, s: SubtotalRow, variant: "subtotal" | "total"): RowDef {
  return {
    cells: [
      "",
      rotulo,
      foldMedia(s.temp_maxima, s.temp_maxima_media),
      foldMedia(s.temp_minima, s.temp_minima_media),
      fmt1(s.precip_acumulada),
      fmt1(s.vento_maximo),
    ],
    variant,
  };
}

export function initRelatorioCidade(): void {
  const select = document.getElementById("filtro-cidades") as HTMLSelectElement | null;
  const inicioInput = document.getElementById("filtro-inicio") as HTMLInputElement | null;
  const fimInput = document.getElementById("filtro-fim") as HTMLInputElement | null;
  const tabela = document.getElementById("tabela-relatorio") as HTMLTableElement | null;
  const stateEl = document.getElementById("relatorio-state");
  const avisoEl = document.getElementById("relatorio-aviso");
  const captionEl = document.getElementById("relatorio-caption");
  const acoesEl = document.getElementById("relatorio-acoes");
  const csvBtn = document.getElementById("btn-exportar-csv") as HTMLButtonElement | null;
  const shareBtn = document.getElementById("btn-compartilhar") as HTMLAnchorElement | null;

  if (!select || !inicioInput || !fimInput || !tabela || !stateEl) return;

  const ctrl = createRequestController();
  let cidadesValidas = new Set<string>();
  let minDate = "";
  let maxDate = "";
  let lastDados: RelatorioResponse | null = null;
  let picker: ReturnType<typeof enhanceCitySelect> | null = null;

  function pickDefaults(allCities: string[]): string[] {
    const found = DEFAULT_CITIES.filter((c) => cidadesValidas.has(c));
    if (found.length > 0) return found;
    return allCities.slice(0, 2);
  }

  function applyUrlToInputs(allCities: string[]): void {
    const qs = readUrlParams();
    const rawCities = qs.get("cidades");
    const parsedCities = rawCities
      ? rawCities.split(",").filter((c) => cidadesValidas.has(c))
      : [];
    const cities = parsedCities.length > 0 ? parsedCities : pickDefaults(allCities);

    const defFim = maxDate;
    const menos6 = maxDate !== "" ? subtrairDias(maxDate, 6) : "";
    const defInicio = menos6 !== "" && minDate !== "" && menos6 < minDate ? minDate : menos6;

    const uInicio = qs.get("inicio");
    const uFim = qs.get("fim");
    const validIso = (v: string | null): v is string => v !== null && /^\d{4}-\d{2}-\d{2}$/.test(v);

    inicioInput!.value = validIso(uInicio) ? uInicio : defInicio;
    fimInput!.value = validIso(uFim) ? uFim : defFim;
    picker?.setValue(cities, true);
  }

  function buildCsvRows(dados: RelatorioResponse): (string | number | null)[][] {
    const subMap = new Map(dados.subtotais.map((s) => [s.city_name, s]));
    const byCity = new Map<string, DiaRow[]>();
    for (const d of dados.dias) {
      const list = byCity.get(d.city_name) ?? [];
      list.push(d);
      byCity.set(d.city_name, list);
    }
    const out: (string | number | null)[][] = [];
    for (const [city, dias] of byCity) {
      for (const d of dias) {
        out.push([
          formatarDataISO(d.date),
          city,
          d.temp_max_c,
          d.temp_min_c,
          d.precipitation_mm,
          d.wind_speed_max_kmh,
        ]);
      }
      const sub = subMap.get(city);
      if (sub) {
        out.push([
          "",
          `Subtotal — ${city}`,
          sub.temp_maxima,
          sub.temp_minima,
          sub.precip_acumulada,
          sub.vento_maximo,
        ]);
      }
    }
    if (dados.total_geral) {
      out.push([
        "",
        "Total Geral",
        dados.total_geral.temp_maxima,
        dados.total_geral.temp_minima,
        dados.total_geral.precip_acumulada,
        dados.total_geral.vento_maximo,
      ]);
    }
    return out;
  }

  function renderDados(dados: RelatorioResponse, cidades: string[], inicio: string, fim: string): void {
    lastDados = dados;
    const fimEfetivo = dados.fim_efetivo ?? fim;

    if (avisoEl) {
      if (dados.periodo_limitado) {
        avisoEl.hidden = false;
        avisoEl.textContent =
          `Período limitado ao dia fechado: exibindo dados de ${formatarDataISO(inicio)} a ${formatarDataISO(fimEfetivo)}.`;
      } else {
        avisoEl.hidden = true;
        avisoEl.textContent = "";
      }
    }

    if (captionEl) {
      captionEl.hidden = false;
      captionEl.textContent =
        `Municípios: ${cidades.join(", ")} · Período efetivo: ${formatarDataISO(inicio)} a ${formatarDataISO(fimEfetivo)}`;
    }

    const subMap = new Map(dados.subtotais.map((s) => [s.city_name, s]));
    const byCity = new Map<string, DiaRow[]>();
    for (const d of dados.dias) {
      const list = byCity.get(d.city_name) ?? [];
      list.push(d);
      byCity.set(d.city_name, list);
    }

    const rows: RowDef[] = [];
    for (const [city, dias] of byCity) {
      for (const d of dias) {
        rows.push({
          cells: [
            formatarDataISO(d.date),
            { text: city, href: `/cidades/${slugifyCity(city)}` },
            fmt1(d.temp_max_c),
            fmt1(d.temp_min_c),
            fmt1(d.precipitation_mm),
            fmt1(d.wind_speed_max_kmh),
          ],
        });
      }
      const sub = subMap.get(city);
      if (sub) rows.push(linhaFecho(`Subtotal — ${city}`, sub, "subtotal"));
    }

    if (dados.total_geral) {
      rows.push(linhaFecho("Total Geral", dados.total_geral, "total"));
    }

    clearState(stateEl!);
    const ok = renderTable(tabela!, rows, {
      onEmpty: () => {
        renderEmptyState(stateEl!, "Sem dados para o período e os municípios selecionados.");
      },
    });

    if (acoesEl) acoesEl.hidden = !ok;
    if (ok && shareBtn) {
      const qs = new URLSearchParams({ cidades: cidades.join(","), inicio, fim: fimEfetivo });
      const shareUrl = `${window.location.origin}/relatorio-cidade?${qs.toString()}`;
      const msg =
        `Relatório de clima — ${cidades.join(", ")} ` +
        `(${formatarDataISO(inicio)} a ${formatarDataISO(fimEfetivo)}): ${shareUrl}`;
      shareBtn.href = `https://wa.me/?text=${encodeURIComponent(msg)}`;
    }
  }

  async function atualizar(pushHistory: boolean): Promise<void> {
    const cidades = [...select!.selectedOptions].map((o) => o.value);
    const inicio = inicioInput!.value;
    const fim = fimInput!.value;

    syncUrlParams(
      {
        cidades: cidades.length > 0 ? cidades.join(",") : null,
        inicio: inicio || null,
        fim: fim || null,
      },
      pushHistory ? "push" : "replace",
    );

    if (acoesEl) acoesEl.hidden = true;
    if (avisoEl) avisoEl.hidden = true;
    tabela!.hidden = true;

    if (cidades.length === 0) {
      if (captionEl) captionEl.hidden = true;
      renderEmptyState(stateEl!, "Selecione ao menos um município para gerar o relatório.");
      return;
    }
    if (inicio === "" || fim === "") {
      if (captionEl) captionEl.hidden = true;
      renderEmptyState(stateEl!, "Informe a data inicial e a data final.");
      return;
    }
    if (inicio > fim) {
      if (captionEl) captionEl.hidden = true;
      renderEmptyState(stateEl!, "A data inicial precisa ser anterior ou igual à data final.");
      return;
    }

    renderSkeleton(stateEl!, 6);
    const signal = ctrl.nextSignal();
    const params = new URLSearchParams({ inicio, fim });
    for (const c of cidades) params.append("cidades", c);

    try {
      const resp = await fetch(`/api/v1/relatorio-cidade/dados?${params.toString()}`, { signal });
      if (!resp.ok) {
        renderErrorState(stateEl!, `Não foi possível carregar o relatório (HTTP ${resp.status}).`, () => {
          void atualizar(false);
        });
        return;
      }
      const dados = (await resp.json()) as RelatorioResponse;
      renderDados(dados, cidades, inicio, fim);
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl!, "Falha de rede ao consultar o relatório por cidade.", () => {
        void atualizar(false);
      });
    }
  }

  if (csvBtn) {
    csvBtn.addEventListener("click", () => {
      if (!lastDados) return;
      downloadCSV(
        ["Data", "Município", "Máxima (°C)", "Mínima (°C)", "Chuva (mm)", "Vento máx. (km/h)"],
        buildCsvRows(lastDados),
        "weather-analytics-relatorio-cidade.csv",
      );
    });
  }

  void (async () => {
    renderSkeleton(stateEl, 5);
    try {
      const [cidadesResp, metaResp] = await Promise.all([
        fetch("/api/v1/ref/cidades"),
        fetch("/api/v1/ref/daily-meta"),
      ]);
      const allCities = cidadesResp.ok ? ((await cidadesResp.json()) as string[]) : [];
      cidadesValidas = new Set(allCities);
      for (const c of allCities) {
        const opt = document.createElement("option");
        opt.value = c;
        opt.textContent = c;
        select.appendChild(opt);
      }
      picker = enhanceCitySelect(select);

      if (metaResp.ok) {
        const meta = (await metaResp.json()) as { min_date: string | null; max_date: string | null };
        setPageMetaDate("rel-cidade-meta", meta.max_date);
        if (meta.min_date && meta.max_date) {
          minDate = meta.min_date;
          maxDate = meta.max_date;
          inicioInput.min = minDate;
          fimInput.min = minDate;
        }
      }

      applyUrlToInputs(allCities);
      select.addEventListener("change", () => void atualizar(true));
      inicioInput.addEventListener("change", () => void atualizar(true));
      fimInput.addEventListener("change", () => void atualizar(true));
      window.addEventListener("popstate", () => {
        applyUrlToInputs(allCities);
        void atualizar(false);
      });

      void atualizar(false);
    } catch {
      renderErrorState(stateEl, "Não foi possível inicializar os filtros do relatório.", () => {
        window.location.reload();
      });
    }
  })();
}
