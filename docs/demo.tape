# Regenerate the real terminal demo:
#   brew install vhs
#   make build
#   vhs docs/demo.tape
Output "../assets/demo.gif"

Set FontSize 15
Set Width 1120
Set Height 700
Set Padding 18
Set Theme "Catppuccin Mocha"
Set CursorBlink false
Set TypingSpeed 60ms

Hide
Type "./toolkitbox --demo"
Enter
Sleep 1500ms
Show
Sleep 1200ms
Type "m"
Sleep 1000ms
Type "j"
Sleep 800ms
Type "i"
Sleep 1800ms
Escape
Sleep 800ms
Type "S"
Sleep 2000ms
Escape
Sleep 800ms
Type "6"
Sleep 1500ms
Type "?"
Sleep 1500ms
Type "x"
Sleep 500ms
Type "q"
Sleep 500ms
