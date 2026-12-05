package compartment

import "errors"

// Create writes a new brain.toml for m in m.ConfigDir. It refuses a manifest without a kind, and
// one that already exists.
func Create(m Manifest) error {
	if m.Kind == KindUnset {
		return errors.New("a new compartment needs --kind (work project personal)")
	}
	m, err := withDefaults(m)
	if err != nil {
		return err
	}
	return writeTOML(m)
}

// SetKind changes the kind in configDir's manifest.
func SetKind(configDir string, kind Kind) error {
	return update(configDir, func(m *Manifest) error {
		m.Kind = kind
		return nil
	})
}

// SetDefaultProfile changes the default-profile setting in configDir's manifest.
func SetDefaultProfile(configDir string, profile DefaultProfile) error {
	return update(configDir, func(m *Manifest) error {
		m.DefaultProfile = profile
		return nil
	})
}

// AddCodeRoots adds the code roots the manifest does not list yet, after the ones it does.
func AddCodeRoots(configDir string, roots []string) error {
	return update(configDir, func(m *Manifest) error {
		for _, root := range roots {
			if !contains(m.CodeRoots, root) {
				m.CodeRoots = append(m.CodeRoots, root)
			}
		}
		return nil
	})
}

// update applies change to configDir's manifest and writes it back.
func update(configDir string, change func(*Manifest) error) error {
	manifest, err := Load(configDir)
	if err != nil {
		return err
	}
	if err := change(&manifest); err != nil {
		return err
	}
	return replaceTOML(manifest)
}

func contains(items []string, item string) bool {
	for _, i := range items {
		if i == item {
			return true
		}
	}
	return false
}
