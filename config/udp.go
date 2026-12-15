package config

// UDP is how UDP is carried through a rule's way; every empty field means the default behaviour.
type UDP struct {
	// Mode is where UDP goes: proxy (through Way, the default), direct (from this machine) or block.
	Mode string `yaml:"mode,omitempty" json:"mode,omitempty"`
	// NAT is full-cone (one socket per client session) or symmetric (one connection per destination); empty picks automatically.
	NAT string `yaml:"nat,omitempty" json:"nat,omitempty"`
	// Idle is the seconds without datagrams after which a session or destination connection ends; 0 means 60.
	Idle uint32 `yaml:"idle,omitempty" json:"idle,omitempty"`
}

// UDP modes, the values of UDP.Mode.
const (
	UDPModeProxy  = "proxy"
	UDPModeDirect = "direct"
	UDPModeBlock  = "block"
)

// UDP NAT behaviours, the values of UDP.NAT.
const (
	NATFullCone  = "full-cone"
	NATSymmetric = "symmetric"
)

// DefaultUDPIdle is the seconds an absent or 0 UDP.Idle stands for.
const DefaultUDPIdle = 60
