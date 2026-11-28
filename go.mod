module github.com/goliatone/go-imagefx

go 1.27.3

require (
	github.com/goliatone/go-extension v0.0.0
	github.com/tetratelabs/wazero v1.12.0
)

require golang.org/x/sys v0.49.0 // indirect

replace github.com/goliatone/go-extension => ../go-extension
