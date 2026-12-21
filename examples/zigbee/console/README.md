# Zigbee console

A serial console for a Zigbee 3.0 end device, with commands like the Espressif [esp-zigbee-console](https://github.com/espressif/esp-zigbee-sdk/tree/main/components/esp-zigbee-console). Build the data model, join a network and look at the device from the serial monitor. Turn on permit join in the coordinator first.

```
cd examples/zigbee/console
tinygo flash -target xiao-esp32c6 -monitor .
tinygo flash -target xiao-esp32c5 -monitor .
```

A session on a XIAO-ESP32C5:

```
zigbee> role
zed
zigbee> address -x
0xd0cf13fffee20eac
zigbee> channel 15
mask 0x00008000
zigbee> zha add 1 on_off_light
zigbee> dm show
endpoint 1 profile 0x0104 device 0x0100 version 0
  cluster 0x0000
  cluster 0x0003
  cluster 0x0006
zigbee> dm register
zigbee> dm read -e 1 -c 0 -a 5
type 0x42 value "tinygo-console"
zigbee> network scan
found 0 networks
zigbee> memdiag heap
heap free 274144 used 80528 total 354682
```

## Commands

| Command | Description |
| --- | --- |
| `help` | list the commands |
| `role` | get the role, only `zed` is supported |
| `address [-x]` | get the short address, or the extended address with `-x` |
| `panid [-x]` | get the PAN ID, or the extended PAN ID with `-x` |
| `channel [-m] [<channel\|mask>]` | get or set the channels to join on, before `dm register` |
| `linkkey set <key>` | set the trust center link key in hex, before `dm register` |
| `zha add <ep> on_off_light` | add an On/Off Light on an endpoint |
| `dm add -e <ep> [--profile <id>] [--device <id>] [--version <v>] [-c <cluster>]` | add an endpoint or a cluster, clusters 0x0000, 0x0003 and 0x0006 |
| `dm show` | print the data model |
| `dm register` | create the device from the data model, it cannot change after this |
| `dm read -e <ep> -c <cluster> -a <attr>` | read a local attribute |
| `start`, `bdb_comm start steer` | join a network |
| `network scan [-m] [<channels>]` | scan for networks, before joining |
| `memdiag heap` | show heap use |
| `reboot` | restart the device |

Numbers are decimal or hex with `0x`.
