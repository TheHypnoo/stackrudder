package pilot

var advancedTasks = []string{"trace", "retry", "batch"}

type Forecast struct {
	Cells        int `json:"cells"`
	Direct       int `json:"direct"`
	Orchestrated int `json:"orchestrated"`
	Processes    int `json:"processes"`
	Ceiling      int `json:"ceiling"`
}

// Estimate uses the actual routes. It cannot count extra work a provider
// starts internally and never authorizes or reserves a process.
func Estimate(task string) (Forecast, error) {
	tasks := []string{task}
	if task == "all" {
		tasks = advancedTasks
	}
	var f Forecast
	for _, kind := range tasks {
		for _, provider := range []string{"codex", "claude"} {
			for _, client := range clients {
				for _, mode := range []string{"direct", "orchestrated"} {
					plan, _, err := advanced(kind, client, "preview", "low", provider, mode)
					if err != nil {
						return Forecast{}, err
					}
					f.Cells++
					f.Ceiling += plan.MaxAttempts
					if mode == "direct" {
						f.Direct += len(plan.Steps)
					} else {
						f.Orchestrated += len(plan.Steps)
					}
				}
			}
		}
	}
	f.Processes = f.Direct + f.Orchestrated
	return f, nil
}
