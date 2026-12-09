package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/ykoloch/kobza/internal/clipboard"
	"github.com/ykoloch/kobza/internal/config"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/tutor"
)

const usage = `Kobza, a modal text editor.

Usage: kobza [file | folder]

  --tutor     open the tutorial
  --version   show the version
  --help      show this help
`

// version is set at release time: -ldflags "-X main.version=v0.2.0".
var version = "dev"

func main() {
	var content []byte
	var path string
	var stamp fileStamp // how the file looked as it was read
	project, practice := false, false
	if len(os.Args) >= 2 {
		switch arg := os.Args[1]; {
		case arg == "--help" || arg == "-h":
			fmt.Print(usage)
			return
		case arg == "--version" || arg == "-v":
			fmt.Println("kobza", version)
			return
		// the tutorial lives in an unnamed buffer: :w can't overwrite it
		case arg == "--tutor":
			content, practice = tutor.Text(), true
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(os.Stderr, "kobza: unknown option %s\n\n%s", arg, usage)
			os.Exit(2)
		default:
			path = arg
		}

		// a folder is a project, as in Helix: work in it, pick a file
		if info, err := os.Stat(path); path != "" && err == nil && info.IsDir() {
			if err := os.Chdir(path); err != nil {
				log.Fatalln(err)
			}
			path, project = "", true
		}

		if path != "" {
			var err error
			stamp = diskStamp(path)
			if content, err = readFile(path); err != nil {
				log.Fatalln(err)
			}
		}
	}

	app := new(App)
	app.cfg, app.cfgErr = config.Load(config.Path())
	app.buf = text.New(content)
	app.path = path
	if path != "" {
		app.noteDisk(path, stamp)
	}
	app.practice = practice
	// a nil *System in the interface would not be nil: set it only if found
	if sys := clipboard.Detect(); sys != nil {
		app.regs.Sys = sys
	}
	app.Init()
	switch {
	case project:
		// the folder is the project, shown in the file tree to pick a file
		app.projectRoot, _ = os.Getwd()
		app.showTree()
	case !practice:
		// the tree is there from the start, the keys stay with the text;
		// the tutorial teaches opening it, so it starts without
		app.showTree()
		app.treeFocus = false
		if path != "" {
			app.tree.Reveal(path)
		}
	}
	app.restoreFolds()
	defer app.saveAllFolds()
	defer app.scr.Fini()
	defer app.shutdownLSP()

	app.Run()
}
