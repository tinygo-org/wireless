// This example is a serial console for a Thread end device, with commands like
// the OpenThread CLI. Type help for the list.
//
// tinygo flash -target xiao-esp32c6 -monitor .
package main

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/soypat/lneto/ipv6"
	"tinygo.org/x/wireless/ieee802154"
	"tinygo.org/x/wireless/thread"
)

// dataset is an optional active operational dataset in hex, set with
// -ldflags="-X main.dataset=...". Print it on the border router with "ot-ctl dataset active -x".
var dataset = ""

// ephemeralPort is the source port of udp send before udp bind.
const ephemeralPort = 49152

var (
	errUsage       = errors.New("InvalidArgs")
	errNoDataset   = errors.New("no dataset, use dataset set active <hex>")
	errUp          = errors.New("InvalidState, interface is up")
	errDown        = errors.New("InvalidState, use ifconfig up")
	errNotAttached = errors.New("InvalidState, not attached")
	errAttached    = errors.New("Already, attached")
)

var (
	radio      ieee802154.Radio
	extAddr    uint64
	cfg        thread.Config
	datasetHex string
	haveDS     bool
	dev        *thread.Device
	udpPort    uint16
	scanMAC    *ieee802154.MAC
	pans       [16]ieee802154.PANDescriptor
)

type command struct {
	name string
	help string
	run  func(args []string) error
}

var commands []command

func init() {
	commands = []command{
		{"help", "list the commands", cmdHelp},
		{"state", "get the device role", cmdState},
		{"dataset", "active [-x] | set active <hex> get or set the active dataset", cmdDataset},
		{"childtimeout", "[<seconds>] get or set the child timeout", cmdChildTimeout},
		{"ifconfig", "[up] get the interface state or bring it up", cmdIfconfig},
		{"thread", "start attach to the network", cmdThread},
		{"scan", "[<channel>] scan for networks, before attaching", cmdScan},
		{"ipaddr", "[linklocal|mleid|rloc] get the IPv6 addresses", cmdIPAddr},
		{"rloc16", "get the RLOC16", cmdRLOC16},
		{"extaddr", "get the extended address", cmdExtAddr},
		{"channel", "get the channel", cmdChannel},
		{"panid", "get the PAN ID", cmdPANID},
		{"extpanid", "get the extended PAN ID", cmdExtPANID},
		{"networkname", "get the network name", cmdNetworkName},
		{"networkkey", "get the network key", cmdNetworkKey},
		{"meshlocalprefix", "get the mesh local prefix", cmdMeshLocalPrefix},
		{"keysequence", "counter get the key sequence counter", cmdKeySequence},
		{"udp", "open | bind [<addr>] <port> | send <addr> <port> <message> use UDP", cmdUDP},
		{"reset", "restart the device", cmdReset},
	}
}

func main() {
	time.Sleep(time.Second)
	initBoard()

	var err error
	radio, extAddr, err = newRadio()
	if err != nil {
		println("could not enable radio:", err.Error())
		return
	}
	println("Thread console, type help for the commands")
	if dataset != "" {
		if err := setDataset(dataset); err != nil {
			println("dataset:", err.Error())
		}
	}
	prompt()

	var line lineReader
	for {
		if s, ok := line.poll(); ok {
			run(s)
			prompt()
		}
		if dev == nil || !dev.Attached() {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if err := dev.Process(20 * time.Millisecond); err != nil {
			setLED(false)
			println()
			println("process:", err.Error())
			prompt()
		}
	}
}

func prompt() { print("> ") }

func run(s string) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return
	}
	for _, c := range commands {
		if c.name == f[0] {
			if err := c.run(f[1:]); err != nil {
				println("Error:", err.Error())
			} else {
				println("Done")
			}
			return
		}
	}
	println("Error: InvalidCommand, type help")
}

func cmdHelp(args []string) error {
	for _, c := range commands {
		println(c.name, c.help)
	}
	return nil
}

func cmdState(args []string) error {
	switch {
	case dev == nil:
		println("disabled")
	case dev.Attached():
		println("child")
	default:
		println("detached")
	}
	return nil
}

func cmdDataset(args []string) error {
	switch {
	case len(args) == 3 && args[0] == "set" && args[1] == "active":
		if dev != nil {
			return errUp
		}
		return setDataset(args[2])
	case len(args) >= 1 && args[0] == "active":
		if !haveDS {
			return errNoDataset
		}
		if len(args) == 2 && args[1] == "-x" {
			println(datasetHex)
			return nil
		}
		ds := &cfg.Dataset
		if ds.ActiveTimestamp != 0 {
			println("Active Timestamp:", ds.ActiveTimestamp)
		}
		println("Channel:", ds.Channel)
		println("Ext PAN ID:", hex(ds.ExtPANID, 16))
		println("Mesh Local Prefix:", prefix(ds.MeshLocalPrefix))
		println("Network Key:", hexBytes(ds.NetworkKey[:]))
		println("Network Name:", ds.NetworkName)
		println("PAN ID:", "0x"+hex(uint64(ds.PANID), 4))
		return nil
	}
	return errUsage
}

func setDataset(s string) error {
	ds, err := thread.ParseDatasetHex(s)
	if err != nil {
		return err
	}
	cfg.Dataset = ds
	datasetHex = s
	haveDS = true
	return nil
}

func cmdChildTimeout(args []string) error {
	if len(args) == 0 {
		t := cfg.Timeout
		if t == 0 {
			t = 240 * time.Second
		}
		println(int(t / time.Second))
		return nil
	}
	if dev != nil {
		return errUp
	}
	v, err := strconv.ParseUint(args[0], 10, 32)
	if err != nil || v == 0 {
		return errUsage
	}
	cfg.Timeout = time.Duration(v) * time.Second
	return nil
}

func cmdIfconfig(args []string) error {
	if len(args) == 0 {
		if dev == nil {
			println("down")
		} else {
			println("up")
		}
		return nil
	}
	if args[0] != "up" {
		return errors.New("NotImplemented, only ifconfig up is supported")
	}
	if dev != nil {
		return nil
	}
	if !haveDS {
		return errNoDataset
	}
	dev = thread.New(radio, extAddr, cfg)
	return nil
}

func cmdThread(args []string) error {
	if len(args) != 1 || args[0] != "start" {
		return errors.New("NotImplemented, only thread start is supported")
	}
	if dev == nil {
		return errDown
	}
	if dev.Attached() {
		return errAttached
	}
	println("attaching to", cfg.Dataset.NetworkName, "on channel", cfg.Dataset.Channel)
	if err := dev.Attach(); err != nil {
		return err
	}
	println("attached as", "0x"+hex(uint64(dev.RLOC16()), 4))
	setLED(true)
	return nil
}

func cmdScan(args []string) error {
	if dev != nil && dev.Attached() {
		return errAttached
	}
	mask := ieee802154.AllChannels
	if len(args) > 0 {
		v, err := strconv.ParseUint(args[0], 10, 8)
		if err != nil || v < 11 || v > 26 {
			return errUsage
		}
		mask = 1 << v
	}
	if scanMAC == nil {
		scanMAC = ieee802154.New(radio, extAddr, ieee802154.DefaultConfig())
	}
	n, err := scanMAC.ActiveScan(mask, 3, pans[:])
	if err != nil {
		return err
	}
	println("| PAN  | MAC Address      | Ch | dBm | LQI | Network Name     |")
	for i := range pans[:n] {
		printPAN(&pans[i])
	}
	return nil
}

func cmdIPAddr(args []string) error {
	if dev == nil {
		return errDown
	}
	if len(args) == 0 {
		for _, a := range dev.Addresses() {
			println(addr(a))
		}
		return nil
	}
	switch args[0] {
	case "linklocal":
		println(addr(dev.LinkLocal()))
	case "mleid":
		println(addr(dev.MeshLocalEID()))
	case "rloc":
		if !dev.Attached() {
			return errNotAttached
		}
		println(addr(dev.Addresses()[2]))
	default:
		return errUsage
	}
	return nil
}

func cmdRLOC16(args []string) error {
	if dev == nil || !dev.Attached() {
		return errNotAttached
	}
	println(hex(uint64(dev.RLOC16()), 4))
	return nil
}

func cmdExtAddr(args []string) error {
	println(hex(extAddr, 16))
	return nil
}

func cmdChannel(args []string) error {
	return printDataset(args, func(ds *thread.Dataset) { println(ds.Channel) })
}

func cmdPANID(args []string) error {
	return printDataset(args, func(ds *thread.Dataset) { println("0x" + hex(uint64(ds.PANID), 4)) })
}

func cmdExtPANID(args []string) error {
	return printDataset(args, func(ds *thread.Dataset) { println(hex(ds.ExtPANID, 16)) })
}

func cmdNetworkName(args []string) error {
	return printDataset(args, func(ds *thread.Dataset) { println(ds.NetworkName) })
}

func cmdNetworkKey(args []string) error {
	return printDataset(args, func(ds *thread.Dataset) { println(hexBytes(ds.NetworkKey[:])) })
}

func cmdMeshLocalPrefix(args []string) error {
	return printDataset(args, func(ds *thread.Dataset) { println(prefix(ds.MeshLocalPrefix)) })
}

func printDataset(args []string, fn func(ds *thread.Dataset)) error {
	if len(args) > 0 {
		return errors.New("NotImplemented, set it with dataset set active")
	}
	if !haveDS {
		return errNoDataset
	}
	fn(&cfg.Dataset)
	return nil
}

func cmdKeySequence(args []string) error {
	if len(args) != 1 || args[0] != "counter" {
		return errors.New("NotImplemented, only keysequence counter is supported")
	}
	if dev == nil {
		println(cfg.KeySequence)
	} else {
		println(dev.KeySequence())
	}
	return nil
}

func cmdUDP(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	if dev == nil {
		return errDown
	}
	switch args[0] {
	case "open":
		return nil
	case "bind":
		if len(args) < 2 || len(args) > 3 {
			return errUsage
		}
		if udpPort != 0 {
			return errors.New("Already, bound to port " + strconv.Itoa(int(udpPort)))
		}
		p, err := strconv.ParseUint(args[len(args)-1], 10, 16)
		if err != nil || p == 0 {
			return errUsage
		}
		if err := dev.HandleUDP(uint16(p), receiveUDP); err != nil {
			return err
		}
		udpPort = uint16(p)
		return nil
	case "send":
		if len(args) < 4 {
			return errUsage
		}
		ip, err := netip.ParseAddr(args[1])
		if err != nil || !ip.Is6() {
			return errUsage
		}
		p, err := strconv.ParseUint(args[2], 10, 16)
		if err != nil || p == 0 {
			return errUsage
		}
		src := udpPort
		if src == 0 {
			src = ephemeralPort
		}
		return dev.SendUDP(ip.As16(), uint16(p), src, []byte(strings.Join(args[3:], " ")))
	}
	return errUsage
}

func receiveUDP(src [16]byte, srcPort uint16, payload []byte) {
	println()
	println(len(payload), "bytes from", addr(src), srcPort, string(payload))
	prompt()
}

func cmdReset(args []string) error {
	reboot()
	return errors.New("NotImplemented on this target")
}

// printPAN prints a network from a beacon. The Thread beacon payload is the
// protocol ID 3, a version byte, the network name and the extended PAN ID,
// see BeaconPayload in OpenThread src/core/mac/mac_frame.hpp.
func printPAN(d *ieee802154.PANDescriptor) {
	coord := uint64(d.Coord.Short)
	if d.Coord.Mode == ieee802154.AddrExt {
		coord = d.Coord.Ext
	}
	name := ""
	if p := d.BeaconPayload(); len(p) >= 18 && p[0] == 3 {
		name = strings.TrimRight(string(p[2:18]), "\x00")
	}
	println("|", hex(uint64(d.Coord.PANID), 4), "|", hex(coord, 16), "|", d.Channel, "|", d.RSSI, "|", d.LQI, "|", name, "|")
}

func addr(a [16]byte) string {
	return string(ipv6.AppendFormatAddr(nil, a))
}

func prefix(p [8]byte) string {
	var a [16]byte
	copy(a[:], p[:])
	return addr(a) + "/64"
}

func hexBytes(b []byte) string {
	const digits = "0123456789abcdef"
	s := make([]byte, 0, 2*len(b))
	for _, v := range b {
		s = append(s, digits[v>>4], digits[v&0xf])
	}
	return string(s)
}

func hex(v uint64, width int) string {
	const digits = "0123456789abcdef"
	var b [16]byte
	for i := width - 1; i >= 0; i-- {
		b[i] = digits[v&0xf]
		v >>= 4
	}
	return string(b[:width])
}
