package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAll295MunicipiosHaveUniqueSlugs(t *testing.T) {
	publicDir := filepath.Join("..", "..", "..", "web", "public")
	list, bySlug, err := LoadCitySlugs(os.DirFS(publicDir))
	if err != nil {
		t.Fatalf("LoadCitySlugs falhou: %v", err)
	}
	if len(list) != 295 {
		t.Fatalf("esperados 295 municípios em sc-municipios.geojson, obtido %d", len(list))
	}
	if len(bySlug) != 295 {
		t.Fatalf("esperados 295 slugs únicos, obtido %d", len(bySlug))
	}

	checks := map[string]string{
		"herval-d-oeste": "Herval d'Oeste",
		"florianopolis":  "Florianópolis",
		"sao-joaquim":    "São Joaquim",
		"grao-para":      "Grão-Pará",
	}
	for s, wantName := range checks {
		got, ok := bySlug[s]
		if !ok {
			t.Errorf("slug esperado %q não encontrado", s)
			continue
		}
		if got.Name != wantName {
			t.Errorf("slug %q mapeou para %q, esperado %q", s, got.Name, wantName)
		}
	}
}
