package sops

import (
	"filippo.io/age"
	upstream "github.com/getsops/sops/v3"
)

// supportedMetadata limits what the upstream parser may interpret; SOPS still
// owns parsing and serialization. Fail closed on unknown policy fields.
func supportedMetadata(value any) bool {
	branch, ok := value.(upstream.TreeBranch)
	if !ok {
		return false
	}
	seen := make(map[string]bool, len(branch))
	for _, item := range branch {
		key, ok := item.Key.(string)
		if !ok || seen[key] {
			return false
		}
		seen[key] = true
		switch key {
		case "version", "mac", "lastmodified":
			if str, ok := item.Value.(string); !ok || str == "" {
				return false
			}
		case "age":
			if !nativeRecipients(item.Value) {
				return false
			}
		case "unencrypted_suffix":
			if item.Value != upstream.DefaultUnencryptedSuffix {
				return false
			}
		case "kms", "gcp_kms", "hckms", "azure_kv", "hc_vault", "pgp":
			// Older SOPS files may include placeholders for inactive backends.
			if entries, ok := item.Value.([]any); item.Value != nil && (!ok || len(entries) > 0) {
				return false
			}
		default:
			return false
		}
	}
	return seen["age"] && seen["version"] && seen["mac"] && seen["lastmodified"]
}

func nativeRecipients(value any) bool {
	records, ok := value.([]any)
	if !ok || len(records) == 0 {
		return false
	}
	for _, record := range records {
		branch, ok := record.(upstream.TreeBranch)
		if !ok || len(branch) != 2 {
			return false
		}
		var recipient, wrappedKey string
		for _, item := range branch {
			str, ok := item.Value.(string)
			if !ok {
				return false
			}
			switch item.Key {
			case "recipient":
				recipient = str
			case "enc":
				wrappedKey = str
			default:
				return false
			}
		}
		if _, err := age.ParseX25519Recipient(recipient); err != nil || wrappedKey == "" {
			return false
		}
	}
	return true
}
