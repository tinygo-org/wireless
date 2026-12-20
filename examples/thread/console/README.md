# Thread console

A serial console for a Thread end device, with commands like the [OpenThread CLI](https://github.com/openthread/openthread/blob/main/src/cli/README.md). Set the dataset, attach to a network and send UDP from the serial monitor. The LED is on while the device is attached.

```
cd examples/thread/console
tinygo flash -target xiao-esp32c6 -monitor .
```

Get the dataset from the border router with `ot-ctl dataset active -x`. Type it in with `dataset set active`, or build it in with `-ldflags="-X main.dataset=..."`.

```
> dataset set active 0e08...
Done
> ifconfig up
Done
> thread start
attaching to OpenThreadDemo on channel 15
```

## Commands

| Command | Description |
| --- | --- |
| `help` | list the commands |
| `state` | get the role, `disabled`, `detached` or `child` |
| `dataset active [-x]` | print the active dataset, in hex with `-x` |
| `dataset set active <hex>` | set the active dataset, before `ifconfig up` |
| `childtimeout [<seconds>]` | get or set the child timeout, set it before `ifconfig up` |
| `ifconfig [up]` | get the interface state, or create the device from the dataset |
| `thread start` | attach to the network |
| `scan [<channel>]` | scan for beacons, before attaching |
| `ipaddr [linklocal\|mleid\|rloc]` | get the IPv6 addresses |
| `rloc16` | get the RLOC16 |
| `extaddr` | get the extended address |
| `channel`, `panid`, `extpanid`, `networkname`, `networkkey`, `meshlocalprefix` | get a value from the dataset |
| `keysequence counter` | get the key sequence counter |
| `udp open` | accepted for OpenThread CLI compatibility |
| `udp bind [<addr>] <port>` | receive datagrams on a port, one port only |
| `udp send <addr> <port> <message>` | send a datagram, from the bound port or 49152 |
| `reset` | restart the device |
