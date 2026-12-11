# Simple Lorawan example

This demo code will connect Lorawan network and send sample uplink message

You may change your Lorawan keys (JoinEUI, DevEUI, AppKey) in keys-default.go


```
$ tinygo monitor
Connected to /dev/ttyACM0. Press Ctrl-C to exit.
Lorawan Simple Demo
Start Lorawan Join sequence
loraConnect: Connected !
```

# Building

## Simulator

```
tinygo flash -target pico ./examples/lora/lorawan/basic-demo
```

## PyBadge with LoRa Featherwing for EU868 region

```
tinygo flash -target pybadge -tags featherwing -ldflags="-X main.reg=EU868" ./examples/lora/lorawan/basic-demo
```

## LoRa-E5 for US915 region

```
tinygo flash -target lorae5 -ldflags="-X main.reg=US915" ./examples/lora/lorawan/basic-demo
```

## LilyGo T3-S3 with SX1280 for the WW2G4 region

Change the pins in common/sx128x.go for other boards.

```
tinygo flash -target esp32s3-generic -tags sx128x -ldflags="-X main.reg=WW2G4" ./examples/lora/lorawan/basic-demo
```


## Enable debugging

You can also enable some debug logs with ldflags :

```
$ tinygo build -ldflags="-X 'main.debug=true'" -target=lorae5
```

