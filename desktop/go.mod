module synko.local/desktop

go 1.25.0

require (
	github.com/ebitengine/purego v0.11.3
	github.com/godbus/dbus/v5 v5.2.4
	synko.local/iphone v0.0.0
)

require golang.org/x/sys v0.27.0 // indirect

replace synko.local/iphone => ../ios/Core
