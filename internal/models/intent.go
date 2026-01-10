package models

// Intent represents the semantic intent of a change
type Intent string

const (
	IntentFeature  Intent = "feat"
	IntentBugfix   Intent = "fix"
	IntentRefactor Intent = "refactor"
	IntentTest     Intent = "test"
	IntentDocs     Intent = "docs"
	IntentStyle    Intent = "style"
	IntentChore    Intent = "chore"
	IntentPerf     Intent = "perf"
	IntentBuild    Intent = "build"
	IntentCI       Intent = "ci"
)

// String returns the string representation of an Intent
func (i Intent) String() string {
	return string(i)
}

// IsValid checks if the intent is a valid conventional commit type
func (i Intent) IsValid() bool {
	switch i {
	case IntentFeature, IntentBugfix, IntentRefactor, IntentTest,
		IntentDocs, IntentStyle, IntentChore, IntentPerf, IntentBuild, IntentCI:
		return true
	default:
		return false
	}
}

// Description returns a human-readable description of the intent
func (i Intent) Description() string {
	descriptions := map[Intent]string{
		IntentFeature:  "A new feature",
		IntentBugfix:   "A bug fix",
		IntentRefactor: "Code refactoring",
		IntentTest:     "Adding or updating tests",
		IntentDocs:     "Documentation changes",
		IntentStyle:    "Code style changes (formatting, etc.)",
		IntentChore:    "Maintenance tasks",
		IntentPerf:     "Performance improvements",
		IntentBuild:    "Build system changes",
		IntentCI:       "CI/CD configuration",
	}
	if desc, ok := descriptions[i]; ok {
		return desc
	}
	return "Unknown intent"
}
