module synko.local/desktop

go 1.25.0

require (
	github.com/ebitengine/purego v0.11.3
	synko.local/iphone v0.0.0
)

replace synko.local/iphone => ../ios/Core
