package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/akunzai/skills-manager/internal/signing"
)

// UseSelectionKind identifies why Use could not resolve a single Skill name.
type UseSelectionKind int

const (
	UseMultipleSkills UseSelectionKind = iota
	UseSkillNotFound
	UseDuplicateSkill
)

// UseSelectionError reports that the requested Skill name does not resolve
// to a single discovered Skill in the Source.
type UseSelectionError struct {
	Kind      UseSelectionKind
	SourceKey string
	SkillName string
	Count     int
}

func (e *UseSelectionError) Error() string {
	switch e.Kind {
	case UseMultipleSkills:
		return fmt.Sprintf("%s has %d Skills; choose one with --skill", e.SourceKey, e.Count)
	case UseSkillNotFound:
		return fmt.Sprintf("no Skill %s in %s", e.SkillName, e.SourceKey)
	case UseDuplicateSkill:
		return fmt.Sprintf("%s has %d Skills named %s; narrow it with --path", e.SourceKey, e.Count, e.SkillName)
	default:
		return fmt.Sprintf("cannot select Skill %s in %s", e.SkillName, e.SourceKey)
	}
}

// UseBlockedError is a Skill Use reached but will not hand over: its
// signature does not verify, or it has no SKILL.md. It is the Skill's state,
// not a failure to read it (ADR-0002).
type UseBlockedError struct {
	Name   string
	Reason string
}

func (e *UseBlockedError) Error() string { return e.Reason }

// UsedSkill is a Skill's SKILL.md as Use read it from the Cache.
type UsedSkill struct {
	Name string
	Body []byte
	// Signed is whether the Skill carried a signature that verified.
	Signed bool
	// Signer is the keyless identity that signed it; nil when unsigned or
	// signed with a certificate chain.
	Signer *signing.Signer
}

// Use resolves skillName against the Source's discovered Skills (picking the
// sole Skill when skillName is empty) and reads its SKILL.md without declaring
// it: it covers the Skill in the Cache and verifies it there first, as every
// command that hands a remote Skill to an Agent does (ADR-0010). Nothing is
// recorded, so a keyless signature is accepted from any identity and the
// Signer is returned for the caller to show. trustCert, when set, is a PEM
// file the signature must chain to instead. An ambiguous, missing, or
// duplicate Skill name is a *UseSelectionError; a Skill that does not verify
// or has no SKILL.md is a *UseBlockedError; any other error is a failure to
// read it, such as a trust root that could not be fetched.
func (in *RemoteIntake) Use(skillName, trustCert string) (UsedSkill, error) {
	name := skillName
	if name == "" {
		if len(in.Discovered) > 1 {
			return UsedSkill{}, &UseSelectionError{
				Kind:      UseMultipleSkills,
				SourceKey: in.spec.SourceKey,
				Count:     len(in.Discovered),
			}
		}
		for only := range in.Discovered {
			name = only
		}
	}
	paths, ok := in.Discovered[name]
	switch {
	case !ok:
		return UsedSkill{}, &UseSelectionError{
			Kind:      UseSkillNotFound,
			SourceKey: in.spec.SourceKey,
			SkillName: name,
		}
	case len(paths) > 1:
		return UsedSkill{}, &UseSelectionError{
			Kind:      UseDuplicateSkill,
			SourceKey: in.spec.SourceKey,
			SkillName: name,
			Count:     len(paths),
		}
	}
	subpath := paths[0]

	if err := in.cache.Cover(subpath); err != nil {
		return UsedSkill{}, fmt.Errorf("fetch %s into the Cache: %w", subpath, err)
	}
	dir := filepath.Join(in.cache.dir(), filepath.FromSlash(subpath))
	trust := signing.Trust{}
	if trustCert != "" {
		var err error
		if trust, err = certificateChainTrust(trustCert, trustCert); err != nil {
			return UsedSkill{}, err
		}
	} else {
		if err := ensureTrustRoot(in.cacheDir, true, dir); err != nil {
			return UsedSkill{}, err
		}
		if anySigned(dir) {
			if trusted, err := root.NewTrustedRootFromPath(trustRootPath(in.cacheDir)); err == nil {
				trust.TrustedRoot = trusted
			}
		}
	}
	result, err := verifySkill(dir, trust)
	if err != nil {
		return UsedSkill{}, &UseBlockedError{Name: name, Reason: "its signature does not verify: " + err.Error()}
	}
	body, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return UsedSkill{}, &UseBlockedError{Name: name, Reason: "it has no SKILL.md"}
	}
	if err != nil {
		return UsedSkill{}, err
	}
	used := UsedSkill{Name: name, Body: body, Signed: result.Signed}
	if result.Signer != (signing.Signer{}) {
		used.Signer = &result.Signer
	}
	return used, nil
}
