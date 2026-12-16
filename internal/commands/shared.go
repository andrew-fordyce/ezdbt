package commands
// ---------- small helpers ----------

func exitCode(success bool) int {
	if success {
		return 0
	}
	return 1
}
