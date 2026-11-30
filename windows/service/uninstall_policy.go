package main

func uninstallKeepsData(args []string) bool {
	for _, arg := range args {
		if arg == "--purge-data" {
			return false
		}
	}
	return true
}

func shouldRemoveProgramData(keepData bool) bool {
	return !keepData
}
