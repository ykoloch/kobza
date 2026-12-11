# The README demo in C, the "ao" theme. Record it with:  vhs docs/demo/demo-c.tape
# Needs vhs, ttyd, ffmpeg, clangd, kobza on the PATH and a Nerd Font.
Output docs/demo/demo-c.gif

Set Shell "bash"
Set FontFamily "JetBrainsMono Nerd Font"
Set FontSize 17
Set Width 1400
Set Height 960
Set Padding 14
# the frame around the editor has the background of the ao theme
Set Theme { "name": "ao", "background": "#080d15", "foreground": "#f3f4f6", "cursor": "#f3f4f6", "selection": "#4c1785", "black": "#080d15", "red": "#fa7970", "green": "#81be83", "yellow": "#ffba00", "blue": "#6eb0ff", "magenta": "#d2a8ff", "cyan": "#45b1e8", "white": "#f3f4f6", "brightBlack": "#838a97", "brightRed": "#fa7970", "brightGreen": "#81be83", "brightYellow": "#ffba00", "brightBlue": "#99c7ff", "brightMagenta": "#d2a8ff", "brightCyan": "#45b1e8", "brightWhite": "#f3f4f6" }
Set TypingSpeed 80ms
Set Framerate 20

# the sandbox: a throwaway git repo, a clean config
Hide
Type "export PS1='$ '" Enter
Type ". docs/demo/setup-c.sh" Enter
Type "clear" Enter
Show

Type "kobza main.c" Enter
Sleep 3s

# select first, then act: 3w selects three words, d deletes them
Type "18G"
Sleep 800ms
Type "3w"
Sleep 2500ms
Type "d"
Sleep 1800ms
Type "u"
Sleep 1500ms

# text objects: mi" selects what is inside the quotes, c changes it
Type "55G"
Type "fz"
Sleep 800ms
Type 'mi"'
Sleep 2500ms
Type "c"
Type '%zu squares, total %ld\n'
Escape
Sleep 2s

# tree-sitter: A-o grows the selection to the syntax node around it
Type "36G"
Type "fs"
Type "miw"
Sleep 1500ms
Alt+o
Sleep 1200ms
Alt+o
Sleep 1200ms
Alt+o
Sleep 2s

# s selects every match of a regex inside the selection: three cursors at once
Type "s"
Type "sum"
Sleep 1s
Enter
Sleep 2500ms
Type "c"
Type "total"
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
Type "vec_push"
Sleep 3s
Escape
Sleep 800ms

# a fuzzy picker with a preview
Space
Sleep 800ms
Type "f"
Sleep 800ms
Type "vtest"
Sleep 3s
Escape
Sleep 1s
