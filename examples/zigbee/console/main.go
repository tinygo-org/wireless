// This example is a serial console for a Zigbee 3.0 end device, with commands
// like the Espressif esp-zigbee-console. Type help for the list.
//
// tinygo flash -target xiao-esp32c6 -monitor .
package main

import (
	"errors"
	"runtime"
	"strconv"
	"strings"
	"time"

	"tinygo.org/x/wireless/ieee802154"
	"tinygo.org/x/wireless/zigbee"
	"tinygo.org/x/wireless/zigbee/aps"
	"tinygo.org/x/wireless/zigbee/security"
	"tinygo.org/x/wireless/zigbee/zcl"
)

// deviceOnOffLight is the On/Off Light device ID, ZCL specification 07-5123 table 2-13.
const deviceOnOffLight = 0x0100

var (
	errUsage      = errors.New("bad arguments, type help")
	errRegistered = errors.New("data model is registered")
	errNoModel    = errors.New("data model is not registered, use dm register")
	errNotJoined  = errors.New("not joined")
	errJoined     = errors.New("already joined")
)

var (
	radio   ieee802154.Radio
	extAddr uint64
	cfg     = zigbee.Config{Channels: ieee802154.AllChannels}
	linkKey [security.KeySize]byte
	model   []zigbee.Endpoint
	dev     *zigbee.Device
	scanMAC *ieee802154.MAC
	pans    [16]ieee802154.PANDescriptor
)

type command struct {
	name string
	help string
	run  func(a *args) error
}

var commands []command

func init() {
	commands = []command{
		{"help", "list the commands", cmdHelp},
		{"role", "[zed] get the role, only zed is supported", cmdRole},
		{"address", "[-x] get the short address, or the extended address with -x", cmdAddress},
		{"panid", "[-x] get the PAN ID, or the extended PAN ID with -x", cmdPANID},
		{"channel", "[-m] [<channel|mask>] get or set the channels to join on", cmdChannel},
		{"linkkey", "set <key> set the trust center link key", cmdLinkKey},
		{"zha", "add <ep> on_off_light add a Home Automation device", cmdZHA},
		{"dm", "show | add -e <ep> [--profile <id>] [--device <id>] [--version <v>] [-c <cluster>] | register | read -e <ep> -c <cluster> -a <attr>", cmdDM},
		{"start", "join a network", cmdStart},
		{"bdb_comm", "start steer join a network", cmdBDBComm},
		{"network", "scan [-m] [<channels>] scan for networks, before joining", cmdNetwork},
		{"memdiag", "heap show heap use", cmdMemdiag},
		{"reboot", "restart the device", cmdReboot},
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
	println("Zigbee console, type help for the commands")
	prompt()

	var line lineReader
	tick := time.Now()
	for {
		if s, ok := line.poll(); ok {
			run(s)
			prompt()
		}
		if time.Since(tick) >= time.Second {
			tick = tick.Add(time.Second)
			countIdentify()
		}
		if dev == nil || !dev.Joined() {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if err := dev.Process(20 * time.Millisecond); err != nil {
			println()
			println("process:", err.Error())
			prompt()
		}
	}
}

func prompt() { print("zigbee> ") }

func run(s string) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return
	}
	for _, c := range commands {
		if c.name == f[0] {
			if err := c.run(parseArgs(f[1:])); err != nil {
				println("error:", err.Error())
			}
			return
		}
	}
	println("unknown command", f[0], "type help")
}

func cmdHelp(a *args) error {
	for _, c := range commands {
		println(c.name, c.help)
	}
	return nil
}

func cmdRole(a *args) error {
	if len(a.pos) > 0 && a.pos[0] != "zed" {
		return errors.New("only zed is supported")
	}
	println("zed")
	return nil
}

func cmdAddress(a *args) error {
	if len(a.pos) > 0 {
		return errors.New("setting the address is not supported")
	}
	if a.has("-x") {
		println(hex(extAddr, 16))
		return nil
	}
	if !joined() {
		return errNotJoined
	}
	println(hex(uint64(dev.NWKAddr()), 4))
	return nil
}

func cmdPANID(a *args) error {
	if len(a.pos) > 0 {
		return errors.New("setting the PAN ID is not supported")
	}
	if !joined() {
		return errNotJoined
	}
	if a.has("-x") {
		println(hex(dev.ExtPANID(), 16))
	} else {
		println(hex(uint64(dev.PANID()), 4))
	}
	return nil
}

func cmdChannel(a *args) error {
	if len(a.pos) == 0 {
		if joined() {
			println("channel", dev.Channel())
		}
		println("mask", hex(uint64(cfg.Channels), 8))
		return nil
	}
	if dev != nil {
		return errRegistered
	}
	v, err := strconv.ParseUint(a.pos[0], 0, 32)
	if err != nil {
		return errUsage
	}
	mask := uint32(v)
	if !a.has("-m") {
		if v < 11 || v > 26 {
			return errors.New("channel must be 11 to 26")
		}
		mask = 1 << v
	}
	if mask == 0 || mask&^ieee802154.AllChannels != 0 {
		return errors.New("mask must only have channels 11 to 26")
	}
	cfg.Channels = mask
	println("mask", hex(uint64(mask), 8))
	return nil
}

func cmdLinkKey(a *args) error {
	if len(a.pos) != 2 || a.pos[0] != "set" {
		return errUsage
	}
	if dev != nil {
		return errRegistered
	}
	s := strings.TrimPrefix(a.pos[1], "0x")
	if len(s) != 2*security.KeySize {
		return errors.New("key must be 16 bytes in hex")
	}
	var key [security.KeySize]byte
	for i := range key {
		v, err := strconv.ParseUint(s[2*i:2*i+2], 16, 8)
		if err != nil {
			return errors.New("key must be 16 bytes in hex")
		}
		key[i] = byte(v)
	}
	linkKey = key
	cfg.TCLinkKey = &linkKey
	return nil
}

func cmdZHA(a *args) error {
	if len(a.pos) != 3 || a.pos[0] != "add" {
		return errUsage
	}
	if dev != nil {
		return errRegistered
	}
	ep, err := strconv.ParseUint(a.pos[1], 0, 8)
	if err != nil || ep == 0 || ep > 240 {
		return errors.New("endpoint must be 1 to 240")
	}
	if a.pos[2] != "on_off_light" {
		return errors.New("only on_off_light is supported")
	}
	if findEndpoint(uint8(ep)) != nil {
		return errors.New("endpoint exists")
	}
	model = append(model, zigbee.Endpoint{
		ID:       uint8(ep),
		Profile:  aps.ProfileHA,
		DeviceID: deviceOnOffLight,
		Clusters: []zcl.Cluster{newCluster(zcl.ClusterBasic), newCluster(zcl.ClusterIdentify), newCluster(zcl.ClusterOnOff)},
	})
	return nil
}

func cmdDM(a *args) error {
	if len(a.pos) != 1 {
		return errUsage
	}
	switch a.pos[0] {
	case "show":
		for i := range model {
			e := &model[i]
			println("endpoint", e.ID, "profile", hex(uint64(e.Profile), 4), "device", hex(uint64(e.DeviceID), 4), "version", e.DeviceVersion)
			for _, c := range e.Clusters {
				println("  cluster", hex(uint64(c.ID()), 4))
			}
		}
		return nil
	case "add":
		return dmAdd(a)
	case "register":
		if dev != nil {
			return errRegistered
		}
		if len(model) == 0 {
			return errors.New("no endpoints, use zha add or dm add")
		}
		cfg.Endpoints = model
		dev = zigbee.New(radio, extAddr, cfg)
		return nil
	case "read":
		return dmRead(a)
	}
	return errUsage
}

func dmAdd(a *args) error {
	if dev != nil {
		return errRegistered
	}
	ep, ok := a.uint("-e", 8)
	if !ok || ep == 0 || ep > 240 {
		return errors.New("endpoint must be 1 to 240")
	}
	e := zigbee.Endpoint{ID: uint8(ep), Profile: aps.ProfileHA}
	old := findEndpoint(uint8(ep))
	if old != nil {
		e = *old
	}
	profile, ok1 := a.optUint("--profile", 16, uint64(e.Profile))
	device, ok2 := a.optUint("--device", 16, uint64(e.DeviceID))
	version, ok3 := a.optUint("--version", 8, uint64(e.DeviceVersion))
	if !ok1 || !ok2 || !ok3 {
		return errUsage
	}
	e.Profile, e.DeviceID, e.DeviceVersion = uint16(profile), uint16(device), uint8(version)
	if a.hasOpt("-c") {
		id, ok := a.uint("-c", 16)
		if !ok {
			return errUsage
		}
		for _, c := range e.Clusters {
			if c.ID() == uint16(id) {
				return errors.New("cluster exists")
			}
		}
		c := newCluster(uint16(id))
		if c == nil {
			return errors.New("only clusters 0x0000, 0x0003 and 0x0006 are supported")
		}
		e.Clusters = append(e.Clusters, c)
	}
	if old != nil {
		*old = e
	} else {
		model = append(model, e)
	}
	return nil
}

func dmRead(a *args) error {
	if dev == nil {
		return errNoModel
	}
	ep, ok1 := a.uint("-e", 8)
	id, ok2 := a.uint("-c", 16)
	attr, ok3 := a.uint("-a", 16)
	if !ok1 || !ok2 || !ok3 {
		return errUsage
	}
	e := findEndpoint(uint8(ep))
	if e == nil {
		return zigbee.ErrNoEndpoint
	}
	for _, c := range e.Clusters {
		if c.ID() != uint16(id) {
			continue
		}
		var buf [64]byte
		b, st := c.AppendAttribute(buf[:0], uint16(attr))
		if st != zcl.Success {
			return errors.New("status " + hex(uint64(st), 2))
		}
		printValue(b)
		return nil
	}
	return zigbee.ErrNoEndpoint
}

func cmdStart(a *args) error {
	if dev == nil {
		return errNoModel
	}
	if dev.Joined() {
		return errJoined
	}
	println("joining...")
	if err := dev.Join(); err != nil {
		return err
	}
	println("joined PAN", hex(uint64(dev.PANID()), 4), "on channel", dev.Channel(), "as", hex(uint64(dev.NWKAddr()), 4))
	return nil
}

func cmdBDBComm(a *args) error {
	if len(a.pos) != 2 || a.pos[0] != "start" || a.pos[1] != "steer" {
		return errors.New("only bdb_comm start steer is supported")
	}
	return cmdStart(a)
}

func cmdNetwork(a *args) error {
	if len(a.pos) == 0 || a.pos[0] != "scan" {
		return errors.New("only network scan is supported")
	}
	if joined() {
		return errJoined
	}
	mask := cfg.Channels
	if len(a.pos) > 1 {
		mask = 0
		for _, s := range a.pos[1:] {
			v, err := strconv.ParseUint(s, 0, 32)
			if err != nil {
				return errUsage
			}
			if a.has("-m") {
				mask |= uint32(v)
			} else if v >= 11 && v <= 26 {
				mask |= 1 << v
			} else {
				return errors.New("channel must be 11 to 26")
			}
		}
	}
	if mask == 0 || mask&^ieee802154.AllChannels != 0 {
		return errors.New("mask must only have channels 11 to 26")
	}
	if scanMAC == nil {
		scanMAC = ieee802154.New(radio, extAddr, ieee802154.DefaultConfig())
	}
	n, err := scanMAC.ActiveScan(mask, 3, pans[:])
	if err != nil {
		return err
	}
	for i := range pans[:n] {
		printPAN(&pans[i])
	}
	println("found", n, "networks")
	return nil
}

func cmdMemdiag(a *args) error {
	if len(a.pos) != 1 || a.pos[0] != "heap" {
		return errors.New("only memdiag heap is supported")
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	println("heap free", m.HeapIdle, "used", m.HeapInuse, "total", m.HeapSys)
	return nil
}

func cmdReboot(a *args) error {
	reboot()
	return errors.New("reboot is not supported on this target")
}

func joined() bool { return dev != nil && dev.Joined() }

func findEndpoint(id uint8) *zigbee.Endpoint {
	for i := range model {
		if model[i].ID == id {
			return &model[i]
		}
	}
	return nil
}

// countIdentify counts IdentifyTime down once a second, ZCL specification
// 07-5123 section 3.5.2.2.
func countIdentify() {
	for i := range model {
		for _, c := range model[i].Clusters {
			if id, ok := c.(*zcl.Identify); ok && id.IdentifyTime > 0 {
				id.IdentifyTime--
			}
		}
	}
}

func newCluster(id uint16) zcl.Cluster {
	switch id {
	case zcl.ClusterBasic:
		return &zcl.Basic{ManufacturerName: "TinyGo", ModelID: "tinygo-console", SWBuildID: "0.1", PowerSource: zcl.PowerMains}
	case zcl.ClusterIdentify:
		return &zcl.Identify{}
	case zcl.ClusterOnOff:
		return &zcl.OnOff{OnChange: func(on bool) {
			println()
			println("on/off:", on)
			setLED(on)
			prompt()
		}}
	}
	return nil
}

// printValue prints the data type and value of an attribute, ZCL
// specification 07-5123 section 2.6.2.
func printValue(b []byte) {
	if len(b) == 0 {
		return
	}
	print("type ", hex(uint64(b[0]), 2), " value ")
	v := b[1:]
	if b[0] == zcl.TypeCharString && len(v) > 0 {
		println(`"` + string(v[1:]) + `"`)
		return
	}
	if len(v) == 0 || len(v) > 8 {
		println("unknown")
		return
	}
	var n uint64
	for i := len(v) - 1; i >= 0; i-- {
		n = n<<8 | uint64(v[i])
	}
	println(hex(n, 2*len(v)))
}

// printPAN prints a network from a beacon, Zigbee specification 05-3474 section 3.6.7.
func printPAN(d *ieee802154.PANDescriptor) {
	print("channel ", d.Channel, " pan ", hex(uint64(d.Coord.PANID), 4))
	if d.Coord.Mode == ieee802154.AddrShort {
		print(" coord ", hex(uint64(d.Coord.Short), 4))
	} else {
		print(" coord ", hex(d.Coord.Ext, 16))
	}
	print(" rssi ", d.RSSI, " lqi ", d.LQI, " permit join ", d.Superframe.AssociationPermit)
	p := d.BeaconPayload()
	if len(p) >= 11 && p[0] == 0 {
		var xpan uint64
		for i := 10; i >= 3; i-- {
			xpan = xpan<<8 | uint64(p[i])
		}
		print(" profile ", p[1]&0x0f, " ext pan ", hex(xpan, 16))
	}
	println()
}

func hex(v uint64, width int) string {
	const digits = "0123456789abcdef"
	var b [18]byte
	b[0], b[1] = '0', 'x'
	for i := width + 1; i >= 2; i-- {
		b[i] = digits[v&0xf]
		v >>= 4
	}
	return string(b[:width+2])
}
