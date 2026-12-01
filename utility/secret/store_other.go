//go:build !darwin && !windows

package secret

// fromStore returns "": there is no credential store here (Linux, including the Docker image),
// so secrets come only from the environment.
func fromStore(name string) string {
	return ""
}
