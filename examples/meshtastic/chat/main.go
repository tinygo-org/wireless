// Chat on the default Meshtastic channel. Prints text messages and echoes
// direct messages back to the sender.
package main

import (
	"time"

	"tinygo.org/x/wireless/examples/lora/lorawan/common"
	"tinygo.org/x/wireless/meshtastic"
)

var (
	reg  = "US"
	name = "TinyGo"
)

const (
	nodeInfoInterval = 15 * time.Minute
	// listen is long since the SX127x driver drops a packet that is still
	// arriving when Rx times out.
	listen = time.Minute
)

func main() {
	time.Sleep(2 * time.Second)
	println("*** Meshtastic chat ***")

	radio, err := common.SetupLora()
	if err != nil {
		fail(err)
	}
	region := meshtastic.RegionByName(reg)
	if region == nil {
		println("unknown region", reg)
		region = &meshtastic.US
	}

	node, err := meshtastic.New(radio, meshtastic.Config{
		NodeNum:    nodeNum(),
		Region:     region,
		Preset:     meshtastic.LongFast,
		SyncWord:   syncWord,
		User:       meshtastic.User{LongName: name, ShortName: "TG"},
		PrivateKey: privateKey(),
	})
	if err != nil {
		fail(err)
	}
	node.Configure()
	println("node", meshtastic.NodeID(node.NodeNum()), "region", region.Name, "frequency", node.Frequency())

	node.Handle(meshtastic.PortText, func(h *meshtastic.Header, d *meshtastic.Data) {
		println(meshtastic.NodeID(h.From), "says:", string(d.Payload))
		// A reply is not echoed, so two of these nodes do not echo each other forever.
		if h.To == node.NodeNum() && d.ReplyID == 0 {
			echo := &meshtastic.Data{Port: meshtastic.PortText, Payload: append([]byte("echo: "), d.Payload...), ReplyID: h.ID}
			if _, err := node.Send(h.From, echo, true); err != nil {
				println("send error:", err.Error())
			}
		}
	})
	node.Handle(meshtastic.PortNodeInfo, func(h *meshtastic.Header, d *meshtastic.Data) {
		var u meshtastic.User
		if u.Decode(d.Payload) == nil {
			println("node", u.ID, "is", u.LongName)
		}
	})

	var last time.Time
	for {
		if time.Since(last) > nodeInfoInterval {
			last = time.Now()
			if _, err := node.SendNodeInfo(meshtastic.Broadcast, true); err != nil {
				println("send error:", err.Error())
			}
		}
		if err := node.Process(listen); err != nil {
			println("radio error:", err.Error())
		}
	}
}

func fail(err error) {
	for {
		println("FATAL:", err.Error())
		time.Sleep(time.Second)
	}
}
