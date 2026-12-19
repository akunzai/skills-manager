package config

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/akunzai/skills-manager/internal/models"
)

type SettingsConfig struct {
	DefaultAgents []string                        `json:"defaultAgents"`
	Availability  map[string]AvailabilityOverride `json:"availability,omitempty"`
}

type AvailabilityOverride struct {
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
}

// WellKnownType is the RemoteRepo type of a Source served through a
// well-known index: URL is its base URL, each Skill maps to its index entry
// name, and it has no branch.
const WellKnownType = "well-known"

type RemoteRepo struct {
	Type   string            `json:"type"`
	URL    string            `json:"url,omitempty"`
	Branch string            `json:"branch,omitempty"`
	Skills map[string]string `json:"skills"`
	// Signature is who this Source's Skills must be signed by, if anyone.
	Signature *SignaturePolicy `json:"signature,omitempty"`
}

// SignaturePolicy is what a remote Source's Skills are verified against
// before they are Materialized. Sigstore and CertificateChain are exclusive.
type SignaturePolicy struct {
	// Require turns an unsigned Skill of this Source into a verification
	// failure.
	Require bool `json:"require,omitempty"`
	// Sigstore is the keyless signer, recorded the first time one is seen.
	Sigstore *SigstoreSigner `json:"sigstore,omitempty"`
	// CertificateChain is a PEM trust anchor, relative to the directory
	// holding this Config unless absolute.
	CertificateChain string `json:"certificateChain,omitempty"`
	// Trusted is each Skill's Trusted content: the Cache tree id of a copy
	// the user chose to Materialize although it does not verify.
	Trusted map[string]string `json:"trusted,omitempty"`
}

// TrustedTree is the tree id of name's Trusted content, if it has one.
func (p *SignaturePolicy) TrustedTree(name string) (string, bool) {
	if p == nil {
		return "", false
	}
	tree, ok := p.Trusted[name]
	return tree, ok
}

// updateSignature applies change to a copy of source's signature policy and
// stores the copy, dropping a policy the change leaves empty. A policy is
// replaced, never changed in place, so a shallow copy of Config, such as
// Adopt's undo snapshot, keeps the policy it had. A Source Config does not
// declare is left undeclared.
func updateSignature(cfg *Config, source string, change func(*SignaturePolicy)) {
	repo, declared := cfg.Remote[source]
	if !declared {
		return
	}
	policy := SignaturePolicy{}
	if repo.Signature != nil {
		policy = *repo.Signature
	}
	policy.Trusted = maps.Clone(policy.Trusted)
	change(&policy)
	if len(policy.Trusted) == 0 {
		policy.Trusted = nil
	}
	repo.Signature = &policy
	if !policy.Require && policy.Sigstore == nil && policy.CertificateChain == "" && policy.Trusted == nil {
		repo.Signature = nil
	}
	cfg.Remote[source] = repo
}

// TrustContent records tree as the Trusted content of name, a Skill of
// source.
func TrustContent(cfg *Config, source, name, tree string) {
	updateSignature(cfg, source, func(policy *SignaturePolicy) {
		if policy.Trusted == nil {
			policy.Trusted = make(map[string]string)
		}
		policy.Trusted[name] = tree
	})
}

// RevokeTrust removes name's Trusted content from every Source, dropping a
// signature policy it leaves empty. It reports whether there was any.
func RevokeTrust(cfg *Config, name string) bool {
	revoked := false
	for _, source := range slices.Sorted(maps.Keys(cfg.Remote)) {
		if _, ok := cfg.Remote[source].Signature.TrustedTree(name); ok {
			updateSignature(cfg, source, func(policy *SignaturePolicy) { delete(policy.Trusted, name) })
			revoked = true
		}
	}
	return revoked
}

// PinSigstoreSigner records the keyless signer source's Skills must be signed
// by.
func PinSigstoreSigner(cfg *Config, source, identity, issuer string) {
	updateSignature(cfg, source, func(policy *SignaturePolicy) {
		policy.Sigstore = &SigstoreSigner{Identity: identity, Issuer: issuer}
	})
}

// SigstoreSigner is a Sigstore keyless identity, matched exactly.
type SigstoreSigner struct {
	Identity string `json:"identity"`
	Issuer   string `json:"issuer"`
}

// Pinned reports whether the policy names a signer, so no new one may be
// recorded.
func (p *SignaturePolicy) Pinned() bool {
	return p != nil && (p.Sigstore != nil || p.CertificateChain != "")
}

type LocalEntry struct {
	Type        SkillKind `json:"type"` // SkillSymlink or SkillCommand; LoadConfig refuses any other
	Source      string    `json:"source,omitempty"`
	Command     string    `json:"command,omitempty"`
	Check       string    `json:"check,omitempty"`
	Description string    `json:"description,omitempty"`
	// Output is where a command Source delivers its Skill: empty when the
	// command installs it itself, CommandOutputStdout when its stdout is the
	// SKILL.md.
	Output string `json:"output,omitempty"`
}

// CommandOutputStdout declares a command whose stdout is the Skill's SKILL.md.
const CommandOutputStdout = "stdout"

type Config struct {
	Schema   string                `json:"$schema,omitempty"`
	Version  int                   `json:"version"`
	Settings SettingsConfig        `json:"settings"`
	Remote   map[string]RemoteRepo `json:"remote"`
	Local    map[string]LocalEntry `json:"local"`
}

// DefaultSchemaURL points at this project's config schema so editors can
// validate and complete skills.json. It is not the JSON Schema meta-schema.
const DefaultSchemaURL = "https://raw.githubusercontent.com/akunzai/skills-manager/main/skills.schema.json"

func DefaultConfig() *Config {
	return &Config{
		Schema:  DefaultSchemaURL,
		Version: 1,
		Settings: SettingsConfig{
			DefaultAgents: []string{"claude"},
			Availability:  map[string]AvailabilityOverride{},
		},
		Remote: make(map[string]RemoteRepo),
		Local:  make(map[string]LocalEntry),
	}
}

func LoadConfig(configPath string) (*Config, error) {
	target := configPath
	if target == "" {
		target = models.DefaultConfigFile()
	}

	if _, err := os.Stat(target); os.IsNotExist(err) {
		return DefaultConfig(), nil
	}

	data, err := os.ReadFile(target)
	if err != nil {
		return nil, fmt.Errorf("failed to read skills config from %s: %w", target, err)
	}

	cfg := DefaultConfig()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse skills config from %s: %w", target, err)
	}

	if cfg.Version == 0 {
		cfg.Version = 1
	}
	if cfg.Remote == nil {
		cfg.Remote = make(map[string]RemoteRepo)
	}
	if cfg.Local == nil {
		cfg.Local = make(map[string]LocalEntry)
	}
	// Only an undeclared list (omitted or null) falls back to the built-in
	// default; an explicit [] declares no default Agents.
	// https://github.com/akunzai/skills-manager/issues/388
	if cfg.Settings.DefaultAgents == nil {
		cfg.Settings.DefaultAgents = []string{"claude"}
	}
	if cfg.Settings.Availability == nil {
		cfg.Settings.Availability = make(map[string]AvailabilityOverride)
	}
	if err := NormalizeAvailability(cfg); err != nil {
		return nil, err
	}
	for key, repo := range cfg.Remote {
		if p := repo.Signature; p != nil && p.Sigstore != nil && p.CertificateChain != "" {
			return nil, fmt.Errorf("invalid signature for Source %q: sigstore and certificateChain are exclusive", key)
		}
		if repo.Type == WellKnownType && (repo.URL == "" || repo.Branch != "") {
			return nil, fmt.Errorf("invalid well-known Source %q: it needs a url and has no branch", key)
		}
	}
	for name, entry := range cfg.Local {
		if entry.Type != SkillSymlink && entry.Type != SkillCommand {
			return nil, fmt.Errorf("invalid local skill %q: type must be %q or %q", name, SkillSymlink, SkillCommand)
		}
		if entry.Output != "" && (entry.Type != SkillCommand || entry.Output != CommandOutputStdout) {
			return nil, fmt.Errorf("invalid local skill %q: output must be %q on a command", name, CommandOutputStdout)
		}
	}

	return cfg, nil
}

// SetDefaultAgents declares the default Agents. The list is always stored
// non-nil, so an empty one saves as an explicit [] (no default Agents)
// rather than null, which LoadConfig reads as undeclared.
// https://github.com/akunzai/skills-manager/issues/388
func SetDefaultAgents(cfg *Config, agents []string) {
	cfg.Settings.DefaultAgents = append([]string{}, agents...)
}

func SaveConfig(cfg *Config, configPath string) error {
	target := configPath
	if target == "" {
		target = models.DefaultConfigFile()
	}

	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return fmt.Errorf("failed to create directory for config: %w", err)
	}

	// Sort remote and local keys deterministically
	if cfg.Remote == nil {
		cfg.Remote = make(map[string]RemoteRepo)
	}
	if cfg.Local == nil {
		cfg.Local = make(map[string]LocalEntry)
	}
	if err := NormalizeAvailability(cfg); err != nil {
		return err
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode config to JSON: %w", err)
	}

	data = append(data, '\n')
	return os.WriteFile(target, data, 0644)
}

func NormalizeAvailability(cfg *Config) error {
	if cfg.Settings.Availability == nil {
		cfg.Settings.Availability = make(map[string]AvailabilityOverride)
		return nil
	}
	for skill, override := range cfg.Settings.Availability {
		override.Include = normalizeAgents(override.Include)
		override.Exclude = normalizeAgents(override.Exclude)
		excluded := make(map[string]struct{}, len(override.Exclude))
		for _, agent := range override.Exclude {
			excluded[agent] = struct{}{}
		}
		for _, agent := range override.Include {
			if _, conflict := excluded[agent]; conflict {
				return fmt.Errorf("invalid availability for skill %q: agent %q is both included and excluded", skill, agent)
			}
		}
		if len(override.Include) == 0 && len(override.Exclude) == 0 {
			delete(cfg.Settings.Availability, skill)
			continue
		}
		cfg.Settings.Availability[skill] = override
	}
	return nil
}

func normalizeAgents(agents []string) []string {
	seen := make(map[string]struct{}, len(agents))
	for _, agent := range agents {
		if norm := models.NormalizeAgentName(agent); norm != "" {
			seen[norm] = struct{}{}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// SkillKind is how Config declares a Skill: from a remote Source, as a local
// symlink, or as a command whose installer provides it.
type SkillKind string

const (
	SkillRemote  SkillKind = "remote"
	SkillSymlink SkillKind = "symlink"
	SkillCommand SkillKind = "command"
)

// FindSkillSource is how skillName is declared: its kind, and the Source key
// of a remote Skill or the name of a local one. A remote declaration wins
// over a local one.
func FindSkillSource(cfg *Config, skillName string) (kind SkillKind, sourceKey string, found bool) {
	for srcKey, repo := range cfg.Remote {
		if _, ok := repo.Skills[skillName]; ok {
			return SkillRemote, srcKey, true
		}
	}
	if entry, ok := cfg.Local[skillName]; ok {
		return entry.Type, skillName, true
	}
	return "", "", false
}

func AddRemoteSkillEntry(
	cfg *Config,
	source string,
	skillName string,
	subpath string,
	repoType string,
	url string,
) {
	// A Skill re-declared in the Source that already holds it keeps that
	// Source's own facts (branch, signature policy); only another Source or a
	// local declaration gives the name up.
	removeSkillRegistrationExcept(cfg, skillName, source)

	if cfg.Remote == nil {
		cfg.Remote = make(map[string]RemoteRepo)
	}
	if repoType == "" {
		repoType = "github"
	}

	entry, ok := cfg.Remote[source]
	if !ok {
		entry = RemoteRepo{
			Type:   repoType,
			URL:    url,
			Skills: make(map[string]string),
		}
	}
	if url != "" {
		entry.URL = url
	}
	entry.Type = repoType
	if entry.Skills == nil {
		entry.Skills = make(map[string]string)
	}
	entry.Skills[skillName] = subpath
	cfg.Remote[source] = entry
}

func AddLocalSymlinkEntry(
	cfg *Config,
	skillName string,
	sourcePath string,
	description string,
) {
	removeSkillRegistration(cfg, skillName)
	if cfg.Local == nil {
		cfg.Local = make(map[string]LocalEntry)
	}
	cfg.Local[skillName] = LocalEntry{
		Type:        SkillSymlink,
		Source:      sourcePath,
		Description: description,
	}
}

func AddLocalCommandEntry(cfg *Config, skillName string, entry LocalEntry) {
	removeSkillRegistration(cfg, skillName)
	if cfg.Local == nil {
		cfg.Local = make(map[string]LocalEntry)
	}
	entry.Type = SkillCommand
	cfg.Local[skillName] = entry
}

func RemoveSkillEntry(cfg *Config, skillName string) bool {
	RevokeTrust(cfg, skillName)
	found := removeSkillRegistration(cfg, skillName)
	if _, ok := cfg.Settings.Availability[skillName]; ok {
		delete(cfg.Settings.Availability, skillName)
		found = true
	}
	return found
}

func removeSkillRegistration(cfg *Config, skillName string) bool {
	return removeSkillRegistrationExcept(cfg, skillName, "")
}

// removeSkillRegistrationExcept undeclares skillName everywhere but in the
// remote Source keep. A Source lives as long as it declares a Skill, so one
// left with none is dropped, and its branch and signature policy with it.
func removeSkillRegistrationExcept(cfg *Config, skillName, keep string) bool {
	found := false

	// Check remote
	for srcKey, repo := range cfg.Remote {
		if srcKey == keep {
			continue
		}
		if _, ok := repo.Skills[skillName]; ok {
			delete(repo.Skills, skillName)
			found = true
			if len(repo.Skills) == 0 {
				delete(cfg.Remote, srcKey)
			} else {
				cfg.Remote[srcKey] = repo
			}
		}
	}

	// Check local
	if _, ok := cfg.Local[skillName]; ok {
		delete(cfg.Local, skillName)
		found = true
	}

	return found
}

func GetConfiguredSkillNames(cfg *Config) []string {
	names := make(map[string]struct{})
	for _, repo := range cfg.Remote {
		for sk := range repo.Skills {
			names[sk] = struct{}{}
		}
	}
	for sk := range cfg.Local {
		names[sk] = struct{}{}
	}

	return slices.Sorted(maps.Keys(names))
}
