package ingest

import (
	"slices"
	"strings"
)

type Kind int

const (
	Counter Kind = iota + 1
	Gauge
)

func (k Kind) String() string {
	switch k {
	case Counter:
		return "counter"
	case Gauge:
		return "gauge"
	}
	return "unknown"
}

type Key struct {
	Name      string
	Kind      Kind
	Max       int64
	PerDevice bool
}

const (
	minutesPerDay = 1440

	KeyDevicesCount    = "devices.count"
	KeyDevicesShade    = "devices.shade_only"
	KeyLongestUptime   = "uptime.longest_device_minutes"
	KeyOnlineMinutes   = "devices.online_minutes"
	KeyScreenMinutes   = "screen.minutes"
	KeyLandscapeMinute = "screen.minutes_landscape"
	MaxDevices         = 256
)

func (k Key) Limit(devices int64) int64 {
	if !k.PerDevice {
		return k.Max
	}
	devices = min(max(devices, 1), MaxDevices)
	return k.Max * devices
}

func registry() []Key {
	c := func(name string, maxPerDay int64) Key { return Key{Name: name, Kind: Counter, Max: maxPerDay} }
	d := func(name string, maxPerDevice int64) Key {
		return Key{Name: name, Kind: Counter, Max: maxPerDevice, PerDevice: true}
	}
	g := func(name string, maxValue int64) Key { return Key{Name: name, Kind: Gauge, Max: maxValue} }
	keys := []Key{
		c("devices.created", 256),
		c("devices.deleted", 256),
		d(KeyOnlineMinutes, minutesPerDay),
		d("devices.wakeups", 288),
		d("devices.image_updates", 16),
		d("devices.update_rollbacks", 16),
		d("devices.reconcile_recoveries", 288),
		d("devices.eco_minutes", minutesPerDay),
		c("apps.installed", 1000),
		c("screen.sessions", 1000),
		c(KeyScreenMinutes, minutesPerDay*8),
		c("screen.sessions_night", 1000),
		c("screen.rotations", 10000),
		c(KeyLandscapeMinute, minutesPerDay*8),
		c("input.scrolls", 1000000),
		c("input.taps", 1000000),
		c("input.keys", 1000000),
		c("clipboard.syncs", 10000),
		c("clients.paired", 100),
		c("clients.pwa_installs", 100),
		c("notifications.captured", 100000),
		c("notifications.forwarded", 100000),
		c("notifications.replied", 10000),
		c("notifications.dismissed", 100000),
		c("notifications.digests", minutesPerDay),
		c("mcp.calls", 500000),
		c("mcp.agent_minutes", minutesPerDay*64),
		c("mcp.actions", 500000),
		c("mcp.takeovers", 10000),
		c("skills.created", 1000),
		c("skills.runs_ok", 100000),
		c("skills.runs_failed", 100000),
		c("skills.repaired", 10000),
		c("snapshots.created", 1000),
		c("snapshots.restored", 1000),
		c("snapshots.restore_cancelled", 1000),
		c("backups.exported", 100),
		c("backups.imported", 100),
		c("storage.critical_events", minutesPerDay),
		c("dev.webview_sessions", 1000),
		c("dev.frida_runs", 10000),
		c("dev.logcat_opens", 10000),
		c("dev.crashes_viewed", 10000),
		c("dev.traffic_rules", 10000),
		c("dev.routes_simulated", 10000),
		c("panel.mascot_pokes", 10000),
		c("panel.dark_theme", 1000),
		c("panel.sessions", 10000),
		c("panel.minutes", minutesPerDay*8),
		c("server.restarts", minutesPerDay),
		g(KeyDevicesCount, MaxDevices),
		g(KeyDevicesShade, MaxDevices),
		g(KeyLongestUptime, minutesPerDay*400),
	}
	slices.SortFunc(keys, func(a, b Key) int { return strings.Compare(a.Name, b.Name) })
	return keys
}

func Keys() []Key { return registry() }

func Lookup(name string) (Key, bool) {
	keys := registry()
	i, ok := slices.BinarySearchFunc(keys, name, func(k Key, n string) int { return strings.Compare(k.Name, n) })
	if !ok {
		return Key{}, false
	}
	return keys[i], true
}

func KnownCounter(name string) bool {
	k, ok := Lookup(name)
	return ok && k.Kind == Counter
}

func KnownGauge(name string) bool {
	k, ok := Lookup(name)
	return ok && k.Kind == Gauge
}
