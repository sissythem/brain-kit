package compartment

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// tomlTemplate is a brain.toml manifest, with a comment above each setting for someone reading
// the file. The name appears twice: as written in the first comment, and as a TOML string.
const tomlTemplate = `# Compartment manifest. ` + "`brain retire %[1]s`" + ` deletes what is listed here.
name = %[2]s
# The compartment's vault: its notes, in their own git repository.
vault = %[3]s
# work | project | personal: decides the skills it gets and where its content may go.
kind = %[4]s
# Folders whose sessions belong to this compartment, besides the vault.
code_roots = %[5]s
# Start of the names of this compartment's tmux sessions; no other compartment's may overlap it.
tmux_prefix = %[6]s
# How session ends reach the remote: push (commit to the branch), pr (one pull request per
# session) or automerge (the same, merged at once).
sync = %[7]s
# load: sessions of a profile that is not a compartment (the desktop app, IDEs) that start in this
# compartment's folders load its brain; warn: they are only told to switch profile.
default_profile = %[8]s
# Things to revoke by hand at retirement (tokens, SSH keys, cloud profiles).
credentials = %[9]s
`

// tomlFields is brain.toml as written. Kind, sync and default profile stay strings here, so that
// their parse functions name an unknown value instead of the decoder reporting a type error.
type tomlFields struct {
	Name           string   `toml:"name"`
	Vault          string   `toml:"vault"`
	Kind           string   `toml:"kind"`
	CodeRoots      []string `toml:"code_roots"`
	TmuxPrefix     string   `toml:"tmux_prefix"`
	Sync           string   `toml:"sync"`
	DefaultProfile string   `toml:"default_profile"`
	Credentials    []string `toml:"credentials"`
}

// loadTOML reads a brain.toml manifest. Errors other than a missing file name the file.
func loadTOML(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	manifest, err := parseTOML(string(data))
	if err != nil {
		return Manifest{}, fmt.Errorf("%s: %w", path, err)
	}
	return manifest, nil
}

// parseTOML turns brain.toml's content into a Manifest. A key brain-kit never writes is an error,
// so a misspelt setting is reported rather than ignored.
func parseTOML(data string) (Manifest, error) {
	var fields tomlFields
	meta, err := toml.Decode(data, &fields)
	if err != nil {
		return Manifest{}, err
	}
	if undecoded := meta.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, key := range undecoded {
			keys[i] = key.String()
		}
		return Manifest{}, fmt.Errorf("unknown setting %s", strings.Join(keys, ", "))
	}
	return fields.manifest()
}

// manifest checks the fields and fills the settings left out.
func (f tomlFields) manifest() (Manifest, error) {
	if f.Name == "" || f.Vault == "" {
		return Manifest{}, errors.New("name and vault are required")
	}
	kind, err := parseKind(f.Kind)
	if err != nil {
		return Manifest{}, err
	}
	sync, err := parseSyncMode(f.Sync)
	if err != nil {
		return Manifest{}, err
	}
	defaultProfile, err := parseDefaultProfile(f.DefaultProfile)
	if err != nil {
		return Manifest{}, err
	}
	return withDefaults(Manifest{
		Name:           f.Name,
		Vault:          f.Vault,
		Kind:           kind,
		CodeRoots:      nilIfEmpty(f.CodeRoots),
		TmuxPrefix:     f.TmuxPrefix,
		Sync:           sync,
		DefaultProfile: defaultProfile,
		Credentials:    nilIfEmpty(f.Credentials),
	})
}

// nilIfEmpty returns nil for an empty list, so `credentials = []` reads the same as leaving the
// setting out.
func nilIfEmpty(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	return items
}

// writeTOML writes m as a new brain.toml in m.ConfigDir. It refuses to overwrite one, and removes
// what it wrote when the write fails, so a half-written manifest is never left behind.
func writeTOML(m Manifest) error {
	path := filepath.Join(m.ConfigDir, manifestName)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.WriteString(tomlContent(m))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// replaceTOML rewrites m.ConfigDir's brain.toml with m. It writes a temporary file next to it and
// renames it over the old one, so an interrupted write leaves the old manifest whole.
func replaceTOML(m Manifest) error {
	path := filepath.Join(m.ConfigDir, manifestName)
	temp, err := os.CreateTemp(m.ConfigDir, manifestName+".*")
	if err != nil {
		return err
	}
	_, err = temp.WriteString(tomlContent(m))
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(temp.Name(), 0o600)
	}
	if err == nil {
		err = os.Rename(temp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(temp.Name())
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

func tomlContent(m Manifest) string {
	return fmt.Sprintf(tomlTemplate, m.Name, tomlString(m.Name), tomlString(m.Vault), tomlString(string(m.Kind)),
		tomlList(m.CodeRoots), tomlString(m.TmuxPrefix), tomlString(string(m.Sync)), tomlString(string(m.DefaultProfile)),
		tomlList(m.Credentials))
}

// tomlString quotes s as a TOML basic string. Quotes and backslashes are escaped, and control
// characters, which a basic string may not hold as they are, become \uXXXX escapes.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// tomlList writes items as a TOML array of strings on one line.
func tomlList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = tomlString(item)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}
