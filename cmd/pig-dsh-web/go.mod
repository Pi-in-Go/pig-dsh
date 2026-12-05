module github.com/Pi-in-Go/pig-dsh/cmd/pig-dsh-web

go 1.26

require github.com/Pi-in-Go/pig-dsh/components/pig-dsh/extensions/pig-dsh v0.0.0

require github.com/MichaelKinsy/PiG/extensions/sdk v0.9.0 // indirect

replace github.com/Pi-in-Go/pig-dsh/components/pig-dsh/extensions/pig-dsh => ../../components/pig-dsh/extensions/pig-dsh
