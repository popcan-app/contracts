package ingest

import (
	"slices"
	"strings"
)

type Kind int

const (
	Counter Kind = iota + 1
	Gauge
	Flag
)

func (k Kind) String() string {
	switch k {
	case Counter:
		return "counter"
	case Gauge:
		return "gauge"
	case Flag:
		return "flag"
	}
	return "unknown"
}

type Key struct {
	Name string
	Kind Kind
	Max  int64
	Step int64
	Down bool
	Once bool
}

func (k Key) Round(total int64) int64 { return round(total, k.Max, k.Step, k.Down) }

func round(total, limit, step int64, down bool) int64 {
	if total <= 0 || step < 1 {
		return 0
	}
	if total >= limit {
		return limit
	}
	rest := total % step
	if rest == 0 {
		return total
	}
	if down {
		return total - rest
	}
	return total - rest + step
}

const (
	minutesPerDay = 24 * 60

	MaxTokens  = 500_000_000
	TokensStep = 10_000
	Other      = "other"

	KeySetupAccess   = "setup.step.access"
	KeySetupServices = "setup.step.services"
	KeySetupBackups  = "setup.step.backups"
	KeySetupAgent    = "setup.step.agent"
	KeySetupAllow    = "setup.step.allow"
	KeySetupStash    = "setup.step.stash"
	KeySetupPower    = "setup.step.power"

	KeyPanelSmall  = "panel.small"
	KeyPanelWide   = "panel.wide"
	KeyLookChanged = "look.changed"

	KeyPhoneReadyMinutes = "phone.ready_minutes"
	KeyPhoneWatchMinutes = "phone.watch_minutes"
	KeyPhoneApps         = "phone.apps"
	KeyPhoneUpdates      = "phone.updates"
	KeyPhoneRollbacks    = "phone.rollbacks"
	KeyPhoneComebacks    = "phone.comebacks"
	KeyPhoneTakeovers    = "phone.takeovers"
	KeyPhoneLogOpened    = "phone.log_opened"
	KeyNetRules          = "net.rules"
	KeyInboxAppNotes     = "inbox.app_notes"
	KeyInboxReplies      = "inbox.replies"
	KeyUsedCalls         = "used.calls"
	KeyUsedSMS           = "used.sms"
	KeyUsedDeviceSpeech  = "used.device_speech"

	KeyAgentDay     = "agent.day"
	KeyChatsStarted = "chats.started"
	KeyUsedMCP      = "used.mcp"
	KeyTasksRuns    = "tasks.runs"
	KeySkillsCount  = "skills.count"
	KeySkillsRuns   = "skills.runs"
	KeySkillsRunsOK = "skills.runs_ok"
	KeyRepairsDone  = "repairs.done"
	KeyRepairsFixed = "repairs.fixed"

	KeyServerAppsCount       = "server_apps.count"
	KeyMachinesCount         = "machines.count"
	KeyBackupsMade           = "backups.made"
	KeyBackupsAway           = "backups.away"
	KeyBackupsFailed         = "backups.failed"
	KeyBackupsRestored       = "backups.restored"
	KeyBackupsRestoreDropped = "backups.restore_dropped"
	KeyBackupsMovedOut       = "backups.moved_out"
	KeyBackupsMovedIn        = "backups.moved_in"

	prefixPhoneFault  = "fail.phone."
	prefixAgentFault  = "fail.agent."
	prefixSection     = "section."
	prefixAgentTokens = "agent.tokens."
)

func PhoneFaults() []string {
	return []string{"host", "engine", "refused", "memory", "exited", "silent", "download", "space"}
}

func AgentFaults() []string {
	return []string{"key-refused", "provider-busy", "model-needed", "provider-failed"}
}

func Sections() []string {
	return []string{
		"home", "inbox", "phone", "apps", "files", "network", "backups", "mail", "calls", "contacts", "calendar",
		"pages", "wallet", "vault", "data", "agentdata", "browsersessions", "tasks", "skills", "usage", "settings",
		"achievements", "news", "hosting", "support",
	}
}

func Agents() []string {
	return []string{"claude", "codex", "antigravity", "copilot", "anthropic", "openai", "gemini", "compatible", Other}
}

func KeyPhoneFault(code string) (string, bool) { return member(prefixPhoneFault, PhoneFaults(), code) }

func KeyAgentFault(code string) (string, bool)   { return member(prefixAgentFault, AgentFaults(), code) }
func KeySection(id string) (string, bool)        { return member(prefixSection, Sections(), id) }
func KeyAgentTokens(agent string) (string, bool) { return member(prefixAgentTokens, Agents(), agent) }

func member(prefix string, of []string, v string) (string, bool) {
	if !slices.Contains(of, v) {
		return "", false
	}
	return prefix + v, true
}

func Keys() []Key {
	flag := func(name string) Key { return Key{Name: name, Kind: Flag, Max: 1, Step: 1} }
	once := func(name string) Key { return Key{Name: name, Kind: Flag, Max: 1, Step: 1, Once: true} }
	counter := func(name string, limit, step int64) Key {
		return Key{Name: name, Kind: Counter, Max: limit, Step: step}
	}
	gauge := func(name string, limit, step int64) Key { return Key{Name: name, Kind: Gauge, Max: limit, Step: step} }
	keys := []Key{
		once(KeySetupAccess), once(KeySetupServices), once(KeySetupBackups), once(KeySetupAgent),
		once(KeySetupAllow), once(KeySetupStash), once(KeySetupPower),
		flag(KeyPanelSmall), flag(KeyPanelWide), flag(KeyLookChanged),
		{Name: KeyPhoneReadyMinutes, Kind: Counter, Max: minutesPerDay, Step: 60, Down: true},
		counter(KeyPhoneWatchMinutes, minutesPerDay, 10),
		gauge(KeyPhoneApps, 500, 5),
		counter(KeyPhoneUpdates, 4, 1),
		counter(KeyPhoneRollbacks, 4, 1),
		counter(KeyPhoneComebacks, 4, 1),
		flag(KeyPhoneTakeovers), flag(KeyPhoneLogOpened), flag(KeyNetRules),
		flag(KeyInboxAppNotes), flag(KeyInboxReplies), flag(KeyUsedCalls), flag(KeyUsedSMS), flag(KeyUsedDeviceSpeech),
		flag(KeyAgentDay),
		counter(KeyChatsStarted, 200, 5),
		flag(KeyUsedMCP),
		counter(KeyTasksRuns, 5000, 10),
		gauge(KeySkillsCount, 500, 5),
		counter(KeySkillsRuns, 10_000, 1),
		counter(KeySkillsRunsOK, 10_000, 1),
		counter(KeyRepairsDone, 100, 1),
		counter(KeyRepairsFixed, 100, 1),
		gauge(KeyServerAppsCount, 100, 1),
		gauge(KeyMachinesCount, 16, 1),
		flag(KeyBackupsMade), flag(KeyBackupsAway), flag(KeyBackupsFailed),
		counter(KeyBackupsRestored, 4, 1),
		flag(KeyBackupsRestoreDropped), flag(KeyBackupsMovedOut), once(KeyBackupsMovedIn),
	}
	for _, code := range PhoneFaults() {
		keys = append(keys, flag(prefixPhoneFault+code))
	}
	for _, code := range AgentFaults() {
		keys = append(keys, flag(prefixAgentFault+code))
	}
	for _, section := range Sections() {
		keys = append(keys, flag(prefixSection+section))
	}
	for _, agent := range Agents() {
		keys = append(keys, counter(prefixAgentTokens+agent, MaxTokens, TokensStep))
	}
	slices.SortFunc(keys, func(a, b Key) int { return strings.Compare(a.Name, b.Name) })
	return keys
}

type index map[string]Key

func newIndex() index {
	keys := Keys()
	x := make(index, len(keys))
	for _, k := range keys {
		x[k.Name] = k
	}
	return x
}

func (x index) counter(name string) (Key, bool) {
	k, ok := x[name]
	return k, ok && k.Kind != Gauge
}

func (x index) gauge(name string) (Key, bool) {
	k, ok := x[name]
	return k, ok && k.Kind == Gauge
}

func Lookup(name string) (Key, bool) {
	k, ok := newIndex()[name]
	return k, ok
}

func KnownCounter(name string) bool {
	_, ok := newIndex().counter(name)
	return ok
}

func KnownGauge(name string) bool {
	_, ok := newIndex().gauge(name)
	return ok
}

type Relation struct {
	Part  string
	Whole string
}

func Relations() []Relation {
	return []Relation{
		{Part: KeySkillsRunsOK, Whole: KeySkillsRuns},
		{Part: KeyRepairsFixed, Whole: KeyRepairsDone},
	}
}
