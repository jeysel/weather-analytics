// Componente de tabela acessível com exportação CSV (; + vírgula decimal + UTF-8 BOM) (specs 021, 042).

export interface RowCell {
  text: string;
  subtext?: string;
  href?: string;
  className?: string;
}

export interface RowDef {
  cells: (string | RowCell | null)[];
  variant?: "subtotal" | "total";
}

export interface RenderTableOptions {
  limit?: number;
  onEmpty?: () => void;
}

function cellText(cell: string | RowCell | null): string {
  if (cell === null) return "—";
  if (typeof cell === "string") return cell;
  return cell.text;
}

function isEmptyCell(cell: string | RowCell | null): boolean {
  const txt = cellText(cell);
  return txt === "" || txt === "—";
}

export function renderTable(
  table: HTMLTableElement,
  rows: RowDef[],
  opts: RenderTableOptions = {},
): boolean {
  const headCells = [...(table.tHead?.rows[0]?.cells ?? [])];
  const labels = headCells.map((th) => th.textContent?.trim() ?? "");
  const numeric = headCells.map((th) => th.classList.contains("col-num"));
  const tbody = table.tBodies[0] ?? table.createTBody();
  tbody.replaceChildren();

  if (rows.length === 0) {
    table.hidden = true;
    opts.onEmpty?.();
    return false;
  }

  table.hidden = false;
  const visible = opts.limit === undefined ? rows : rows.slice(0, opts.limit);
  for (const row of visible) {
    const tr = document.createElement("tr");
    if (row.variant !== undefined) tr.className = `row-${row.variant}`;
    row.cells.forEach((cell, i) => {
      const td = document.createElement("td");
      const empty = isEmptyCell(cell);
      const txt = cell === null ? "—" : cellText(cell);

      if (cell !== null && typeof cell !== "string" && cell.href !== undefined) {
        const a = document.createElement("a");
        a.href = cell.href;
        a.textContent = txt;
        td.appendChild(a);
      } else if (cell !== null && typeof cell !== "string" && cell.className !== undefined) {
        const span = document.createElement("span");
        span.className = cell.className;
        span.textContent = txt;
        td.appendChild(span);
      } else {
        td.textContent = txt;
      }

      if (cell !== null && typeof cell !== "string" && cell.subtext) {
        const sub = document.createElement("span");
        sub.className = "cell-sub";
        sub.textContent = cell.subtext;
        td.appendChild(sub);
      }

      if (empty) td.dataset.empty = "";
      const label = labels[i];
      if (label !== undefined && label !== "") td.dataset.label = label;
      if (numeric[i] === true) td.className = "col-num";
      tr.appendChild(td);
    });
    tbody.appendChild(tr);
  }
  return true;
}

export function escapeCSVField(val: string): string {
  const clean = val.replace(/\r?\n/g, " ").trim();
  if (/[";\r\n]/.test(clean)) return `"${clean.replace(/"/g, '""')}"`;
  return clean;
}

// Gera conteúdo CSV em pt-BR: separador ';', vírgula decimal, UTF-8 com BOM.
export function buildCSV(headers: string[], rows: (string | number | null | undefined)[][]): string {
  const lines: string[] = [];
  if (headers.length > 0) {
    lines.push(headers.map(escapeCSVField).join(";"));
  }
  for (const row of rows) {
    const formatted = row.map((v) => {
      if (v === null || v === undefined) return "";
      if (typeof v === "number") {
        if (Number.isNaN(v)) return "";
        return String(v).replace(".", ",");
      }
      return escapeCSVField(v);
    });
    lines.push(formatted.join(";"));
  }
  return `\uFEFF${lines.join("\n")}\n`;
}

export function downloadCSV(
  headers: string[],
  rows: (string | number | null | undefined)[][],
  filename: string,
): void {
  const csv = buildCSV(headers, rows);
  const blob = new Blob([csv], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename.endsWith(".csv") ? filename : `${filename}.csv`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}
