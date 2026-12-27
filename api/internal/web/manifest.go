package web

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

// Assets contém os caminhos resolvidos com hash do entrypoint Vite src/main.ts,
// incluindo o arquivo .woff2 latino da fonte Archivo Variable para preload (spec 042).
type Assets struct {
	MainJS      string
	MainCSS     []string
	FontPreload string
}

type manifestEntry struct {
	File   string   `json:"file"`
	CSS    []string `json:"css"`
	Assets []string `json:"assets"`
}

// LoadMainEntry lê `.vite/manifest.json` a partir de staticFS (fail-fast — spec 006/042).
func LoadMainEntry(staticFS fs.FS) (Assets, error) {
	const manifestRel = ".vite/manifest.json"
	data, err := fs.ReadFile(staticFS, manifestRel)
	if err != nil {
		return Assets{}, fmt.Errorf(
			"manifest do Vite não encontrado em %s — rode `npm run build` em web/ antes de iniciar a API (spec 006): %w",
			manifestRel,
			err,
		)
	}

	var manifest map[string]manifestEntry
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Assets{}, fmt.Errorf("manifest do Vite inválido (%s): %w", manifestRel, err)
	}

	entry, ok := manifest["src/main.ts"]
	if !ok || entry.File == "" {
		return Assets{}, fmt.Errorf("manifest do Vite (%s) não tem entrada válida para src/main.ts (spec 006)", manifestRel)
	}

	cssList := make([]string, 0, len(entry.CSS))
	for _, css := range entry.CSS {
		cssList = append(cssList, "/static/api/"+css)
	}

	// Resolve dinamicamente apenas o subset latino da fonte variável (exclui latin-ext).
	var fontPreload string
	for _, asset := range entry.Assets {
		lower := strings.ToLower(asset)
		if strings.HasSuffix(lower, ".woff2") &&
			strings.Contains(lower, "archivo-latin-") &&
			!strings.Contains(lower, "latin-ext") {
			fontPreload = "/static/api/" + asset
			break
		}
	}

	return Assets{
		MainJS:      "/static/api/" + entry.File,
		MainCSS:     cssList,
		FontPreload: fontPreload,
	}, nil
}
