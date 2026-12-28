import assert from "node:assert/strict";
import test from "node:test";
import { buildIntegerPieces, buildRoundedPieces } from "./map-scale.ts";

const COLORS = ["#1", "#2", "#3", "#4", "#5"] as const;

test("buildRoundedPieces cobre [min, max] e nenhuma classe excede 40% em distribuição assimétrica", () => {
  const values: number[] = [];
  for (let i = 0; i < 295; i++) {
    values.push(Number((20 + (i / 294) * 18 + Math.sin(i) * 0.6).toFixed(1)));
  }
  const pieces = buildRoundedPieces(values, COLORS, "°C");
  assert.equal(pieces.length, 5);

  const counts = [0, 0, 0, 0, 0];
  for (const v of values) {
    if (pieces[0]!.lt !== undefined && v < pieces[0]!.lt) counts[0]!++;
    else if (pieces[1]!.lt !== undefined && v < pieces[1]!.lt) counts[1]!++;
    else if (pieces[2]!.lt !== undefined && v < pieces[2]!.lt) counts[2]!++;
    else if (pieces[3]!.lt !== undefined && v < pieces[3]!.lt) counts[3]!++;
    else counts[4]!++;
  }
  assert.equal(counts.reduce((a, b) => a + b, 0), 295);
  for (const c of counts) {
    assert.ok(c / 295 <= 0.40, `classe excedeu 40%: ${c}/295 (${counts.join(", ")})`);
  }
  assert.ok(pieces[4]!.label.includes("°C"));
});

const DIAS = { one: "dia", many: "dias" };
const labels = (values: (number | null)[]) =>
  buildIntegerPieces(values, COLORS, DIAS).map((p) => p.label.replace("\u00A0", " "));

// Cada valor cai em exatamente uma classe e nenhuma classe fica vazia.
function assertPartition(values: (number | null)[]): number[] {
  const pieces = buildIntegerPieces(values, COLORS, DIAS);
  const nums = values.filter((v): v is number => v !== null);
  const counts = pieces.map((p) => nums.filter((v) => v >= p.gte! && v <= p.lte!).length);
  assert.equal(counts.reduce((a, b) => a + b, 0), nums.length);
  assert.ok(counts.every((c) => c > 0), `classe vazia: ${counts.join(", ")}`);
  assert.equal(new Set(pieces.map((p) => p.color)).size, pieces.length);
  return counts;
}

test("buildIntegerPieces usa inteiros sem sobreposição nem classe vazia", () => {
  assert.deepEqual(labels([0, 0, 1, 1, 2, 2, 7, 3, 3, 4, 5]).length, 5);
  assert.deepEqual(labels([0, 0, 0, 1, 1, 1, 2, 2, 2, 3]), ["0", "1", "2", "3 dias"]);
  // Distribuição típica: muitos municípios em 0 e cauda longa.
  const skewed = [...Array(110).fill(0), ...Array(70).fill(1), ...Array(50).fill(2), ...Array(30).fill(3), ...Array(20).fill(4), 5, 5, 6, 7, 7, 12, 19, 23, 40, 41, 41, 41, 41, 41, 41];
  assertPartition(skewed);
  const wide = Array.from({ length: 295 }, (_, i) => Math.floor(i / 6));
  for (const c of assertPartition(wide)) assert.ok(c / 295 <= 0.4);
});

test("buildIntegerPieces com pouca variação reduz o número de classes", () => {
  assert.deepEqual(labels(Array(295).fill(0)), ["0 dias"]);
  assert.deepEqual(labels(Array(295).fill(1)), ["1 dia"]);
  assert.deepEqual(labels([0, 0, 0, 1]), ["0", "1 dia"]);
  assert.deepEqual(labels([null, 3, 9, 9]), ["3", "9 dias"]);
  assert.deepEqual(labels([null, null]), ["sem dado"]);
  for (const v of [[0], [0, 1], [2, 2, 5], [null, 0, 30]]) assertPartition(v);
});
