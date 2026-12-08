// Package zdo implements Zigbee device object messages, from the Zigbee
// specification 05-3474-23 section 2.4.
package zdo

import "errors"

var ErrInvalid = errors.New("zigbee: invalid ZDO message")

// Cluster identifiers, section 2.4.3 and 2.4.4. A response is the request
// cluster with the Response bit set.
const (
	NWKAddrReq     = 0x0000
	IEEEAddrReq    = 0x0001
	NodeDescReq    = 0x0002
	PowerDescReq   = 0x0003
	SimpleDescReq  = 0x0004
	ActiveEPReq    = 0x0005
	MatchDescReq   = 0x0006
	DeviceAnnounce = 0x0013
	BindReq        = 0x0021
	UnbindReq      = 0x0022
	MgmtLqiReq     = 0x0031
	MgmtLeaveReq   = 0x0034
	Response       = 0x8000
)

// Status values, table 2-139.
const (
	Success        = 0x00
	InvRequestType = 0x80
	DeviceNotFound = 0x81
	InvalidEP      = 0x82
	NotActive      = 0x83
	NotSupported   = 0x84
	NoMatch        = 0x86
	TableFull      = 0x8c
)

// Logical device types of the node descriptor, table 2-35.
const (
	Coordinator = 0
	Router      = 1
	EndDevice   = 2
)

// NodeDescriptor is the node descriptor, section 2.3.2.3.
type NodeDescriptor struct {
	LogicalType  uint8
	Capability   uint8
	Manufacturer uint16
	MaxBuffer    uint8
	MaxTransfer  uint16
}

// Append appends the 13 byte descriptor for the 2.4 GHz band and stack
// compliance revision 22, table 2-37.
func (d *NodeDescriptor) Append(b []byte) []byte {
	b = append(b, d.LogicalType&7, 0x40, d.Capability)
	b = appendU16(b, d.Manufacturer)
	b = append(b, d.MaxBuffer)
	b = appendU16(b, d.MaxTransfer)
	b = appendU16(b, 22<<9)
	b = appendU16(b, d.MaxTransfer)
	return append(b, 0)
}

// SimpleDescriptor is the simple descriptor of an endpoint, section 2.3.2.5.
type SimpleDescriptor struct {
	Endpoint      uint8
	Profile       uint16
	DeviceID      uint16
	DeviceVersion uint8
	InClusters    []uint16
	OutClusters   []uint16
}

// Append appends the descriptor.
func (d *SimpleDescriptor) Append(b []byte) []byte {
	b = append(b, d.Endpoint)
	b = appendU16(b, d.Profile)
	b = appendU16(b, d.DeviceID)
	b = append(b, d.DeviceVersion&0xf, byte(len(d.InClusters)))
	for _, c := range d.InClusters {
		b = appendU16(b, c)
	}
	b = append(b, byte(len(d.OutClusters)))
	for _, c := range d.OutClusters {
		b = appendU16(b, c)
	}
	return b
}

// Len returns the encoded length.
func (d *SimpleDescriptor) Len() int {
	return 8 + 2*len(d.InClusters) + 2*len(d.OutClusters)
}

// Matches reports whether the descriptor has one of clusters on profile, for
// match descriptor requests, section 2.4.3.1.7.
func (d *SimpleDescriptor) Matches(profile uint16, in, out []byte) bool {
	if profile != d.Profile {
		return false
	}
	for ; len(in) >= 2; in = in[2:] {
		if contains(d.InClusters, getU16(in)) {
			return true
		}
	}
	for ; len(out) >= 2; out = out[2:] {
		if contains(d.OutClusters, getU16(out)) {
			return true
		}
	}
	return false
}

func contains(s []uint16, v uint16) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// AppendDeviceAnnounce appends a device announce, section 2.4.3.1.11.
func AppendDeviceAnnounce(b []byte, seq uint8, nwk uint16, ieee uint64, capability uint8) []byte {
	b = append(b, seq)
	b = appendU16(b, nwk)
	b = appendU64(b, ieee)
	return append(b, capability)
}

// AppendStatus appends a response with only a sequence number and status,
// such as the bind or leave response.
func AppendStatus(b []byte, seq, status uint8) []byte {
	return append(b, seq, status)
}

// AppendNodeDescRsp appends a node descriptor response, section 2.4.4.2.3.
func AppendNodeDescRsp(b []byte, seq uint8, nwk uint16, d *NodeDescriptor) []byte {
	b = append(b, seq, Success)
	b = appendU16(b, nwk)
	return d.Append(b)
}

// AppendPowerDescRsp appends a power descriptor response for a device that
// is always on mains power, section 2.4.4.2.4 and 2.3.2.4.
func AppendPowerDescRsp(b []byte, seq uint8, nwk uint16) []byte {
	b = append(b, seq, Success)
	b = appendU16(b, nwk)
	return append(b, 0x10, 0xc1)
}

// AppendSimpleDescRsp appends a simple descriptor response, section 2.4.4.2.5.
// A nil d means the endpoint was not found.
func AppendSimpleDescRsp(b []byte, seq uint8, nwk uint16, d *SimpleDescriptor) []byte {
	if d == nil {
		b = append(b, seq, NotActive)
		b = appendU16(b, nwk)
		return append(b, 0)
	}
	b = append(b, seq, Success)
	b = appendU16(b, nwk)
	b = append(b, byte(d.Len()))
	return d.Append(b)
}

// AppendEndpointsRsp appends an active endpoints or match descriptor
// response, section 2.4.4.2.6 and 2.4.4.2.7.
func AppendEndpointsRsp(b []byte, seq uint8, nwk uint16, endpoints []uint8) []byte {
	b = append(b, seq, Success)
	b = appendU16(b, nwk)
	b = append(b, byte(len(endpoints)))
	return append(b, endpoints...)
}

// AppendIEEEAddrRsp appends a single device IEEE or NWK address response,
// section 2.4.4.2.1 and 2.4.4.2.2.
func AppendIEEEAddrRsp(b []byte, seq uint8, ieee uint64, nwk uint16) []byte {
	b = append(b, seq, Success)
	b = appendU64(b, ieee)
	return appendU16(b, nwk)
}

// Address modes of a bind request, table 2-74.
const (
	AddrGroup = 0x01
	AddrExt   = 0x03
)

// BindRequest is a bind or unbind request, section 2.4.3.2.2.
type BindRequest struct {
	SrcIEEE     uint64
	SrcEndpoint uint8
	Cluster     uint16
	DstMode     uint8
	DstGroup    uint16
	DstIEEE     uint64
	DstEndpoint uint8
}

// Decode reads the request after the sequence number.
func (r *BindRequest) Decode(p []byte) error {
	if len(p) < 14 {
		return ErrInvalid
	}
	*r = BindRequest{SrcIEEE: getU64(p), SrcEndpoint: p[8], Cluster: getU16(p[9:]), DstMode: p[11]}
	switch r.DstMode {
	case AddrGroup:
		r.DstGroup = getU16(p[12:])
	case AddrExt:
		if len(p) < 21 {
			return ErrInvalid
		}
		r.DstIEEE = getU64(p[12:])
		r.DstEndpoint = p[20]
	default:
		return ErrInvalid
	}
	return nil
}

func appendU16(b []byte, v uint16) []byte {
	return append(b, byte(v), byte(v>>8))
}

func appendU64(b []byte, v uint64) []byte {
	for i := 0; i < 8; i++ {
		b = append(b, byte(v>>(8*i)))
	}
	return b
}

func getU16(b []byte) uint16 {
	return uint16(b[0]) | uint16(b[1])<<8
}

func getU64(b []byte) uint64 {
	var v uint64
	for i := 7; i >= 0; i-- {
		v = v<<8 | uint64(b[i])
	}
	return v
}
