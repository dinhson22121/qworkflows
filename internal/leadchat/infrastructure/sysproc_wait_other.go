//go:build !linux && !darwin

package infrastructure

import "errors"

var errNoNonReapingWait = errors.New("platform has no non-reaping child exit wait")

func awaitLeaderExit(int) error {
	return errNoNonReapingWait
}
