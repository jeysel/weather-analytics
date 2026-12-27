import assert from "node:assert/strict";
import test from "node:test";

import { buildSearchString, createRequestController, readUrlParams } from "./url-state.ts";

test("buildSearchString omite valores vazios e preserva ordem", () => {
  assert.equal(
    buildSearchString({ days: "30", meso: "", city: "Florianópolis", empty: undefined }),
    "?days=30&city=Florian%C3%B3polis",
  );
  assert.equal(buildSearchString({ a: "", b: null }), "");
});

test("readUrlParams decodifica query string corretamente", () => {
  const params = readUrlParams("?days=90&meso=Vale+do+Itaja%C3%AD");
  assert.equal(params.get("days"), "90");
  assert.equal(params.get("meso"), "Vale do Itajaí");
});

test("createRequestController cancela requisição anterior ao iniciar nova", () => {
  const ctrl = createRequestController();
  const s1 = ctrl.nextSignal();
  assert.equal(s1.aborted, false);
  const s2 = ctrl.nextSignal();
  assert.equal(s1.aborted, true);
  assert.equal(s2.aborted, false);
  ctrl.abort();
  assert.equal(s2.aborted, true);
});
