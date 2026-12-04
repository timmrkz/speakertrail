module github.com/timmrkz/speakertrail

go 1.27

// What npm installs for the interface is not ours to build or test, and
// one of ESLint's packages, flatted, carries Go code of its own.
ignore ./web/node_modules

require (
	github.com/dsnet/compress v0.0.0-20171208185109-cc9eb1d7ad76
	github.com/gabstv/go-bsdiff v1.0.5
	github.com/gen2brain/malgo v0.11.27
	github.com/k2-fsa/sherpa-onnx-go/v2 v2.0.1
	github.com/klauspost/compress v1.20.4
	github.com/rs/zerolog v1.35.1
	github.com/spf13/afero v1.15.0
	github.com/wailsapp/wails/v3 v3.2.0-nightly.20261123
	go.yaml.in/yaml/v3 v3.0.5
	golang.org/x/sys v0.50.0
	golang.org/x/text v0.42.0
	gopkg.in/natefinch/lumberjack.v2 v2.2.1
)

require (
	github.com/coder/websocket v1.8.15 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	github.com/k2-fsa/sherpa-onnx-go-linux/v2 v2.0.1 // indirect
	github.com/k2-fsa/sherpa-onnx-go-macos/v2 v2.0.1 // indirect
	github.com/k2-fsa/sherpa-onnx-go-windows/v2 v2.0.1 // indirect
	github.com/mattn/go-colorable v0.1.14 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/stretchr/testify v1.12.1 // indirect
	golang.org/x/term v0.46.0 // indirect
)
