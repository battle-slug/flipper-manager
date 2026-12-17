module flippermanager

// Older versions have known security holes in what the web server uses.
go 1.26.12

require (
	go.bug.st/serial v1.8.0
	google.golang.org/protobuf v1.36.12
)

require (
	github.com/coder/websocket v1.8.16
	golang.org/x/sys v0.43.0 // indirect
)

tool google.golang.org/protobuf/cmd/protoc-gen-go

ignore ./web/node_modules
