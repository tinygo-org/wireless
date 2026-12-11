//go:build tinygo

package main

import (
	"errors"
	"strings"
)

var (
	errInvalidCommand = errors.New("Invalid command")
	errInvalidLength  = errors.New("Invalid length")

	msgPort uint8 = 1
	nbTrans uint8
)

func parse(data []byte) error {
	switch {
	case len(data) < 2, string(data[0:2]) != "AT":
		return errInvalidCommand
	case len(data) == 2:
		// just the AT command by itself
		quicktest()
	case len(data) < 6 || data[2] != '+':
		return errInvalidCommand
	default:
		// parse the rest of the command
		cmd, args, _ := strings.Cut(string(data[3:]), "=")
		return parseCommand(cmd, args)
	}

	return nil
}

func parseCommand(cmd, args string) error {
	switch cmd {
	case "VER":
		version()
	case "ID":
		return id(args)
	case "RESET":
		return reset()
	case "MSG":
		return msg(args)
	case "CMSG":
		return cmsg(args)
	case "MSGHEX":
		return msghex(args)
	case "CMSGHEX":
		return cmsghex(args)
	case "PMSG":
		return pmsg(args)
	case "PMSGHEX":
		return pmsghex(args)
	case "PORT":
		return port(args)
	case "ADR":
		return adr(args)
	case "DR":
		return dr(args)
	case "CH":
		return ch(args)
	case "POWER":
		return power(args)
	case "REPT":
		return rept(args)
	case "RETRY":
		return retry(args)
	case "RXWIN2":
		return rxwin2(args)
	case "RXWIN1":
		return rxwin1(args)
	case "KEY":
		return key(args)
	case "FDEFAULT":
		return fdefault(args)
	case "MODE":
		return mode(args)
	case "JOIN":
		return join(args)
	case "BEACON":
		return beacon(args)
	case "CLASS":
		return class(args)
	case "DELAY":
		return delay(args)
	case "LW":
		return lw(args)
	case "WDT":
		return wdt(args)
	case "LOWPOWER":
		return lowpower(args)
	case "VDD":
		return vdd(args)
	case "TEMP":
		return temp(args)
	case "RTC":
		return rtc(args)
	case "EEPROM":
		return eeprom(args)
	case "UART":
		return uartcmd(args)
	case "TEST":
		return test(args)
	case "LOG":
		return log(args)
	case "RECV":
		return recv(args)
	case "RECVHEX":
		return recvhex(args)
	case "SEND":
		return send(args)
	case "SENDHEX":
		return sendhex(args)
	default:
		return errInvalidCommand
	}

	return nil
}
