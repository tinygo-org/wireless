// Package zigbee implements a Zigbee 3.0 end device that is always on, from the
// Zigbee specification 05-3474-23 and the Base Device Behavior spec 13-0402.
package zigbee

import (
	"errors"
	"time"

	"tinygo.org/x/wireless/ieee802154"
	"tinygo.org/x/wireless/zigbee/aps"
	"tinygo.org/x/wireless/zigbee/nwk"
	"tinygo.org/x/wireless/zigbee/security"
	"tinygo.org/x/wireless/zigbee/zcl"
	"tinygo.org/x/wireless/zigbee/zdo"
)

var (
	ErrNoNetwork    = errors.New("zigbee: no network to join")
	ErrNoNetworkKey = errors.New("zigbee: no network key from the trust center")
	ErrNotJoined    = errors.New("zigbee: not joined")
	ErrLeft         = errors.New("zigbee: left the network")
	ErrNoEndpoint   = errors.New("zigbee: no such endpoint or cluster")
)

// capability is a mains powered end device that is always on and asks for a
// short address, IEEE 802.15.4-2020 section 7.5.2.
const capability = ieee802154.CapAllocateAddress | ieee802154.CapRxOnWhenIdle | ieee802154.CapMainsPower

const (
	keepAlive = time.Minute
	// endDeviceTimeout asks the parent to keep this device for 256 minutes, table 3-54.
	endDeviceTimeout = 8
	stackProfilePRO  = 2
)

// Endpoint is an application endpoint with its server clusters.
type Endpoint struct {
	ID            uint8
	Profile       uint16
	DeviceID      uint16
	DeviceVersion uint8
	Clusters      []zcl.Cluster
	OutClusters   []uint16
}

func (e *Endpoint) cluster(id uint16) zcl.Cluster {
	for _, c := range e.Clusters {
		if c.ID() == id {
			return c
		}
	}
	return nil
}

// Config sets up a Device.
type Config struct {
	// Channels is the channel mask to scan. Zero means all channels.
	Channels uint32
	// TCLinkKey is the trust center link key. Nil means ZigBeeAlliance09, with the
	// distributed security global link key also accepted for the network key.
	TCLinkKey *[security.KeySize]byte
	Endpoints []Endpoint
	// Manufacturer is the manufacturer code in the node descriptor.
	Manufacturer uint16
	// FrameCounter is the first outgoing NWK frame counter.
	FrameCounter uint32
	// JoinTimeout is how long to wait for the network key. Zero means 10 s.
	JoinTimeout time.Duration
	// NewBlock returns an AES-128 block for one key. Nil means
	// security.SoftBlock. Set it to use a hardware AES.
	NewBlock func() security.Block
}

type reportDst struct {
	endpoint uint8
	cluster  uint16
	dst      uint16
	dstEP    uint8
}

// reportCfg is a periodic report set up by configure reporting, ZCL
// specification 07-5123 section 2.5.7.1.6.
type reportCfg struct {
	endpoint uint8
	cluster  uint16
	attr     uint16
	max      time.Duration
	next     time.Time
}

type counterEntry struct {
	src     uint64
	counter uint32
}

type dupEntry struct {
	src     uint16
	counter uint8
	used    bool
}

// Device is a Zigbee end device. It is not safe for use by more than one goroutine.
type Device struct {
	mac       *ieee802154.MAC
	cfg       Config
	ext       uint64
	nwkAddr   uint16
	parent    uint16
	extPANID  uint64
	tcAddr    uint64
	joined    bool
	left      bool
	haveKey   bool
	netKeySeq uint8
	netCipher security.Block
	ktkCipher security.Block
	ktkDist   security.Block
	tcCipher  security.Block

	nwkCounter uint32
	nwkSeq     uint8
	apsCounter uint8
	zclSeq     uint8
	lastPoll   time.Time

	counters [8]counterEntry
	nextCtr  int
	dups     [8]dupEntry
	nextDup  int
	reports  [8]reportDst
	nReports int
	cfgs     [8]reportCfg
	nCfgs    int

	frame ieee802154.Frame
	pans  [16]ieee802154.PANDescriptor
	ids   [16]uint16
	nwk   [ieee802154.MaxFrame]byte
	aps   [ieee802154.MaxFrame]byte
	rsp   [ieee802154.MaxFrame]byte
}

// New returns a Device with extended address ext on radio r.
func New(r ieee802154.Radio, ext uint64, cfg Config) *Device {
	if cfg.Channels == 0 {
		cfg.Channels = ieee802154.AllChannels
	}
	if cfg.JoinTimeout == 0 {
		cfg.JoinTimeout = 10 * time.Second
	}
	key := &security.DefaultTCLinkKey
	if cfg.TCLinkKey != nil {
		key = cfg.TCLinkKey
	}
	newBlock := cfg.NewBlock
	if newBlock == nil {
		newBlock = newSoftBlock
	}
	d := &Device{
		mac:        ieee802154.New(r, ext, ieee802154.DefaultConfig()),
		cfg:        cfg,
		ext:        ext,
		nwkCounter: cfg.FrameCounter,
		netCipher:  newBlock(),
		ktkCipher:  newBlock(),
		tcCipher:   newBlock(),
	}
	ktk := security.KeyTransportKey(d.ktkCipher, key)
	d.ktkCipher.SetKey(&ktk)
	d.tcCipher.SetKey(key)
	if cfg.TCLinkKey == nil {
		d.ktkDist = newBlock()
		ktk = security.KeyTransportKey(d.ktkDist, &security.DistributedLinkKey)
		d.ktkDist.SetKey(&ktk)
	}
	return d
}

func newSoftBlock() security.Block { return &security.SoftBlock{} }

// Joined reports whether the device is in a network.
func (d *Device) Joined() bool { return d.joined }

// NWKAddr returns the 16 bit network address from the last join.
func (d *Device) NWKAddr() uint16 { return d.nwkAddr }

// PANID returns the PAN ID of the network.
func (d *Device) PANID() uint16 { return d.mac.PANID() }

// ExtPANID returns the 64 bit extended PAN ID of the network.
func (d *Device) ExtPANID() uint64 { return d.extPANID }

// Channel returns the channel of the network.
func (d *Device) Channel() uint8 { return d.mac.Channel() }

// ExtAddr returns the 64 bit extended address.
func (d *Device) ExtAddr() uint64 { return d.ext }

// FrameCounter returns the next outgoing NWK frame counter. Save it and pass
// it as Config.FrameCounter after a restart.
func (d *Device) FrameCounter() uint32 { return d.nwkCounter }

// Join finds a network that permits joining, associates with it, waits for
// the network key and announces the device, BDB spec section 8.3.
func (d *Device) Join() error {
	d.reset()
	n, err := d.mac.ActiveScan(d.cfg.Channels, 3, d.pans[:])
	if err != nil {
		return err
	}
	tried := 0
	for tried < 3 {
		best := -1
		for i := range d.pans[:n] {
			if joinable(&d.pans[i]) && (best < 0 || d.pans[i].LQI > d.pans[best].LQI) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		p := d.pans[best]
		d.pans[best].PayloadLen = 0
		tried++
		if err = d.joinPAN(&p); err == nil {
			return nil
		}
	}
	if tried == 0 {
		return ErrNoNetwork
	}
	return err
}

// joinable checks the Zigbee beacon payload, Zigbee specification section 3.6.7.
func joinable(p *ieee802154.PANDescriptor) bool {
	b := p.BeaconPayload()
	return len(b) >= 11 && b[0] == 0 && b[1]&0xf == stackProfilePRO && b[1]>>4 == nwk.ProtocolVersion &&
		b[2]&0x80 != 0 && p.Superframe.AssociationPermit && p.Coord.Mode == ieee802154.AddrShort
}

func (d *Device) joinPAN(p *ieee802154.PANDescriptor) error {
	short, status, err := d.mac.Associate(p.Channel, p.Coord, capability)
	if err != nil {
		return err
	}
	if status != ieee802154.AssocSuccess {
		return errors.New("zigbee: association denied")
	}
	b := p.BeaconPayload()
	d.nwkAddr, d.parent = short, p.Coord.Short
	d.extPANID = getU64(b[3:])

	deadline := time.Now().Add(d.cfg.JoinTimeout)
	for !d.haveKey && time.Now().Before(deadline) {
		err := d.mac.Receive(&d.frame, 300*time.Millisecond)
		if err == nil {
			d.handleMAC(&d.frame)
			continue
		}
		// The parent may hold the key for a poll.
		if got, _ := d.mac.Poll(d.parentAddr(), &d.frame); got {
			d.handleMAC(&d.frame)
		}
	}
	if !d.haveKey {
		d.reset()
		return ErrNoNetworkKey
	}
	d.joined = true
	d.lastPoll = time.Now()
	if err := d.announce(); err != nil {
		return err
	}
	return d.sendEndDeviceTimeout()
}

func (d *Device) reset() {
	d.joined, d.left, d.haveKey = false, false, false
	d.nReports, d.nCfgs = 0, 0
	d.counters = [8]counterEntry{}
	d.dups = [8]dupEntry{}
	d.mac.SetShortAddr(ieee802154.BroadcastShort)
}

func (d *Device) parentAddr() ieee802154.Address {
	return ieee802154.ShortAddress(d.mac.PANID(), d.parent)
}

// Process handles received frames for up to timeout, sends reports for
// changed attributes and keeps the parent link alive. Call it in a loop.
func (d *Device) Process(timeout time.Duration) error {
	if !d.joined {
		return ErrNotJoined
	}
	if timeout <= 0 {
		timeout = time.Second
	}
	err := d.mac.Receive(&d.frame, timeout)
	if err == nil {
		d.handleMAC(&d.frame)
	} else if err != ieee802154.ErrTimeout {
		return err
	}
	d.reportChanges()
	d.reportPeriodic()
	if time.Since(d.lastPoll) >= keepAlive {
		d.lastPoll = time.Now()
		if got, _ := d.mac.Poll(d.parentAddr(), &d.frame); got {
			d.handleMAC(&d.frame)
		}
	}
	if d.left {
		d.reset()
		return ErrLeft
	}
	return nil
}

// Report sends the attribute attr of cluster on endpoint ep now.
func (d *Device) Report(ep uint8, cluster, attr uint16) error {
	e := d.endpoint(ep)
	if e == nil || e.cluster(cluster) == nil {
		return ErrNoEndpoint
	}
	return d.report(e, e.cluster(cluster), attr)
}

func (d *Device) endpoint(id uint8) *Endpoint {
	for i := range d.cfg.Endpoints {
		if d.cfg.Endpoints[i].ID == id {
			return &d.cfg.Endpoints[i]
		}
	}
	return nil
}

func (d *Device) handleMAC(f *ieee802154.Frame) {
	if f.Type == ieee802154.FrameData {
		d.handleNWK(f.Payload)
	}
}

func (d *Device) handleNWK(p []byte) {
	var h nwk.Header
	n, err := h.Decode(p)
	if err != nil || h.Version != nwk.ProtocolVersion {
		return
	}
	if h.Dst != d.nwkAddr && h.Dst != nwk.BroadcastAll && h.Dst != nwk.BroadcastRxOnWhenIdle {
		return
	}
	payload := p[n:]
	if h.Security {
		if !d.haveKey {
			return
		}
		var aux security.AuxHeader
		an, err := aux.Decode(p[n:])
		if err != nil || aux.KeyID != security.KeyNetwork || !aux.ExtNonce || aux.KeySeq != d.netKeySeq {
			return
		}
		if !d.counterFresh(aux.Source, aux.FrameCounter) {
			return
		}
		out, err := security.Open(d.netCipher, p, n, n+an, aux.Source)
		if err != nil {
			return
		}
		d.counterAccept(aux.Source, aux.FrameCounter)
		payload = out[n+an:]
	} else if d.haveKey {
		return
	}
	switch h.Type {
	case nwk.FrameCommand:
		d.handleNWKCommand(&h, payload)
	case nwk.FrameData:
		d.handleAPS(&h, payload)
	}
}

func (d *Device) handleNWKCommand(h *nwk.Header, p []byte) {
	if len(p) < 1 {
		return
	}
	switch p[0] {
	case nwk.CmdLeave:
		// The request bit asks this device to leave, section 3.4.4.3.1.
		if len(p) >= 2 && p[1]&(1<<6) != 0 && (h.Src == d.parent || h.Src == nwk.Coordinator) {
			d.left = true
		}
	}
}

func (d *Device) handleAPS(nh *nwk.Header, p []byte) {
	var h aps.Header
	n, err := h.Decode(p)
	if err != nil {
		return
	}
	payload := p[n:]
	var src uint64
	if h.Security {
		var aux security.AuxHeader
		an, err := aux.Decode(p[n:])
		if err != nil {
			return
		}
		src = nh.SrcExt
		if aux.ExtNonce {
			src = aux.Source
		} else if src == 0 && nh.Src == nwk.Coordinator {
			src = d.tcAddr
		}
		var blk security.Block
		switch aux.KeyID {
		case security.KeyKeyTransport:
			blk = d.ktkCipher
		case security.KeyData:
			blk = d.tcCipher
		default:
			return
		}
		out, err := security.Open(blk, p, n, n+an, src)
		if err != nil && aux.KeyID == security.KeyKeyTransport && d.ktkDist != nil {
			out, err = security.Open(d.ktkDist, p, n, n+an, src)
		}
		if err != nil {
			return
		}
		payload = out[n+an:]
	} else if !d.haveKey {
		return
	}

	switch h.Type {
	case aps.FrameCommand:
		d.handleAPSCommand(payload, src)
	case aps.FrameData:
		if h.Delivery == aps.Group {
			return
		}
		if h.Delivery == aps.Unicast && h.AckRequest {
			d.sendAPSAck(nh.Src, &h)
		}
		if d.duplicate(nh.Src, h.Counter) {
			return
		}
		if h.Profile == aps.ProfileZDO && h.DstEndpoint == 0 {
			d.handleZDO(nh, &h, payload)
			return
		}
		for i := range d.cfg.Endpoints {
			e := &d.cfg.Endpoints[i]
			if e.ID == h.DstEndpoint || (h.DstEndpoint == 0xff && e.Profile == h.Profile) {
				d.handleZCL(nh.Src, e, &h, payload)
			}
		}
	}
}

// handleAPSCommand handles a command that src secured, or zero if unsecured.
func (d *Device) handleAPSCommand(p []byte, src uint64) {
	if len(p) < 1 || p[0] != aps.CmdTransportKey {
		return
	}
	var tk aps.TransportKey
	if tk.Decode(p[1:]) != nil || (tk.Dst != d.ext && tk.Dst != 0) {
		return
	}
	switch tk.KeyType {
	case aps.KeyStandardNwk:
		d.netCipher.SetKey(&tk.Key)
		d.netKeySeq = tk.KeySeq
		d.tcAddr = tk.Src
		if tk.Src == 0 || tk.Src == ^uint64(0) {
			// Some trust centers send all ones here, as in distributed security,
			// Zigbee specification 05-3474-23 section 4.4.10.1.
			d.tcAddr = src
		}
		d.haveKey = true
	case aps.KeyTCLink:
		d.tcCipher.SetKey(&tk.Key)
	}
}

func (d *Device) handleZDO(nh *nwk.Header, h *aps.Header, p []byte) {
	if len(p) < 1 || h.Cluster&zdo.Response != 0 {
		return
	}
	seq, req := p[0], p[1:]
	broadcast := nh.Dst >= nwk.BroadcastRouters
	mine := len(req) >= 2 && getU16(req) == d.nwkAddr
	rsp := d.rsp[:0]
	switch h.Cluster {
	case zdo.NodeDescReq:
		if !mine {
			return
		}
		nd := zdo.NodeDescriptor{LogicalType: zdo.EndDevice, Capability: uint8(capability),
			Manufacturer: d.cfg.Manufacturer, MaxBuffer: 82, MaxTransfer: 82}
		rsp = zdo.AppendNodeDescRsp(rsp, seq, d.nwkAddr, &nd)
	case zdo.PowerDescReq:
		if !mine {
			return
		}
		rsp = zdo.AppendPowerDescRsp(rsp, seq, d.nwkAddr)
	case zdo.ActiveEPReq:
		if !mine {
			return
		}
		var eps [8]uint8
		n := 0
		for i := range d.cfg.Endpoints {
			if n < len(eps) {
				eps[n] = d.cfg.Endpoints[i].ID
				n++
			}
		}
		rsp = zdo.AppendEndpointsRsp(rsp, seq, d.nwkAddr, eps[:n])
	case zdo.SimpleDescReq:
		if !mine || len(req) < 3 {
			return
		}
		var sd *zdo.SimpleDescriptor
		var tmp zdo.SimpleDescriptor
		if e := d.endpoint(req[2]); e != nil {
			tmp = d.simpleDesc(e, d.ids[:0])
			sd = &tmp
		}
		rsp = zdo.AppendSimpleDescRsp(rsp, seq, d.nwkAddr, sd)
	case zdo.IEEEAddrReq:
		if !mine {
			return
		}
		rsp = zdo.AppendIEEEAddrRsp(rsp, seq, d.ext, d.nwkAddr)
	case zdo.NWKAddrReq:
		if len(req) < 8 || getU64(req) != d.ext {
			return
		}
		rsp = zdo.AppendIEEEAddrRsp(rsp, seq, d.ext, d.nwkAddr)
	case zdo.MatchDescReq:
		rsp, _ = d.matchDesc(rsp, seq, req)
		if rsp == nil {
			return
		}
	case zdo.BindReq, zdo.UnbindReq:
		var br zdo.BindRequest
		st := uint8(zdo.Success)
		if br.Decode(req) != nil || br.SrcIEEE != d.ext {
			st = zdo.NotSupported
		} else if h.Cluster == zdo.BindReq {
			if br.DstMode == zdo.AddrExt && br.DstIEEE == d.tcAddr {
				d.addReport(br.SrcEndpoint, br.Cluster, nwk.Coordinator, br.DstEndpoint)
			}
		} else {
			d.removeReports(br.SrcEndpoint, br.Cluster)
		}
		rsp = zdo.AppendStatus(rsp, seq, st)
	case zdo.MgmtLeaveReq:
		if broadcast {
			return
		}
		rsp = zdo.AppendStatus(rsp, seq, zdo.Success)
		d.left = true
	default:
		if broadcast || h.Cluster == zdo.DeviceAnnounce {
			return
		}
		rsp = zdo.AppendStatus(rsp, seq, zdo.NotSupported)
	}
	d.sendAPS(nh.Src, aps.Unicast, 0, 0, h.Cluster|zdo.Response, aps.ProfileZDO, rsp, false)
}

// simpleDesc builds the simple descriptor of e with in as the cluster list storage.
func (d *Device) simpleDesc(e *Endpoint, in []uint16) zdo.SimpleDescriptor {
	for _, c := range e.Clusters {
		in = append(in, c.ID())
	}
	return zdo.SimpleDescriptor{Endpoint: e.ID, Profile: e.Profile, DeviceID: e.DeviceID,
		DeviceVersion: e.DeviceVersion, InClusters: in, OutClusters: e.OutClusters}
}

func (d *Device) matchDesc(rsp []byte, seq uint8, req []byte) ([]byte, bool) {
	if len(req) < 5 {
		return nil, false
	}
	profile := getU16(req[2:])
	nIn := int(req[4])
	if len(req) < 6+2*nIn {
		return nil, false
	}
	in := req[5 : 5+2*nIn]
	nOut := int(req[5+2*nIn])
	if len(req) < 6+2*nIn+2*nOut {
		return nil, false
	}
	out := req[6+2*nIn : 6+2*nIn+2*nOut]
	var eps [8]uint8
	n := 0
	for i := range d.cfg.Endpoints {
		sd := d.simpleDesc(&d.cfg.Endpoints[i], d.ids[:0])
		if n < len(eps) && sd.Matches(profile, in, out) {
			eps[n] = sd.Endpoint
			n++
		}
	}
	if n == 0 {
		return nil, false
	}
	return zdo.AppendEndpointsRsp(rsp, seq, d.nwkAddr, eps[:n]), true
}

func (d *Device) handleZCL(src uint16, e *Endpoint, h *aps.Header, p []byte) {
	var zh zcl.Header
	n, err := zh.Decode(p)
	if err != nil || zh.ServerToClient {
		return
	}
	body := p[n:]
	rh := zcl.Header{ServerToClient: true, DisableDefaultResponse: true, Seq: zh.Seq}
	rsp := d.rsp[:0]
	c := e.cluster(h.Cluster)
	switch {
	case c == nil || zh.ManufacturerSpecific:
		st := zcl.UnsupClusterCommand
		if !zh.ClusterSpecific {
			st = zcl.UnsupGeneralCommand
		}
		rh.Command = zcl.CmdDefaultRsp
		rsp = zcl.AppendDefaultRsp(rh.Append(rsp), zh.Command, st)
	case zh.ClusterSpecific:
		st := c.Command(zh.Command, body)
		if zh.DisableDefaultResponse && st == zcl.Success {
			d.reportChanges()
			return
		}
		rh.Command = zcl.CmdDefaultRsp
		rsp = zcl.AppendDefaultRsp(rh.Append(rsp), zh.Command, st)
	case zh.Command == zcl.CmdReadAttributes:
		rh.Command = zcl.CmdReadAttributesRsp
		rsp = zcl.AppendReadAttributesRsp(rh.Append(rsp), c, body)
	case zh.Command == zcl.CmdWriteAttributes:
		rh.Command = zcl.CmdWriteAttributesRsp
		rsp = zcl.AppendWriteAttributesRsp(rh.Append(rsp), c, body)
	case zh.Command == zcl.CmdConfigureReporting:
		st := zcl.Success
		var rcs [8]zcl.ReportingConfig
		n, err := zcl.DecodeConfigureReporting(body, rcs[:])
		for _, rc := range rcs[:n] {
			d.configReport(e.ID, h.Cluster, rc)
			if rc.MaxInterval != 0xffff {
				d.addReport(e.ID, h.Cluster, src, h.SrcEndpoint)
			}
		}
		if err != nil {
			st = zcl.InvalidField
		}
		rh.Command = zcl.CmdConfigureReportingRsp
		rsp = append(rh.Append(rsp), byte(st))
	default:
		if zh.DisableDefaultResponse {
			return
		}
		rh.Command = zcl.CmdDefaultRsp
		rsp = zcl.AppendDefaultRsp(rh.Append(rsp), zh.Command, zcl.UnsupGeneralCommand)
	}
	d.sendAPS(src, aps.Unicast, h.SrcEndpoint, e.ID, h.Cluster, h.Profile, rsp, false)
	d.reportChanges()
}

func (d *Device) addReport(ep uint8, cluster, dst uint16, dstEP uint8) {
	for _, r := range d.reports[:d.nReports] {
		if r.endpoint == ep && r.cluster == cluster && r.dst == dst && r.dstEP == dstEP {
			return
		}
	}
	if d.nReports < len(d.reports) {
		d.reports[d.nReports] = reportDst{ep, cluster, dst, dstEP}
		d.nReports++
	}
}

// configReport saves a periodic report. A max interval of 0 means no periodic
// reports and 0xffff means no reports, ZCL section 2.5.7.1.6.
func (d *Device) configReport(ep uint8, cluster uint16, rc zcl.ReportingConfig) {
	n := 0
	for _, r := range d.cfgs[:d.nCfgs] {
		if r.endpoint != ep || r.cluster != cluster || r.attr != rc.Attr {
			d.cfgs[n] = r
			n++
		}
	}
	d.nCfgs = n
	if rc.MaxInterval == 0 || rc.MaxInterval == 0xffff || n == len(d.cfgs) {
		return
	}
	max := time.Duration(rc.MaxInterval) * time.Second
	d.cfgs[n] = reportCfg{ep, cluster, rc.Attr, max, time.Now().Add(max)}
	d.nCfgs++
}

func (d *Device) reportPeriodic() {
	now := time.Now()
	for i := range d.cfgs[:d.nCfgs] {
		r := &d.cfgs[i]
		if now.Before(r.next) {
			continue
		}
		if e := d.endpoint(r.endpoint); e != nil {
			if c := e.cluster(r.cluster); c != nil {
				d.report(e, c, r.attr)
			}
		}
		r.next = now.Add(r.max)
	}
}

func (d *Device) removeReports(ep uint8, cluster uint16) {
	n := 0
	for _, r := range d.reports[:d.nReports] {
		if r.endpoint != ep || r.cluster != cluster {
			d.reports[n] = r
			n++
		}
	}
	d.nReports = n
}

func (d *Device) reportChanges() {
	if !d.joined {
		return
	}
	for i := range d.cfg.Endpoints {
		e := &d.cfg.Endpoints[i]
		for _, c := range e.Clusters {
			r, ok := c.(zcl.Reporter)
			if !ok {
				continue
			}
			for attr, changed := r.TakeChanged(); changed; attr, changed = r.TakeChanged() {
				d.report(e, c, attr)
			}
		}
	}
}

// report sends attr to every destination set up for the cluster, or else to
// the coordinator, as BDB spec section 8.2 suggests for a device with no bindings.
func (d *Device) report(e *Endpoint, c zcl.Cluster, attr uint16) error {
	h := zcl.Header{ServerToClient: true, DisableDefaultResponse: true, Seq: d.zclSeq, Command: zcl.CmdReportAttributes}
	d.zclSeq++
	rsp, st := zcl.AppendReport(h.Append(d.rsp[:0]), c, attr)
	if st != zcl.Success {
		return ErrNoEndpoint
	}
	for i := range d.cfgs[:d.nCfgs] {
		if r := &d.cfgs[i]; r.endpoint == e.ID && r.cluster == c.ID() && r.attr == attr {
			r.next = time.Now().Add(r.max)
		}
	}
	sent := false
	var err error
	for _, r := range d.reports[:d.nReports] {
		if r.endpoint == e.ID && r.cluster == c.ID() {
			err = d.sendAPS(r.dst, aps.Unicast, r.dstEP, e.ID, c.ID(), e.Profile, rsp, true)
			sent = true
		}
	}
	if !sent {
		err = d.sendAPS(nwk.Coordinator, aps.Unicast, 1, e.ID, c.ID(), e.Profile, rsp, true)
	}
	return err
}

func (d *Device) announce() error {
	p := zdo.AppendDeviceAnnounce(d.rsp[:0], d.zclSeq, d.nwkAddr, d.ext, uint8(capability))
	return d.sendAPS(nwk.BroadcastRxOnWhenIdle, aps.Broadcast, 0, 0, zdo.DeviceAnnounce, aps.ProfileZDO, p, false)
}

// sendEndDeviceTimeout sends the end device timeout request, section 3.4.11.
func (d *Device) sendEndDeviceTimeout() error {
	return d.sendNWK(nwk.FrameCommand, d.parent, []byte{nwk.CmdEndDeviceTimeout, endDeviceTimeout, 0})
}

func (d *Device) sendAPSAck(dst uint16, req *aps.Header) error {
	h := aps.Header{Type: aps.FrameAck, DstEndpoint: req.SrcEndpoint, Cluster: req.Cluster,
		Profile: req.Profile, SrcEndpoint: req.DstEndpoint, Counter: req.Counter}
	n, err := h.Encode(d.aps[:])
	if err != nil {
		return err
	}
	return d.sendNWK(nwk.FrameData, dst, d.aps[:n])
}

func (d *Device) sendAPS(dst uint16, delivery aps.Delivery, dstEP, srcEP uint8, cluster, profile uint16, payload []byte, ack bool) error {
	h := aps.Header{Type: aps.FrameData, Delivery: delivery, AckRequest: ack, DstEndpoint: dstEP,
		Cluster: cluster, Profile: profile, SrcEndpoint: srcEP, Counter: d.apsCounter}
	d.apsCounter++
	n, err := h.Encode(d.aps[:])
	if err != nil {
		return err
	}
	if n+len(payload) > len(d.aps) {
		return ieee802154.ErrFrameTooLong
	}
	n += copy(d.aps[n:], payload)
	return d.sendNWK(nwk.FrameData, dst, d.aps[:n])
}

// sendNWK secures payload with the network key and sends it to the parent,
// which an end device sends every frame through.
func (d *Device) sendNWK(typ nwk.FrameType, dst uint16, payload []byte) error {
	h := nwk.Header{Type: typ, Version: nwk.ProtocolVersion, DiscoverRoute: 1, Security: true,
		Dst: dst, Src: d.nwkAddr, Radius: nwk.DefaultRadius, Seq: d.nwkSeq}
	d.nwkSeq++
	n, err := h.Encode(d.nwk[:])
	if err != nil {
		return err
	}
	aux := security.AuxHeader{KeyID: security.KeyNetwork, ExtNonce: true, FrameCounter: d.nwkCounter,
		Source: d.ext, KeySeq: d.netKeySeq}
	d.nwkCounter++
	an, err := aux.Encode(d.nwk[n:])
	if err != nil {
		return err
	}
	payOff := n + an
	if payOff+len(payload)+security.MICLen > len(d.nwk) {
		return ieee802154.ErrFrameTooLong
	}
	end := payOff + copy(d.nwk[payOff:], payload)
	frame, err := security.Seal(d.netCipher, d.nwk[:end], n, payOff, d.ext)
	if err != nil {
		return err
	}
	mh := ieee802154.Header{Type: ieee802154.FrameData, AckRequest: true, PANIDCompression: true,
		Dst: d.parentAddr(), Src: ieee802154.ShortAddress(d.mac.PANID(), d.nwkAddr)}
	return d.mac.Send(&mh, frame)
}

// counterFresh rejects a replayed frame, section 4.3.1.2 step 6.
func (d *Device) counterFresh(src uint64, counter uint32) bool {
	for _, e := range d.counters {
		if e.src == src && src != 0 {
			return counter > e.counter
		}
	}
	return true
}

func (d *Device) counterAccept(src uint64, counter uint32) {
	for i := range d.counters {
		if d.counters[i].src == src {
			d.counters[i].counter = counter
			return
		}
	}
	d.counters[d.nextCtr] = counterEntry{src, counter}
	d.nextCtr = (d.nextCtr + 1) % len(d.counters)
}

// duplicate reports an APS frame seen before, section 2.2.8.4.4.
func (d *Device) duplicate(src uint16, counter uint8) bool {
	for _, e := range d.dups {
		if e.used && e.src == src && e.counter == counter {
			return true
		}
	}
	d.dups[d.nextDup] = dupEntry{src, counter, true}
	d.nextDup = (d.nextDup + 1) % len(d.dups)
	return false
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
