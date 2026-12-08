// Package zcl implements the Zigbee Cluster Library frame format and a few
// clusters, from the ZCL specification 07-5123 revision 8.
package zcl

import "errors"

var ErrInvalid = errors.New("zigbee: invalid ZCL frame")

// Global command identifiers, table 2-3.
const (
	CmdReadAttributes        = 0x00
	CmdReadAttributesRsp     = 0x01
	CmdWriteAttributes       = 0x02
	CmdWriteAttributesRsp    = 0x04
	CmdConfigureReporting    = 0x06
	CmdConfigureReportingRsp = 0x07
	CmdReportAttributes      = 0x0a
	CmdDefaultRsp            = 0x0b
)

// Status values, table 2-12.
type Status uint8

const (
	Success              Status = 0x00
	Failure              Status = 0x01
	UnsupClusterCommand  Status = 0x81
	UnsupGeneralCommand  Status = 0x82
	InvalidField         Status = 0x85
	UnsupportedAttribute Status = 0x86
	InvalidValue         Status = 0x87
	ReadOnly             Status = 0x88
	InvalidDataType      Status = 0x8d
)

// Data types, table 2-10.
const (
	TypeBool       = 0x10
	TypeUint8      = 0x20
	TypeUint16     = 0x21
	TypeEnum8      = 0x30
	TypeCharString = 0x42
)

// Header is the ZCL frame header, section 2.4.1.
type Header struct {
	ClusterSpecific        bool
	ServerToClient         bool
	DisableDefaultResponse bool
	ManufacturerSpecific   bool
	Manufacturer           uint16
	Seq                    uint8
	Command                uint8
}

// Decode reads the header and returns its length.
func (h *Header) Decode(b []byte) (int, error) {
	if len(b) < 3 {
		return 0, ErrInvalid
	}
	fc := b[0]
	*h = Header{
		ClusterSpecific:        fc&3 == 1,
		ManufacturerSpecific:   fc&(1<<2) != 0,
		ServerToClient:         fc&(1<<3) != 0,
		DisableDefaultResponse: fc&(1<<4) != 0,
	}
	i := 1
	if h.ManufacturerSpecific {
		if len(b) < 5 {
			return 0, ErrInvalid
		}
		h.Manufacturer = getU16(b[1:])
		i += 2
	}
	h.Seq, h.Command = b[i], b[i+1]
	return i + 2, nil
}

// Append appends the header.
func (h *Header) Append(b []byte) []byte {
	var fc byte
	if h.ClusterSpecific {
		fc |= 1
	}
	if h.ManufacturerSpecific {
		fc |= 1 << 2
	}
	if h.ServerToClient {
		fc |= 1 << 3
	}
	if h.DisableDefaultResponse {
		fc |= 1 << 4
	}
	b = append(b, fc)
	if h.ManufacturerSpecific {
		b = appendU16(b, h.Manufacturer)
	}
	return append(b, h.Seq, h.Command)
}

// Cluster is the server side of a cluster on an endpoint.
type Cluster interface {
	// ID returns the cluster identifier.
	ID() uint16
	// AppendAttribute appends the data type and value of attribute id.
	AppendAttribute(b []byte, id uint16) ([]byte, Status)
	// Command handles a cluster specific command from a client.
	Command(cmd uint8, payload []byte) Status
}

// Reporter is a Cluster with an attribute to report after it changes.
type Reporter interface {
	// TakeChanged returns a changed attribute and clears its change.
	TakeChanged() (attr uint16, ok bool)
}

// AppendReadAttributesRsp appends the records of a read attributes response
// for the attribute identifiers in req, section 2.5.2.
func AppendReadAttributesRsp(b []byte, c Cluster, req []byte) []byte {
	for ; len(req) >= 2; req = req[2:] {
		id := getU16(req)
		b = appendU16(b, id)
		start := len(b)
		b = append(b, byte(Success))
		var st Status
		if b, st = c.AppendAttribute(b, id); st != Success {
			b = append(b[:start], byte(st))
		}
	}
	return b
}

// AppendReport appends one attribute record of a report attributes command,
// section 2.5.11.
func AppendReport(b []byte, c Cluster, id uint16) ([]byte, Status) {
	start := len(b)
	b = appendU16(b, id)
	b, st := c.AppendAttribute(b, id)
	if st != Success {
		return b[:start], st
	}
	return b, Success
}

// AppendWriteAttributesRsp appends a write attributes response for a cluster
// with read only attributes, section 2.5.5.
func AppendWriteAttributesRsp(b []byte, c Cluster, req []byte) []byte {
	var scratch [64]byte
	for len(req) >= 3 {
		id, typ := getU16(req), req[2]
		n := ValueLen(typ, req[3:])
		if n < 0 || len(req) < 3+n {
			return append(b, byte(InvalidValue))
		}
		req = req[3+n:]
		st := ReadOnly
		if _, s := c.AppendAttribute(scratch[:0], id); s != Success {
			st = UnsupportedAttribute
		}
		b = append(b, byte(st))
		b = appendU16(b, id)
	}
	return b
}

// ReportingConfig is one record of a configure reporting command, section 2.5.7.
type ReportingConfig struct {
	Attr        uint16
	Type        uint8
	MinInterval uint16
	MaxInterval uint16
}

// DecodeConfigureReporting puts the records that set up reports sent by this
// device into out and returns how many. Records past len(out) are skipped.
func DecodeConfigureReporting(p []byte, out []ReportingConfig) (int, error) {
	n := 0
	for len(p) > 0 {
		if p[0] == 1 {
			// A timeout record for reports this device would receive.
			if len(p) < 5 {
				return n, ErrInvalid
			}
			p = p[5:]
			continue
		}
		if len(p) < 8 {
			return n, ErrInvalid
		}
		rc := ReportingConfig{Attr: getU16(p[1:]), Type: p[3], MinInterval: getU16(p[4:]), MaxInterval: getU16(p[6:])}
		p = p[8:]
		if l := analogLen(rc.Type); l > 0 {
			if len(p) < l {
				return n, ErrInvalid
			}
			p = p[l:]
		}
		if n < len(out) {
			out[n] = rc
			n++
		}
	}
	return n, nil
}

// AppendDefaultRsp appends a default response payload, section 2.5.12.
func AppendDefaultRsp(b []byte, cmd uint8, st Status) []byte {
	return append(b, cmd, byte(st))
}

// ValueLen returns the length of a value of type typ that starts v, or -1.
func ValueLen(typ uint8, v []byte) int {
	switch {
	case typ == TypeCharString || typ == 0x41:
		if len(v) < 1 {
			return -1
		}
		if v[0] == 0xff {
			return 1
		}
		return 1 + int(v[0])
	case typ >= 0x08 && typ <= 0x0f:
		return int(typ - 0x07)
	case typ == TypeBool:
		return 1
	case typ >= 0x18 && typ <= 0x1f:
		return int(typ - 0x17)
	case typ == TypeEnum8:
		return 1
	case typ == 0x31:
		return 2
	}
	return analogLen(typ)
}

// analogLen returns the size of the analog data types, which carry a
// reportable change in configure reporting, table 2-10.
func analogLen(typ uint8) int {
	switch {
	case typ >= 0x20 && typ <= 0x27:
		return int(typ - 0x1f)
	case typ >= 0x28 && typ <= 0x2f:
		return int(typ - 0x27)
	case typ == 0x38:
		return 2
	case typ == 0x39, typ >= 0xe0 && typ <= 0xe2:
		return 4
	case typ == 0x3a:
		return 8
	}
	return 0
}

func appendU16(b []byte, v uint16) []byte {
	return append(b, byte(v), byte(v>>8))
}

func appendString(b []byte, s string) []byte {
	if len(s) > 254 {
		s = s[:254]
	}
	b = append(b, TypeCharString, byte(len(s)))
	return append(b, s...)
}

func getU16(b []byte) uint16 {
	return uint16(b[0]) | uint16(b[1])<<8
}
