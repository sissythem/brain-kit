package provision

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sissythem/brain-kit/internal/compartment"
)

// skillsFolder writes three skills: shared (no applies_to), standup (work) and coordinator
// (project and personal, in brackets).
func skillsFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	skills := map[string]string{
		"shared":      "---\nname: shared\n---\n",
		"standup":     "---\nname: standup\napplies_to: work\n---\n",
		"coordinator": "---\nname: coordinator\napplies_to: [project, personal]\n---\n",
	}
	for name, content := range skills {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, name), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name, "SKILL.md"), []byte(content), 0o644))
	}
	return dir
}

func linked(t *testing.T, configDir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(configDir, "skills"))
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func TestLinkSkillsLinksTheSkillsForTheKind(t *testing.T) {
	tests := []struct {
		kind compartment.Kind
		want []string
	}{
		{compartment.KindWork, []string{"shared", "standup"}},
		{compartment.KindProject, []string{"coordinator", "shared"}},
		{compartment.KindPersonal, []string{"coordinator", "shared"}},
		{compartment.KindUnset, []string{"shared"}},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			skills, configDir := skillsFolder(t), t.TempDir()

			err := LinkSkills(skills, configDir, tt.kind, &bytes.Buffer{})

			require.NoError(t, err)
			assert.Equal(t, tt.want, linked(t, configDir))
			target, err := os.Readlink(filepath.Join(configDir, "skills", "shared"))
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(skills, "shared"), target)
		})
	}
}

func TestLinkSkillsAfterAChangeOfKindRemovesTheOldKindsLinks(t *testing.T) {
	skills, configDir := skillsFolder(t), t.TempDir()
	require.NoError(t, LinkSkills(skills, configDir, compartment.KindWork, &bytes.Buffer{}))

	err := LinkSkills(skills, configDir, compartment.KindProject, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, []string{"coordinator", "shared"}, linked(t, configDir))
}

func TestLinkSkillsRepointsLinksToANewFolder(t *testing.T) {
	oldSkills, newSkills, configDir := skillsFolder(t), skillsFolder(t), t.TempDir()
	require.NoError(t, LinkSkills(oldSkills, configDir, compartment.KindWork, &bytes.Buffer{}))

	err := LinkSkills(newSkills, configDir, compartment.KindWork, &bytes.Buffer{})

	require.NoError(t, err)
	target, err := os.Readlink(filepath.Join(configDir, "skills", "standup"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(newSkills, "standup"), target)
}

func TestLinkSkillsLeavesTheUsersOwnSkillsAlone(t *testing.T) {
	skills, configDir := skillsFolder(t), t.TempDir()
	own := filepath.Join(configDir, "skills", "standup")
	require.NoError(t, os.MkdirAll(own, 0o755))

	err := LinkSkills(skills, configDir, compartment.KindProject, &bytes.Buffer{})

	require.NoError(t, err)
	info, err := os.Lstat(own)
	require.NoError(t, err)
	assert.True(t, info.IsDir(), "the user's own folder is kept, not removed")
}

func TestLinkSkillsWithoutAKindWarns(t *testing.T) {
	var warnings bytes.Buffer

	err := LinkSkills(skillsFolder(t), filepath.Join(t.TempDir(), ".claude-legacy"), compartment.KindUnset, &warnings)

	require.NoError(t, err)
	assert.Equal(t, "brain: .claude-legacy has no kind; only shared skills linked (re-run with --kind)\n", warnings.String())
}

func TestInstallAssetsWritesThemUnderTheVersion(t *testing.T) {
	assets := fstest.MapFS{
		"skills/shared/SKILL.md":         {Data: []byte("shared")},
		"templates/vault/inbox/.gitkeep": {Data: nil},
	}
	dataDir := t.TempDir()

	root, err := InstallAssets(assets, dataDir, "v1.2.3", "")

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dataDir, "brain-kit", "v1.2.3"), root)
	assert.FileExists(t, filepath.Join(root, "skills", "shared", "SKILL.md"))
	assert.FileExists(t, filepath.Join(root, "templates", "vault", "inbox", ".gitkeep"))
}

func TestInstallAssetsWithAKitRootUsesTheCheckout(t *testing.T) {
	dataDir := t.TempDir()

	root, err := InstallAssets(fstest.MapFS{"skills/shared/SKILL.md": {}}, dataDir, "v1.2.3", "/home/you/brain-kit")

	require.NoError(t, err)
	assert.Equal(t, "/home/you/brain-kit", root)
	assert.NoDirExists(t, filepath.Join(dataDir, "brain-kit"))
}
