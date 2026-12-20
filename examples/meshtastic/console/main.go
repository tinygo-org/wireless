// This example is a serial console for a Meshtastic node, with commands like
// the options of the Meshtastic Python CLI. Type help for the list.
package main

import (
	"crypto/rand"
	"errors"
	"strconv"
	"strings"
	"time"

	"tinygo.org/x/drivers/lora"
	"tinygo.org/x/wireless/examples/lora/lorawan/common"
	"tinygo.org/x/wireless/meshtastic"
)

var (
	reg  = "US"
	name = "TinyGo"
)

const (
	nodeInfoInterval = 15 * time.Minute
	// listen is how long the node receives between commands. The SX127x driver
	// drops a packet that is still arriving when Rx times out.
	listen   = time.Second
	maxNodes = 32
)

var errUsage = errors.New("bad arguments, type help")

// presets are the names of ModemPreset in config.proto, as the CLI takes them.
var presets = []struct {
	name string
	p    meshtastic.Preset
}{
	{"LONG_FAST", meshtastic.LongFast},
	{"LONG_SLOW", meshtastic.LongSlow},
	{"LONG_MODERATE", meshtastic.LongModerate},
	{"LONG_TURBO", meshtastic.LongTurbo},
	{"MEDIUM_SLOW", meshtastic.MediumSlow},
	{"MEDIUM_FAST", meshtastic.MediumFast},
	{"SHORT_SLOW", meshtastic.ShortSlow},
	{"SHORT_FAST", meshtastic.ShortFast},
	{"SHORT_TURBO", meshtastic.ShortTurbo},
}

type nodeEntry struct {
	num    uint32
	user   meshtastic.User
	pub    [meshtastic.KeySize]byte
	hasPub bool
	heard  time.Time
	hops   int
	pos    meshtastic.Position
	hasPos bool
}

var (
	radio    lora.Radio
	cfg      meshtastic.Config
	chName   string
	psk      []byte
	node     *meshtastic.Node
	nodes    []nodeEntry
	position meshtastic.Position
	lastSent uint32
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
		{"info", "show the node settings", cmdInfo},
		{"nodes", "list the nodes heard", cmdNodes},
		{"sendtext", "[--dest <!id>] <message> send a text message", cmdSendText},
		{"sendnodeinfo", "[--dest <!id>] send the NodeInfo", cmdSendNodeInfo},
		{"setlat", "<degrees> set the latitude", cmdSetLat},
		{"setlon", "<degrees> set the longitude", cmdSetLon},
		{"setalt", "<meters> set the altitude", cmdSetAlt},
		{"sendposition", "send the position to everyone", cmdSendPosition},
		{"set-owner", "<name> set the long name", cmdSetOwner},
		{"set-owner-short", "<name> set the short name, up to 4 characters", cmdSetOwnerShort},
		{"set", "<field> <value> set lora.region, lora.modem_preset, lora.channel_num, lora.hop_limit, lora.tx_power or device.role", cmdSet},
		{"get", "<field> get a field that set takes", cmdGet},
		{"ch-set", "name <name> | psk <default|none|random|0x<hex>> set the primary channel", cmdChSet},
	}
}

func main() {
	time.Sleep(2 * time.Second)
	println("*** Meshtastic console ***")

	var err error
	radio, err = common.SetupLora()
	if err != nil {
		fail(err)
	}
	region := meshtastic.RegionByName(reg)
	if region == nil {
		println("unknown region", reg)
		region = &meshtastic.US
	}
	cfg = meshtastic.Config{
		NodeNum:    nodeNum(),
		Region:     region,
		Preset:     meshtastic.LongFast,
		SyncWord:   syncWord,
		User:       meshtastic.User{LongName: name, ShortName: "TG"},
		PrivateKey: privateKey(),
	}
	if err := start(); err != nil {
		fail(err)
	}
	println("type help for the commands")
	prompt()

	lines := make(chan string)
	go readLines(lines)

	var last time.Time
	for {
		if time.Since(last) > nodeInfoInterval {
			last = time.Now()
			if _, err := node.SendNodeInfo(meshtastic.Broadcast, true); err != nil {
				printAsync("send error: " + err.Error())
			}
		}
		select {
		case s := <-lines:
			run(s)
			prompt()
		default:
		}
		if err := node.Process(listen); err != nil {
			printAsync("radio error: " + err.Error())
		}
	}
}

// readLines runs in its own goroutine, so typing echoes while the node receives.
func readLines(lines chan<- string) {
	var l lineReader
	for {
		if s, ok := l.poll(); ok {
			lines <- s
			continue
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// start makes the node from the settings. The node keeps its number and the
// public keys of the nodes heard.
func start() error {
	var ch *meshtastic.Channel
	if chName != "" || psk != nil {
		n, k := chName, psk
		if n == "" {
			n = cfg.Preset.String()
		}
		if k == nil {
			k = meshtastic.DefaultPSK
		}
		var err error
		if ch, err = meshtastic.NewChannel(n, k); err != nil {
			return err
		}
	}
	cfg.Channel = ch
	n, err := meshtastic.New(radio, cfg)
	if err != nil {
		return err
	}
	node = n
	cfg.NodeNum = node.NodeNum()
	node.Configure()
	node.Handle(meshtastic.PortText, handleText)
	node.Handle(meshtastic.PortNodeInfo, handleNodeInfo)
	node.Handle(meshtastic.PortPosition, handlePosition)
	node.Handle(meshtastic.PortRouting, handleRouting)
	for i := range nodes {
		if nodes[i].hasPub {
			node.AddPeer(nodes[i].num, nodes[i].pub[:])
		}
	}
	println("node", meshtastic.NodeID(node.NodeNum()), "region", cfg.Region.Name, "preset", presetName(cfg.Preset), "frequency", node.Frequency())
	_, err = node.SendNodeInfo(meshtastic.Broadcast, true)
	return err
}

func prompt() { print("> ") }

func printAsync(s string) {
	println()
	println(s)
	prompt()
}

func run(s string) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return
	}
	for _, c := range commands {
		if c.name == f[0] {
			if err := c.run(f[1:]); err != nil {
				println("error:", err.Error())
			}
			return
		}
	}
	println("unknown command", f[0], "type help")
}

func cmdHelp(args []string) error {
	for _, c := range commands {
		println(c.name, c.help)
	}
	return nil
}

func cmdInfo(args []string) error {
	println("Owner:", cfg.User.LongName, "("+cfg.User.ShortName+")")
	println("Node:", meshtastic.NodeID(node.NodeNum()))
	println("Region:", cfg.Region.Name)
	println("Preset:", presetName(cfg.Preset))
	println("Frequency:", node.Frequency())
	if cfg.Channel != nil {
		println("Channel:", cfg.Channel.Name, "encrypted", cfg.Channel.Encrypted())
	} else {
		println("Channel:", cfg.Preset.String(), "default key")
	}
	println("Hop limit:", hopLimit())
	println("Role:", roleName())
	if pub := node.PublicKey(); pub != nil {
		println("Public key:", hexBytes(pub))
	} else {
		println("Public key: none, no direct messages")
	}
	return nil
}

func cmdNodes(args []string) error {
	println("| ID        | Short | Long name        | Hops | Last heard | Position")
	for i := range nodes {
		e := &nodes[i]
		pos := ""
		if e.hasPos {
			pos = degrees(e.pos.Latitude) + "," + degrees(e.pos.Longitude) + " " + strconv.Itoa(int(e.pos.Altitude)) + "m"
		}
		println("|", meshtastic.NodeID(e.num), "|", e.user.ShortName, "|", e.user.LongName, "|", e.hops, "|", int(time.Since(e.heard)/time.Second), "s ago |", pos)
	}
	return nil
}

// dest takes the --dest option of the CLI.
func dest(args []string) (uint32, []string, error) {
	if len(args) < 2 || args[0] != "--dest" {
		return meshtastic.Broadcast, args, nil
	}
	s := strings.TrimPrefix(args[1], "!")
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, nil, errors.New("destination must be a node ID such as !1a2b3c4d")
	}
	return uint32(v), args[2:], nil
}

func cmdSendText(args []string) error {
	to, args, err := dest(args)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return errUsage
	}
	id, err := node.SendText(to, strings.Join(args, " "))
	if err != nil {
		return err
	}
	lastSent = id
	return nil
}

func cmdSendNodeInfo(args []string) error {
	to, args, err := dest(args)
	if err != nil || len(args) != 0 {
		return errUsage
	}
	_, err = node.SendNodeInfo(to, to != meshtastic.Broadcast)
	return err
}

func cmdSetLat(args []string) error { return setDegrees(args, &position.Latitude, 90) }
func cmdSetLon(args []string) error { return setDegrees(args, &position.Longitude, 180) }

// setDegrees stores degrees in units of 1e-7, latitude_i in mesh.proto.
func setDegrees(args []string, v *int32, limit float64) error {
	if len(args) != 1 {
		return errUsage
	}
	d, err := strconv.ParseFloat(args[0], 64)
	if err != nil || d < -limit || d > limit {
		return errUsage
	}
	*v = int32(d * 1e7)
	return nil
}

func cmdSetAlt(args []string) error {
	if len(args) != 1 {
		return errUsage
	}
	v, err := strconv.ParseInt(args[0], 10, 32)
	if err != nil {
		return errUsage
	}
	position.Altitude = int32(v)
	return nil
}

func cmdSendPosition(args []string) error {
	_, err := node.SendPosition(&position)
	return err
}

func cmdSetOwner(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	cfg.User.LongName = strings.Join(args, " ")
	return start()
}

func cmdSetOwnerShort(args []string) error {
	if len(args) != 1 || len(args[0]) > 4 {
		return errors.New("short name must be up to 4 characters")
	}
	cfg.User.ShortName = args[0]
	return start()
}

func cmdSet(args []string) error {
	if len(args) != 2 {
		return errUsage
	}
	c := cfg
	switch args[0] {
	case "lora.region":
		r := meshtastic.RegionByName(args[1])
		if r == nil {
			return errors.New("unknown region, use a name such as US or EU_868")
		}
		c.Region = r
	case "lora.modem_preset":
		found := false
		for _, p := range presets {
			if p.name == args[1] {
				c.Preset, found = p.p, true
			}
		}
		if !found {
			return errors.New("unknown preset, use a name such as LONG_FAST")
		}
	case "lora.channel_num":
		v, err := strconv.ParseUint(args[1], 10, 32)
		if err != nil {
			return errUsage
		}
		c.Slot = uint32(v)
	case "lora.hop_limit":
		v, err := strconv.ParseUint(args[1], 10, 8)
		if err != nil || v == 0 || v > 7 {
			return errors.New("hop limit must be 1 to 7")
		}
		c.HopLimit = uint8(v)
	case "lora.tx_power":
		v, err := strconv.ParseInt(args[1], 10, 8)
		if err != nil || v < 0 {
			return errUsage
		}
		c.TxPower = int8(v)
	case "device.role":
		switch args[1] {
		case "CLIENT":
			c.NoRebroadcast = false
		case "CLIENT_MUTE":
			c.NoRebroadcast = true
		default:
			return errors.New("only CLIENT and CLIENT_MUTE are supported")
		}
	default:
		return errUsage
	}
	old := cfg
	cfg = c
	if err := start(); err != nil {
		cfg = old
		start()
		return err
	}
	return nil
}

func cmdGet(args []string) error {
	if len(args) != 1 {
		return errUsage
	}
	switch args[0] {
	case "lora.region":
		println(cfg.Region.Name)
	case "lora.modem_preset":
		println(presetName(cfg.Preset))
	case "lora.channel_num":
		println(cfg.Slot)
	case "lora.hop_limit":
		println(hopLimit())
	case "lora.tx_power":
		println(cfg.TxPower)
	case "device.role":
		println(roleName())
	default:
		return errUsage
	}
	return nil
}

func cmdChSet(args []string) error {
	if len(args) != 2 {
		return errUsage
	}
	n, k := chName, psk
	switch args[0] {
	case "name":
		if len(args[1]) > 11 {
			return errors.New("channel name must be up to 11 characters")
		}
		n = args[1]
	case "psk":
		switch {
		case args[1] == "default":
			k = meshtastic.DefaultPSK
		case args[1] == "none":
			k = []byte{0}
		case args[1] == "random":
			k = make([]byte, 32)
			if _, err := rand.Read(k); err != nil {
				return err
			}
		case strings.HasPrefix(args[1], "0x"):
			b, err := parseHex(args[1][2:])
			if err != nil || (len(b) != 16 && len(b) != 32) {
				return errors.New("key must be 16 or 32 bytes in hex")
			}
			k = b
		default:
			return errUsage
		}
	default:
		return errUsage
	}
	oldName, oldPSK := chName, psk
	chName, psk = n, k
	if err := start(); err != nil {
		chName, psk = oldName, oldPSK
		start()
		return err
	}
	if args[0] == "psk" {
		println("psk", hexBytes(k))
	}
	return nil
}

func handleText(h *meshtastic.Header, d *meshtastic.Data) {
	e := heard(h)
	from := meshtastic.NodeID(h.From)
	if e != nil && e.user.ShortName != "" {
		from += " (" + e.user.ShortName + ")"
	}
	if h.To == node.NodeNum() {
		from += " direct"
	}
	printAsync(from + ": " + string(d.Payload))
}

func handleNodeInfo(h *meshtastic.Header, d *meshtastic.Data) {
	var u meshtastic.User
	if u.Decode(d.Payload) != nil {
		return
	}
	e := heard(h)
	if e == nil {
		return
	}
	isNew := e.user.LongName == ""
	e.user = meshtastic.User{ID: u.ID, LongName: u.LongName, ShortName: u.ShortName}
	if len(u.PublicKey) == meshtastic.KeySize && !e.hasPub {
		copy(e.pub[:], u.PublicKey)
		e.hasPub = true
	}
	if isNew {
		printAsync("node " + u.ID + " is " + u.LongName)
	}
}

func handlePosition(h *meshtastic.Header, d *meshtastic.Data) {
	var p meshtastic.Position
	if p.Decode(d.Payload) != nil {
		return
	}
	if e := heard(h); e != nil {
		e.pos, e.hasPos = p, true
	}
}

func handleRouting(h *meshtastic.Header, d *meshtastic.Data) {
	heard(h)
	if h.To != node.NodeNum() || d.RequestID == 0 || d.RequestID != lastSent {
		return
	}
	var r meshtastic.Routing
	if r.Decode(d.Payload) != nil {
		return
	}
	if r.Error == meshtastic.RoutingNone {
		printAsync("delivered to " + meshtastic.NodeID(h.From))
	} else {
		printAsync("not delivered, routing error " + strconv.Itoa(int(r.Error)))
	}
}

// heard finds or adds the sender in the node list. A full list drops the
// node heard longest ago.
func heard(h *meshtastic.Header) *nodeEntry {
	var e *nodeEntry
	for i := range nodes {
		if nodes[i].num == h.From {
			e = &nodes[i]
		}
	}
	if e == nil {
		if len(nodes) < maxNodes {
			nodes = append(nodes, nodeEntry{num: h.From})
			e = &nodes[len(nodes)-1]
		} else {
			e = &nodes[0]
			for i := range nodes {
				if nodes[i].heard.Before(e.heard) {
					e = &nodes[i]
				}
			}
			*e = nodeEntry{num: h.From}
		}
	}
	e.heard = time.Now()
	e.hops = int(h.HopStart) - int(h.HopLimit)
	return e
}

func hopLimit() uint8 {
	if cfg.HopLimit == 0 {
		return 3
	}
	return cfg.HopLimit
}

func roleName() string {
	if cfg.NoRebroadcast {
		return "CLIENT_MUTE"
	}
	return "CLIENT"
}

func presetName(p meshtastic.Preset) string {
	for _, x := range presets {
		if x.p == p {
			return x.name
		}
	}
	return p.String()
}

// degrees formats a latitude_i or longitude_i value from mesh.proto.
func degrees(v int32) string {
	s := ""
	if v < 0 {
		s, v = "-", -v
	}
	frac := strconv.Itoa(int(v % 1e7))
	return s + strconv.Itoa(int(v/1e7)) + "." + strings.Repeat("0", 7-len(frac)) + frac
}

func parseHex(s string) ([]byte, error) {
	if len(s)%2 != 0 {
		return nil, errUsage
	}
	b := make([]byte, len(s)/2)
	for i := range b {
		v, err := strconv.ParseUint(s[2*i:2*i+2], 16, 8)
		if err != nil {
			return nil, err
		}
		b[i] = byte(v)
	}
	return b, nil
}

func hexBytes(b []byte) string {
	const digits = "0123456789abcdef"
	s := make([]byte, 0, 2*len(b))
	for _, v := range b {
		s = append(s, digits[v>>4], digits[v&0xf])
	}
	return string(s)
}

func fail(err error) {
	for {
		println("FATAL:", err.Error())
		time.Sleep(time.Second)
	}
}
