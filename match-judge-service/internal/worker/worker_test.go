package worker

import "testing"

func TestIsSupportedTask(t *testing.T) {
	supportedLanguages := []string{"python", "javascript", "cpp"}
	for _, firstLanguage := range supportedLanguages {
		for _, secondLanguage := range supportedLanguages {
			task := MatchTaskMessage{
				PlayerOneLanguage: firstLanguage,
				PlayerTwoLanguage: secondLanguage,
			}
			if !isSupportedTask(task) {
				t.Fatalf("expected %q vs %q to be supported", firstLanguage, secondLanguage)
			}
		}
	}

	unsupportedTasks := []MatchTaskMessage{
		{PlayerOneLanguage: "typescript", PlayerTwoLanguage: "python"},
		{PlayerOneLanguage: "python", PlayerTwoLanguage: "typescript"},
		{PlayerOneLanguage: "python", PlayerTwoLanguage: "js"},
	}
	for _, task := range unsupportedTasks {
		if isSupportedTask(task) {
			t.Fatalf("expected %q vs %q to be unsupported", task.PlayerOneLanguage, task.PlayerTwoLanguage)
		}
	}
}
