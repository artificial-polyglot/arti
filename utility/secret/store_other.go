//go:build !darwin && !windows

package secret

import "errors"

// fromStore returns "": there is no credential store here (Linux, including the Docker image),
// so secrets come only from the environment.
func fromStore(name string) string {
	return ""
}

// promptToStore fails: there is no credential store to save to.
func promptToStore(name string) error {
	return errors.New("this system has no credential store; set " + name + " in the environment")
}
