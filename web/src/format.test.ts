import assert from "node:assert/strict";
import test from "node:test";

import {
  fmt1,
  fmtInt,
  fmtN,
  fmtPctDelta,
  fmtSigned,
  formatarDataISO,
  formatarDiaMesISO,
  formatarMesISO,
  formatarPeriodoExtenso,
  slugifyCity,
} from "./format.ts";

test("fmt1 e fmtN usam vírgula decimal, ponto de milhar e sinal de menos tipográfico em pt-BR", () => {
  assert.equal(fmt1(32.5), "32,5");
  assert.equal(fmt1(-2.4), "−2,4");
  assert.equal(fmt1(1234.56), "1.234,6");
  assert.equal(fmt1(null), "—");
  assert.equal(fmtN(14.123, 2), "14,12");
  assert.equal(fmtN(-12.34, 2), "−12,34");
  assert.equal(fmtInt(12345), "12.345");
  assert.equal(fmtInt(-5), "−5");
});

test("fmtSigned e fmtPctDelta formatam sinais em pt-BR", () => {
  assert.equal(fmtSigned(4.4), "+4,4");
  assert.equal(fmtSigned(-3.1), "−3,1");
  assert.equal(fmtSigned(0), "0,0");
  assert.equal(fmtPctDelta(-57), "57% menos");
  assert.equal(fmtPctDelta(25), "25% mais");
  assert.equal(fmtPctDelta(0), "na média");
});

test("formatação de datas e períodos sem deslocamento de fuso", () => {
  assert.equal(formatarDataISO("2026-12-26"), "26/12/2026");
  assert.equal(formatarDiaMesISO("2026-12-26"), "26/12");
  assert.equal(formatarMesISO("2026-12"), "12/2026");
  assert.equal(formatarPeriodoExtenso("2026-12-20", "2026-12-26"), "20 a 26 de dezembro de 2026");
  assert.equal(formatarPeriodoExtenso("2025-12-28", "2026-01-03"), "28 de dezembro de 2025 a 3 de janeiro de 2026");
});

test("slugifyCity gera slugs consistentes com o backend Go", () => {
  assert.equal(slugifyCity("Florianópolis"), "florianopolis");
  assert.equal(slugifyCity("Herval d'Oeste"), "herval-d-oeste");
  assert.equal(slugifyCity("São José do Cerrito"), "sao-jose-do-cerrito");
  assert.equal(slugifyCity("Grão-Pará"), "grao-para");
});
