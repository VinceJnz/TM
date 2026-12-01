package bookingschema

import (
	"crypto/md5"
	"fmt"
)

// Name matches the namespace created by migration 0043 for each application schema.
func Name(main string) string {
	if main == "public" {
		return "booking_v2"
	}
	return fmt.Sprintf("booking_v2_%x", md5.Sum([]byte(main)))
}
