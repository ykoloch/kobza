# A 20 second cut of the demo for social networks, as mp4 (they do not play
# gifs well). Record it with:  vhs docs/demo/short.tape
Output docs/demo/short.mp4

Set Shell "bash"
Set FontFamily "JetBrainsMono Nerd Font"
Set FontSize 17
Set Width 1400
Set Height 960
Set Padding 14
Set Theme "GitHub Dark"
Set TypingSpeed 60ms
Set Framerate 25

Hide
Type "export PS1='$ '" Enter
Type ". docs/demo/setup.sh" Enter
Type "clear" Enter
Show

Type "kobza main.go" Enter
Sleep 1500ms

# select first, then act
Type "27G"
Type "3w"
Sleep 1800ms
Type "d"
Sleep 1s
Type "u"
Sleep 600ms

# inside the quotes
Type "61G"
Type "fa"
Type 'mi"'
Sleep 1500ms
Type "c"
Type "plum"
Escape
Sleep 1s

# the syntax tree, then a regex inside the selection
Type "42G"
Type "l"
Type "miw"
Sleep 600ms
Alt+o
Sleep 700ms
Alt+o
Sleep 700ms
Alt+o
Sleep 1200ms
Type "s"
Type "names"
Enter
Sleep 1800ms
Type "c"
Type "list"
Escape
Sleep 1500ms

# function to function, fold, picker
Type "]f"
Sleep 1s
Type "za"
Sleep 1500ms
Type "za"
Space
Type "f"
Type "usr"
Sleep 2s
Escape
Sleep 500ms
