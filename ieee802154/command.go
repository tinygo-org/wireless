package ieee802154

// CommandID is the MAC command identifier, section 7.5.1.
type CommandID uint8

const (
	CmdAssociationRequest  CommandID = 0x01
	CmdAssociationResponse CommandID = 0x02
	CmdDisassociation      CommandID = 0x03
	CmdDataRequest         CommandID = 0x04
	CmdPANIDConflict       CommandID = 0x05
	CmdOrphanNotification  CommandID = 0x06
	CmdBeaconRequest       CommandID = 0x07
	CmdCoordRealignment    CommandID = 0x08
)

// Capability is the capability information field, section 7.5.2.
type Capability uint8

const (
	CapAltPANCoordinator Capability = 1 << 0
	CapFFD               Capability = 1 << 1
	CapMainsPower        Capability = 1 << 2
	CapRxOnWhenIdle      Capability = 1 << 3
	CapSecurity          Capability = 1 << 6
	CapAllocateAddress   Capability = 1 << 7
)

// AssocStatus is the association status field, section 7.5.3 and table 7-50.
type AssocStatus uint8

const (
	AssocSuccess      AssocStatus = 0x00
	AssocPANAtCap     AssocStatus = 0x01
	AssocAccessDenied AssocStatus = 0x02
)

// DecodeAssociationResponse reads the MAC payload of an association response.
func DecodeAssociationResponse(p []byte) (short uint16, status AssocStatus, err error) {
	if len(p) < 4 || CommandID(p[0]) != CmdAssociationResponse {
		return 0, 0, ErrInvalidFrame
	}
	return getU16(p[1:]), AssocStatus(p[3]), nil
}
