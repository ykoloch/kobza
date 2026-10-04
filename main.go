package main

func main() {
	app := new(App)
	app.Init()
	defer app.scr.Fini()

	app.Run()
}
