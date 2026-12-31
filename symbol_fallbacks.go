package main

import (
	"embed"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"
)

//go:embed resources/icons/*.svg
var symbolFallbackFiles embed.FS

var symbolFallbacks = loadSymbolFallbacks()

func loadSymbolFallbacks() map[string]*ui.SVG {
	const directory = "resources/icons"
	files, err := symbolFallbackFiles.ReadDir(directory)
	if err != nil {
		log.Fatal(err)
	}
	fallbacks := make(map[string]*ui.SVG, len(files))
	for _, file := range files {
		drawing, err := symbolFallbackFiles.ReadFile(directory + "/" + file.Name())
		if err != nil {
			log.Fatal(err)
		}
		fallbacks[strings.TrimSuffix(file.Name(), ".svg")] = ui.MustParseSVG(drawing)
	}
	return fallbacks
}
