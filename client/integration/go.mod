module integration

go 1.25.0

require (
	agent-scanner v0.0.0
	connect v0.0.0
	github.com/glebarez/go-sqlite v1.21.2
	github.com/modelcontextprotocol/go-sdk v1.9.1
	github.com/robfig/cron/v3 v3.0.1
	knowledge v0.0.0
	runtimepaths v0.0.0
	skill-scanner v0.0.0
	static-server v0.0.0
)

require (
	github.com/SeriousBug/webp-go-pure v1.2.0
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.17 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/oauth2 v0.35.0 // indirect
	golang.org/x/sync v0.20.0 // indirect
	golang.org/x/sys v0.41.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
	modernc.org/libc v1.22.5 // indirect
	modernc.org/mathutil v1.5.0 // indirect
	modernc.org/memory v1.5.0 // indirect
	modernc.org/sqlite v1.23.1 // indirect
)

replace agent-scanner => ../agent

replace cli-get => ../cli-get

replace connect => ../connect

replace knowledge => ../knowledge

replace runtimepaths => ../runtimepaths

replace skill-scanner => ../skills

replace static-server => ../static
