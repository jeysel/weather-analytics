import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import { renderMetricStrip, type MetricComparisonItem } from "./metric-comparison.ts";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../../..");

interface SimpleNode {
  tag: string;
  className: string;
  text: string;
  children: SimpleNode[];
}

interface MockElement {
  tagName: string;
  className: string;
  href: string;
  textContent: string;
  children: Array<MockElement | { nodeType: 3; textContent: string }>;
  appendChild: (child: MockElement | { nodeType: 3; textContent: string }) => void;
  replaceChildren: () => void;
}

function createMockElement(tag: string): MockElement {
  const el: MockElement = {
    tagName: tag.toLowerCase(),
    className: "",
    href: "",
    textContent: "",
    children: [],
    appendChild(child) {
      this.children.push(child);
    },
    replaceChildren() {
      this.children = [];
    },
  };
  return el;
}

function mockElementToSimple(el: MockElement): SimpleNode {
  const elementChildren = el.children
    .filter((c): c is MockElement => "tagName" in c)
    .map(mockElementToSimple);
  return {
    tag: el.tagName,
    className: el.className,
    text: el.textContent.trim(),
    children: elementChildren,
  };
}

function renderWithMockDOM(items: MetricComparisonItem[]): SimpleNode[] {
  const prevDoc = globalThis.document;
  (globalThis as unknown as { document: unknown }).document = {
    createElement: (tag: string) => createMockElement(tag),
    createTextNode: (text: string) => ({ nodeType: 3 as const, textContent: text }),
  };
  try {
    const container = createMockElement("div");
    renderMetricStrip(container as unknown as HTMLElement, items);
    return container.children
      .filter((c): c is MockElement => "tagName" in c)
      .map(mockElementToSimple);
  } finally {
    (globalThis as unknown as { document: unknown }).document = prevDoc;
  }
}

function decodeHtmlEntities(s: string): string {
  return s
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&amp;/g, "&")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'");
}

function extractElementHtmlById(html: string, id: string): string {
  const openRe = new RegExp(`<([a-z0-9]+)\\b[^>]*\\bid="${id}"[^>]*>`, "i");
  const m = openRe.exec(html);
  assert.ok(m, `Elemento #${id} não encontrado no template`);
  const rootTag = m[1].toLowerCase();
  const contentStart = m.index + m[0].length;
  const tagRe = new RegExp(`<(\\/)?${rootTag}\\b[^>]*>`, "gi");
  tagRe.lastIndex = contentStart;
  let depth = 1;
  let match: RegExpExecArray | null;
  while ((match = tagRe.exec(html)) !== null) {
    if (match[1]) depth--;
    else depth++;
    if (depth === 0) {
      return html.slice(contentStart, match.index);
    }
  }
  throw new Error(`Fechamento de #${id} (<${rootTag}>) não encontrado`);
}

function parseHtmlFragment(fragment: string): SimpleNode[] {
  const root: SimpleNode = { tag: "root", className: "", text: "", children: [] };
  const stack: SimpleNode[] = [root];
  const tokenRe = /<(\/)?([a-z0-9]+)([^>]*)>|([^<]+)/gi;
  let match: RegExpExecArray | null;
  while ((match = tokenRe.exec(fragment)) !== null) {
    const [, closing, tagName, attrs, textChunk] = match;
    if (textChunk !== undefined) {
      const trimmed = decodeHtmlEntities(textChunk).trim();
      if (trimmed !== "") {
        const cur = stack[stack.length - 1];
        cur.text = cur.text ? `${cur.text} ${trimmed}` : trimmed;
      }
      continue;
    }
    if (closing) {
      if (stack.length > 1) stack.pop();
      continue;
    }
    const classMatch = /\bclass="([^"]*)"/.exec(attrs);
    const node: SimpleNode = {
      tag: tagName.toLowerCase(),
      className: classMatch ? classMatch[1].trim() : "",
      text: "",
      children: [],
    };
    stack[stack.length - 1].children.push(node);
    if (!attrs.trimEnd().endsWith("/")) {
      stack.push(node);
    }
  }
  return root.children;
}

function assertKpiPlaceholderMatchesRender(
  templateName: string,
  containerId: string,
  items: MetricComparisonItem[],
): void {
  const html = fs.readFileSync(
    path.join(repoRoot, "api/internal/web/templates", templateName),
    "utf8",
  );
  const templateNodes = parseHtmlFragment(extractElementHtmlById(html, containerId));
  const renderedNodes = renderWithMockDOM(items);

  assert.equal(
    templateNodes.length,
    renderedNodes.length,
    `${templateName} #${containerId}: quantidade de .kpi-item difere do renderMetricStrip`,
  );

  for (let i = 0; i < renderedNodes.length; i++) {
    const tpl = templateNodes[i];
    const ren = renderedNodes[i];
    const ctx = `${templateName} #${containerId} item[${i}]`;

    assert.equal(tpl.tag, ren.tag, `${ctx}: tag raiz difere`);
    assert.equal(tpl.className, ren.className, `${ctx}: classe raiz difere`);

    assert.deepEqual(
      tpl.children.map((c) => `${c.tag}.${c.className}`),
      ren.children.map((c) => `${c.tag}.${c.className}`),
      `${ctx}: estrutura de filhos diretos difere do renderMetricStrip`,
    );

    const tplLabel = tpl.children.find((c) => c.className === "kpi-item__label");
    const renLabel = ren.children.find((c) => c.className === "kpi-item__label");
    assert.equal(tplLabel?.text, renLabel?.text, `${ctx}: rótulo provisório difere`);

    const tplRow = tpl.children.find((c) => c.className === "kpi-item__row");
    const renRow = ren.children.find((c) => c.className === "kpi-item__row");
    assert.ok(tplRow && renRow, `${ctx}: .kpi-item__row ausente`);
    assert.equal(
      `${tplRow.children[0]?.tag}.${tplRow.children[0]?.className}`,
      `${renRow.children[0]?.tag}.${renRow.children[0]?.className}`,
      `${ctx}: elemento de valor dentro de .kpi-item__row difere`,
    );

    const tplPeak = tpl.children.find((c) => c.className === "kpi-peak");
    const renPeak = ren.children.find((c) => c.className === "kpi-peak");
    if (renPeak) {
      assert.ok(tplPeak, `${ctx}: bloco .kpi-peak ausente no placeholder`);
      assert.deepEqual(
        tplPeak.children.map((c) => `${c.tag}.${c.className}`),
        renPeak.children.map((c) => `${c.tag}.${c.className}`),
        `${ctx}: estrutura interna de .kpi-peak difere`,
      );
      const tplHead = tplPeak.children.find((c) => c.className === "kpi-peak__head");
      const renHead = renPeak.children.find((c) => c.className === "kpi-peak__head");
      assert.equal(tplHead?.text, renHead?.text, `${ctx}: cabeçalho de .kpi-peak difere`);

      const tplLines = tplPeak.children.filter((c) => c.className === "kpi-peak__line");
      const renLines = renPeak.children.filter((c) => c.className === "kpi-peak__line");
      for (let j = 0; j < renLines.length; j++) {
        const renVal = renLines[j].children.find((c) => c.className === "kpi-peak__value");
        const tplVal = tplLines[j].children.find((c) => c.className === "kpi-peak__value");
        assert.ok(renVal && tplVal, `${ctx} peak line[${j}]: .kpi-peak__value ausente`);
        assert.equal(tplVal.tag, renVal.tag, `${ctx} peak line[${j}]: tag de .kpi-peak__value difere`);
      }
    }
  }
}

function extractStringLiterals(source: string, key: "label" | "heading"): string[] {
  const re = new RegExp(`\\b${key}:\\s*"([^"]+)"`, "g");
  const out: string[] = [];
  let m: RegExpExecArray | null;
  while ((m = re.exec(source)) !== null) {
    out.push(m[1]);
  }
  return out;
}

test("home.html #home-kpis coincide em rótulos e estrutura com renderMetricStrip e home.ts", () => {
  const homeTs = fs.readFileSync(path.join(repoRoot, "web/src/pages/home.ts"), "utf8");
  const kpiBlockMatch = /const kpis:\s*MetricComparisonItem\[\]\s*=\s*\[([\s\S]*?)\];\s*renderMetricStrip/.exec(homeTs);
  assert.ok(kpiBlockMatch, "Bloco kpis de home.ts não encontrado");

  const labels = extractStringLiterals(kpiBlockMatch[1], "label");
  const headings = extractStringLiterals(kpiBlockMatch[1], "heading");
  assert.equal(labels.length, 3, "Esperados 3 rótulos de KPI em home.ts");
  assert.equal(headings.length, 3, "Esperados 3 cabeçalhos de pico em home.ts");

  const sampleItems: MetricComparisonItem[] = [
    {
      label: labels[0],
      value: "25,0\u00A0°C",
      subtext: "24,0\u00A0°C na mesma semana",
      peak: {
        heading: headings[0],
        primary: { value: "32,0\u00A0°C", cityName: "Joinville", cityHref: "/cidades/joinville" },
      },
    },
    {
      label: labels[1],
      value: "15,0\u00A0°C",
      subtext: "14,0\u00A0°C na mesma semana",
      peak: {
        heading: headings[1],
        primary: { value: "5,0\u00A0°C", cityName: "São Joaquim", cityHref: "/cidades/sao-joaquim" },
      },
    },
    {
      label: labels[2],
      value: "30,0\u00A0mm",
      subtext: "28,0\u00A0mm na mesma semana",
      peak: {
        heading: headings[2],
        primary: { prefix: "Acumulado", value: "90,0\u00A0mm", cityName: "Blumenau", cityHref: "/cidades/blumenau" },
        secondary: { prefix: "Em um dia", value: "45,0\u00A0mm", cityName: "Blumenau", cityHref: "/cidades/blumenau" },
      },
    },
  ];

  assertKpiPlaceholderMatchesRender("home.html", "home-kpis", sampleItems);
});

test("cidade-detalhe.html #cidade-semana-kpis coincide com renderMetricStrip e cidades.ts", () => {
  const cidadesTs = fs.readFileSync(path.join(repoRoot, "web/src/pages/cidades.ts"), "utf8");
  const semanaMatch = /renderMetricStrip\(semanaHost,\s*\[([\s\S]*?)\]\);/.exec(cidadesTs);
  assert.ok(semanaMatch, "Chamada renderMetricStrip(semanaHost, ...) em cidades.ts não encontrada");

  const labels = extractStringLiterals(semanaMatch[1], "label");
  assert.equal(labels.length, 4, "Esperados 4 rótulos de KPI semanal em cidades.ts");

  const sampleItems: MetricComparisonItem[] = labels.map((label) => ({
    label,
    value: "25,0\u00A0°C",
    subtext: "Típico: 24,0\u00A0°C",
  }));

  assertKpiPlaceholderMatchesRender("cidade-detalhe.html", "cidade-semana-kpis", sampleItems);
});

test("cidade-detalhe.html #cidade-mes-seca-kpis coincide com renderMetricStrip e cidades.ts", () => {
  const cidadesTs = fs.readFileSync(path.join(repoRoot, "web/src/pages/cidades.ts"), "utf8");
  const mesMatch = /const mesKpiHost = document\.getElementById\("cidade-mes-seca-kpis"\);([\s\S]*?)renderMetricStrip\(mesKpiHost,\s*kpis\);/.exec(cidadesTs);
  assert.ok(mesMatch, "Bloco de KPIs mensais/seca em cidades.ts não encontrado");

  const labels = extractStringLiterals(mesMatch[1], "label");
  assert.equal(labels.length, 3, "Esperados 3 rótulos de KPI mensal/seca em cidades.ts");

  const sampleItems: MetricComparisonItem[] = labels.map((label) => ({
    label,
    value: "10",
    subtext: "Subtexto",
  }));

  assertKpiPlaceholderMatchesRender("cidade-detalhe.html", "cidade-mes-seca-kpis", sampleItems);
});
