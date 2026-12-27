package web

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"

	"github.com/jeysel/weather-analytics/api/internal/slug"
)

// CitySlug representa um município de Santa Catarina extraído da malha GeoJSON embarcada.
type CitySlug struct {
	Name string
	Slug string
}

type geoJSONCollection struct {
	Features []struct {
		Properties struct {
			Name string `json:"name"`
		} `json:"properties"`
	} `json:"features"`
}

// LoadCitySlugs lê sc-municipios.geojson do staticFS na inicialização e monta
// a lista ordenada e o índice por slug sem depender do BigQuery (spec 043).
func LoadCitySlugs(staticFS fs.FS) ([]CitySlug, map[string]CitySlug, error) {
	raw, err := fs.ReadFile(staticFS, "sc-municipios.geojson")
	if err != nil {
		return nil, nil, fmt.Errorf("erro lendo sc-municipios.geojson: %w", err)
	}
	var col geoJSONCollection
	if err := json.Unmarshal(raw, &col); err != nil {
		return nil, nil, fmt.Errorf("sc-municipios.geojson inválido: %w", err)
	}

	list := make([]CitySlug, 0, len(col.Features))
	bySlug := make(map[string]CitySlug, len(col.Features))
	for _, f := range col.Features {
		name := f.Properties.Name
		if name == "" {
			continue
		}
		s := slug.FromName(name)
		if existing, dup := bySlug[s]; dup {
			return nil, nil, fmt.Errorf("slug duplicado %q para %q e %q", s, existing.Name, name)
		}
		item := CitySlug{Name: name, Slug: s}
		list = append(list, item)
		bySlug[s] = item
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].Name < list[j].Name
	})
	return list, bySlug, nil
}
