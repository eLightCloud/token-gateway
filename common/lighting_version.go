package common

// Set at link time. An upstream release can have the same numeric version.
var versionSource string

func IsLightingBuild() bool {
	return versionSource == "lighting"
}
