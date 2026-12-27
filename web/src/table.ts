// Re-exporta componente de tabela acessível e CSV pt-BR (spec 042).

export {
  buildCSV,
  downloadCSV,
  escapeCSVField,
  renderTable,
  type RenderTableOptions,
  type RowCell,
  type RowDef,
} from "./components/table";

import { downloadCSV } from "./components/table";

export function exportTableCSV(table: HTMLTableElement, filename: string): void {
  const headers = [...(table.tHead?.rows[0]?.cells ?? [])].map((th) => th.textContent?.trim() ?? "");
  const rows = [...(table.tBodies[0]?.rows ?? [])].map((tr) =>
    [...tr.cells].map((td) => td.textContent?.trim() ?? ""),
  );
  downloadCSV(headers, rows, filename);
}
