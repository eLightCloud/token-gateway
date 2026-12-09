package service

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
)

func sampleOperationsDeploymentDisk(path string) operationsResource {
	sample, _ := common.InspectDeploymentDisk(path)
	resource := operationsResource{
		Name: "Disk", DiskPath: path,
		Detail: operationsAlertText("disk_deployment") + " " + path,
	}
	if space := sample.Space; space != nil {
		resource.Valid = true
		resource.Value = space.UsedPercent
		resource.Detail += fmt.Sprintf(" free=%d total=%d bytes", space.Free, space.Total)
	}
	return resource
}

// Keep disk alerts tied to the selected path when the settings change while mail is queued.
func alertsForDeploymentDisk(dst, batch []operationsAlert, path string) []operationsAlert {
	for _, alert := range batch {
		if alert.DiskPath == "" || alert.DiskPath == path {
			dst = append(dst, alert)
		}
	}
	return dst
}
