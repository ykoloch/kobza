package main

import (
	"errors"
	"log"
	"os"

	"github.com/ykoloch/kobza/internal/text"
)

func main() {
	var content []byte
	var path string
	if len(os.Args) >= 2 {
		path = os.Args[1]

		var err error
		content, err = os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Fatalln(err)
		}
	}

	app := new(App)
	app.buf = text.New(content)
	app.path = path
	app.Init()
	defer app.scr.Fini()

	app.Run()
}
