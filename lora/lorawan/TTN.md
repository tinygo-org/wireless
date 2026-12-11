# The Things Network

How to register a device on The Things Network (TTN) with the `ttn-lw-cli` command line tool, and use its keys with the LoRaWAN examples.

The commands come from the [The Things Stack docs](https://www.thethingsindustries.com/docs/concepts/features/cli/). Run any command with `--help` to see all its flags.

## Install the CLI

Linux:

```
sudo snap install ttn-lw-stack
sudo snap alias ttn-lw-stack.ttn-lw-cli ttn-lw-cli
```

macOS:

```
brew install TheThingsNetwork/lorawan-stack/ttn-lw-cli
```

Binaries for other systems are on the [releases page](https://github.com/TheThingsNetwork/lorawan-stack/releases).

## Log in

Pick the cluster for your region, such as `eu1`, `nam1` or `au1`. This writes `.ttn-lw-cli.yml` in the current directory.

```
ttn-lw-cli use eu1.cloud.thethings.network
ttn-lw-cli login
```

`login` opens a browser. Add `--callback=false` to paste the code by hand on a machine without a browser.

## Create an application

```
APP_ID="tinygo-lorawan"
USER_ID="your-ttn-user"
ttn-lw-cli applications create $APP_ID --user-id $USER_ID
```

## Register the device

List the frequency plans to find yours, such as `EU_863_870_TTN` or `US_902_928_FSB_2`.

```
ttn-lw-cli end-devices list-frequency-plans
```

Register an OTAA device for LoRaWAN 1.0.4. TTN gives it a DevEUI and generates the AppKey.

```
DEVICE_ID="pybadge-1"
ttn-lw-cli end-devices create $APP_ID $DEVICE_ID \
  --frequency-plan-id EU_863_870_TTN \
  --lorawan-version 1.0.4 \
  --lorawan-phy-version RP002_V1_0_4 \
  --request-dev-eui \
  --with-root-keys
```

The JoinEUI is left out, so the CLI uses the default of the TTN join server.

## Read the keys

```
ttn-lw-cli end-devices get $APP_ID $DEVICE_ID --root-keys
```

The output has `ids.dev_eui`, `ids.join_eui` and `root_keys.app_key.key`. They are in the usual order, most significant byte first, which is the order `lorawan.Device` uses.

Keep the AppKey secret. Do not commit it.

## Use the keys in basic-demo

Create `examples/lora/lorawan/basic-demo/keys-custom.go` with your values:

```go
//go:build customkeys

package main

func setLorawanKeys() {
	dev.JoinEUI = [8]byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	dev.DevEUI = [8]byte{0x70, 0xB3, 0xD5, 0x7E, 0xD0, 0x00, 0x00, 0x00}
	dev.AppKey = [16]byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	dev.DevNonce = 0
	dev.Radio.SetPublicNetwork(true)
}
```

Then flash it with the `customkeys` tag, for example on a PyBadge with a LoRa FeatherWing:

```
tinygo flash -target pybadge -tags featherwing,customkeys -ldflags="-X main.reg=EU868" ./examples/lora/lorawan/basic-demo
```

## DevNonce

TTN rejects a join request with a DevNonce it has already seen. The example does not save the DevNonce in flash, so it starts again from `dev.DevNonce` after each reset. Before you flash again, raise `dev.DevNonce` above the last value the device used. The TTN Console shows the join requests and their DevNonce.

## Watch the traffic

Follow the events of the application:

```
ttn-lw-cli events subscribe --application-id $APP_ID
```

Queue a downlink on port 42. It goes out after the next uplink.

```
ttn-lw-cli end-devices downlink push $APP_ID $DEVICE_ID \
  --frm-payload 01020304 \
  --priority NORMAL \
  --f-port 42
```

Add `--confirmed` for a confirmed downlink.
