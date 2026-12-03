//go:build sx128x

package common

import (
	"machine"
	"strconv"
	"time"

	"tinygo.org/x/drivers/lora"
	"tinygo.org/x/drivers/sx128x"
)

const (
	LORA_DEFAULT_RXTIMEOUT_MS = 1000
	LORA_DEFAULT_TXTIMEOUT_MS = 5000
)

var (
	loraRadio *sx128x.Device
)

// Pins for the LilyGo T3-S3 with sx1280, change as needed for your board.
var (
	spi                       = machine.SPI0
	sdoPin, sdiPin, sckPin    = machine.GPIO6, machine.GPIO3, machine.GPIO5
	nssPin, busyPin, resetPin = machine.GPIO7, machine.GPIO36, machine.GPIO8
	dio1Pin                   = machine.GPIO9
)

// do sx128x setup here
func SetupLora() (lora.Radio, error) {
	nssPin.Configure(machine.PinConfig{Mode: machine.PinOutput})
	nssPin.Set(true)
	resetPin.Configure(machine.PinConfig{Mode: machine.PinOutput})
	resetPin.Set(true)
	busyPin.Configure(machine.PinConfig{Mode: machine.PinInput})
	spi.Configure(machine.SPIConfig{Frequency: 8 * 1e6, Mode: 0, SDO: sdoPin, SDI: sdiPin, SCK: sckPin})

	loraRadio = sx128x.New(spi, nssPin, resetPin, busyPin)
	loraRadio.Reset()
	if err := loraRadio.WaitWhileBusy(time.Second); err != nil {
		return nil, errRadioNotFound
	}
	if err := loraRadio.SetupInterrupts(risingEdge(dio1Pin)); err != nil {
		return nil, err
	}

	if err := loraRadio.SetPacketType(sx128x.PACKET_TYPE_LORA); err != nil {
		return nil, err
	}
	if pt, err := loraRadio.GetPacketType(); err != nil || pt != sx128x.PACKET_TYPE_LORA {
		return nil, errRadioNotFound
	}

	return loraRadio, nil
}

func FirmwareVersion() string {
	v, _ := loraRadio.GetFirmwareVersion()
	return "sx128x v" + strconv.Itoa(int(v))
}

func Lorarx() ([]byte, error) {
	return loraRadio.Rx(LORA_DEFAULT_RXTIMEOUT_MS)
}
