package rules

import (
	"fmt"
	"os"
	"path/filepath"
)

// SeedFile copies defaultPath to path if path does not exist yet (or is
// empty).
//
// Regeln som redigeras i webbläsaren ligger på en volym som överlever
// omstarter. Första gången containern startar finns det ingen regelfil på
// volymen, och då kopieras den version som bakades in i imagen. Senare
// starter behåller den sparade versionen - en redigerad regel ska inte
// försvinna bara för att containern startades om.
func SeedFile(path, defaultPath string) error {
	if path == "" || defaultPath == "" {
		return nil
	}

	if info, err := os.Stat(path); err == nil {
		if info.Size() > 0 {
			// Filen finns redan - spara inte över den sparade versionen.
			return nil
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("kunde inte kontrollera regelfilen %s: %w", path, err)
	}

	data, err := os.ReadFile(defaultPath)
	if err != nil {
		return fmt.Errorf("kunde inte läsa standardreglerna %s: %w", defaultPath, err)
	}

	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("kunde inte skapa katalogen %s: %w", dir, err)
		}
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("kunde inte skriva regelfilen %s: %w", path, err)
	}

	return nil
}
