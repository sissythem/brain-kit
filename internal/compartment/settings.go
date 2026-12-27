package compartment

import "fmt"

// EnvrcMarker is the first line of every .envrc brain-kit writes in a code root. A .envrc without
// it is the user's own: brain-kit never overwrites it, and retiring the compartment leaves it.
const EnvrcMarker = "# managed by brain-kit"

// Kind says what a compartment holds. It decides which skills the compartment gets and where its
// content may go.
type Kind string

// The kinds a compartment can have. KindUnset belongs to manifests written before kinds existed:
// such a compartment gets only the shared skills and the rule that nothing leaves it.
const (
	KindUnset    Kind = ""
	KindWork     Kind = "work"
	KindProject  Kind = "project"
	KindPersonal Kind = "personal"
)

// SyncMode says how a session end reaches the vault's remote.
type SyncMode string

// The sync modes: commit and push to the vault's branch, open one pull request per session for
// the user to review, or open it and merge it at once.
const (
	SyncPush      SyncMode = "push"
	SyncPR        SyncMode = "pr"
	SyncAutomerge SyncMode = "automerge"
)

// UsesPullRequests reports whether session ends reach the remote through a session branch.
func (m SyncMode) UsesPullRequests() bool {
	return m == SyncPR || m == SyncAutomerge
}

// DefaultProfile says what happens to a session of a profile that is not a compartment (the
// desktop app, IDEs) when it starts in this compartment's folders.
type DefaultProfile string

// The default-profile settings: load this compartment's brain, or only warn about the profile.
const (
	ProfileLoad DefaultProfile = "load"
	ProfileWarn DefaultProfile = "warn"
)

// parseKind accepts the kinds above and nothing else, so a typo in a manifest stops the command
// instead of quietly giving the compartment the strictest rules.
func parseKind(s string) (Kind, error) {
	switch k := Kind(s); k {
	case KindUnset, KindWork, KindProject, KindPersonal:
		return k, nil
	}
	return "", fmt.Errorf("unknown kind %q (want work, project or personal)", s)
}

// parseSyncMode accepts the sync modes above, and an empty value as a missing one, which
// withDefaults fills.
func parseSyncMode(s string) (SyncMode, error) {
	switch m := SyncMode(s); m {
	case "", SyncPush, SyncPR, SyncAutomerge:
		return m, nil
	}
	return "", fmt.Errorf("unknown sync mode %q (want push, pr or automerge)", s)
}

// parseDefaultProfile accepts the default-profile settings above, and an empty value as a missing
// one, which withDefaults fills.
func parseDefaultProfile(s string) (DefaultProfile, error) {
	switch p := DefaultProfile(s); p {
	case "", ProfileLoad, ProfileWarn:
		return p, nil
	}
	return "", fmt.Errorf("unknown default profile %q (want load or warn)", s)
}
