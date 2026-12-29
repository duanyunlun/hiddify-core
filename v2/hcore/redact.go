package hcore

// redactString and redactError replace fork-only hiddify/redact helpers.
// Encrypted profile support is removed when targeting official sing-box.
func redactString(s string) string {
	return s
}

func redactError(err error) error {
	return err
}
