package ui

import "os"

// IsTerminal reports whether value is an *os.File attached to a character device.
func IsTerminal(value any) bool {
	file, ok := value.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Interactive reports whether both input and output are terminals.
func Interactive(input, output any) bool {
	return IsTerminal(input) && IsTerminal(output)
}
