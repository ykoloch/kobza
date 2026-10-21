package main

import (
	"errors"
	"log"
	"os"

	"github.com/ykoloch/kobza/internal/text"
)

func main() {
	var content []byte
	if len(os.Args) >= 2 {
		fName := os.Args[1]

		var err error
		content, err = os.ReadFile(fName)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Fatalln(err)
		}
	}

	app := new(App)
	app.buf = text.New(content)
	app.Init()
	defer app.scr.Fini()

	app.Run()
}
