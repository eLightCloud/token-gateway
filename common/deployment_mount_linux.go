package common

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

func deploymentMountAt(path string) (deploymentMount, error) {
	file, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return deploymentMount{}, err
	}
	defer file.Close()
	return linuxDeploymentMount(file, path)
}

// linuxDeploymentMount finds the deepest mount containing the resolved path.
func linuxDeploymentMount(mounts io.Reader, path string) (deploymentMount, error) {
	var mount deploymentMount
	scanner := bufio.NewScanner(mounts)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	for scanner.Scan() {
		left, right, ok := strings.Cut(scanner.Text(), " - ")
		if !ok {
			continue
		}
		fields := strings.Fields(left)
		kind, _, _ := strings.Cut(right, " ")
		if len(fields) < 6 || kind == "" {
			continue
		}
		point := unescape.Replace(fields[4])
		if len(point) >= len(mount.point) && (point == "/" || path == point || strings.HasPrefix(path, point+"/")) {
			mount = deploymentMount{point: point, kind: kind, id: fields[0], filesystem: fields[2]}
		}
	}
	if err := scanner.Err(); err != nil {
		return deploymentMount{}, err
	}
	if mount.point == "" {
		return deploymentMount{}, fmt.Errorf("mount for %q not found", path)
	}
	return mount, nil
}
