package zcl

// Cluster identifiers, ZCL specification chapter 3.
const (
	ClusterBasic    = 0x0000
	ClusterIdentify = 0x0003
	ClusterGroups   = 0x0004
	ClusterScenes   = 0x0005
	ClusterOnOff    = 0x0006
	ClusterOTA      = 0x0019
)

// Power sources of the Basic cluster, table 3-9.
const (
	PowerMains   = 0x01
	PowerBattery = 0x03
)

// Basic is the Basic cluster, section 3.2.
type Basic struct {
	ManufacturerName string
	ModelID          string
	DateCode         string
	SWBuildID        string
	AppVersion       uint8
	HWVersion        uint8
	PowerSource      uint8
}

// ID returns ClusterBasic.
func (c *Basic) ID() uint16 { return ClusterBasic }

// AppendAttribute appends the data type and value of attribute id.
func (c *Basic) AppendAttribute(b []byte, id uint16) ([]byte, Status) {
	switch id {
	case 0x0000:
		return append(b, TypeUint8, 8), Success
	case 0x0001:
		return append(b, TypeUint8, c.AppVersion), Success
	case 0x0002:
		return append(b, TypeUint8, 0), Success
	case 0x0003:
		return append(b, TypeUint8, c.HWVersion), Success
	case 0x0004:
		return appendString(b, c.ManufacturerName), Success
	case 0x0005:
		return appendString(b, c.ModelID), Success
	case 0x0006:
		return appendString(b, c.DateCode), Success
	case 0x0007:
		return append(b, TypeEnum8, c.PowerSource), Success
	case 0xfffd:
		return append(b, TypeUint16, 3, 0), Success
	case 0x4000:
		return appendString(b, c.SWBuildID), Success
	}
	return b, UnsupportedAttribute
}

// Command returns UnsupClusterCommand, since this cluster has no commands.
func (c *Basic) Command(cmd uint8, p []byte) Status {
	return UnsupClusterCommand
}

// Identify is the Identify cluster, section 3.5. The device application
// counts IdentifyTime down.
type Identify struct {
	IdentifyTime uint16
	// OnIdentify is called when a client starts or stops identify.
	OnIdentify func(seconds uint16)
}

// ID returns ClusterIdentify.
func (c *Identify) ID() uint16 { return ClusterIdentify }

// AppendAttribute appends the data type and value of attribute id.
func (c *Identify) AppendAttribute(b []byte, id uint16) ([]byte, Status) {
	switch id {
	case 0x0000:
		return appendU16(append(b, TypeUint16), c.IdentifyTime), Success
	case 0xfffd:
		return append(b, TypeUint16, 4, 0), Success
	}
	return b, UnsupportedAttribute
}

// Command handles the Identify and Identify Query commands.
func (c *Identify) Command(cmd uint8, p []byte) Status {
	switch cmd {
	case 0x00:
		if len(p) < 2 {
			return InvalidField
		}
		c.IdentifyTime = getU16(p)
		if c.OnIdentify != nil {
			c.OnIdentify(c.IdentifyTime)
		}
		return Success
	case 0x01:
		return Success
	}
	return UnsupClusterCommand
}

// OnOff is the On/Off cluster, section 3.8.
type OnOff struct {
	on      bool
	changed bool
	// OnChange is called when the state changes.
	OnChange func(on bool)
}

// ID returns ClusterOnOff.
func (c *OnOff) ID() uint16 { return ClusterOnOff }

// On reports the state.
func (c *OnOff) On() bool { return c.on }

// Set changes the state. The device reports the change.
func (c *OnOff) Set(on bool) {
	if on == c.on {
		return
	}
	c.on, c.changed = on, true
	if c.OnChange != nil {
		c.OnChange(on)
	}
}

// AppendAttribute appends the data type and value of attribute id.
func (c *OnOff) AppendAttribute(b []byte, id uint16) ([]byte, Status) {
	switch id {
	case 0x0000:
		v := byte(0)
		if c.on {
			v = 1
		}
		return append(b, TypeBool, v), Success
	case 0xfffd:
		return append(b, TypeUint16, 2, 0), Success
	}
	return b, UnsupportedAttribute
}

// Command handles the Off, On and Toggle commands.
func (c *OnOff) Command(cmd uint8, p []byte) Status {
	switch cmd {
	case 0x00:
		c.Set(false)
	case 0x01:
		c.Set(true)
	case 0x02:
		c.Set(!c.on)
	default:
		return UnsupClusterCommand
	}
	return Success
}

// TakeChanged returns the OnOff attribute if the state changed since the last
// call, and clears the change.
func (c *OnOff) TakeChanged() (uint16, bool) {
	if !c.changed {
		return 0, false
	}
	c.changed = false
	return 0x0000, true
}
