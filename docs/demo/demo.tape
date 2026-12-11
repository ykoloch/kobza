# The README demo. Record it with:  vhs docs/demo/demo.tape
# Needs vhs, ttyd, ffmpeg, kobza on the PATH and a Nerd Font.
Output docs/demo/demo.gif

Set Shell "bash"
Set FontFamily "JetBrainsMono Nerd Font"
Set FontSize 17
Set Width 1400
Set Height 960
Set Padding 14
Set Theme "GitHub Dark"
Set TypingSpeed 80ms
Set Framerate 20

# the sandbox: a throwaway git repo, a clean config
Hide
Type "export PS1='$ '" Enter
Type ". docs/demo/setup.sh" Enter
Type "clear" Enter
Show

Type "kobza main.go" Enter
Sleep 2500ms

# select first, then act: 3w selects three words, d deletes them
Type "27G"
Sleep 800ms
Type "3w"
Sleep 2500ms
Type "d"
Sleep 1800ms
Type "u"
Sleep 1500ms

# text objects: mi" selects what is inside the quotes, c changes it
Type "61G"
Type "fa"
Sleep 800ms
Type 'mi"'
Sleep 2500ms
Type "c"
Type "plum"
Escape
Sleep 2s

# tree-sitter: A-o grows the selection to the syntax node around it
Type "42G"
Type "l"
Type "miw"
Sleep 1500ms
Alt+o
Sleep 1500ms
Alt+o
Sleep 1500ms
Alt+o
Sleep 2s

# s selects every match of a regex inside the selection: three cursors at once
Type "s"
Type "names"
Sleep 1s
Enter
Sleep 2500ms
Type "c"
Type "list"
Escape
Sleep 2500ms

# jump from function to function, fold one
Type "]f"
Sleep 1800ms
Type "za"
Sleep 2s
Type "za"
Sleep 1s

# the changes since the last commit
Type "gg"
Type "]g"
Sleep 1500ms
Type "]g"
Sleep 1500ms

# search the project, with the hits as you type
Space
Sleep 1s
Type "/"
Sleep 600ms
Type "Total"
Sleep 3s
Escape
Sleep 800ms

# a fuzzy picker with a preview
Space
Sleep 800ms
Type "f"
Sleep 800ms
Type "usr"
Sleep 3s
Escape
Sleep 1s
