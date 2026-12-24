//go:build unix

package infrastructure

import "syscall"

const auditNoFollow = syscall.O_NOFOLLOW
