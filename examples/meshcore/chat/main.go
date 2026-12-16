// Chat on the MeshCore Public channel. Prints channel messages and adverts, and
// echoes direct messages back to the sender. On the PyBadge, A sends to the
// Public channel and B sends a direct message to the last node heard.
package main

import (
	"errors"
	"strconv"
	"strings"
	"time"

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
	echo                  = "echo: "
)

func main() {
	time.Sleep(2 * time.Second)
	println("*** MeshCore chat ***")

	radio, err := common.SetupLora()
	if err != nil {
		fail(err)
	}
	p := meshcore.PresetByName(preset)
	if p == nil {
		fail(errors.New("unknown preset " + preset))
	}
	public := meshcore.NewPublicChannel()
	cfg := meshcore.Config{
		PrivateKey: privateKey(),
		Name:       name,
		Preset:     p,
		SyncWord:   syncWord,
		Channels:   []*meshcore.Channel{public},
	}
	if epoch, err := strconv.ParseUint(buildTime, 10, 32); err == nil {
		start := time.Now()
		cfg.Clock = func() uint32 { return uint32(epoch) + uint32(time.Since(start)/time.Second) }
	}
	node, err := meshcore.New(radio, cfg)
	if err != nil {
		fail(err)
	}
	node.Configure()
	pub := node.PublicKey()
	println("node", hex(pub[:]), "preset", p.Name, "frequency", p.FrequencyHz)

	node.HandleChannel(func(ch *meshcore.Channel, ts uint32, text []byte) {
		println(ch.Name, string(text))
	})
	// last is the key of the chat node heard last, the one B sends to.
	var last [meshcore.PublicKeySize]byte
	var waitAck uint32
	node.HandleAdvert(func(c *meshcore.Contact, a *meshcore.Advert) {
		println("advert from", string(a.Name), hex(a.PublicKey[:4]))
		if c.Type == meshcore.NodeChat {
			last = c.PublicKey
		}
	})
	node.HandleAck(func(ack uint32) {
		if ack == waitAck && ack != 0 {
			println("delivered")
			waitAck = 0
		}
	})
	node.HandleText(func(c *meshcore.Contact, ts uint32, text []byte) {
		println(string(c.Name()), "says:", string(text))
		last = c.PublicKey
		// An echo is not echoed, so two of these nodes do not echo each other forever.
		if strings.HasPrefix(string(text), echo) {
			return
		}
		if _, err := node.SendText(c, echo+string(text)); err != nil {
			println("send error:", err.Error())
		}
	})

	presses := startButtons()
	sent := 0
	var lastFlood, lastZeroHop time.Time
	for {
		for done := false; !done; {
			select {
			case b := <-presses:
				sent++
				msg := "hello from " + name + " " + strconv.Itoa(sent)
				if b&buttonChannel != 0 {
					println("sending to Public:", msg)
					if err := node.SendChannel(public, msg); err != nil {
						println("send error:", err.Error())
					}
				}
				if b&buttonDirect != 0 {
					c := node.Contact(last[:])
					if c == nil {
						println("no node to send to")
						break
					}
					println("sending to", string(c.Name())+":", msg)
					ack, err := node.SendText(c, msg)
					if err != nil {
						println("send error:", err.Error())
						break
					}
					waitAck = ack
				}
			default:
				done = true
			}
		}
		if lastFlood.IsZero() || time.Since(lastFlood) > floodAdvertInterval {
			if err := node.SendAdvert(true); err != nil {
				println("send error:", err.Error())
			} else {
				lastFlood = time.Now()
				lastZeroHop = lastFlood
			}
		} else if time.Since(lastZeroHop) > zeroHopAdvertInterval {
			if err := node.SendAdvert(false); err != nil {
				println("send error:", err.Error())
			} else {
				lastZeroHop = time.Now()
			}
		}
		if err := node.Process(listen); err != nil {
			println("radio error:", err.Error())
		}
	}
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
