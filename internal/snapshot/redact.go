package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
)

const redactionDigestBytes = 8

// RedactEventMessage returns a stable marker that does not expose the message.
func RedactEventMessage(message string) string {
	return "redacted:sha256:" + shortDigest(message)
}

// RedactImage returns a stable marker that does not expose an image reference.
func RedactImage(image string) string {
	if image == "" {
		return ""
	}
	return "sha256:" + shortDigest(image)
}

func shortDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:redactionDigestBytes])
}
