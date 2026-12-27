import assert from "node:assert/strict";
import test from "node:test";

import { buildCSV, escapeCSVField } from "./table.ts";

test("buildCSV gera UTF-8 BOM, separador ponto e vírgula e vírgula decimal", () => {
  const csv = buildCSV(
    ["Município", "Máxima (°C)", "Chuva (mm)"],
    [
      ["Florianópolis", 32.5, 14.1],
      ["Herval d'Oeste", null, 0],
    ],
  );
  assert.ok(csv.startsWith("\uFEFF"), "deve começar com UTF-8 BOM");
  const lines = csv.slice(1).trimEnd().split("\n");
  assert.equal(lines.length, 3);
  assert.equal(lines[0], "Município;Máxima (°C);Chuva (mm)");
  assert.equal(lines[1], "Florianópolis;32,5;14,1");
  assert.equal(lines[2], "Herval d'Oeste;;0");
});

test("escapeCSVField protege ponto e vírgula e aspas duplas", () => {
  assert.equal(escapeCSVField('Foz; "Nordeste"'), '"Foz; ""Nordeste"""');
  assert.equal(escapeCSVField("linha1\nlinha2"), "linha1 linha2");
});
