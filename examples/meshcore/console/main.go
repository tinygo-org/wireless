// This example is a serial console for a MeshCore chat node, with commands like
// meshcore-cli. Type help for the list.
package main

import (
	"errors"
	"runtime"
	"strconv"
	"strings"
	"time"

	"tinygo.org/x/drivers/lora"
	"tinygo.org/x/wireless/examples/lora/lorawan/common"
	"tinygo.org/x/wireless/meshcore"
)

var (
	preset = "USA"
	name   = "TinyGo"
	// buildTime is the Unix time of the build, set with -X main.buildTime=$(date +%s).
	buildTime = ""
)

const (
	floodAdvertInterval   = 3 * time.Hour
	zeroHopAdvertInterval = 15 * time.Minute
	// listen is how long the node receives between commands. The SX127x driver
	// drops a packet that is still arriving when Rx times out.
	listen = time.Second
	// defaultEpoch is 2026-01-01, the start of the meshcore package clock.
	defaultEpoch = 1767225600
	maxChannels  = 4
	maxAcks      = 4
)

var errUsage = errors.New("bad arguments, type help")

var (
	radio     lora.Radio
	cfg       meshcore.Config
	radioConf meshcore.Preset
	channels  []*meshcore.Channel
	node      *meshcore.Node
	epoch     uint32
	started   time.Time
	acks      [maxAcks]struct {
		code uint32
		to   string
	}
	nextAck int
)

type command struct {
	names []string
	help  string
	run   func(args []string) error
}

var commands []command

func init() {
	commands = []command{
		{[]string{"help"}, "list the commands", cmdHelp},
		{[]string{"infos", "i"}, "show the node settings", cmdInfos},
		{[]string{"ver", "v"}, "show the version", cmdVer},
		{[]string{"contacts", "list", "lc"}, "list the contacts", cmdContacts},
		{[]string{"msg", "m"}, "<contact> <message> send a direct message", cmdMsg},
		{[]string{"public", "dch"}, "<message> send to the Public channel", cmdPublic},
		{[]string{"chan", "ch"}, "<n> <message> send to a channel", cmdChan},
		{[]string{"get_channels"}, "list the channels", cmdGetChannels},
		{[]string{"set_channel"}, "<n> <name> [<key>] set a channel, a #name needs no key", cmdSetChannel},
		{[]string{"remove_channel"}, "<n> remove a channel", cmdRemoveChannel},
		{[]string{"advert", "a"}, "send a zero hop advert", cmdAdvert},
		{[]string{"floodadv"}, "send a flood advert", cmdFloodAdv},
		{[]string{"path"}, "<contact> show the path to a contact", cmdPath},
		{[]string{"reset_path", "rp"}, "<contact> flood the next message to a contact", cmdResetPath},
		{[]string{"time"}, "<epoch> set the Unix time", cmdTime},
		{[]string{"clock"}, "show the time", cmdClock},
		{[]string{"set"}, "<name|radio|tx|lat|lon|coords> <value> set a setting", cmdSet},
		{[]string{"get"}, "<name|radio|tx|lat|lon|coords> get a setting", cmdGet},
	}
}

func main() {
	time.Sleep(2 * time.Second)
	println("*** MeshCore console ***")

	var err error
	radio, err = common.SetupLora()
	if err != nil {
		fail(err)
	}
	p := meshcore.PresetByName(preset)
	if p == nil {
		fail(errors.New("unknown preset " + preset))
	}
	radioConf = *p
	epoch = defaultEpoch
	if t, err := strconv.ParseUint(buildTime, 10, 32); err == nil {
		epoch = uint32(t)
	}
	started = time.Now()
	key := privateKey()
	if key == nil {
		k, err := meshcore.GenerateKey(random)
		if err != nil {
			fail(err)
		}
		key = &k
	}
	cfg = meshcore.Config{
		PrivateKey: key,
		Name:       name,
		Preset:     &radioConf,
		SyncWord:   syncWord,
		Clock:      clock,
	}
	channels = []*meshcore.Channel{meshcore.NewPublicChannel()}
	if err := start(); err != nil {
		fail(err)
	}
	println("type help for the commands")
	prompt()

	lines := make(chan string)
	go readLines(lines)

	lastFlood := time.Now()
	lastZeroHop := lastFlood
	for {
		if time.Since(lastFlood) > floodAdvertInterval {
			lastFlood, lastZeroHop = time.Now(), time.Now()
			if err := node.SendAdvert(true); err != nil {
				printAsync("send error: " + err.Error())
			}
		} else if time.Since(lastZeroHop) > zeroHopAdvertInterval {
			lastZeroHop = time.Now()
			if err := node.SendAdvert(false); err != nil {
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

func clock() uint32 {
	return epoch + uint32(time.Since(started)/time.Second)
}

// start makes the node from the settings and sends a flood advert. The new
// node gets the contacts of the old one, without their paths.
func start() error {
	var old []meshcore.Contact
	if node != nil {
		old = append(old, node.Contacts()...)
	}
	cfg.Channels = channels
	n, err := meshcore.New(radio, cfg)
	if err != nil {
		return err
	}
	node = n
	node.Configure()
	node.HandleText(handleText)
	node.HandleChannel(handleChannel)
	node.HandleAdvert(handleAdvert)
	node.HandleAck(handleAck)
	for i := range old {
		c, err := node.AddContact(old[i].PublicKey[:], string(old[i].Name()))
		if err != nil {
			continue
		}
		c.Type, c.LastAdvert, c.Lat, c.Lon = old[i].Type, old[i].LastAdvert, old[i].Lat, old[i].Lon
	}
	pub := node.PublicKey()
	println("node", hex(pub[:4]), "name", cfg.Name, "frequency", radioConf.FrequencyHz)
	return node.SendAdvert(true)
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
		for _, n := range c.names {
			if n == f[0] {
				if err := c.run(f[1:]); err != nil {
					println("error:", err.Error())
				}
				return
			}
		}
	}
	println("unknown command", f[0], "type help")
}

func cmdHelp(args []string) error {
	for _, c := range commands {
		println(strings.Join(c.names, ", "), c.help)
	}
	return nil
}

func cmdInfos(args []string) error {
	pub := node.PublicKey()
	println("name:", cfg.Name)
	println("public_key:", hex(pub[:]))
	println("radio:", radioString())
	println("tx_power:", txPower())
	println("coords:", coords())
	println("time:", clock())
	return nil
}

func cmdVer(args []string) error {
	println("TinyGo MeshCore console,", runtime.Version())
	return nil
}

func cmdContacts(args []string) error {
	cs := node.Contacts()
	for i := range cs {
		c := &cs[i]
		path := "Flood"
		if c.HasPath() {
			path = "Direct"
		}
		age := "-"
		if c.LastAdvert != 0 && clock() >= c.LastAdvert {
			age = ago(clock() - c.LastAdvert)
		}
		println(pad(string(c.Name()), 24), typeName(c.Type), hex(c.PublicKey[:6]), pad(path, 6), age)
	}
	println(len(cs), "contacts")
	return nil
}

// findContact matches the longest run of leading args that is a contact name,
// or a public key prefix in hex. It returns the contact and the rest.
func findContact(args []string) (*meshcore.Contact, []string) {
	cs := node.Contacts()
	for k := len(args); k > 0; k-- {
		s := strings.Join(args[:k], " ")
		for i := range cs {
			if strings.EqualFold(string(cs[i].Name()), s) || (len(s) >= 4 && strings.HasPrefix(hex(cs[i].PublicKey[:]), strings.ToLower(s))) {
				return &cs[i], args[k:]
			}
		}
	}
	return nil, args
}

func cmdMsg(args []string) error {
	c, rest := findContact(args)
	if c == nil {
		return errors.New("unknown contact")
	}
	if len(rest) == 0 {
		return errUsage
	}
	code, err := node.SendText(c, strings.Join(rest, " "))
	if err != nil {
		return err
	}
	acks[nextAck].code, acks[nextAck].to = code, string(c.Name())
	nextAck = (nextAck + 1) % maxAcks
	return nil
}

func cmdPublic(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	return node.SendChannel(channels[0], strings.Join(args, " "))
}

func cmdChan(args []string) error {
	if len(args) < 2 {
		return errUsage
	}
	ch, err := channel(args[0])
	if err != nil {
		return err
	}
	return node.SendChannel(ch, strings.Join(args[1:], " "))
}

func channel(s string) (*meshcore.Channel, error) {
	i, err := strconv.Atoi(s)
	if err != nil || i < 0 || i >= len(channels) {
		return nil, errors.New("no such channel, see get_channels")
	}
	return channels[i], nil
}

func cmdGetChannels(args []string) error {
	for i, ch := range channels {
		println(strconv.Itoa(i)+":", ch.Name, "hash", hex([]byte{ch.Hash()}))
	}
	return nil
}

func cmdSetChannel(args []string) error {
	if len(args) < 2 || len(args) > 3 {
		return errUsage
	}
	i, err := strconv.Atoi(args[0])
	if err != nil || i < 0 || i > len(channels) || i >= maxChannels {
		return errors.New("channel must be 0 to " + strconv.Itoa(min(len(channels), maxChannels-1)))
	}
	var ch *meshcore.Channel
	switch {
	case len(args) == 3:
		key, err := parseHex(args[2])
		if err != nil {
			return errors.New("key must be 16 or 32 bytes in hex")
		}
		ch, err = meshcore.NewChannel(args[1], key)
		if err != nil {
			return err
		}
	case strings.HasPrefix(args[1], "#"):
		ch, err = meshcore.NewHashtagChannel(args[1])
		if err != nil {
			return err
		}
	default:
		return errors.New("a channel without a # needs a key")
	}
	old := channels
	channels = append([]*meshcore.Channel(nil), channels...)
	if i == len(channels) {
		channels = append(channels, ch)
	} else {
		channels[i] = ch
	}
	return restart(func() { channels = old })
}

func cmdRemoveChannel(args []string) error {
	if len(args) != 1 {
		return errUsage
	}
	i, err := strconv.Atoi(args[0])
	if err != nil || i < 0 || i >= len(channels) {
		return errors.New("no such channel, see get_channels")
	}
	if len(channels) == 1 {
		return errors.New("the node needs one channel")
	}
	old := channels
	channels = append(append([]*meshcore.Channel(nil), channels[:i]...), channels[i+1:]...)
	return restart(func() { channels = old })
}

// restart makes the node again after a change of settings, and undoes the
// change if that fails.
func restart(undo func()) error {
	err := start()
	if err != nil {
		undo()
		start()
	}
	return err
}

func cmdAdvert(args []string) error   { return node.SendAdvert(false) }
func cmdFloodAdv(args []string) error { return node.SendAdvert(true) }

func cmdPath(args []string) error {
	c, rest := findContact(args)
	if c == nil || len(rest) != 0 {
		return errors.New("unknown contact")
	}
	if c.HasPath() {
		println("Direct")
	} else {
		println("Flood")
	}
	return nil
}

func cmdResetPath(args []string) error {
	c, rest := findContact(args)
	if c == nil || len(rest) != 0 {
		return errors.New("unknown contact")
	}
	c.ResetPath()
	return nil
}

func cmdTime(args []string) error {
	if len(args) != 1 {
		return errUsage
	}
	t, err := strconv.ParseUint(args[0], 10, 32)
	if err != nil {
		return errUsage
	}
	if uint32(t) < clock() {
		return errors.New("time must not go back, other nodes drop older adverts")
	}
	epoch, started = uint32(t), time.Now()
	println("Time set")
	return nil
}

func cmdClock(args []string) error {
	t := clock()
	println("Current time :", time.Unix(int64(t), 0).UTC().Format("2006-01-02 15:04:05"), "("+strconv.Itoa(int(t))+")")
	return nil
}

func cmdSet(args []string) error {
	if len(args) < 2 {
		return errUsage
	}
	v := strings.Join(args[1:], " ")
	c, r := cfg, radioConf
	switch args[0] {
	case "name":
		c.Name = v
	case "radio":
		var err error
		if r, err = parseRadio(v); err != nil {
			return err
		}
	case "tx":
		t, err := strconv.ParseInt(v, 10, 8)
		if err != nil || t <= 0 {
			return errUsage
		}
		c.TxPower = int8(t)
	case "lat":
		d, err := parseDegrees(v, 90)
		if err != nil {
			return err
		}
		c.Lat, c.HasLocation = d, true
	case "lon":
		d, err := parseDegrees(v, 180)
		if err != nil {
			return err
		}
		c.Lon, c.HasLocation = d, true
	case "coords":
		lat, lon, ok := strings.Cut(v, ",")
		if !ok {
			return errUsage
		}
		la, err := parseDegrees(lat, 90)
		if err != nil {
			return err
		}
		lo, err := parseDegrees(lon, 180)
		if err != nil {
			return err
		}
		c.Lat, c.Lon, c.HasLocation = la, lo, true
	default:
		return errUsage
	}
	oldCfg, oldRadio := cfg, radioConf
	cfg, radioConf = c, r
	return restart(func() { cfg, radioConf = oldCfg, oldRadio })
}

func cmdGet(args []string) error {
	if len(args) != 1 {
		return errUsage
	}
	switch args[0] {
	case "name":
		println(cfg.Name)
	case "radio":
		println(radioString())
	case "tx":
		println(txPower())
	case "lat":
		println(micro(cfg.Lat))
	case "lon":
		println(micro(cfg.Lon))
	case "coords":
		println(coords())
	default:
		return errUsage
	}
	return nil
}

// bandwidths maps kHz to the lora package constants.
var bandwidths = []struct {
	khz string
	hz  uint32
	bw  uint8
}{
	{"7.8", 7800, lora.Bandwidth_7_8},
	{"10.4", 10400, lora.Bandwidth_10_4},
	{"15.6", 15600, lora.Bandwidth_15_6},
	{"20.8", 20800, lora.Bandwidth_20_8},
	{"31.25", 31250, lora.Bandwidth_31_25},
	{"41.7", 41700, lora.Bandwidth_41_7},
	{"62.5", 62500, lora.Bandwidth_62_5},
	{"125", 125000, lora.Bandwidth_125_0},
	{"250", 250000, lora.Bandwidth_250_0},
	{"500", 500000, lora.Bandwidth_500_0},
}

// parseRadio reads freq,bw,sf,cr as meshcore-cli takes it, the frequency in
// MHz, the bandwidth in kHz and the coding rate as 5 to 8 for 4/5 to 4/8.
func parseRadio(s string) (meshcore.Preset, error) {
	r := radioConf
	r.Name = "custom"
	f := strings.Split(s, ",")
	if len(f) != 4 {
		return r, errors.New("radio is freq,bw,sf,cr such as 869.618,62.5,8,8")
	}
	mhz, err := strconv.ParseFloat(f[0], 64)
	if err != nil || mhz < 150 || mhz > 960 {
		return r, errors.New("frequency must be in MHz")
	}
	r.FrequencyHz = uint32(mhz*1e6 + 0.5)
	found := false
	for _, b := range bandwidths {
		if strings.TrimSuffix(f[1], ".0") == b.khz {
			r.BandwidthHz, r.Bandwidth, found = b.hz, b.bw, true
		}
	}
	if !found {
		return r, errors.New("bandwidth must be in kHz, such as 62.5, 125 or 250")
	}
	sf, err := strconv.ParseUint(f[2], 10, 8)
	if err != nil || sf < 5 || sf > 12 {
		return r, errors.New("spreading factor must be 5 to 12")
	}
	r.SpreadingFactor = uint8(sf)
	cr, err := strconv.ParseUint(f[3], 10, 8)
	if err != nil || cr < 5 || cr > 8 {
		return r, errors.New("coding rate must be 5 to 8")
	}
	r.CodingRate = lora.CodingRate4_5 + uint8(cr-5)
	return r, nil
}

func radioString() string {
	khz := strconv.FormatFloat(float64(radioConf.BandwidthHz)/1000, 'f', -1, 64)
	mhz := strconv.FormatFloat(float64(radioConf.FrequencyHz)/1e6, 'f', -1, 64)
	cr := int(radioConf.CodingRate-lora.CodingRate4_5) + 5
	return mhz + "," + khz + "," + strconv.Itoa(int(radioConf.SpreadingFactor)) + "," + strconv.Itoa(cr)
}

func txPower() int8 {
	if cfg.TxPower == 0 {
		return 20
	}
	return cfg.TxPower
}

func coords() string {
	if !cfg.HasLocation {
		return "none"
	}
	return micro(cfg.Lat) + "," + micro(cfg.Lon)
}

// parseDegrees returns degrees times 1e6, as adverts carry them.
func parseDegrees(s string, limit float64) (int32, error) {
	d, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || d < -limit || d > limit {
		return 0, errors.New("bad degrees")
	}
	return int32(d * 1e6), nil
}

// micro formats degrees times 1e6.
func micro(v int32) string {
	s := ""
	if v < 0 {
		s, v = "-", -v
	}
	frac := strconv.Itoa(int(v % 1e6))
	return s + strconv.Itoa(int(v/1e6)) + "." + strings.Repeat("0", 6-len(frac)) + frac
}

func handleText(c *meshcore.Contact, ts uint32, text []byte) {
	printAsync(string(c.Name()) + ": " + string(text))
}

func handleChannel(ch *meshcore.Channel, ts uint32, text []byte) {
	printAsync("[" + ch.Name + "] " + string(text))
}

func handleAdvert(c *meshcore.Contact, a *meshcore.Advert) {
	printAsync("advert from " + string(a.Name) + " " + typeName(a.Type) + " " + hex(a.PublicKey[:4]))
}

func handleAck(code uint32) {
	for i := range acks {
		if acks[i].code == code && code != 0 {
			printAsync("delivered to " + acks[i].to)
			acks[i].code = 0
		}
	}
}

func typeName(t meshcore.NodeType) string {
	switch t {
	case meshcore.NodeChat:
		return "CLI "
	case meshcore.NodeRepeater:
		return "REP "
	case meshcore.NodeRoom:
		return "ROOM"
	case meshcore.NodeSensor:
		return "SENS"
	}
	return "NONE"
}

func ago(s uint32) string {
	switch {
	case s < 60:
		return strconv.Itoa(int(s)) + "s"
	case s < 3600:
		return strconv.Itoa(int(s/60)) + "m"
	case s < 86400:
		return strconv.Itoa(int(s/3600)) + "h"
	}
	return strconv.Itoa(int(s/86400)) + "d"
}

func pad(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}

func parseHex(s string) ([]byte, error) {
	s = strings.TrimPrefix(s, "0x")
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

func hex(b []byte) string {
	const digits = "0123456789abcdef"
	s := make([]byte, 0, 2*len(b))
	for _, c := range b {
		s = append(s, digits[c>>4], digits[c&15])
	}
	return string(s)
}

func fail(err error) {
	for {
		println("FATAL:", err.Error())
		time.Sleep(time.Second)
	}
}
