//go:build esp32c6 || esp32c5

package main

import (
	"time"

	"tinygo.org/x/espradio"
	"tinygo.org/x/wireless/ieee802154"
)

// espRadio adapts the espradio IEEE 802.15.4 driver to ieee802154.Radio.
type espRadio struct {
	r *espradio.IEEE802154
}

func newRadio() (ieee802154.Radio, uint64, error) {
	r, err := espradio.EnableIEEE802154(espradio.IEEE802154Config{})
	if err != nil {
		return nil, 0, err
	}
	return espRadio{r}, espradio.IEEE802154ExtAddr(), nil
}

func (e espRadio) Transmit(frame []byte, cca bool) error {
	return mapErr(e.r.Transmit(frame, cca))
}

func (e espRadio) AckFramePending() bool { return e.r.AckFramePending() }

func (e espRadio) Receive(buf []byte, timeout time.Duration) (ieee802154.RxInfo, error) {
	info, err := e.r.Receive(buf, timeout)
	return ieee802154.RxInfo{Length: info.Length, RSSI: info.RSSI, LQI: info.LQI}, mapErr(err)
}

func (e espRadio) SetChannel(ch uint8) error { return e.r.SetChannel(ch) }
func (e espRadio) SetPANID(id uint16)        { e.r.SetPANID(id) }
func (e espRadio) SetShortAddr(a uint16)     { e.r.SetShortAddr(a) }
func (e espRadio) SetExtAddr(a uint64)       { e.r.SetExtAddr(a) }

func mapErr(err error) error {
	switch err {
	case espradio.ErrIEEE802154NoAck:
		return ieee802154.ErrNoAck
	case espradio.ErrIEEE802154ChannelBusy:
		return ieee802154.ErrChannelBusy
	case espradio.ErrIEEE802154Timeout:
		return ieee802154.ErrTimeout
	}
	return err
}
