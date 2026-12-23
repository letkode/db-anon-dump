//go:build !unix

package doctor

import "go.letkode.cl/dbanondump/internal/msg"

func freeBytes(string) (uint64, error) { return 0, msg.Err("doctor.space.unsupported") }
