# How to contribute

Thank you for your interest in improving TinyGo wireless.

Please read these pages first. They apply to this repo too.

- [Contributing guide](https://tinygo.org/docs/guides/contributing/)
- [AI tool policy](https://tinygo.org/docs/guides/contributing/ai-tool-use/), if you use such tools

The rest of this page covers what is different for this repo.

## Add a protocol or feature

Please open a GitHub issue before you start on a new protocol or feature. Someone else may already be working on it. The [roadmap](ROADMAP.md) lists what is still missing.

This repo has the protocols. The drivers for radio chips and the LoRa radio types are in the [drivers](https://github.com/tinygo-org/drivers) repo.

## Branches

Start your branch from `main` and open the pull request against `main`. This repo has no `dev` branch.

## How to run tests

Check the format and run the unit tests. They do not need a radio.

```
gofmt -l .
go vet ./...
go test ./...
```

`gofmt` must not list any files.

Then run the unit tests with TinyGo.

```
tinygo test $(go list ./... | grep -v /examples/)
```

CI does not build the examples for boards, so build the ones your change affects.

| Protocol | Command |
|----------|---------|
| LoRaWAN | `tinygo build -o /dev/null -target=lorae5 ./examples/lora/lorawan/basic-demo` |
| Meshtastic | `tinygo build -o /dev/null -target=lorae5 ./examples/meshtastic/chat` |
| MeshCore | `tinygo build -o /dev/null -target=lorae5 -stack-size=8KB ./examples/meshcore/chat` |

Some examples have their own `go.mod`, so build them from their own directory. The ones for Zigbee, Thread, and IEEE 802.15.4 need a [development build of TinyGo](https://tinygo.org/docs/guides/build/).

```
cd examples/zigbee/light
tinygo build -o /dev/null -target=xiao-esp32c6 .
```

These tests do not use the radio. If you change how a protocol sends or receives, test it on a board too, and say in the pull request which board and radio you used.
