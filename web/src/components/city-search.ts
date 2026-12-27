// Componente de busca de município (datalist nativo para busca rápida + Tom Select para selects múltiplos).

import { slugifyCity } from "../format";

export interface CitySearchOptions {
  input: HTMLInputElement;
  datalist: HTMLDataListElement;
  cities: string[];
  onSelect: (cityName: string, slug: string) => void;
}

export function bindCityDatalistSearch(opts: CitySearchOptions): void {
  const { input, datalist, cities, onSelect } = opts;
  datalist.replaceChildren();
  const byLower = new Map<string, string>();
  const bySlug = new Map<string, string>();

  for (const name of cities) {
    const opt = document.createElement("option");
    opt.value = name;
    datalist.appendChild(opt);
    byLower.set(name.toLowerCase(), name);
    bySlug.set(slugifyCity(name), name);
  }

  const resolve = (raw: string): string | null => {
    const trimmed = raw.trim();
    if (trimmed === "") return null;
    return byLower.get(trimmed.toLowerCase()) ?? bySlug.get(slugifyCity(trimmed)) ?? null;
  };

  input.addEventListener("change", () => {
    const match = resolve(input.value);
    if (match !== null) {
      onSelect(match, slugifyCity(match));
    }
  });

  input.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter") {
      const match = resolve(input.value);
      if (match !== null) {
        ev.preventDefault();
        onSelect(match, slugifyCity(match));
      }
    }
  });
}
