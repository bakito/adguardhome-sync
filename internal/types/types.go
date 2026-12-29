// Package types
// +kubebuilder:object:generate=true
package types

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"
)

const (
	// DefaultAPIPath default api path.
	DefaultAPIPath = "/control"
)

// Config application configuration struct
// +k8s:deepcopy-gen=true
type Config struct {
	Cron                string        `docs:"Cron expression for the sync interval (leave empty for one-shot mode; see runOnStart and api.port)" env:"CRON"                json:"cron,omitempty"            yaml:"cron,omitempty"`
	RunOnStart          bool          `docs:"Run the sync on startup (required for one-shot mode with empty cron and api.port=0)"                env:"RUN_ON_START"        json:"runOnStart,omitempty"      yaml:"runOnStart,omitempty"`
	PrintConfigOnly     bool          `docs:"Print current config only and stop the application"                                                 env:"PRINT_CONFIG_ONLY"   json:"printConfigOnly,omitempty" yaml:"printConfigOnly,omitempty"`
	ContinueOnError     bool          `docs:"Continue sync on errors"                                                                            env:"CONTINUE_ON_ERROR"   json:"continueOnError,omitempty" yaml:"continueOnError,omitempty"`
	SyncTriggerFile     string        `docs:"Path to a file to watch; when modified, a re-sync is triggered"                                     env:"SYNC_TRIGGER_FILE"   json:"syncTriggerFile,omitempty" yaml:"syncTriggerFile,omitempty"`
	ClientTimeoutString string        `docs:"Define a custom http client timeout ^([0-9]+(\\.[0-9]+)?(ns|us|µs|ms|s|m|h))+$"                     env:"HTTP_CLIENT_TIMEOUT" faker:"oneof: 30s, 5m"           json:"httpClientTimeout,omitempty" yaml:"httpClientTimeout,omitempty"`
	ClientTimeout       time.Duration `json:"-"                                                                                                  yaml:"-"`
	// Origin adguardhome instance
	Origin *AdGuardInstance `docs:"Origin instance" json:"origin" yaml:"origin"`
	// One single replica adguardhome instance
	Replica *Replica `docs:"Single or replica instance (don't use in combination with replicas')" json:"replica,omitempty" yaml:"replica,omitempty"`
	// Multiple replica instances
	Replicas []Replica `docs:"List or replica instances (don't use in combination with replicas')" faker:"slice_len=2"       json:"replicas,omitempty" yaml:"replicas,omitempty"`
	API      API       `json:"api,omitempty"                                                       yaml:"api,omitempty"`
	Features Features  `json:"features,omitempty"                                                  yaml:"features,omitempty"`
}

// API configuration.
type API struct {
	AllowUnauthenticated bool    `docs:"Allow management access without credentials (disabled by default)"                        env:"API_ALLOW_UNAUTHENTICATED" json:"allowUnauthenticated,omitempty" yaml:"allowUnauthenticated,omitempty"`
	Port                 int     `docs:"API port (disabled if 0; set to 0 for one-shot mode with empty cron and runOnStart=true)" env:"API_PORT"                  json:"port,omitempty"                 yaml:"port,omitempty"`
	Username             string  `docs:"API username"                                                                             env:"API_USERNAME"              json:"username,omitempty"             yaml:"username,omitempty"`
	Password             string  `docs:"API password"                                                                             env:"API_PASSWORD"              json:"password,omitempty"             yaml:"password,omitempty"`
	DarkMode             bool    `docs:"Dashboard dark mode (enabled by default)"                                                 env:"API_DARK_MODE"             json:"darkMode"                       yaml:"darkMode"`
	Metrics              Metrics `json:"metrics,omitempty"                                                                        yaml:"metrics,omitempty"`
	TLS                  TLS     `json:"tls,omitempty"                                                                            yaml:"tls,omitempty"`
}

// ManagementEnabled keeps the dashboard, API and metrics behind the same access policy.
func (a *API) ManagementEnabled() bool {
	if a.Username == "" && a.Password == "" {
		return a.AllowUnauthenticated
	}
	return a.Username != "" && a.Password != ""
}

// Metrics configuration.
type Metrics struct {
	Enabled        bool          `docs:"Enable metrics"                env:"API_METRICS_ENABLED"         json:"enabled,omitempty"        yaml:"enabled,omitempty"`
	ScrapeInterval time.Duration `docs:"Interval for metrics scraping" env:"API_METRICS_SCRAPE_INTERVAL" json:"scrapeInterval,omitempty" yaml:"scrapeInterval,omitempty"`
	QueryLogLimit  int           `docs:"Metrics log query limit"       env:"API_METRICS_QUERY_LOG_LIMIT" json:"queryLogLimit,omitempty"  yaml:"queryLogLimit,omitempty"`
}

// TLS configuration.
type TLS struct {
	CertDir  string `docs:"API TLS certificate directory" env:"API_TLS_CERT_DIR"  json:"certDir,omitempty"  yaml:"certDir,omitempty"`
	CertName string `docs:"API TLS certificate file name" env:"API_TLS_CERT_NAME" json:"certName,omitempty" yaml:"certName,omitempty"`
	KeyName  string `docs:"API TLS key file name"         env:"API_TLS_KEY_NAME"  json:"keyName,omitempty"  yaml:"keyName,omitempty"`
}

func (t *TLS) Enabled() bool {
	return strings.TrimSpace(t.CertDir) != ""
}

func (t *TLS) Certs() (cert, key string) {
	cert = filepath.Join(t.CertDir, defaultIfEmpty(t.CertName, "tls.crt"))
	key = filepath.Join(t.CertDir, defaultIfEmpty(t.KeyName, "tls.key"))
	return cert, key
}

func defaultIfEmpty(val, fallback string) string {
	if strings.TrimSpace(val) == "" {
		return fallback
	}
	return val
}

// Mask maks username and password.
func (a *API) Mask() {
	a.Username = mask(a.Username)
	a.Password = mask(a.Password)
}

// UniqueReplicas get unique replication instances.
func (cfg *Config) UniqueReplicas() []Replica {
	dedup := make(map[string]Replica)
	if cfg.Replica != nil && cfg.Replica.URL != "" {
		if cfg.Replica.APIPath == "" {
			cfg.Replica.APIPath = DefaultAPIPath
		}
		dedup[cfg.Replica.Key()] = *cfg.Replica
	}
	for _, replica := range cfg.Replicas {
		if replica.APIPath == "" {
			replica.APIPath = DefaultAPIPath
		}
		if replica.URL != "" {
			dedup[replica.Key()] = replica
		}
	}

	var r []Replica
	for _, replica := range dedup {
		r = append(r, replica)
	}
	return r
}

// HasDHCPFeature checks whether DHCP syncing is needed by global config or any replica.
func (cfg *Config) HasDHCPFeature() bool {
	if cfg.Features.DHCP.ServerConfig || cfg.Features.DHCP.StaticLeases {
		return true
	}
	for _, replica := range cfg.UniqueReplicas() {
		f := replica.EffectiveFeatures(cfg.Features)
		if f.DHCP.ServerConfig || f.DHCP.StaticLeases {
			return true
		}
	}
	return false
}

// HasTLSFeature checks whether TLS syncing is needed by global config or any replica.
func (cfg *Config) HasTLSFeature() bool {
	if cfg.Features.TLSConfig {
		return true
	}
	for _, replica := range cfg.UniqueReplicas() {
		f := replica.EffectiveFeatures(cfg.Features)
		if f.TLSConfig {
			return true
		}
	}
	return false
}

// Log the current config.
func (cfg *Config) Log(l *zap.SugaredLogger) {
	c := cfg.mask()
	l.With("config", c).Debug("Using config")
}

func (cfg *Config) mask() *Config {
	c := cfg.DeepCopy()
	c.Origin.Mask()
	if c.Replica != nil {
		if c.Replica.URL == "" {
			c.Replica = nil
		} else {
			c.Replica.Mask()
		}
	}
	for i := range c.Replicas {
		c.Replicas[i].Mask()
	}
	c.API.Mask()
	return c
}

func (cfg *Config) Init() error {
	if err := cfg.Origin.Init(); err != nil {
		return err
	}
	for i := range cfg.Replicas {
		replica := &cfg.Replicas[i]
		if err := replica.Init(); err != nil {
			return err
		}
	}
	return nil
}

// AdGuardInstance AdguardHome config instance
// +k8s:deepcopy-gen=true
type AdGuardInstance struct {
	URL                string            `docs:"URL of adguardhome instance"                               env:"URL"                  faker:"url"                        json:"url"                         yaml:"url"`
	WebURL             string            `docs:"Web URL of adguardhome instance"                           env:"WEB_URL"              faker:"url"                        json:"webURL"                      yaml:"webURL"`
	APIPath            string            `docs:"API Path"                                                  env:"API_PATH"             json:"apiPath,omitempty"           yaml:"apiPath,omitempty"`
	Username           string            `docs:"Adguardhome username"                                      env:"USERNAME"             json:"username,omitempty"          yaml:"username,omitempty"`
	Password           string            `docs:"Adguardhome password"                                      env:"PASSWORD"             json:"password,omitempty"          yaml:"password,omitempty"`
	Cookie             string            `docs:"Adguardhome cookie"                                        env:"COOKIE"               json:"cookie,omitempty"            yaml:"cookie,omitempty"`
	RequestHeaders     map[string]string `docs:"Request Headers 'key1:value1,key2:value2'"                 env:"REQUEST_HEADERS"      json:"requestHeaders,omitempty"    yaml:"requestHeaders,omitempty"`
	InsecureSkipVerify bool              `docs:"Skip TLS verification"                                     env:"INSECURE_SKIP_VERIFY" json:"insecureSkipVerify"          yaml:"insecureSkipVerify"`
	AutoSetup          bool              `docs:"Automatically setup the instance if it is not initialized" env:"AUTO_SETUP"           json:"autoSetup"                   yaml:"autoSetup"`
	InterfaceName      string            `docs:"Network interface name"                                    env:"INTERFACE_NAME"       json:"interfaceName,omitempty"     yaml:"interfaceName,omitempty"`
	DHCPServerEnabled  *bool             `docs:"Enable DHCP server"                                        env:"DHCP_SERVER_ENABLED"  json:"dhcpServerEnabled,omitempty" yaml:"dhcpServerEnabled,omitempty"`

	Host    string `json:"-" yaml:"-"`
	WebHost string `json:"-" yaml:"-"`
}

// Replica AdguardHome replica instance
// +k8s:deepcopy-gen=true
type Replica struct {
	AdGuardInstance `json:",inline" yaml:",inline"`

	DNSConfigExcludedFields []string  `docs:"DNS server settings to keep local on this replica" env:"DNS_CONFIG_EXCLUDED_FIELDS" json:"dnsConfigExcludedFields,omitempty" yaml:"dnsConfigExcludedFields,omitempty"`
	Features                *Features `docs:"Feature flags for this replica"                    json:"features,omitempty"        yaml:"features,omitempty"`
}

// Instance converts Replica to AdGuardInstance.
func (r *Replica) Instance() AdGuardInstance {
	if r == nil {
		return AdGuardInstance{}
	}
	return r.AdGuardInstance
}

// EffectiveFeatures returns the effective features for this replica, falling back to global features if not set.
func (r *Replica) EffectiveFeatures(global Features) Features {
	if r != nil && r.Features != nil {
		return *r.Features
	}
	return global
}

// Key AdGuardInstance key.
func (i *AdGuardInstance) Key() string {
	return fmt.Sprintf("%s#%s", i.URL, i.APIPath)
}

// Mask removes instance credentials from the copy used for logging.
func (i *AdGuardInstance) Mask() {
	i.Username = mask(i.Username)
	i.Password = mask(i.Password)
	i.Cookie = mask(i.Cookie)
	i.RequestHeaders = nil
	i.URL = maskedURL(i.URL)
	i.WebURL = maskedURL(i.WebURL)
}

func maskedURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.User = nil
	return u.String()
}

// ParseInstanceURL keeps the input URL out of parse errors shown to operators.
func ParseInstanceURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if parseErr, ok := errors.AsType[*url.Error](err); ok {
		parseErr.URL = "[redacted]"
	}
	return u, err
}

func (i *AdGuardInstance) Init() error {
	u, err := ParseInstanceURL(i.URL)
	if err != nil {
		return fmt.Errorf("invalid instance URL: %w", err)
	}
	i.Host = u.Host

	if i.WebURL != "" {
		u, err = ParseInstanceURL(i.WebURL)
		if err != nil {
			return fmt.Errorf("invalid instance web URL: %w", err)
		}
	}
	// Only the backend client needs URL credentials. The dashboard gets a public link.
	u.User = nil
	i.WebHost = u.Host
	i.WebURL = u.String()
	return nil
}

func mask(s string) string {
	if len(s) < 3 {
		return strings.Repeat("*", len(s))
	}
	mask := strings.Repeat("*", len(s)-2)
	return fmt.Sprintf("%v%s%v", string(s[0]), mask, string(s[len(s)-1]))
}

// Protection API struct.
type Protection struct {
	ProtectionEnabled bool `json:"protection_enabled"`
}

// InstallConfig AdguardHome install config.
type InstallConfig struct {
	Web      InstallPort `json:"web"`
	DNS      InstallPort `json:"dns"`
	Username string      `json:"username"`
	Password string      `json:"password"`
}

// InstallPort AdguardHome install config port.
type InstallPort struct {
	IP         string `json:"ip"`
	Port       int    `json:"port"`
	Status     string `json:"status"`
	CanAutofix bool   `json:"can_autofix"`
}
