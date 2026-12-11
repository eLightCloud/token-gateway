package common

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLinuxDeploymentMountUsesDeepestWholePathMatch(t *testing.T) {
	mounts := `10 1 0:1 / / rw - overlay overlay rw
20 10 8:1 / /data rw - ext4 /dev/sda1 rw
30 20 8:2 /cache /data/my\040files rw - xfs /dev/sda2 rw
40 20 8:1 /archive /archive rw - ext4 /dev/sda1 rw
`
	mount, err := linuxDeploymentMount(strings.NewReader(mounts), "/data/my files/cache")
	require.NoError(t, err)
	assert.Equal(t, "/data/my files", mount.point)
	assert.Equal(t, "xfs", mount.kind)
	assert.Equal(t, "30", mount.id)

	mount, err = linuxDeploymentMount(strings.NewReader(mounts), "/database")
	require.NoError(t, err)
	assert.Equal(t, "/", mount.point)

	data, err := linuxDeploymentMount(strings.NewReader(mounts), "/data/business")
	require.NoError(t, err)
	archive, err := linuxDeploymentMount(strings.NewReader(mounts), "/archive/reports")
	require.NoError(t, err)
	assert.NotEqual(t, data.id, archive.id)
	assert.True(t, (DeploymentDisk{filesystem: data.filesystem}).MayShareFilesystem(DeploymentDisk{filesystem: archive.filesystem}))
	assert.False(t, (DeploymentDisk{filesystem: mount.filesystem}).MayShareFilesystem(DeploymentDisk{filesystem: archive.filesystem}))
}
