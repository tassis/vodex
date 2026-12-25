package store

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

func Signature(v any) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
