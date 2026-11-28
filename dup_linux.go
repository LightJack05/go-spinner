package spinner

import "golang.org/x/sys/unix"

// dup2 uses dup3 because some Linux architectures (e.g. arm64) have no dup2.
func dup2(oldfd, newfd int) error {
	for {
		err := unix.Dup3(oldfd, newfd, 0)
		if err != unix.EINTR {
			return err
		}
	}
}
