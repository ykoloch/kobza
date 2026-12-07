package main

import (
	"log"
	"os"

	"github.com/ykoloch/kobza/internal/clipboard"
	"github.com/ykoloch/kobza/internal/config"
	"github.com/ykoloch/kobza/internal/text"
)

func main() {
	var content []byte
	var path string
	project := false
	if len(os.Args) >= 2 {
		path = os.Args[1]

		// a folder is a project, as in Helix: work in it, pick a file
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			if err := os.Chdir(path); err != nil {
				log.Fatalln(err)
			}
			path, project = "", true
		}

		if path != "" {
			var err error
			if content, err = readFile(path); err != nil {
				log.Fatalln(err)
			}
		}
	}

	app := new(App)
	app.cfg, app.cfgErr = config.Load(config.Path())
	app.buf = text.New(content)
	app.path = path
	// a nil *System in the interface would not be nil: set it only if found
	if sys := clipboard.Detect(); sys != nil {
		app.regs.Sys = sys
	}
	app.Init()
	if project {
		// the folder is the project, shown in the file tree
		app.projectRoot, _ = os.Getwd()
		app.showTree()
	}
	app.restoreFolds()
	defer app.saveAllFolds()
	defer app.scr.Fini()
	defer app.shutdownLSP()

	app.Run()
}
