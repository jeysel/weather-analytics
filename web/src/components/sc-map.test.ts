import assert from "node:assert/strict";
import test from "node:test";
import { buildRoundedPieces } from "./map-scale.ts";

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
