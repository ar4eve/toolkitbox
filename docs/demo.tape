# Regenerate the real terminal demo:
#   brew install vhs
#   make build
#   vhs docs/demo.tape (run from the repository root)
# The custom theme matches toolkitbox's Storm dark palette so the recording
# has one uniform background, with no mismatched rectangles behind dialogs.
Output "assets/demo.gif"

Set FontSize 15
Set Width 1120
Set Height 700
Set Padding 18
Set Theme { "background": "#0a101d", "foreground": "#e8eef7", "cursor": "#2dd4bf", "selection": "#2dd4bf" }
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
Type ","
Sleep 1600ms
Type "l"
Sleep 1200ms
Type "h"
Sleep 900ms
Escape
Sleep 700ms
Type "?"
Sleep 1500ms
Type "x"
Sleep 500ms
Type "q"
Sleep 500ms
