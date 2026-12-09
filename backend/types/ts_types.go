package types

import (
	"time"
)

type Namespace struct {
	Name  string `json:"name"`
	Peers []Peer `json:"peers"`
}

type Peer struct {
	ID               string        `json:"id"`
	PublicKey        string        `json:"public_key,omitempty"`
	DNSName          string        `json:"dns_name"`
	Name             string        `json:"name"`
	Tags             []string      `json:"tags,omitempty"`
	Location         *PeerLocation `json:"location,omitempty"`
	ExitNode         bool          `json:"exit_node"`
	ExitNodeOption   bool          `json:"exit_node_option"`
	AllowLANAccess   bool          `json:"allow_lan_access"`
	AcceptRoutes     bool          `json:"accept_routes"`
	AcceptDNS        bool          `json:"accept_dns"`
	RunSSH           bool          `json:"run_ssh"`
	Online           bool          `json:"online"`
	OS               string        `json:"os"`
	Addrs            []string      `json:"addrs"`
	Routes           []string      `json:"routes"`            // primary routes
	AdvertisedRoutes []string      `json:"advertised_routes"` // advertised routes
	AllowedIPs       []string      `json:"allowed_ips"`
	IPs              []string      `json:"ips"`
	Created          time.Time     `json:"created_at"`
	LastSeen         time.Time     `json:"last_seen"`
	LastWrite        time.Time     `json:"last_write"`
	LastHandshake    *time.Time    `json:"last_handshake,omitempty"`
	RxBytes          *int64        `json:"rx_bytes,omitempty"`
	TxBytes          *int64        `json:"tx_bytes,omitempty"`
}

type PeerLocation struct {
	Country     string `json:"country"`
	CountryCode string `json:"country_code"`
	City        string `json:"city"`
	CityCode    string `json:"city_code"`
}

type MullvadNode struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Country     string `json:"country"`
	CountryCode string `json:"country_code"`
	City        string `json:"city"`
	CityCode    string `json:"city_code"`
	Active      bool   `json:"active"`
}

type TailscalePreferences struct {
	Hostname                  string `json:"hostname"`
	ShieldsUp                 bool   `json:"shields_up"`
	StatefulFiltering         bool   `json:"stateful_filtering"`
	NetfilterMode             int    `json:"netfilter_mode"`
	PostureChecking           bool   `json:"posture_checking"`
	RunWebClient              bool   `json:"run_web_client"`
	ManagementURL             string `json:"management_url"`
	SupportsStatefulFiltering bool   `json:"supports_stateful_filtering"`
	SupportsNetfilterMode     bool   `json:"supports_netfilter_mode"`
}

type TailscalePreferencesEdit struct {
	Hostname          *string `json:"hostname,omitempty"`
	ShieldsUp         *bool   `json:"shields_up,omitempty"`
	StatefulFiltering *bool   `json:"stateful_filtering,omitempty"`
	NetfilterMode     *int    `json:"netfilter_mode,omitempty"`
	PostureChecking   *bool   `json:"posture_checking,omitempty"`
	RunWebClient      *bool   `json:"run_web_client,omitempty"`
}

type File struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	ProfileID string `json:"profile_id"`
}

type NetworkCheck struct {
	RanAt         time.Time             `json:"ran_at"`
	UDP           bool                  `json:"udp"`
	IPv4          bool                  `json:"ipv4"`
	IPv4Address   string                `json:"ipv4_address"`
	IPv6          bool                  `json:"ipv6"`
	IPv6Address   string                `json:"ipv6_address"`
	UPnP          *bool                 `json:"upnp"`
	PMP           *bool                 `json:"pmp"`
	PCP           *bool                 `json:"pcp"`
	CaptivePortal *bool                 `json:"captive_portal"`
	PreferredDERP string                `json:"preferred_derp"`
	DERPLatencies []NetworkCheckLatency `json:"derp_latencies"`
}

type NetworkCheckLatency struct {
	Region  string `json:"region"`
	Latency string `json:"latency"`
}

type PeerPingResult struct {
	Success   bool    `json:"success"`
	LatencyMS float64 `json:"latency_ms"`
	Path      string  `json:"path"`
	Error     string  `json:"error"`
}
