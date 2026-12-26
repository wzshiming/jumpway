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
