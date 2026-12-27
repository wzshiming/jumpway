package config

// NoProxy lists the hosts and networks that bypass the proxies: entries given inline, read from environment
// variables such as NO_PROXY, and read line by line from files or from what URLs were downloaded into. Every source may
// hold comma-separated entries. The runtime reads them, see bored.NoProxyList.
type NoProxy struct {
	List     []string `yaml:"list" json:"list"`
	FromEnv  []string `yaml:"from_env" json:"from_env"`
	FromFile []string `yaml:"from_file" json:"from_file"`
}
