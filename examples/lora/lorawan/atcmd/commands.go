//go:build tinygo

package main

import (
	"encoding/binary"
	"encoding/hex"
	"strconv"
	"strings"

	"tinygo.org/x/wireless/examples/lora/lorawan/common"
	"tinygo.org/x/wireless/lora/lorawan"
)

// Use to test if connection to module is OK.
func quicktest() {
	writeCommandOutput("AT", "OK")
}

// Check firmware version.
func version() {
	writeCommandOutput("VER", common.CurrentVersion()+" ("+common.FirmwareVersion()+")")
}

// Use to check the ID of the LoRaWAN module, or change the ID.
func id(args string) error {
	cmd := "ID"

	// look for comma in args
	param, val, hasComma := strings.Cut(args, ",")
	if hasComma {
		// set
		data := strings.Trim(val, "\"'")

		// convert data from hex formatted string
		data = strings.ReplaceAll(data, " ", "")
		hexdata, err := hex.DecodeString(data)
		if err != nil {
			writeCommandOutput(cmd, err.Error())

			return err
		}

		switch param {
		case "DevAddr":
			if len(hexdata) != 4 {
				return errInvalidLength
			}
			dev.Session.DevAddr = binary.BigEndian.Uint32(hexdata)
			writeCommandOutput(cmd, "DevAddr, "+devAddr())
		case "DevEui":
			if len(hexdata) != 8 {
				return errInvalidLength
			}
			dev.DevEUI = [8]byte(hexdata)
			writeCommandOutput(cmd, "DevEui, "+hex.EncodeToString(dev.DevEUI[:]))
		case "AppEui":
			if len(hexdata) != 8 {
				return errInvalidLength
			}
			dev.JoinEUI = [8]byte(hexdata)
			writeCommandOutput(cmd, "AppEui, "+hex.EncodeToString(dev.JoinEUI[:]))
		default:
			return errInvalidCommand
		}

		return nil
	}

	// get
	switch param {
	case "DevAddr":
		writeCommandOutput(cmd, "DevAddr, "+devAddr())
	case "DevEui":
		writeCommandOutput(cmd, "DevEui, "+hex.EncodeToString(dev.DevEUI[:]))
	case "AppEui":
		writeCommandOutput(cmd, "AppEui, "+hex.EncodeToString(dev.JoinEUI[:]))
	default:
		writeCommandOutput(cmd, "DevAddr, "+devAddr())
		writeCommandOutput(cmd, "DevEui, "+hex.EncodeToString(dev.DevEUI[:]))
		writeCommandOutput(cmd, "AppEui, "+hex.EncodeToString(dev.JoinEUI[:]))
	}

	return nil
}

func devAddr() string {
	return hex.EncodeToString(binary.BigEndian.AppendUint32(nil, dev.Session.DevAddr))
}

// Use to reset the module. If module returns error, then reset function is invalid.
func reset() error {
	radio.Reset()

	writeCommandOutput("RESET", "OK")
	return nil
}

// Use to send string format frame which is no need to be confirmed by the server.
func msg(data string) error {
	return sendMessage("MSG", []byte(strings.Trim(data, "\"'")), false)
}

// Use to send string format frame which must be confirmed by the server
func cmsg(data string) error {
	return sendMessage("CMSG", []byte(strings.Trim(data, "\"'")), true)
}

// Use to send hex format frame which is no need to be confirmed by the server
func msghex(data string) error {
	payload, err := hex.DecodeString(strings.ReplaceAll(strings.Trim(data, "\"'"), " ", ""))
	if err != nil {
		return err
	}
	return sendMessage("MSGHEX", payload, false)
}

// Use to send hex format frame which must be confirmed by the server.
func cmsghex(data string) error {
	payload, err := hex.DecodeString(strings.ReplaceAll(strings.Trim(data, "\"'"), " ", ""))
	if err != nil {
		return err
	}
	return sendMessage("CMSGHEX", payload, true)
}

func sendMessage(cmd string, payload []byte, confirmed bool) error {
	writeCommandOutput(cmd, "Start")
	var dl lorawan.Downlink
	var err error
	if confirmed {
		dl, err = dev.SendConfirmed(msgPort, payload)
	} else {
		dl, err = dev.Send(msgPort, payload)
	}
	if dl.Ack {
		writeCommandOutput(cmd, "ACK Received")
	}
	if dl.Received && dl.Port != 0 {
		writeCommandOutput(cmd, "PORT: "+strconv.Itoa(int(dl.Port))+"; RX: \""+hex.EncodeToString(dl.Payload)+"\"")
	}
	if err != nil {
		writeCommandOutput(cmd, err.Error())
		return err
	}
	writeCommandOutput(cmd, "Done")
	return nil
}

// Use to send string format LoRaWAN proprietary frames
func pmsg(data string) error {
	cmd := "PMSG"
	writeCommandOutput(cmd, "Start")

	writeCommandOutput(cmd, "Done")
	return nil
}

// Use to send hex format LoRaWAN proprietary frames.
func pmsghex(data string) error {
	cmd := "PMSGHEX"
	writeCommandOutput(cmd, "Start")

	writeCommandOutput(cmd, "Done")

	return nil
}

// Set PORT number which will be used by MSG/CMSG/MSGHEX/CMSGHEX command to send
// message, port number should range from 1 to 255. User should refer to LoRaWAN
// specification to choose port.
func port(p string) error {
	cmd := "PORT"
	if p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 223 {
			return lorawan.ErrInvalidPort
		}
		msgPort = uint8(n)
	}
	writeCommandOutput(cmd, strconv.Itoa(int(msgPort)))

	return nil
}

// Set ADR function of LoRaWAN module
func adr(state string) error {
	cmd := "ADR"
	switch state {
	case "ON":
		dev.ADR = true
	case "OFF":
		dev.ADR = false
	case "":
	default:
		return errInvalidCommand
	}
	if dev.ADR {
		writeCommandOutput(cmd, "ON")
	} else {
		writeCommandOutput(cmd, "OFF")
	}

	return nil
}

// Use LoRaWAN defined DRx to set datarate of LoRaWAN AT modem.
func dr(rate string) error {
	cmd := "DR"
	if rate != "" {
		if !dev.Activated() {
			return lorawan.ErrNotActivated
		}
		n, err := strconv.Atoi(strings.TrimPrefix(rate, "DR"))
		if err != nil || n < 0 || n > 15 || dev.Plan.MaxPayload(uint8(n)) == 0 {
			return lorawan.ErrInvalidDataRate
		}
		dev.Session.DataRate = uint8(n)
	}
	writeCommandOutput(cmd, "DR"+strconv.Itoa(int(dev.Session.DataRate)))

	return nil
}

// Channel Configuration
func ch(channel string) error {
	cmd := "CH"
	writeCommandOutput(cmd, channel)

	return nil
}

// Set and Check Power
func power(setting string) error {
	cmd := "POWER"
	writeCommandOutput(cmd, setting)

	return nil
}

// Unconfirmed message repeats times.
func rept(setting string) error {
	cmd := "REPT"
	if setting != "" {
		n, err := strconv.Atoi(setting)
		if err != nil || n < 1 || n > 15 {
			return errInvalidCommand
		}
		nbTrans = uint8(n)
		dev.Session.NbTrans = nbTrans
	}
	writeCommandOutput(cmd, strconv.Itoa(max(int(dev.Session.NbTrans), 1)))

	return nil
}

// Confirmed message retry times. Valid range 0~254,
// if retry times is less than 2, only one message will
// be sent. Random delay 3 - 10s between each retry
// (band duty cycle limitation has the priority)
func retry(setting string) error {
	cmd := "RETRY"
	writeCommandOutput(cmd, setting)

	return nil
}

func rxwin2(setting string) error {
	cmd := "RXWIN2"
	writeCommandOutput(cmd, setting)

	return nil
}

func rxwin1(setting string) error {
	cmd := "RXWIN1"
	writeCommandOutput(cmd, setting)

	return nil
}

func key(setting string) error {
	cmd := "KEY"

	// look for comma in args
	param, val, hasComma := strings.Cut(setting, ",")
	if hasComma {
		// set
		data := strings.Trim(val, "\"'")

		// convert data from hex formatted string
		data = strings.ReplaceAll(data, " ", "")
		hexdata, err := hex.DecodeString(data)
		if err != nil {
			writeCommandOutput(cmd, err.Error())

			return err
		}

		switch param {
		case "APPKEY":
			if len(hexdata) != 16 {
				return errInvalidLength
			}
			dev.AppKey = [16]byte(hexdata)
			writeCommandOutput(cmd, "APPKEY, "+hex.EncodeToString(dev.AppKey[:]))
			return nil
		default:
			return errInvalidCommand
		}
	}

	// cannot get keys
	return errInvalidCommand
}

func fdefault(setting string) error {
	cmd := "FDEFAULT"
	writeCommandOutput(cmd, "OK")

	return nil
}

func mode(setting string) error {
	cmd := "MODE"
	writeCommandOutput(cmd, setting)

	return nil
}

func join(setting string) error {
	// TODO: check that DevEUI, AppEUI, and AppKey have values

	cmd := "JOIN"
	writeCommandOutput(cmd, "Starting")
	// DevNonce is not saved in flash, so it starts over after a reset. See the
	// DevNonce section of lora/lorawan/TTN.md.
	if err := dev.Join(); err != nil {
		writeCommandOutput(cmd, err.Error())

		return err
	}
	if nbTrans > 0 {
		dev.Session.NbTrans = nbTrans
	}

	writeCommandOutput(cmd, "Network joined")
	writeCommandOutput(cmd, "NetID "+strconv.FormatUint(uint64(dev.Session.NetID), 16)+" DevAddr "+devAddr())
	writeCommandOutput(cmd, "Done")
	return nil
}

func beacon(setting string) error {
	cmd := "BEACON"
	writeCommandOutput(cmd, "Starting")

	writeCommandOutput(cmd, "Done")

	return nil
}

func class(setting string) error {
	cmd := "CLASS"
	writeCommandOutput(cmd, "Starting")

	writeCommandOutput(cmd, "Done")

	return nil
}

func delay(setting string) error {
	cmd := "DELAY"
	writeCommandOutput(cmd, setting)

	return nil
}

func lw(setting string) error {
	cmd := "LW"

	param, val, hasComma := strings.Cut(setting, ",")
	if hasComma {
		if param == "NET" {
			if val == "ON" {
				radio.SetPublicNetwork(true)
			} else {
				radio.SetPublicNetwork(false)
			}
		}
	}
	writeCommandOutput(cmd, setting)

	return nil
}

func wdt(setting string) error {
	cmd := "WDT"
	writeCommandOutput(cmd, "Not implemented")

	return nil
}

func lowpower(setting string) error {
	cmd := "LOWPOWER"
	writeCommandOutput(cmd, "Not implemented")

	return nil
}

func vdd(setting string) error {
	cmd := "VDD"
	writeCommandOutput(cmd, "Not implemented")

	return nil
}

func temp(setting string) error {
	cmd := "TEMP"
	writeCommandOutput(cmd, "Not implemented")

	return nil
}

func rtc(setting string) error {
	cmd := "RTC"
	writeCommandOutput(cmd, "Not implemented")

	return nil
}

func eeprom(setting string) error {
	cmd := "EEPROM"
	writeCommandOutput(cmd, "Not implemented")

	return nil
}

func uartcmd(setting string) error {
	cmd := "UART"
	writeCommandOutput(cmd, "Not implemented")

	return nil
}

func test(setting string) error {
	cmd := "TEST"
	writeCommandOutput(cmd, "Not implemented")

	return nil
}

func log(setting string) error {
	cmd := "LOG"
	writeCommandOutput(cmd, "Not implemented")

	return nil
}

func send(data string) error {
	cmd := "SEND"
	writeCommandOutput(cmd, "Start")

	// remove leading/trailing quotes
	data = strings.Trim(data, "\"'")

	if err := radio.Tx([]byte(data), defaultTimeout); err != nil {
		writeCommandOutput(cmd, err.Error())

		return err
	}

	writeCommandOutput(cmd, "Done")
	return nil
}

func sendhex(data string) error {
	cmd := "SENDHEX"
	writeCommandOutput(cmd, "Start")

	// remove leading/trailing quotes
	data = strings.Trim(data, "\"'")

	// convert data from hex formatted string
	data = strings.ReplaceAll(data, " ", "")
	payload, err := hex.DecodeString(data)
	if err != nil {
		writeCommandOutput(cmd, err.Error())

		return err
	}

	if err := radio.Tx(payload, defaultTimeout); err != nil {
		writeCommandOutput(cmd, err.Error())

		return err
	}

	writeCommandOutput(cmd, "Done")
	return nil
}

func recv(setting string) error {
	cmd := "RECV"

	data, err := common.Lorarx()
	if err != nil {
		writeCommandOutput(cmd, "ERROR "+err.Error())
		return err
	}
	writeCommandOutput(cmd, string(data))

	return nil
}

func recvhex(setting string) error {
	cmd := "RECVHEX"

	data, err := common.Lorarx()
	if err != nil {
		writeCommandOutput(cmd, "ERROR "+err.Error())
		return err
	}
	writeCommandOutput(cmd, string(data))

	return nil
}

func crlf() {
	uart.Write([]byte("\r\n"))
}

func writeCommandOutput(cmd, data string) {
	uart.Write([]byte("+" + cmd + ": "))
	uart.Write([]byte(data))
	crlf()
}
